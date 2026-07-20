package scmd

import (
	"fmt"
	"reflect"
	"strings"
)

// flagSpec — модель одного флага, построенная из тегов поля.
type flagSpec struct {
	name       string // длинное имя: --port
	short      string // короткое имя: -p
	help       string
	def        string
	hasDef     bool
	env        string // имя переменной среды
	conf       string // ключ sconf (по умолчанию — имя флага)
	required   bool
	hidden     bool   // не показывать в help и completion
	deprecated string // сообщение об устаревании; выводится при использовании
	enum       []string
	index      []int // путь к полю (с учётом встроенных структур)
	ftype      reflect.Type
	isBool     bool
	isCount    bool
	isSlice    bool
	isMap      bool
	isValue    bool // поле типа scmd.Value[T]
}

// takesValue сообщает, требует ли флаг явного значения в argv.
func (f *flagSpec) takesValue() bool { return !f.isBool && !f.isCount }

// argSpec — модель позиционного аргумента.
type argSpec struct {
	name     string
	help     string
	required bool
	rest     bool // arg:"..." — забирает все оставшиеся токены
	enum     []string
	index    []int
	ftype    reflect.Type
	isValue  bool
}

// spec — полный контракт команды: флаги и позиционные аргументы.
type spec struct {
	typ   reflect.Type
	flags []*flagSpec
	args  []*argSpec
}

func (sp *spec) flag(name string) *flagSpec {
	for _, f := range sp.flags {
		if f.name == name {
			return f
		}
	}
	return nil
}

// mustSpec строит spec по типу структуры опций и fail-fast проверяет весь
// контракт: имена, default'ы, enum'ы, порядок позиционных аргументов.
// Любая ошибка — паника с точным указанием типа и поля: один вызов
// конструктора приложения (например, в smoke-тесте) проверяет всё CLI.
func mustSpec(t reflect.Type) *spec {
	if t.Kind() != reflect.Struct {
		panic(fmt.Sprintf("scmd: тип опций %s должен быть структурой", t))
	}
	sp := &spec{typ: t}
	if err := sp.addFields(t, nil); err != nil {
		panic("scmd: " + err.Error())
	}
	if err := sp.checkArgs(); err != nil {
		panic("scmd: " + err.Error())
	}
	return sp
}

func (sp *spec) addFields(t reflect.Type, prefix []int) error {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		idx := append(append([]int{}, prefix...), i)
		flagTag, hasFlag := f.Tag.Lookup("flag")
		argTag, hasArg := f.Tag.Lookup("arg")

		if f.Anonymous && !hasFlag && !hasArg && f.Type.Kind() == reflect.Struct &&
			!reflect.PointerTo(f.Type).Implements(flagValueType) {
			if err := sp.addFields(f.Type, idx); err != nil {
				return err
			}
			continue
		}
		if !hasFlag && !hasArg {
			continue
		}
		where := fmt.Sprintf("%s.%s", t, f.Name)
		if !f.IsExported() {
			return fmt.Errorf("%s: поле с тегом flag/arg должно быть экспортируемым", where)
		}
		if hasFlag && hasArg {
			return fmt.Errorf("%s: поле не может быть одновременно flag и arg", where)
		}
		if hasFlag {
			if err := sp.addFlag(f, flagTag, idx, where); err != nil {
				return err
			}
			continue
		}
		if err := sp.addArg(f, argTag, idx, where); err != nil {
			return err
		}
	}
	return nil
}

func (sp *spec) addFlag(f reflect.StructField, name string, idx []int, where string) error {
	if name == "" {
		return fmt.Errorf("%s: тег flag не может быть пустым", where)
	}
	if name == "help" || name == "version" {
		return fmt.Errorf("%s: имя флага %q зарезервировано", where, name)
	}
	ftype := f.Type
	fl := &flagSpec{
		name:       name,
		short:      f.Tag.Get("short"),
		help:       f.Tag.Get("help"),
		env:        f.Tag.Get("env"),
		conf:       f.Tag.Get("conf"),
		hidden:     f.Tag.Get("hidden") == "true",
		deprecated: f.Tag.Get("deprecated"),
		index:      idx,
		ftype:      ftype,
		isValue:    reflect.PointerTo(ftype).Implements(flagValueType),
	}
	elem := ftype
	if fl.isValue {
		elem = reflect.New(ftype).Interface().(flagValue).valueElemType()
		if elem.Kind() == reflect.Slice || elem.Kind() == reflect.Map {
			return fmt.Errorf("%s: scmd.Value поддерживает только скалярные типы, получен %s", where, elem)
		}
	}
	fl.isBool = elem.Kind() == reflect.Bool
	fl.isCount = elem == countType
	fl.isSlice = !fl.isValue && ftype.Kind() == reflect.Slice
	fl.isMap = !fl.isValue && ftype.Kind() == reflect.Map
	if fl.isMap {
		if ftype.Key().Kind() != reflect.String {
			return fmt.Errorf("%s: map-флаг требует строковый ключ, получен %s", where, ftype.Key())
		}
	}
	fl.def, fl.hasDef = f.Tag.Lookup("default")
	fl.required = f.Tag.Get("required") == "true"
	if e := f.Tag.Get("enum"); e != "" {
		if fl.isMap {
			return fmt.Errorf("%s: enum не поддерживается для map-флагов", where)
		}
		for _, v := range strings.Split(e, ",") {
			fl.enum = append(fl.enum, strings.TrimSpace(v))
		}
	}
	if fl.short != "" && len(fl.short) != 1 {
		return fmt.Errorf("%s: short должен быть одним символом, получено %q", where, fl.short)
	}
	if fl.short == "h" || fl.short == "V" {
		return fmt.Errorf("%s: короткое имя %q зарезервировано", where, fl.short)
	}
	if fl.required && fl.hasDef {
		return fmt.Errorf("%s: required и default несовместимы", where)
	}
	for _, other := range sp.flags {
		if other.name == fl.name {
			return fmt.Errorf("%s: флаг --%s уже объявлен", where, fl.name)
		}
		if fl.short != "" && other.short == fl.short {
			return fmt.Errorf("%s: короткое имя -%s уже занято флагом --%s", where, fl.short, other.name)
		}
	}
	// Сухая проверка default: значение обязано парситься в тип поля.
	if fl.hasDef {
		if err := assignFlag(reflect.New(ftype).Elem(), fl, []string{fl.def}, SourceDefault, &LocaleRU); err != nil {
			return fmt.Errorf("%s: default %q не приводится к типу %s: %v", where, fl.def, ftype, err)
		}
		if len(fl.enum) > 0 && !contains(fl.enum, fl.def) {
			return fmt.Errorf("%s: default %q отсутствует в enum %v", where, fl.def, fl.enum)
		}
	}
	sp.flags = append(sp.flags, fl)
	return nil
}

func (sp *spec) addArg(f reflect.StructField, name string, idx []int, where string) error {
	if name == "" {
		return fmt.Errorf("%s: тег arg не может быть пустым", where)
	}
	a := &argSpec{
		name:     name,
		help:     f.Tag.Get("help"),
		required: f.Tag.Get("required") == "true",
		rest:     name == "...",
		index:    idx,
		ftype:    f.Type,
		isValue:  reflect.PointerTo(f.Type).Implements(flagValueType),
	}
	if e := f.Tag.Get("enum"); e != "" {
		for _, v := range strings.Split(e, ",") {
			a.enum = append(a.enum, strings.TrimSpace(v))
		}
	}
	if a.rest {
		// Имя для help: тег name, иначе имя поля в нижнем регистре.
		if n := f.Tag.Get("name"); n != "" {
			a.name = n
		} else {
			a.name = strings.ToLower(f.Name)
		}
		if f.Type != stringsType {
			return fmt.Errorf("%s: arg:\"...\" требует тип []string", where)
		}
	} else if !a.isValue && f.Type.Kind() == reflect.Slice {
		return fmt.Errorf("%s: слайс допустим только для arg:\"...\"", where)
	}
	sp.args = append(sp.args, a)
	return nil
}

// checkArgs проверяет порядок позиционных аргументов: обязательные раньше
// опциональных, rest — строго последний.
func (sp *spec) checkArgs() error {
	seenOptional, seenRest := false, false
	for _, a := range sp.args {
		if seenRest {
			return fmt.Errorf("%s: после arg:\"...\" не может быть других аргументов", sp.typ)
		}
		if a.rest {
			seenRest = true
			continue
		}
		if a.required && seenOptional {
			return fmt.Errorf("%s: обязательный аргумент <%s> идёт после опционального", sp.typ, a.name)
		}
		if !a.required {
			seenOptional = true
		}
	}
	return nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
