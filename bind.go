package scmd

import (
	"fmt"
	"os"
	"reflect"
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
			}
		}
		if len(vals) == 0 && f.hasDef {
			vals, src = []string{f.def}, SourceDefault
		}
		if len(vals) == 0 {
			if f.required {
				errs = append(errs, fmt.Sprintf("--%s: обязательный флаг не задан", f.name))
			}
			continue
		}
		if src == SourceArgv && f.deprecated != "" {
			fmt.Fprintf(a.stderr, "предупреждение: флаг --%s устарел: %s\n", f.name, f.deprecated)
		}
		if len(f.enum) > 0 && !f.isCount {
			for _, v := range expand(vals, f.isSlice) {
				if v != "" && !contains(f.enum, v) {
					errs = append(errs, fmt.Sprintf("--%s: %q не входит в допустимые значения (%s)",
						f.name, v, strings.Join(f.enum, "|")))
				}
			}
		}
		fv := target.FieldByIndex(f.index)
		if err := assignFlag(fv, f, vals, src); err != nil {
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
				errs = append(errs, fmt.Sprintf("<%s>: обязательный аргумент не задан", arg.name))
			}
			continue
		}
		if len(arg.enum) > 0 && !contains(arg.enum, pos[0]) {
			errs = append(errs, fmt.Sprintf("<%s>: %q не входит в допустимые значения (%s)",
				arg.name, pos[0], strings.Join(arg.enum, "|")))
			pos = pos[1:]
			continue
		}
		var err error
		if arg.isValue {
			err = fv.Addr().Interface().(flagValue).setFromString(pos[0], SourceArgv)
		} else {
			err = setScalar(fv, pos[0])
		}
		if err != nil {
			errs = append(errs, fmt.Sprintf("<%s>: %v", arg.name, err))
		}
		pos = pos[1:]
	}
	if len(pos) > 0 {
		errs = append(errs, fmt.Sprintf("лишние аргументы: %s", strings.Join(pos, " ")))
	}

	if len(errs) > 0 {
		return &UsageError{Problems: errs}
	}
	return nil
}

// assignFlag записывает значения в поле с учётом вида флага.
func assignFlag(v reflect.Value, f *flagSpec, vals []string, src Source) error {
	fromArgv := src == SourceArgv
	switch {
	case f.isValue:
		if fromArgv && len(vals) > 1 {
			return fmt.Errorf("флаг указан несколько раз")
		}
		return v.Addr().Interface().(flagValue).setFromString(vals[len(vals)-1], src)
	case f.isCount:
		if !fromArgv {
			return setScalar(v, vals[0])
		}
		n := 0
		for _, s := range vals {
			if s == "" {
				n++
				continue
			}
			k, err := strconv.Atoi(strings.TrimSpace(s))
			if err != nil {
				return fmt.Errorf("%q не является целым числом", s)
			}
			n += k
		}
		v.SetInt(int64(n))
		return nil
	case f.isSlice:
		return setSlice(v, vals)
	case f.isMap:
		return setMap(v, vals)
	default:
		if fromArgv && len(vals) > 1 {
			return fmt.Errorf("флаг указан несколько раз")
		}
		return setScalar(v, vals[len(vals)-1])
	}
}
