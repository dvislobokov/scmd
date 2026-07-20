// depl — демонстрационное CLI на scmd: verbs-структуры опций в духе dotnet
// CommandLineParser, слои конфигурации через sconf, ни одного глобала.
//
// Примеры:
//
//	depl serve --port 9090 appsettings.json
//	DEPL_TIMEOUT=1m depl serve appsettings.json
//	depl deploy --env prod api
//	depl secrets set db.password s3cr3t
//	depl -h, depl deploy --help
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/dvislobokov/scmd"
	"github.com/dvislobokov/sconf"
)

// Globals — флаги, общие для команд. Никакой магии persistent-флагов:
// кто встроил структуру — у того флаги и есть.
type Globals struct {
	Verbose scmd.Count `flag:"verbose" short:"v" help:"Подробный вывод: -v, -vv, -vvv"`
	Output  string     `flag:"output" short:"o" default:"text" enum:"text,json,yaml" help:"Формат вывода"`
}

type ServeOptions struct {
	Globals
	Port    int           `flag:"port" short:"p" default:"8080" conf:"server.port" help:"Порт HTTP-сервера"`
	Host    string        `flag:"host" default:"0.0.0.0" conf:"server.host" help:"Адрес прослушивания"`
	Timeout time.Duration `flag:"timeout" default:"30s" env:"DEPL_TIMEOUT" help:"Таймаут запросов"`

	ConfigFile string `arg:"config" required:"true" help:"Путь к конфигу приложения"`
}

type DeployOptions struct {
	Globals
	Env      string            `flag:"env" required:"true" enum:"dev,stage,prod" help:"Целевое окружение"`
	Tags     []string          `flag:"tag" short:"t" help:"Теги релиза (можно повторять)"`
	Labels   map[string]string `flag:"label" short:"l" help:"Метки релиза: -l team=core,tier=1"`
	DryRun   scmd.Value[bool]  `flag:"dry-run" help:"Только показать план"`
	Force    bool              `flag:"force" deprecated:"используйте --env prod осознанно" hidden:"true"`
	Services []string          `arg:"..." help:"Сервисы для деплоя"`
}

// Validate — произвольная валидация поверх деклараций в тегах.
func (o DeployOptions) Validate() error {
	if o.Env == "prod" && len(o.Services) > 1 {
		return errors.New("в prod деплоим по одному сервису")
	}
	return nil
}

type SecretSetOptions struct {
	Key   string `arg:"key" required:"true" help:"Ключ секрета"`
	Value string `arg:"value" required:"true" help:"Значение"`
}

type SecretListOptions struct {
	Globals
}

func newApp() *scmd.App {
	// Слои: флаг > env > appsettings.json > default из тега.
	cfg, err := sconf.New().
		AddJSONFile("appsettings.json", sconf.Optional()).
		AddEnvironmentVariables("DEPL_").
		Build()
	if err != nil {
		fmt.Fprintln(os.Stderr, "конфигурация:", err)
		os.Exit(1)
	}

	return scmd.New("depl", "Деплой-утилита (пример scmd)",
		scmd.WithConfiguration(cfg),
		scmd.WithVersion("0.2.0"),
		scmd.Cmd("serve", "Запустить сервер", runServe).
			With(scmd.HelpGroup("Основные")),
		scmd.Cmd("deploy", "Задеплоить сервисы", runDeploy).
			With(scmd.Aliases("d"), scmd.HelpGroup("Основные")),
		scmd.Group("secrets", "Работа с секретами",
			scmd.Cmd("list", "Показать секреты", runSecretsList),
			scmd.Cmd("set", "Записать секрет", runSecretsSet),
		).With(scmd.HelpGroup("Служебные")),
	)
}

func runServe(ctx context.Context, opts ServeOptions) error {
	fmt.Printf("serve: %s:%d, таймаут %s, конфиг %s, verbose=%d\n",
		opts.Host, opts.Port, opts.Timeout, opts.ConfigFile, opts.Verbose)
	return nil
}

func runDeploy(ctx context.Context, opts DeployOptions) error {
	if opts.DryRun.Get() {
		fmt.Printf("deploy (план): env=%s services=%v\n", opts.Env, opts.Services)
		return nil
	}
	fmt.Printf("deploy: env=%s tags=%v labels=%v services=%v\n",
		opts.Env, opts.Tags, opts.Labels, opts.Services)
	return nil
}

func runSecretsList(ctx context.Context, opts SecretListOptions) error {
	fmt.Printf("secrets list (output=%s)\n", opts.Output)
	return nil
}

func runSecretsSet(ctx context.Context, opts SecretSetOptions) error {
	fmt.Printf("secrets set: %s=***\n", opts.Key)
	return nil
}

func main() {
	os.Exit(newApp().Run(context.Background(), os.Args[1:]))
}
