package scmd

// Locale — каталог всех пользовательских строк scmd: заголовки help,
// аннотации флагов, ошибки использования, предупреждения. Позволяет
// выпускать англоязычные CLI (protogen) и любые другие переводы:
//
//	scmd.New("mytool", "...", scmd.WithLocale(scmd.LocaleEN), ...)
//
// По умолчанию используется LocaleRU. Сообщения fail-fast паник (ошибки
// контракта тегов) не локализуются — они адресованы разработчику CLI.
type Locale struct {
	// Заголовки справки.
	Usage       string
	Commands    string // и заголовок группы команд без HelpGroup
	Arguments   string
	Flags       string
	Constraints string
	Aliases     string // "Алиасы: %s"
	Subcommands string // заголовок в generated docs

	CommandPlaceholder string // "<команда> [флаги]" в usage-строке групп
	FlagsPlaceholder   string // "[флаги]" в usage-строке команды

	// Имена типов в левой колонке флагов.
	TypeList string
	TypeMap  string

	// Аннотации в правой колонке флагов.
	AnnOneOf      string // "(одно из: %s)"
	AnnRequired   string
	AnnDefault    string // "(по умолчанию %s)"
	AnnEnv        string // "(env %s)"
	AnnDeprecated string // "(устарел: %s)"

	CmdDeprecatedMark string // пометка команды в списке
	DocsDeprecated    string // "> **Устарела:** %s" в markdown

	// Тексты ограничений в help.
	ConMutexHelp       string // "%s — взаимоисключающие"
	ConTogetherHelp    string
	ConOneRequiredHelp string

	// Ошибки использования.
	ErrUnknownFlag    string // "неизвестный флаг %s"
	ErrFlagNeedsValue string // "флаг %s требует значение"
	ErrFlagRepeated   string
	ErrRequiredFlag   string // "--%s: обязательный флаг не задан"
	ErrRequiredArg    string // "<%s>: обязательный аргумент не задан"
	ErrExtraArgs      string // "лишние аргументы: %s"
	ErrEnumFlag       string // "--%s: %q не входит в допустимые значения (%s)"
	ErrEnumArg        string // "<%s>: %q не входит в допустимые значения (%s)"
	ErrConMutex       string // "флаги %s взаимоисключающие"
	ErrConTogether    string
	ErrConOneRequired string
	ErrRunPrefix      string // "ошибка: %v"

	// Ошибки преобразования значений.
	ErrNotBool         string // "%q не является булевым значением"
	ErrNotInt          string
	ErrNotUint         string
	ErrNotFloat        string
	ErrNotDuration     string
	ErrNotPair         string // "%q не является парой ключ=значение"
	ErrUnsupportedType string // "тип %s не поддерживается"

	// Маршрутизация и предупреждения.
	UnknownCommand     string // "%s: неизвестная команда %q"
	DidYouMean         string // "Возможно, имелось в виду %q?"
	NoCommand          string // "%s: не указана команда"
	SeeHelp            string // "Смотрите %q."
	WarnDeprecatedFlag string // "предупреждение: флаг --%s устарел: %s"
	WarnDeprecatedCmd  string // "предупреждение: команда %q устарела: %s"

	// Авто-команды.
	CompletionDesc string // описание команды completion
	HelpFlagDesc   string // описание --help в подсказках completion
}

// LocaleRU — русский каталог (по умолчанию).
var LocaleRU = Locale{
	Usage:       "Использование:",
	Commands:    "Команды",
	Arguments:   "Аргументы:",
	Flags:       "Флаги:",
	Constraints: "Ограничения:",
	Aliases:     "Алиасы: %s",
	Subcommands: "Подкоманды",

	CommandPlaceholder: "<команда> [флаги]",
	FlagsPlaceholder:   "[флаги]",

	TypeList: "список",
	TypeMap:  "ключ=значение",

	AnnOneOf:      "(одно из: %s)",
	AnnRequired:   "(обязательный)",
	AnnDefault:    "(по умолчанию %s)",
	AnnEnv:        "(env %s)",
	AnnDeprecated: "(устарел: %s)",

	CmdDeprecatedMark: "(устарела)",
	DocsDeprecated:    "Устарела: %s",

	ConMutexHelp:       "%s — взаимоисключающие",
	ConTogetherHelp:    "%s — только вместе",
	ConOneRequiredHelp: "%s — хотя бы один обязателен",

	ErrUnknownFlag:    "неизвестный флаг %s",
	ErrFlagNeedsValue: "флаг %s требует значение",
	ErrFlagRepeated:   "флаг указан несколько раз",
	ErrRequiredFlag:   "--%s: обязательный флаг не задан",
	ErrRequiredArg:    "<%s>: обязательный аргумент не задан",
	ErrExtraArgs:      "лишние аргументы: %s",
	ErrEnumFlag:       "--%s: %q не входит в допустимые значения (%s)",
	ErrEnumArg:        "<%s>: %q не входит в допустимые значения (%s)",
	ErrConMutex:       "флаги %s взаимоисключающие",
	ErrConTogether:    "флаги %s указываются только вместе",
	ErrConOneRequired: "требуется хотя бы один из флагов: %s",
	ErrRunPrefix:      "ошибка: %v",

	ErrNotBool:         "%q не является булевым значением",
	ErrNotInt:          "%q не является целым числом",
	ErrNotUint:         "%q не является неотрицательным целым",
	ErrNotFloat:        "%q не является числом",
	ErrNotDuration:     "%q не является длительностью (пример: 30s, 1h5m)",
	ErrNotPair:         "%q не является парой ключ=значение",
	ErrUnsupportedType: "тип %s не поддерживается",

	UnknownCommand:     "%s: неизвестная команда %q",
	DidYouMean:         "Возможно, имелось в виду %q?",
	NoCommand:          "%s: не указана команда",
	SeeHelp:            "Смотрите %q.",
	WarnDeprecatedFlag: "предупреждение: флаг --%s устарел: %s",
	WarnDeprecatedCmd:  "предупреждение: команда %q устарела: %s",

	CompletionDesc: "Сгенерировать скрипт автодополнения",
	HelpFlagDesc:   "Справка",
}

// LocaleEN — английский каталог.
var LocaleEN = Locale{
	Usage:       "Usage:",
	Commands:    "Commands",
	Arguments:   "Arguments:",
	Flags:       "Flags:",
	Constraints: "Constraints:",
	Aliases:     "Aliases: %s",
	Subcommands: "Subcommands",

	CommandPlaceholder: "<command> [flags]",
	FlagsPlaceholder:   "[flags]",

	TypeList: "list",
	TypeMap:  "key=value",

	AnnOneOf:      "(one of: %s)",
	AnnRequired:   "(required)",
	AnnDefault:    "(default %s)",
	AnnEnv:        "(env %s)",
	AnnDeprecated: "(deprecated: %s)",

	CmdDeprecatedMark: "(deprecated)",
	DocsDeprecated:    "Deprecated: %s",

	ConMutexHelp:       "%s — mutually exclusive",
	ConTogetherHelp:    "%s — must be used together",
	ConOneRequiredHelp: "%s — at least one required",

	ErrUnknownFlag:    "unknown flag %s",
	ErrFlagNeedsValue: "flag %s requires a value",
	ErrFlagRepeated:   "flag specified multiple times",
	ErrRequiredFlag:   "--%s: required flag not set",
	ErrRequiredArg:    "<%s>: required argument not set",
	ErrExtraArgs:      "unexpected arguments: %s",
	ErrEnumFlag:       "--%s: %q is not an allowed value (%s)",
	ErrEnumArg:        "<%s>: %q is not an allowed value (%s)",
	ErrConMutex:       "flags %s are mutually exclusive",
	ErrConTogether:    "flags %s must be used together",
	ErrConOneRequired: "at least one of the flags is required: %s",
	ErrRunPrefix:      "error: %v",

	ErrNotBool:         "%q is not a boolean",
	ErrNotInt:          "%q is not an integer",
	ErrNotUint:         "%q is not a non-negative integer",
	ErrNotFloat:        "%q is not a number",
	ErrNotDuration:     "%q is not a duration (e.g. 30s, 1h5m)",
	ErrNotPair:         "%q is not a key=value pair",
	ErrUnsupportedType: "type %s is not supported",

	UnknownCommand:     "%s: unknown command %q",
	DidYouMean:         "Did you mean %q?",
	NoCommand:          "%s: no command given",
	SeeHelp:            "See %q.",
	WarnDeprecatedFlag: "warning: flag --%s is deprecated: %s",
	WarnDeprecatedCmd:  "warning: command %q is deprecated: %s",

	CompletionDesc: "Generate a shell completion script",
	HelpFlagDesc:   "Help",
}
