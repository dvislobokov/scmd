# scmd

Типобезопасный CLI-фреймворк для Go в духе dotnet `CommandLineParser`. Часть
семейства `s*`: [sconf](https://github.com/dvislobokov/sconf) (конфигурация),
[srog](https://github.com/dvislobokov/srog) (логирование),
[shost](https://github.com/dvislobokov/shost) (хостинг),
[smsg](https://github.com/dvislobokov/smsg) (сообщения),
[sorm](https://github.com/dvislobokov/sorm) (ORM).

## Чем отличается от cobra

- **Структура опций вместо строковых Get.** Команда описывается verb-структурой
  с тегами, хендлер получает уже заполненное типизированное значение.
- **Ни одного глобала и `init()`.** Приложение — чистое значение; тесты
  создают его заново и параллелятся свободно.
- **Слои конфигурации из коробки** (замена связки cobra+viper): значение флага
  ищется в порядке `argv > env (тег env) > sconf (тег conf) > default`.
- **Fail-fast контракт.** Все теги, default'ы и enum'ы проверяются при
  конструировании: один smoke-тест `newApp()` валидирует всё CLI.
- **Все ошибки разом**, как в CommandLineParser, а не по одной.

## Возможности

- verbs и вложенные группы, **алиасы**, **hidden**- и **deprecated**-команды,
  группировка команд в help (`HelpGroup`);
- флаги до и между именами команд (interleaved; значение перед именем
  подкоманды — в форме `--флаг=значение`);
- **одно-командные CLI** через `scmd.Root(...)`;
- `--version` (`WithVersion`), `--help`/`-h` на любом уровне;
- **`scmd.Value[T]`** — аналог `flag.Changed`: `Get()`, `IsSet()`, `Source()`;
- **группы флагов**: `MutuallyExclusive`, `RequiredTogether`, `OneRequired`;
- типы: примитивы, `time.Duration`, слайсы, **map-флаги** (`-l k=v,k2=v2`),
  `scmd.Count` (`-vvv` → 3), любой `encoding.TextUnmarshaler`;
- отрицательные числа в позиционных аргументах; `--` — конец флагов;
  `PassUnknownFlags` для CLI-обёрток;
- «Возможно, имелось в виду …?» при опечатке в команде;
- **shell completion** для bash/zsh/fish/powershell (`app completion <shell>`,
  включая подсказку значений enum) — авто-команда;
- **генерация документации**: `app.GenMarkdownTree(dir)`, `app.GenManTree(dir)`;
- **локализация**: все пользовательские строки (help, ошибки, предупреждения)
  собраны в каталог `Locale`; `scmd.WithLocale(scmd.LocaleEN)` для англоязычных
  CLI, по умолчанию `LocaleRU`, можно передать собственный перевод;
- **списки и map из sconf-слоя**: YAML-массив `proto_paths: [a, b]` приходит
  в слайс-флаг (ключи `key:0, key:1, ...` собираются в числовом порядке),
  YAML-map — в map-флаг;
- парсер argv отфаззен (`go test -fuzz FuzzParseArgs`).

## Пример

```go
type ServeOptions struct {
    Port    int           `flag:"port" short:"p" default:"8080" conf:"server.port" help:"Порт"`
    Timeout time.Duration `flag:"timeout" default:"30s" env:"APP_TIMEOUT"`
    DryRun  scmd.Value[bool] `flag:"dry-run"`     // DryRun.IsSet() — задан ли явно
    Config  string        `arg:"config" required:"true"`
}

func runServe(ctx context.Context, opts ServeOptions) error { ... }

cfg, _ := sconf.New().
    AddJSONFile("appsettings.json", sconf.Optional()).
    AddEnvironmentVariables("APP_").
    Build()

app := scmd.New("depl", "Деплой-утилита",
    scmd.WithConfiguration(cfg),
    scmd.WithVersion("1.0.0"),
    scmd.Cmd("serve", "Запустить сервер", runServe).
        With(scmd.Aliases("s"), scmd.HelpGroup("Основные")),
    scmd.Group("secrets", "Секреты",
        scmd.Cmd("list", "Показать", runSecretsList),
    ),
)
os.Exit(app.Run(context.Background(), os.Args[1:]))
```

Одно-командное CLI: `scmd.New("fmtx", "Форматтер", scmd.Root(scmd.Cmd("", "", runFmt)))`.

Полный пример: [`example/depl`](example/depl/main.go).

## Теги

| Тег | Назначение |
|---|---|
| `flag:"name"` | длинное имя флага |
| `short:"p"` | короткое имя (один символ) |
| `default:"8080"` | значение по умолчанию (парсится fail-fast) |
| `required:"true"` | обязательный флаг/аргумент |
| `enum:"dev,stage,prod"` | допустимые значения (для флагов и аргументов) |
| `help:"..."` | описание для справки |
| `env:"APP_PORT"` | переменная среды как источник |
| `conf:"server.port"` | ключ sconf (по умолчанию — имя флага) |
| `hidden:"true"` | скрыть флаг из help и completion |
| `deprecated:"текст"` | предупреждение при использовании флага |
| `arg:"name"` | позиционный аргумент |
| `arg:"..."` | остаток argv (`[]string`, включая всё после `--`) |
| `name:"inputs"` | имя rest-аргумента в справке (иначе — имя поля в нижнем регистре) |

Общие флаги — через встраивание структуры (никаких persistent-флагов —
это сознательное решение). Произвольная валидация — метод `Validate() error`
на структуре опций.

## Тестирование

```go
res := scmdtest.Run(newApp(), "deploy", "--env", "prod", "api", "web")
// res.ExitCode == 2, res.Stderr содержит текст ошибки
```

Коды выхода: `0` успех, `1` ошибка хендлера, `2` ошибка использования.

## TODO

- автоопределение локали из LANG/LC_ALL;
- динамические completion-подсказки (аналог ValidArgsFunction);
- `min`/`max` и прочие декларативные валидаторы;
- middleware (`scmd.Use`) для сквозной логики вместо PersistentPreRun;
- анализатор `scmdcheck` для `go vet`;
- интеграция с shost (`serve` как hosted-приложение).
