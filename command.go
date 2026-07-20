package scmd

import (
	"context"
	"fmt"
	"reflect"
	"strings"
)

// Command — узел дерева команд: либо лист с опциями и хендлером (Cmd),
// либо группа подкоманд (Group). Создаётся конструкторами, не литералом.
type Command struct {
	name        string
	desc        string
	aliases     []string
	hidden      bool
	deprecated  string
	helpGroup   string
	passUnknown bool
	children    []*Command
	constraints []constraint
	sp          *spec // nil у групп
	invoke      func(ctx context.Context, a *App, p *parsed) error
}

// applyTo позволяет передавать команды прямо в New наравне с опциями.
func (c *Command) applyTo(a *App) { a.root.children = append(a.root.children, c) }

func (c *Command) child(name string) *Command {
	for _, ch := range c.children {
		if ch.name == name || contains(ch.aliases, name) {
			return ch
		}
	}
	return nil
}

// Cmd создаёт команду. T — структура опций; её контракт (теги) проверяется
// здесь же, fail-fast. Тип T выводится из сигнатуры run, писать Cmd[T] руками
// не нужно. Хендлер вызывается только с заполненными и провалидированными
// опциями.
func Cmd[T any](name, desc string, run func(ctx context.Context, opts T) error) *Command {
	sp := mustSpec(reflect.TypeOf((*T)(nil)).Elem())
	c := &Command{name: name, desc: desc, sp: sp}
	c.invoke = func(ctx context.Context, a *App, p *parsed) error {
		if err := c.checkConstraints(p); err != nil {
			return err
		}
		ptr := reflect.New(sp.typ)
		if err := a.bindOptions(sp, p, ptr.Elem()); err != nil {
			return err
		}
		opts := ptr.Interface().(*T)
		if v, ok := any(opts).(Validator); ok {
			if err := v.Validate(); err != nil {
				return &UsageError{Problems: []string{err.Error()}}
			}
		}
		return run(ctx, *opts)
	}
	return c
}

// Group создаёт группу подкоманд (аналог вложенных verbs).
func Group(name, desc string, children ...*Command) *Command {
	return &Command{name: name, desc: desc, children: children}
}

// CmdOption — донастройка команды через With.
type CmdOption func(*Command)

// With применяет опции к команде и возвращает её же (chainable):
//
//	scmd.Cmd("deploy", "...", runDeploy).With(scmd.Aliases("d"), scmd.MutuallyExclusive("json", "yaml"))
func (c *Command) With(opts ...CmdOption) *Command {
	for _, o := range opts {
		o(c)
	}
	return c
}

// Aliases задаёт дополнительные имена команды.
func Aliases(names ...string) CmdOption {
	return func(c *Command) { c.aliases = append(c.aliases, names...) }
}

// HiddenCmd скрывает команду из help, подсказок и completion
// (маршрутизация продолжает работать).
func HiddenCmd() CmdOption {
	return func(c *Command) { c.hidden = true }
}

// DeprecatedCmd помечает команду устаревшей: при вызове в stderr выводится
// предупреждение с указанным текстом.
func DeprecatedCmd(msg string) CmdOption {
	return func(c *Command) { c.deprecated = msg }
}

// HelpGroup помещает команду в именованную группу в help родителя
// (аналог GroupID в cobra).
func HelpGroup(title string) CmdOption {
	return func(c *Command) { c.helpGroup = title }
}

// PassUnknownFlags отключает ошибку на неизвестных флагах: они попадают
// в позиционные аргументы (нужно CLI-обёрткам вроде "app exec ...").
func PassUnknownFlags() CmdOption {
	return func(c *Command) { c.passUnknown = true }
}

type constraintKind int

const (
	conMutex constraintKind = iota
	conTogether
	conOneRequired
)

type constraint struct {
	kind  constraintKind
	flags []string
}

// MutuallyExclusive запрещает одновременное явное указание перечисленных
// флагов (аналог MarkFlagsMutuallyExclusive в cobra).
func MutuallyExclusive(flags ...string) CmdOption {
	return addConstraint(conMutex, flags)
}

// RequiredTogether требует, чтобы перечисленные флаги указывались только
// все вместе.
func RequiredTogether(flags ...string) CmdOption {
	return addConstraint(conTogether, flags)
}

// OneRequired требует явного указания хотя бы одного из перечисленных флагов.
func OneRequired(flags ...string) CmdOption {
	return addConstraint(conOneRequired, flags)
}

func addConstraint(kind constraintKind, flags []string) CmdOption {
	return func(c *Command) {
		if c.sp == nil {
			panic(fmt.Sprintf("scmd: ограничения флагов неприменимы к группе %q", c.name))
		}
		if len(flags) < 2 && kind != conOneRequired {
			panic("scmd: ограничению нужно минимум два флага")
		}
		for _, name := range flags {
			if c.sp.flag(name) == nil {
				panic(fmt.Sprintf("scmd: команда %q не имеет флага --%s, указанного в ограничении", c.name, name))
			}
		}
		c.constraints = append(c.constraints, constraint{kind: kind, flags: flags})
	}
}

// checkConstraints проверяет группы флагов. Флаг считается заданным, если
// он явно присутствует в argv (как flag.Changed в cobra).
func (c *Command) checkConstraints(p *parsed) error {
	if len(c.constraints) == 0 {
		return nil
	}
	var errs []string
	for _, con := range c.constraints {
		var set []string
		for _, n := range con.flags {
			if len(p.values[n]) > 0 {
				set = append(set, "--"+n)
			}
		}
		all := "--" + strings.Join(con.flags, ", --")
		switch con.kind {
		case conMutex:
			if len(set) > 1 {
				errs = append(errs, fmt.Sprintf("флаги %s взаимоисключающие", strings.Join(set, ", ")))
			}
		case conTogether:
			if len(set) > 0 && len(set) < len(con.flags) {
				errs = append(errs, fmt.Sprintf("флаги %s указываются только вместе", all))
			}
		case conOneRequired:
			if len(set) == 0 {
				errs = append(errs, fmt.Sprintf("требуется хотя бы один из флагов: %s", all))
			}
		}
	}
	if len(errs) > 0 {
		return &UsageError{Problems: errs}
	}
	return nil
}

// rootItem — результат Root: делает корень приложения исполняемой командой.
type rootItem struct{ cmd *Command }

func (r rootItem) applyTo(a *App) {
	// Проверка ограничений уже зашита в invoke команды (замыкание на r.cmd).
	a.root.sp = r.cmd.sp
	a.root.passUnknown = r.cmd.passUnknown
	a.root.invoke = r.cmd.invoke
}

// Root делает корень приложения исполняемой командой — для одно-командных
// CLI (как gofmt) или для приложений, где корень работает сам по себе,
// но имеет подкоманды:
//
//	app := scmd.New("fmtx", "Форматтер", scmd.Root(scmd.Cmd("", "", runFmt)))
func Root(cmd *Command) AppItem {
	if cmd.sp == nil {
		panic("scmd: Root требует команду, созданную Cmd")
	}
	return rootItem{cmd: cmd}
}
