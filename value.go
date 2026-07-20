package scmd

import (
	"encoding"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
)

var (
	countType     = reflect.TypeOf(Count(0))
	durationType  = reflect.TypeOf(time.Duration(0))
	stringsType   = reflect.TypeOf([]string(nil))
	flagValueType = reflect.TypeOf((*flagValue)(nil)).Elem()
)

// Source — откуда пришло значение флага.
type Source int

const (
	SourceNone    Source = iota // значение не задано вовсе
	SourceDefault               // default из тега
	SourceConf                  // конфигурация sconf
	SourceEnv                   // переменная среды
	SourceArgv                  // командная строка
)

func (s Source) String() string {
	switch s {
	case SourceDefault:
		return "default"
	case SourceConf:
		return "conf"
	case SourceEnv:
		return "env"
	case SourceArgv:
		return "argv"
	default:
		return "none"
	}
}

// Value[T] — обёртка поля опций, помнящая, было ли значение задано явно и
// откуда пришло (аналог flag.Changed в cobra):
//
//	Port scmd.Value[int] `flag:"port" default:"8080"`
//	...
//	opts.Port.Get()    // 8080
//	opts.Port.IsSet()  // false, если остался default
type Value[T any] struct {
	val T
	src Source
}

// Get возвращает значение (нулевое, если не задано и нет default).
func (v Value[T]) Get() T { return v.val }

// IsSet сообщает, было ли значение задано явно (argv, env или sconf),
// а не взято из default.
func (v Value[T]) IsSet() bool { return v.src > SourceDefault }

// Source возвращает источник значения.
func (v Value[T]) Source() Source { return v.src }

// flagValue — внутренний интерфейс, который реализует *Value[T].
type flagValue interface {
	setFromString(s string, src Source) error
	valueElemType() reflect.Type
}

func (v *Value[T]) setFromString(s string, src Source) error {
	if err := setScalar(reflect.ValueOf(&v.val).Elem(), s); err != nil {
		return err
	}
	v.src = src
	return nil
}

func (v *Value[T]) valueElemType() reflect.Type {
	return reflect.TypeOf((*T)(nil)).Elem()
}

// setScalar записывает строковое значение в скалярное поле. Поддерживаются
// примитивы, time.Duration и любой тип с encoding.TextUnmarshaler.
func setScalar(v reflect.Value, s string) error {
	if v.CanAddr() {
		if u, ok := v.Addr().Interface().(encoding.TextUnmarshaler); ok {
			return u.UnmarshalText([]byte(s))
		}
	}
	s = strings.TrimSpace(s)
	switch v.Kind() {
	case reflect.String:
		v.SetString(s)
	case reflect.Bool:
		b, err := strconv.ParseBool(s)
		if err != nil {
			return fmt.Errorf("%q не является булевым значением", s)
		}
		v.SetBool(b)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if v.Type() == durationType {
			d, err := time.ParseDuration(s)
			if err != nil {
				return fmt.Errorf("%q не является длительностью (пример: 30s, 1h5m)", s)
			}
			v.SetInt(int64(d))
			return nil
		}
		n, err := strconv.ParseInt(s, 10, v.Type().Bits())
		if err != nil {
			return fmt.Errorf("%q не является целым числом", s)
		}
		v.SetInt(n)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(s, 10, v.Type().Bits())
		if err != nil {
			return fmt.Errorf("%q не является неотрицательным целым", s)
		}
		v.SetUint(n)
	case reflect.Float32, reflect.Float64:
		f, err := strconv.ParseFloat(s, v.Type().Bits())
		if err != nil {
			return fmt.Errorf("%q не является числом", s)
		}
		v.SetFloat(f)
	default:
		return fmt.Errorf("тип %s не поддерживается", v.Type())
	}
	return nil
}

// setSlice заполняет слайс. Каждое из vals может содержать несколько
// элементов через запятую: --tag a --tag b,c даёт [a b c].
func setSlice(v reflect.Value, vals []string) error {
	elem := v.Type().Elem()
	out := reflect.MakeSlice(v.Type(), 0, len(vals))
	for _, raw := range vals {
		for _, part := range strings.Split(raw, ",") {
			ev := reflect.New(elem).Elem()
			if err := setScalar(ev, part); err != nil {
				return err
			}
			out = reflect.Append(out, ev)
		}
	}
	v.Set(out)
	return nil
}

// setMap заполняет map[string]T из значений вида k=v (аналог StringToString
// в pflag): --label a=1 --label b=2,c=3 даёт {a:1 b:2 c:3}.
func setMap(v reflect.Value, vals []string) error {
	elem := v.Type().Elem()
	out := reflect.MakeMap(v.Type())
	for _, raw := range vals {
		for _, part := range strings.Split(raw, ",") {
			k, val, ok := strings.Cut(part, "=")
			if !ok {
				return fmt.Errorf("%q не является парой ключ=значение", part)
			}
			ev := reflect.New(elem).Elem()
			if err := setScalar(ev, val); err != nil {
				return err
			}
			out.SetMapIndex(reflect.ValueOf(strings.TrimSpace(k)), ev)
		}
	}
	v.Set(out)
	return nil
}

// expand разворачивает сырые значения в итоговый список элементов —
// для проверки enum у слайсов (с учётом запятых).
func expand(vals []string, isSlice bool) []string {
	if !isSlice {
		return vals
	}
	var out []string
	for _, raw := range vals {
		for _, part := range strings.Split(raw, ",") {
			out = append(out, strings.TrimSpace(part))
		}
	}
	return out
}
