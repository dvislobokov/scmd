package scmd_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dvislobokov/scmd"
	"github.com/dvislobokov/scmd/scmdtest"
	"github.com/dvislobokov/sconf"
)

func TestInterleavedFlagsBeforeCommand(t *testing.T) {
	t.Parallel()
	var got serveOpts
	app := newApp(t, func(v any) { got = v.(serveOpts) })
	// bool-короткий и =-форма до имени команды.
	res := scmdtest.Run(app, "-d", "--timeout=5s", "serve", "conf.json")
	if res.ExitCode != 0 {
		t.Fatalf("код %d, stderr: %s", res.ExitCode, res.Stderr)
	}
	if !got.Debug || got.Timeout != 5*time.Second {
		t.Fatalf("interleaved не сработал: %+v", got)
	}
}

func TestRootSingleCommand(t *testing.T) {
	t.Parallel()
	type fmtOpts struct {
		Width int    `flag:"width" short:"w" default:"80"`
		File  string `arg:"file" required:"true"`
	}
	var got fmtOpts
	app := scmd.New("fmtx", "Форматтер",
		scmd.Root(scmd.Cmd("", "", func(ctx context.Context, o fmtOpts) error {
			got = o
			return nil
		})))
	res := scmdtest.Run(app, "-w", "120", "main.go")
	if res.ExitCode != 0 {
		t.Fatalf("код %d, stderr: %s", res.ExitCode, res.Stderr)
	}
	if got.Width != 120 || got.File != "main.go" {
		t.Fatalf("root-команда: %+v", got)
	}
}

func TestVersion(t *testing.T) {
	t.Parallel()
	app := newApp(t, func(any) {}, scmd.WithVersion("1.2.3"))
	res := scmdtest.Run(app, "--version")
	if res.ExitCode != 0 || !strings.Contains(res.Stdout, "app 1.2.3") {
		t.Fatalf("код %d, stdout: %q", res.ExitCode, res.Stdout)
	}
}

func TestValueIsSet(t *testing.T) {
	t.Parallel()
	type opts struct {
		Port scmd.Value[int] `flag:"port" default:"8080" conf:"server.port"`
	}
	var got opts
	cfg, err := sconf.New().AddInMemory(map[string]string{"server:port": "9000"}).Build()
	if err != nil {
		t.Fatal(err)
	}
	mk := func(items ...scmd.AppItem) *scmd.App {
		all := append([]scmd.AppItem{scmd.Cmd("run", "", func(ctx context.Context, o opts) error {
			got = o
			return nil
		})}, items...)
		return scmd.New("app", "", all...)
	}

	if res := scmdtest.Run(mk(), "run"); res.ExitCode != 0 {
		t.Fatalf("stderr: %s", res.Stderr)
	}
	if got.Port.Get() != 8080 || got.Port.IsSet() || got.Port.Source() != scmd.SourceDefault {
		t.Fatalf("default: %v %v %v", got.Port.Get(), got.Port.IsSet(), got.Port.Source())
	}
	if res := scmdtest.Run(mk(), "run", "--port", "7777"); res.ExitCode != 0 {
		t.Fatalf("stderr: %s", res.Stderr)
	}
	if got.Port.Get() != 7777 || !got.Port.IsSet() || got.Port.Source() != scmd.SourceArgv {
		t.Fatalf("argv: %v %v", got.Port.Get(), got.Port.Source())
	}
	if res := scmdtest.Run(mk(scmd.WithConfiguration(cfg)), "run"); res.ExitCode != 0 {
		t.Fatalf("stderr: %s", res.Stderr)
	}
	if got.Port.Get() != 9000 || !got.Port.IsSet() || got.Port.Source() != scmd.SourceConf {
		t.Fatalf("conf: %v %v", got.Port.Get(), got.Port.Source())
	}
}

func TestMapFlag(t *testing.T) {
	t.Parallel()
	type opts struct {
		Labels map[string]string `flag:"label" short:"l"`
	}
	var got opts
	app := scmd.New("app", "", scmd.Cmd("run", "", func(ctx context.Context, o opts) error {
		got = o
		return nil
	}))
	res := scmdtest.Run(app, "run", "-l", "a=1", "--label", "b=2,c=3")
	if res.ExitCode != 0 {
		t.Fatalf("stderr: %s", res.Stderr)
	}
	if got.Labels["a"] != "1" || got.Labels["b"] != "2" || got.Labels["c"] != "3" {
		t.Fatalf("map: %v", got.Labels)
	}
	if res := scmdtest.Run(app, "run", "-l", "нет-знака-равно"); res.ExitCode != 2 {
		t.Fatalf("ожидался код 2: %s", res.Stderr)
	}
}

func TestFlagGroups(t *testing.T) {
	t.Parallel()
	type opts struct {
		JSON bool   `flag:"json"`
		YAML bool   `flag:"yaml"`
		User string `flag:"user"`
		Pass string `flag:"pass"`
	}
	app := scmd.New("app", "",
		scmd.Cmd("run", "", func(ctx context.Context, o opts) error { return nil }).
			With(
				scmd.MutuallyExclusive("json", "yaml"),
				scmd.RequiredTogether("user", "pass"),
				scmd.OneRequired("json", "yaml", "user"),
			))
	if res := scmdtest.Run(app, "run", "--json", "--yaml"); res.ExitCode != 2 ||
		!strings.Contains(res.Stderr, "взаимоисключающие") {
		t.Fatalf("mutex: %d %s", res.ExitCode, res.Stderr)
	}
	if res := scmdtest.Run(app, "run", "--json", "--user", "u"); res.ExitCode != 2 ||
		!strings.Contains(res.Stderr, "только вместе") {
		t.Fatalf("together: %d %s", res.ExitCode, res.Stderr)
	}
	if res := scmdtest.Run(app, "run"); res.ExitCode != 2 ||
		!strings.Contains(res.Stderr, "хотя бы один") {
		t.Fatalf("one-required: %d %s", res.ExitCode, res.Stderr)
	}
	if res := scmdtest.Run(app, "run", "--json"); res.ExitCode != 0 {
		t.Fatalf("валидная комбинация: %s", res.Stderr)
	}
}

func TestAliasesAndHidden(t *testing.T) {
	t.Parallel()
	var called bool
	app := scmd.New("app", "",
		scmd.Cmd("deploy", "Деплой", func(ctx context.Context, o struct{}) error {
			called = true
			return nil
		}).With(scmd.Aliases("d")),
		scmd.Cmd("secret", "Скрытая", func(ctx context.Context, o struct{}) error {
			return nil
		}).With(scmd.HiddenCmd()),
	)
	if res := scmdtest.Run(app, "d"); res.ExitCode != 0 || !called {
		t.Fatalf("алиас не сработал: %d %s", res.ExitCode, res.Stderr)
	}
	res := scmdtest.Run(app, "--help")
	if strings.Contains(res.Stdout, "secret") {
		t.Fatalf("hidden-команда видна в help:\n%s", res.Stdout)
	}
	if !strings.Contains(res.Stdout, "deploy (d)") {
		t.Fatalf("алиас не показан в help:\n%s", res.Stdout)
	}
	// Скрытая команда остаётся вызываемой.
	if res := scmdtest.Run(app, "secret"); res.ExitCode != 0 {
		t.Fatalf("hidden не вызывается: %s", res.Stderr)
	}
}

func TestDeprecated(t *testing.T) {
	t.Parallel()
	type opts struct {
		Old string `flag:"old" deprecated:"используйте --new"`
		New string `flag:"new"`
	}
	app := scmd.New("app", "",
		scmd.Cmd("run", "", func(ctx context.Context, o opts) error { return nil }).
			With(scmd.DeprecatedCmd("используйте команду exec")),
	)
	res := scmdtest.Run(app, "run", "--old", "x")
	if res.ExitCode != 0 {
		t.Fatalf("stderr: %s", res.Stderr)
	}
	if !strings.Contains(res.Stderr, "--old устарел") || !strings.Contains(res.Stderr, "команда \"run\" устарела") {
		t.Fatalf("нет предупреждений:\n%s", res.Stderr)
	}
}

func TestDidYouMean(t *testing.T) {
	t.Parallel()
	app := newApp(t, func(any) {})
	res := scmdtest.Run(app, "sevre")
	if res.ExitCode != 2 || !strings.Contains(res.Stderr, `"serve"`) {
		t.Fatalf("нет подсказки: %d\n%s", res.ExitCode, res.Stderr)
	}
}

func TestPassUnknownFlags(t *testing.T) {
	t.Parallel()
	type opts struct {
		Rest []string `arg:"..."`
	}
	var got opts
	app := scmd.New("app", "",
		scmd.Cmd("exec", "", func(ctx context.Context, o opts) error {
			got = o
			return nil
		}).With(scmd.PassUnknownFlags()))
	res := scmdtest.Run(app, "exec", "kubectl", "--namespace", "prod")
	if res.ExitCode != 0 {
		t.Fatalf("stderr: %s", res.Stderr)
	}
	if strings.Join(got.Rest, " ") != "kubectl --namespace prod" {
		t.Fatalf("passthrough: %v", got.Rest)
	}
}

func TestNegativeNumberIsPositional(t *testing.T) {
	t.Parallel()
	type opts struct {
		N int `arg:"n" required:"true"`
	}
	var got opts
	app := scmd.New("app", "", scmd.Cmd("add", "", func(ctx context.Context, o opts) error {
		got = o
		return nil
	}))
	res := scmdtest.Run(app, "add", "-5")
	if res.ExitCode != 0 {
		t.Fatalf("stderr: %s", res.Stderr)
	}
	if got.N != -5 {
		t.Fatalf("n = %d", got.N)
	}
}

func TestCompletionScript(t *testing.T) {
	t.Parallel()
	app := newApp(t, func(any) {})
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		res := scmdtest.Run(app, "completion", shell)
		if res.ExitCode != 0 || !strings.Contains(res.Stdout, "__complete") {
			t.Fatalf("%s: код %d\n%s%s", shell, res.ExitCode, res.Stdout, res.Stderr)
		}
	}
	if res := scmdtest.Run(app, "completion", "tcsh"); res.ExitCode != 2 {
		t.Fatalf("неизвестный шелл должен давать код 2, получен %d", res.ExitCode)
	}
}

func TestCompleteProtocol(t *testing.T) {
	t.Parallel()
	app := newApp(t, func(any) {})
	// Подкоманды по префиксу.
	res := scmdtest.Run(app, "__complete", "--", "s")
	if !strings.Contains(res.Stdout, "serve") {
		t.Fatalf("нет serve:\n%s", res.Stdout)
	}
	// Имена флагов.
	res = scmdtest.Run(app, "__complete", "--", "serve", "--")
	if !strings.Contains(res.Stdout, "--port") || !strings.Contains(res.Stdout, "--help") {
		t.Fatalf("нет флагов:\n%s", res.Stdout)
	}
	// Значения enum после флага.
	res = scmdtest.Run(app, "__complete", "--", "deploy", "--env", "")
	for _, want := range []string{"dev", "stage", "prod"} {
		if !strings.Contains(res.Stdout, want) {
			t.Fatalf("нет %s:\n%s", want, res.Stdout)
		}
	}
	// Скрытые команды не подсказываются.
	res = scmdtest.Run(app, "__complete", "--", "")
	if strings.Contains(res.Stdout, "__complete") {
		t.Fatalf("__complete виден:\n%s", res.Stdout)
	}
}

func TestGenDocs(t *testing.T) {
	t.Parallel()
	app := newApp(t, func(any) {})
	dir := t.TempDir()
	if err := app.GenMarkdownTree(filepath.Join(dir, "md")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "md", "app_serve.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "--port") {
		t.Fatalf("markdown без флагов:\n%s", data)
	}
	if err := app.GenManTree(filepath.Join(dir, "man")); err != nil {
		t.Fatal(err)
	}
	man, err := os.ReadFile(filepath.Join(dir, "man", "app-serve.1"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(man), ".SH OPTIONS") {
		t.Fatalf("man без OPTIONS:\n%s", man)
	}
}
