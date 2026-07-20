// Package scmdtest — тест-harness для приложений scmd: запуск команды
// с захватом вывода и кода выхода, без подмены os.Stdout и без глобального
// состояния. Приложение — чистое значение, поэтому тесты параллелятся.
package scmdtest

import (
	"bytes"
	"context"

	"github.com/dvislobokov/scmd"
)

// Result — результат прогона команды.
type Result struct {
	ExitCode int
	Stdout   string
	Stderr   string
}

// Run исполняет приложение с указанными аргументами и возвращает захваченный
// вывод и код выхода:
//
//	res := scmdtest.Run(newApp(), "deploy", "--env", "prod", "api")
func Run(app *scmd.App, args ...string) Result {
	return RunContext(context.Background(), app, args...)
}

// RunContext — как Run, но с внешним контекстом.
func RunContext(ctx context.Context, app *scmd.App, args ...string) Result {
	var stdout, stderr bytes.Buffer
	app.SetOutput(&stdout, &stderr)
	code := app.Run(ctx, args)
	return Result{ExitCode: code, Stdout: stdout.String(), Stderr: stderr.String()}
}
