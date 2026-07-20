package scmd

import (
	"fmt"
	"io"
	"reflect"
	"strings"
	"unicode/utf8"
)

// printHelp рендерит справку из структурной модели команды — никаких
// text/template, формат целиком определяется кодом.
func (a *App) printHelp(w io.Writer, c *Command, path []string) {
	full := strings.Join(path, " ")
	if c.desc != "" {
		fmt.Fprintf(w, "%s — %s\n\n", full, c.desc)
	}
	if len(c.aliases) > 0 {
		fmt.Fprintf(w, "Алиасы: %s\n\n", strings.Join(c.aliases, ", "))
	}

	fmt.Fprintln(w, "Использование:")
	if c.sp != nil {
		fmt.Fprintf(w, "  %s%s%s\n", full, usageFlags(c.sp), usageArgs(c.sp))
	}
	if len(c.children) > 0 {
		fmt.Fprintf(w, "  %s <команда> [флаги]\n", full)
	}

	printChildren(w, c)

	if c.sp != nil && len(c.sp.args) > 0 {
		fmt.Fprintln(w, "\nАргументы:")
		rows := make([][2]string, 0, len(c.sp.args))
		for _, arg := range c.sp.args {
			left := "<" + arg.name + ">"
			if arg.rest {
				left = "[" + arg.name + "...]"
			} else if !arg.required {
				left = "[" + arg.name + "]"
			}
			right := arg.help
			if len(arg.enum) > 0 {
				right = strings.TrimSpace(right + " (одно из: " + strings.Join(arg.enum, "|") + ")")
			}
			rows = append(rows, [2]string{left, right})
		}
		printRows(w, rows)
	}

	if c.sp != nil {
		var rows [][2]string
		for _, f := range c.sp.flags {
			if f.hidden {
				continue
			}
			rows = append(rows, [2]string{flagLeft(f), flagRight(f)})
		}
		if len(rows) > 0 {
			fmt.Fprintln(w, "\nФлаги:")
			printRows(w, rows)
		}
	}

	if len(c.constraints) > 0 {
		fmt.Fprintln(w, "\nОграничения:")
		for _, con := range c.constraints {
			fmt.Fprintf(w, "  %s\n", constraintText(con))
		}
	}
}

// printChildren печатает подкоманды, группируя по HelpGroup: сначала
// команды без группы под заголовком "Команды:", затем именованные группы
// в порядке первого появления.
func printChildren(w io.Writer, c *Command) {
	type group struct {
		title string
		rows  [][2]string
	}
	var groups []*group
	byTitle := map[string]*group{}
	for _, ch := range c.children {
		if ch.hidden {
			continue
		}
		g, ok := byTitle[ch.helpGroup]
		if !ok {
			g = &group{title: ch.helpGroup}
			byTitle[ch.helpGroup] = g
			groups = append(groups, g)
		}
		name := ch.name
		if len(ch.aliases) > 0 {
			name += " (" + strings.Join(ch.aliases, ", ") + ")"
		}
		desc := ch.desc
		if ch.deprecated != "" {
			desc = strings.TrimSpace(desc + " (устарела)")
		}
		g.rows = append(g.rows, [2]string{name, desc})
	}
	for _, g := range groups {
		title := g.title
		if title == "" {
			title = "Команды"
		}
		fmt.Fprintf(w, "\n%s:\n", title)
		printRows(w, g.rows)
	}
}

func constraintText(con constraint) string {
	all := "--" + strings.Join(con.flags, ", --")
	switch con.kind {
	case conMutex:
		return fmt.Sprintf("%s — взаимоисключающие", all)
	case conTogether:
		return fmt.Sprintf("%s — только вместе", all)
	default:
		return fmt.Sprintf("%s — хотя бы один обязателен", all)
	}
}

func usageFlags(sp *spec) string {
	if len(sp.flags) == 0 {
		return ""
	}
	return " [флаги]"
}

func usageArgs(sp *spec) string {
	var b strings.Builder
	for _, arg := range sp.args {
		switch {
		case arg.rest:
			fmt.Fprintf(&b, " [%s...]", arg.name)
		case arg.required:
			fmt.Fprintf(&b, " <%s>", arg.name)
		default:
			fmt.Fprintf(&b, " [%s]", arg.name)
		}
	}
	return b.String()
}

// flagLeft — левая колонка: "-p, --port int" либо "    --host string".
func flagLeft(f *flagSpec) string {
	var b strings.Builder
	if f.short != "" {
		fmt.Fprintf(&b, "-%s, ", f.short)
	} else {
		b.WriteString("    ")
	}
	fmt.Fprintf(&b, "--%s", f.name)
	if t := typeName(f); t != "" {
		b.WriteString(" " + t)
	}
	return b.String()
}

// flagRight — правая колонка: описание и аннотации источников.
func flagRight(f *flagSpec) string {
	parts := make([]string, 0, 5)
	if f.help != "" {
		parts = append(parts, f.help)
	}
	if len(f.enum) > 0 {
		parts = append(parts, fmt.Sprintf("(одно из: %s)", strings.Join(f.enum, "|")))
	}
	if f.required {
		parts = append(parts, "(обязательный)")
	}
	if f.hasDef {
		parts = append(parts, fmt.Sprintf("(по умолчанию %s)", f.def))
	}
	if f.env != "" {
		parts = append(parts, fmt.Sprintf("(env %s)", f.env))
	}
	if f.deprecated != "" {
		parts = append(parts, fmt.Sprintf("(устарел: %s)", f.deprecated))
	}
	return strings.Join(parts, " ")
}

func typeName(f *flagSpec) string {
	if f.isBool || f.isCount {
		return ""
	}
	t := f.ftype
	if f.isValue {
		t = reflect.New(f.ftype).Interface().(flagValue).valueElemType()
	}
	if t.Kind() == reflect.Slice {
		return "список"
	}
	if t.Kind() == reflect.Map {
		return "ключ=значение"
	}
	if t == durationType {
		return "duration"
	}
	switch t.Kind() {
	case reflect.String:
		return "string"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return "int"
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "uint"
	case reflect.Float32, reflect.Float64:
		return "float"
	default:
		return strings.ToLower(t.Kind().String())
	}
}

// printRows печатает выровненные две колонки с отступом в два пробела.
// Ширина считается в рунах, чтобы кириллица не ломала выравнивание.
func printRows(w io.Writer, rows [][2]string) {
	width := 0
	for _, r := range rows {
		if n := utf8.RuneCountInString(r[0]); n > width {
			width = n
		}
	}
	for _, r := range rows {
		if r[1] == "" {
			fmt.Fprintf(w, "  %s\n", r[0])
			continue
		}
		pad := strings.Repeat(" ", width-utf8.RuneCountInString(r[0]))
		fmt.Fprintf(w, "  %s%s  %s\n", r[0], pad, r[1])
	}
}
