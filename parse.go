package scmd

import (
	"fmt"
	"strings"
)

// parsed — результат разбора argv для одной команды: сырые значения флагов
// (по длинному имени) и позиционные токены. Ошибки собираются все разом,
// а не по одной, как в dotnet CommandLineParser.
type parsed struct {
	values map[string][]string
	pos    []string
	help   bool
}

// looksLikeFlag сообщает, выглядит ли токен как флаг. Отрицательные числа
// ("-1", "-0.5") флагами не считаются.
func looksLikeFlag(t string) bool {
	if len(t) < 2 || t[0] != '-' {
		return false
	}
	c := t[1]
	return !(c >= '0' && c <= '9') && c != '.'
}

// parseArgs разбирает argv по спеке команды. Поддерживается GNU-стиль:
// --flag v, --flag=v, -p v, -p=v, комбинированные короткие (-vvv) для
// bool/count, "--" — конец флагов. При passUnknown неизвестные флаги не
// считаются ошибкой, а попадают в позиционные токены (для CLI-обёрток).
func parseArgs(sp *spec, argv []string, passUnknown bool, loc *Locale) (*parsed, []string) {
	byLong := map[string]*flagSpec{}
	byShort := map[string]*flagSpec{}
	for _, f := range sp.flags {
		byLong[f.name] = f
		if f.short != "" {
			byShort[f.short] = f
		}
	}

	p := &parsed{values: map[string][]string{}}
	var errs []string
	add := func(f *flagSpec, v string) { p.values[f.name] = append(p.values[f.name], v) }
	unknown := func(display string, raw string) {
		if passUnknown {
			p.pos = append(p.pos, raw)
			return
		}
		errs = append(errs, fmt.Sprintf(loc.ErrUnknownFlag, display))
	}

	for i := 0; i < len(argv); i++ {
		t := argv[i]

		if t == "--" {
			p.pos = append(p.pos, argv[i+1:]...)
			break
		}

		if !looksLikeFlag(t) {
			p.pos = append(p.pos, t)
			continue
		}

		if strings.HasPrefix(t, "--") {
			name, val, hasVal := strings.Cut(t[2:], "=")
			if name == "help" {
				p.help = true
				continue
			}
			f := byLong[name]
			if f == nil {
				unknown("--"+name, t)
				continue
			}
			switch {
			case hasVal:
				add(f, val)
			case f.isBool:
				add(f, "true")
			case f.isCount:
				add(f, "")
			default:
				if i+1 >= len(argv) {
					errs = append(errs, fmt.Sprintf(loc.ErrFlagNeedsValue, "--"+name))
					continue
				}
				i++
				add(f, argv[i])
			}
			continue
		}

		body := t[1:]
		if body == "h" {
			p.help = true
			continue
		}
		name, val, hasVal := strings.Cut(body, "=")
		if len(name) == 1 {
			f := byShort[name]
			if f == nil {
				unknown("-"+name, t)
				continue
			}
			switch {
			case hasVal:
				add(f, val)
			case f.isBool:
				add(f, "true")
			case f.isCount:
				add(f, "")
			default:
				if i+1 >= len(argv) {
					errs = append(errs, fmt.Sprintf(loc.ErrFlagNeedsValue, "-"+name))
					continue
				}
				i++
				add(f, argv[i])
			}
			continue
		}
		// Комбинированные короткие флаги: каждый символ обязан быть
		// зарегистрированным bool- или count-флагом (-vvv, -vd).
		ok := !hasVal
		for _, c := range name {
			f := byShort[string(c)]
			if f == nil || (!f.isBool && !f.isCount) {
				ok = false
				break
			}
		}
		if !ok {
			unknown(t, t)
			continue
		}
		for _, c := range name {
			f := byShort[string(c)]
			if f.isBool {
				add(f, "true")
			} else {
				add(f, "")
			}
		}
	}
	return p, errs
}
