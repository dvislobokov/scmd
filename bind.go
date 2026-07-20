package scmd

import (
	"fmt"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// UsageError — ошибка использования CLI (не заданы обязательные флаги,
// не парсится значение, не прошёл Validate). Приводит к коду выхода 2.
// Problems содержит все проблемы разом.
type UsageError struct {
	Problems []string
}

func (e *UsageError) Error() string { return strings.Join(e.Problems, "; ") }

// bindOptions заполняет структуру опций по цепочке источников:
// флаг из argv > переменная среды (тег env) > sconf (тег conf либо имя
// флага) > default из тега. Все ошибки собираются в один UsageError.
func (a *App) bindOptions(sp *spec, p *parsed, target reflect.Value) error {
	loc := &a.loc
	var errs []string

	for _, f := range sp.flags {
		vals := p.values[f.name]
		src := SourceNone
		if len(vals) > 0 {
			src = SourceArgv
		}
		if len(vals) == 0 && f.env != "" {
			if v, ok := os.LookupEnv(f.env); ok {
				vals, src = []string{v}, SourceEnv
			}
		}
		if len(vals) == 0 && a.cfg != nil {
			key := f.conf
			if key == "" {
				key = f.name
			}
			key = strings.ReplaceAll(key, ".", ":")
			if v, ok := a.cfg.Get(key); ok {
				vals, src = []string{v}, SourceConf
			} else if (f.isSlice || f.isMap) && a.cfg.Exists(key) {
				// Списки и map из конфигурации: YAML-массив приходит как
				// key:0, key:1, ..., map — как key:имя. Собираем дочерние
				// значения; для map — в форме "имя=значение".
				if vs := confChildren(a.cfg, key, f.isMap); len(vs) > 0 {
					vals, src = vs, SourceConf
				}
			}
		}
		if len(vals) == 0 && f.hasDef {
			vals, src = []string{f.def}, SourceDefault
		}
		if len(vals) == 0 {
			if f.required {
				errs = append(errs, fmt.Sprintf(loc.ErrRequiredFlag, f.name))
			}
			continue
		}
		if src == SourceArgv && f.deprecated != "" {
			fmt.Fprintf(a.stderr, loc.WarnDeprecatedFlag+"\n", f.name, f.deprecated)
		}
		if len(f.enum) > 0 && !f.isCount {
			for _, v := range expand(vals, f.isSlice) {
				if v != "" && !contains(f.enum, v) {
					errs = append(errs, fmt.Sprintf(loc.ErrEnumFlag,
						f.name, v, strings.Join(f.enum, "|")))
				}
			}
		}
		fv := target.FieldByIndex(f.index)
		if err := assignFlag(fv, f, vals, src, loc); err != nil {
			errs = append(errs, fmt.Sprintf("--%s: %v", f.name, err))
		}
	}

	pos := p.pos
	for _, arg := range sp.args {
		fv := target.FieldByIndex(arg.index)
		if arg.rest {
			fv.Set(reflect.ValueOf(append([]string{}, pos...)))
			pos = nil
			continue
		}
		if len(pos) == 0 {
			if arg.required {
				errs = append(errs, fmt.Sprintf(loc.ErrRequiredArg, arg.name))
			}
			continue
		}
		if len(arg.enum) > 0 && !contains(arg.enum, pos[0]) {
			errs = append(errs, fmt.Sprintf(loc.ErrEnumArg,
				arg.name, pos[0], strings.Join(arg.enum, "|")))
			pos = pos[1:]
			continue
		}
		var err error
		if arg.isValue {
			err = fv.Addr().Interface().(flagValue).setFromString(pos[0], SourceArgv, loc)
		} else {
			err = setScalar(fv, pos[0], loc)
		}
		if err != nil {
			errs = append(errs, fmt.Sprintf("<%s>: %v", arg.name, err))
		}
		pos = pos[1:]
	}
	if len(pos) > 0 {
		errs = append(errs, fmt.Sprintf(loc.ErrExtraArgs, strings.Join(pos, " ")))
	}

	if len(errs) > 0 {
		return &UsageError{Problems: errs}
	}
	return nil
}

// confReader — часть API sconf.Config, нужная для чтения дочерних значений.
type confReader interface {
	Get(key string) (string, bool)
	GetChildren(key string) []string
}

// confChildren собирает значения списка или map из дочерних ключей
// конфигурации. Индексы списков сортируются численно (2 раньше 10).
func confChildren(cfg confReader, key string, asMap bool) []string {
	children := cfg.GetChildren(key)
	if len(children) == 0 {
		return nil
	}
	if !asMap {
		numeric := true
		for _, ch := range children {
			if _, err := strconv.Atoi(ch); err != nil {
				numeric = false
				break
			}
		}
		if numeric {
			sort.Slice(children, func(i, j int) bool {
				a, _ := strconv.Atoi(children[i])
				b, _ := strconv.Atoi(children[j])
				return a < b
			})
		}
	}
	out := make([]string, 0, len(children))
	for _, ch := range children {
		v, ok := cfg.Get(key + ":" + ch)
		if !ok {
			continue
		}
		if asMap {
			out = append(out, ch+"="+v)
		} else {
			out = append(out, v)
		}
	}
	return out
}

// assignFlag записывает значения в поле с учётом вида флага.
func assignFlag(v reflect.Value, f *flagSpec, vals []string, src Source, loc *Locale) error {
	fromArgv := src == SourceArgv
	switch {
	case f.isValue:
		if fromArgv && len(vals) > 1 {
			return fmt.Errorf("%s", loc.ErrFlagRepeated)
		}
		return v.Addr().Interface().(flagValue).setFromString(vals[len(vals)-1], src, loc)
	case f.isCount:
		if !fromArgv {
			return setScalar(v, vals[0], loc)
		}
		n := 0
		for _, s := range vals {
			if s == "" {
				n++
				continue
			}
			k, err := strconv.Atoi(strings.TrimSpace(s))
			if err != nil {
				return fmt.Errorf(loc.ErrNotInt, s)
			}
			n += k
		}
		v.SetInt(int64(n))
		return nil
	case f.isSlice:
		return setSlice(v, vals, loc)
	case f.isMap:
		return setMap(v, vals, loc)
	default:
		if fromArgv && len(vals) > 1 {
			return fmt.Errorf("%s", loc.ErrFlagRepeated)
		}
		return setScalar(v, vals[len(vals)-1], loc)
	}
}
