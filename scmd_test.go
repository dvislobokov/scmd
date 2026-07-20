package scmd_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dvislobokov/scmd"
	"github.com/dvislobokov/scmd/scmdtest"
	"github.com/dvislobokov/sconf"
)

type serveOpts struct {
	Port    int           `flag:"port" short:"p" default:"8080" conf:"server.port" help:"Порт"`
	Timeout time.Duration `flag:"timeout" default:"30s" env:"SCMD_TEST_TIMEOUT"`
	Debug   bool          `flag:"debug" short:"d"`
	Tags    []string      `flag:"tag" short:"t"`
	Config  string        `arg:"config" required:"true"`
}

type deployOpts struct {
	Verbose  scmd.Count `flag:"verbose" short:"v"`
	Env      string     `flag:"env" required:"true" enum:"dev,stage,prod"`
	Services []string   `arg:"..."`
}

func (o deployOpts) Validate() error {
	if o.Env == "prod" && len(o.Services) > 1 {
		return errors.New("в prod деплоим по одному сервису")
	}
	return nil
}

// newApp собирает приложение заново для каждого теста — состояние не
// разделяется, тесты можно параллелить.
func newApp(t *testing.T, capture func(any), items ...scmd.AppItem) *scmd.App {
	t.Helper()
	all := append([]scmd.AppItem{
		scmd.Cmd("serve", "Запустить сервер", func(ctx context.Context, o serveOpts) error {
			capture(o)
			return nil
		}),
		scmd.Cmd("deploy", "Задеплоить", func(ctx context.Context, o deployOpts) error {
			capture(o)
			return nil
		}),
	}, items...)
	return scmd.New("app", "Тестовое приложение", all...)
}

func TestBindTypes(t *testing.T) {
	t.Parallel()
	var got serveOpts
	app := newApp(t, func(v any) { got = v.(serveOpts) })
	res := scmdtest.Run(app, "serve", "-p", "9090", "--timeout=1m", "-d", "-t", "a", "--tag", "b,c", "conf.json")
	if res.ExitCode != 0 {
		t.Fatalf("код выхода %d, stderr: %s", res.ExitCode, res.Stderr)
	}
	if got.Port != 9090 || got.Timeout != time.Minute || !got.Debug || got.Config != "conf.json" {
		t.Fatalf("неверный бинд: %+v", got)
	}
	if strings.Join(got.Tags, "|") != "a|b|c" {
		t.Fatalf("слайс: %v", got.Tags)
	}
}

func TestDefaults(t *testing.T) {
	t.Parallel()
	var got serveOpts
	app := newApp(t, func(v any) { got = v.(serveOpts) })
	res := scmdtest.Run(app, "serve", "conf.json")
	if res.ExitCode != 0 {
		t.Fatalf("код выхода %d, stderr: %s", res.ExitCode, res.Stderr)
	}
	if got.Port != 8080 || got.Timeout != 30*time.Second {
		t.Fatalf("default'ы не применились: %+v", got)
	}
}

func TestRequiredCollectsAllErrors(t *testing.T) {
	t.Parallel()
	app := newApp(t, func(any) {})
	res := scmdtest.Run(app, "serve")
	if res.ExitCode != 2 {
		t.Fatalf("ожидался код 2, получен %d", res.ExitCode)
	}
	if !strings.Contains(res.Stderr, "<config>") {
		t.Fatalf("нет ошибки об аргументе: %s", res.Stderr)
	}
}

func TestEnum(t *testing.T) {
	t.Parallel()
	app := newApp(t, func(any) {})
	res := scmdtest.Run(app, "deploy", "--env", "qa")
	if res.ExitCode != 2 || !strings.Contains(res.Stderr, "dev|stage|prod") {
		t.Fatalf("код %d, stderr: %s", res.ExitCode, res.Stderr)
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	app := newApp(t, func(any) {})
	res := scmdtest.Run(app, "deploy", "--env", "prod", "api", "web")
	if res.ExitCode != 2 || !strings.Contains(res.Stderr, "по одному сервису") {
		t.Fatalf("код %d, stderr: %s", res.ExitCode, res.Stderr)
	}
}

func TestCount(t *testing.T) {
	t.Parallel()
	var got deployOpts
	app := newApp(t, func(v any) { got = v.(deployOpts) })
	res := scmdtest.Run(app, "deploy", "--env", "dev", "-vvv", "api")
	if res.ExitCode != 0 {
		t.Fatalf("stderr: %s", res.Stderr)
	}
	if got.Verbose != 3 {
		t.Fatalf("verbose = %d, ожидалось 3", got.Verbose)
	}
}

func TestRestArgsAfterDashDash(t *testing.T) {
	t.Parallel()
	var got deployOpts
	app := newApp(t, func(v any) { got = v.(deployOpts) })
	res := scmdtest.Run(app, "deploy", "--env", "dev", "api", "--", "--not-a-flag")
	if res.ExitCode != 0 {
		t.Fatalf("stderr: %s", res.Stderr)
	}
	if strings.Join(got.Services, "|") != "api|--not-a-flag" {
		t.Fatalf("rest: %v", got.Services)
	}
}

func TestEnvLayer(t *testing.T) {
	t.Setenv("SCMD_TEST_TIMEOUT", "45s")
	var got serveOpts
	app := newApp(t, func(v any) { got = v.(serveOpts) })
	res := scmdtest.Run(app, "serve", "conf.json")
	if res.ExitCode != 0 {
		t.Fatalf("stderr: %s", res.Stderr)
	}
	if got.Timeout != 45*time.Second {
		t.Fatalf("env-слой не применился: %v", got.Timeout)
	}
	// Флаг перекрывает env.
	res = scmdtest.Run(app, "serve", "--timeout", "5s", "conf.json")
	if res.ExitCode != 0 || got.Timeout != 5*time.Second {
		t.Fatalf("флаг не перекрыл env: %v", got.Timeout)
	}
}

func TestSconfLayer(t *testing.T) {
	t.Parallel()
	cfg, err := sconf.New().
		AddInMemory(map[string]string{"server:port": "9000"}).
		Build()
	if err != nil {
		t.Fatal(err)
	}
	var got serveOpts
	app := newApp(t, func(v any) { got = v.(serveOpts) }, scmd.WithConfiguration(cfg))
	// Без флага — значение из sconf по ключу conf:"server.port".
	res := scmdtest.Run(app, "serve", "conf.json")
	if res.ExitCode != 0 {
		t.Fatalf("stderr: %s", res.Stderr)
	}
	if got.Port != 9000 {
		t.Fatalf("sconf-слой не применился: %d", got.Port)
	}
	// Флаг перекрывает sconf.
	res = scmdtest.Run(app, "serve", "--port", "7777", "conf.json")
	if res.ExitCode != 0 || got.Port != 7777 {
		t.Fatalf("флаг не перекрыл sconf: %d", got.Port)
	}
}

func TestHelp(t *testing.T) {
	t.Parallel()
	app := newApp(t, func(any) {})
	res := scmdtest.Run(app, "serve", "--help")
	if res.ExitCode != 0 {
		t.Fatalf("код %d", res.ExitCode)
	}
	for _, want := range []string{"--port", "-p", "по умолчанию 8080", "<config>"} {
		if !strings.Contains(res.Stdout, want) {
			t.Fatalf("в help нет %q:\n%s", want, res.Stdout)
		}
	}
	// help корня — список команд.
	res = scmdtest.Run(app, "--help")
	if res.ExitCode != 0 || !strings.Contains(res.Stdout, "serve") || !strings.Contains(res.Stdout, "deploy") {
		t.Fatalf("help корня:\n%s", res.Stdout)
	}
}

func TestUnknownCommandAndFlag(t *testing.T) {
	t.Parallel()
	app := newApp(t, func(any) {})
	if res := scmdtest.Run(app, "nope"); res.ExitCode != 2 {
		t.Fatalf("неизвестная команда: код %d", res.ExitCode)
	}
	res := scmdtest.Run(app, "serve", "--nope", "conf.json")
	if res.ExitCode != 2 || !strings.Contains(res.Stderr, "--nope") {
		t.Fatalf("неизвестный флаг: код %d, stderr: %s", res.ExitCode, res.Stderr)
	}
}
