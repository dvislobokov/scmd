package scmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/dvislobokov/sconf"
)

// App — собранное CLI-приложение. Чистое значение: без глобального
// состояния, создаётся сколько угодно раз, тесты параллелятся свободно.
type App struct {
	root    *Command
	cfg     *sconf.Config
	version string
	noHints bool
	loc     Locale
	stdout  io.Writer
	stderr  io.Writer
}

// AppItem — то, что можно передать в New: команда или опция приложения.
type AppItem interface {
	applyTo(a *App)
}

// Option — опция приложения (WithConfiguration, WithOutput, WithVersion).
type Option struct {
	f func(*App)
}

func (o Option) applyTo(a *App) { o.f(a) }

// WithConfiguration подключает sconf как слой под флагами: значение флага
// ищется в порядке argv > env-тег > конфигурация (тег conf либо имя флага)
// > default. Это замена связки cobra+viper одним параметром.
func WithConfiguration(cfg *sconf.Config) Option {
	return Option{func(a *App) { a.cfg = cfg }}
}

// WithOutput задаёт потоки вывода (по умолчанию os.Stdout/os.Stderr).
func WithOutput(stdout, stderr io.Writer) Option {
	return Option{func(a *App) { a.stdout, a.stderr = stdout, stderr }}
}

// WithVersion включает обработку "app --version" / "app -V".
func WithVersion(v string) Option {
	return Option{func(a *App) { a.version = v }}
}

// WithoutUsageHints подавляет подсказку `Смотрите "... --help"` после
// ошибок использования (аналог SilenceUsage в cobra).
func WithoutUsageHints() Option {
	return Option{func(a *App) { a.noHints = true }}
}

// WithLocale задаёт язык всех пользовательских строк (help, ошибки,
// предупреждения). По умолчанию LocaleRU; для англоязычных CLI —
// scmd.WithLocale(scmd.LocaleEN). Можно передать и собственный каталог.
func WithLocale(l Locale) Option {
	return Option{func(a *App) { a.loc = l }}
}

// New собирает приложение из команд и опций. Все структуры опций всех
// команд уже проверены fail-fast в Cmd — один вызов New в smoke-тесте
// валидирует весь контракт CLI. Автоматически добавляются команды
// completion и служебная __complete (если не переопределены).
func New(name, desc string, items ...AppItem) *App {
	a := &App{
		root:   &Command{name: name, desc: desc},
		loc:    LocaleRU,
		stdout: os.Stdout,
		stderr: os.Stderr,
	}
	for _, it := range items {
		it.applyTo(a)
	}
	a.addAutoCommands()
	return a
}

// SetOutput перенаправляет вывод; используется тест-harness'ом scmdtest.
func (a *App) SetOutput(stdout, stderr io.Writer) {
	a.stdout, a.stderr = stdout, stderr
}

// route ведёт по дереву команд, допуская флаги до и между именами команд
// (interleaved). Флаго-подобные токены откладываются в pending и позже
// разбираются спекой достигнутого листа. Ограничение: значение флага перед
// именем подкоманды должно указываться в форме --флаг=значение, иначе оно
// может быть принято за имя команды.
func (a *App) route(argv []string) (cur *Command, path []string, pending []string) {
	cur = a.root
	path = []string{a.root.name}
	for i := 0; i < len(argv); i++ {
		t := argv[i]
		if t == "--" {
			pending = append(pending, argv[i:]...)
			return
		}
		if looksLikeFlag(t) {
			pending = append(pending, t)
			continue
		}
		child := cur.child(t)
		if child == nil {
			// Не подкоманда: позиционный аргумент — дальше не маршрутизируем.
			pending = append(pending, argv[i:]...)
			return
		}
		cur = child
		path = append(path, child.name)
		if len(cur.children) == 0 {
			// Достигли листа — остаток без интерпретации имён.
			pending = append(pending, argv[i+1:]...)
			return
		}
	}
	return
}

// Run исполняет приложение и возвращает код выхода:
// 0 — успех, 1 — ошибка хендлера, 2 — ошибка использования.
// Типичный main: os.Exit(app.Run(context.Background(), os.Args[1:])).
func (a *App) Run(ctx context.Context, argv []string) int {
	cur, path, pending := a.route(argv)

	if a.version != "" && cur == a.root && len(pending) > 0 &&
		(pending[0] == "--version" || pending[0] == "-V") {
		fmt.Fprintf(a.stdout, "%s %s\n", a.root.name, a.version)
		return 0
	}

	if cur.sp == nil {
		// Группа: исполнять нечего.
		if containsHelp(pending) {
			a.printHelp(a.stdout, cur, path)
			return 0
		}
		if len(pending) == 0 {
			a.printHelp(a.stderr, cur, path)
			return 2
		}
		if tok := firstNonFlag(pending); tok != "" {
			a.unknownCommand(cur, path, tok)
			return 2
		}
		fmt.Fprintf(a.stderr, a.loc.NoCommand+"\n", strings.Join(path, " "))
		a.seeHelp(path)
		return 2
	}

	p, perrs := parseArgs(cur.sp, pending, cur.passUnknown, &a.loc)
	if p.help {
		a.printHelp(a.stdout, cur, path)
		return 0
	}
	if len(perrs) > 0 {
		a.reportUsage(path, perrs)
		return 2
	}
	if cur.deprecated != "" {
		fmt.Fprintf(a.stderr, a.loc.WarnDeprecatedCmd+"\n",
			strings.Join(path[1:], " "), cur.deprecated)
	}

	err := cur.invoke(ctx, a, p)
	if err == nil {
		return 0
	}
	var ue *UsageError
	if errors.As(err, &ue) {
		a.reportUsage(path, ue.Problems)
		return 2
	}
	fmt.Fprintf(a.stderr, a.loc.ErrRunPrefix+"\n", err)
	return 1
}

// unknownCommand сообщает о неизвестной команде с подсказкой по Левенштейну.
func (a *App) unknownCommand(cur *Command, path []string, tok string) {
	fmt.Fprintf(a.stderr, a.loc.UnknownCommand+"\n", strings.Join(path, " "), tok)
	if s := suggest(tok, visibleNames(cur)); s != "" {
		fmt.Fprintf(a.stderr, a.loc.DidYouMean+"\n", s)
	}
	a.seeHelp(path)
}

// reportUsage печатает все проблемы разом и подсказку про --help.
func (a *App) reportUsage(path []string, problems []string) {
	for _, m := range problems {
		fmt.Fprintln(a.stderr, m)
	}
	a.seeHelp(path)
}

func (a *App) seeHelp(path []string) {
	if a.noHints {
		return
	}
	fmt.Fprintf(a.stderr, a.loc.SeeHelp+"\n", strings.Join(path, " ")+" --help")
}

func containsHelp(tokens []string) bool {
	for _, t := range tokens {
		if t == "--" {
			return false
		}
		if t == "-h" || t == "--help" {
			return true
		}
	}
	return false
}

func firstNonFlag(tokens []string) string {
	for _, t := range tokens {
		if t == "--" {
			return ""
		}
		if !looksLikeFlag(t) {
			return t
		}
	}
	return ""
}

func visibleNames(c *Command) []string {
	var out []string
	for _, ch := range c.children {
		if ch.hidden {
			continue
		}
		out = append(out, ch.name)
		out = append(out, ch.aliases...)
	}
	return out
}

// suggest возвращает ближайшее имя (расстояние Левенштейна <= 2) или "".
func suggest(input string, names []string) string {
	best, bestDist := "", 3
	for _, n := range names {
		if d := levenshtein(input, n); d < bestDist {
			best, bestDist = n, d
		}
	}
	return best
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, min(cur[j-1]+1, prev[j-1]+cost))
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}
