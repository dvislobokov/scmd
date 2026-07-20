package scmd_test

import (
	"context"
	"strings"
	"testing"

	"github.com/dvislobokov/scmd"
	"github.com/dvislobokov/scmd/scmdtest"
	"github.com/dvislobokov/sconf"
)

func TestLocaleEN(t *testing.T) {
	t.Parallel()
	type opts struct {
		Env  string   `flag:"env" required:"true" enum:"dev,prod" help:"Target env"`
		Rest []string `arg:"..." name:"services"`
	}
	app := scmd.New("tool", "An English tool",
		scmd.WithLocale(scmd.LocaleEN),
		scmd.Cmd("deploy", "Deploy services", func(ctx context.Context, o opts) error { return nil }),
	)

	res := scmdtest.Run(app, "deploy", "--help")
	for _, want := range []string{"Usage:", "Flags:", "Arguments:", "(required)", "(one of: dev|prod)", "[services...]"} {
		if !strings.Contains(res.Stdout, want) {
			t.Fatalf("в EN-help нет %q:\n%s", want, res.Stdout)
		}
	}
	if strings.Contains(res.Stdout, "Использование") {
		t.Fatalf("в EN-help остались русские строки:\n%s", res.Stdout)
	}

	res = scmdtest.Run(app, "deploy")
	if !strings.Contains(res.Stderr, "required flag not set") || !strings.Contains(res.Stderr, `See "tool deploy --help".`) {
		t.Fatalf("EN-ошибки: %s", res.Stderr)
	}
	res = scmdtest.Run(app, "deploy", "--env", "qa")
	if !strings.Contains(res.Stderr, "is not an allowed value") {
		t.Fatalf("EN-enum: %s", res.Stderr)
	}
	res = scmdtest.Run(app, "deplyo")
	if !strings.Contains(res.Stderr, "unknown command") || !strings.Contains(res.Stderr, `Did you mean "deploy"?`) {
		t.Fatalf("EN-подсказка: %s", res.Stderr)
	}
	res = scmdtest.Run(app, "--help")
	if !strings.Contains(res.Stdout, "Generate a shell completion script") {
		t.Fatalf("EN-описание completion: %s", res.Stdout)
	}
}

func TestRestArgName(t *testing.T) {
	t.Parallel()
	type named struct {
		Inputs []string `arg:"..." name:"inputs" help:"input files"`
	}
	type unnamed struct {
		Inputs []string `arg:"..."`
	}
	app := scmd.New("tool", "",
		scmd.Cmd("a", "", func(ctx context.Context, o named) error { return nil }),
		scmd.Cmd("b", "", func(ctx context.Context, o unnamed) error { return nil }),
	)
	if res := scmdtest.Run(app, "a", "--help"); !strings.Contains(res.Stdout, "[inputs...]") {
		t.Fatalf("тег name не применился:\n%s", res.Stdout)
	}
	// Без тега — имя поля в нижнем регистре, а не "Inputs".
	if res := scmdtest.Run(app, "b", "--help"); !strings.Contains(res.Stdout, "[inputs...]") {
		t.Fatalf("имя поля не приведено к нижнему регистру:\n%s", res.Stdout)
	}
}

func TestConfListAndMap(t *testing.T) {
	t.Parallel()
	type opts struct {
		Paths  []string          `flag:"proto_path" conf:"proto_paths"`
		Labels map[string]string `flag:"label" conf:"labels"`
		Inputs []string          `flag:"input"` // ключ = имя флага
	}
	// YAML-массив приходит в sconf как key:0, key:1, ...; map — как key:имя.
	cfg, err := sconf.New().AddInMemory(map[string]string{
		"proto_paths:0": "proto",
		"proto_paths:1": "third_party",
		"labels:team":   "core",
		"labels:tier":   "1",
		"input:0":       "a.proto",
	}).Build()
	if err != nil {
		t.Fatal(err)
	}
	var got opts
	app := scmd.New("tool", "",
		scmd.WithConfiguration(cfg),
		scmd.Cmd("gen", "", func(ctx context.Context, o opts) error {
			got = o
			return nil
		}),
	)
	if res := scmdtest.Run(app, "gen"); res.ExitCode != 0 {
		t.Fatalf("stderr: %s", res.Stderr)
	}
	if strings.Join(got.Paths, "|") != "proto|third_party" {
		t.Fatalf("список из conf: %v", got.Paths)
	}
	if got.Labels["team"] != "core" || got.Labels["tier"] != "1" {
		t.Fatalf("map из conf: %v", got.Labels)
	}
	if strings.Join(got.Inputs, "|") != "a.proto" {
		t.Fatalf("список по имени флага: %v", got.Inputs)
	}
	// Явный флаг перекрывает список из конфигурации.
	if res := scmdtest.Run(app, "gen", "--proto_path", "x"); res.ExitCode != 0 || strings.Join(got.Paths, "|") != "x" {
		t.Fatalf("флаг не перекрыл conf-список: %v", got.Paths)
	}
}

func TestConfListNumericOrder(t *testing.T) {
	t.Parallel()
	type opts struct {
		Items []string `flag:"item"`
	}
	kv := map[string]string{}
	for i, v := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"} {
		kv["item:"+itoa(i)] = v
	}
	cfg, err := sconf.New().AddInMemory(kv).Build()
	if err != nil {
		t.Fatal(err)
	}
	var got opts
	app := scmd.New("tool", "",
		scmd.WithConfiguration(cfg),
		scmd.Cmd("run", "", func(ctx context.Context, o opts) error {
			got = o
			return nil
		}),
	)
	if res := scmdtest.Run(app, "run"); res.ExitCode != 0 {
		t.Fatalf("stderr: %s", res.Stderr)
	}
	// Лексикографический порядок дал бы 0,1,10,11,2,... — проверяем числовой.
	if strings.Join(got.Items, "") != "abcdefghijkl" {
		t.Fatalf("порядок элементов: %v", got.Items)
	}
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}
