package scmd

import (
	"context"
	"fmt"
	"strings"
)

// addAutoCommands добавляет стандартные команды completion и служебную
// __complete, если пользователь не определил свои.
func (a *App) addAutoCommands() {
	if a.root.child("completion") == nil {
		a.root.children = append(a.root.children, a.completionCommand())
	}
	if a.root.child("__complete") == nil {
		a.root.children = append(a.root.children, a.completeCommand())
	}
}

type completionOpts struct {
	Shell string `arg:"shell" required:"true" enum:"bash,zsh,fish,powershell" help:"Целевой шелл"`
}

func (a *App) completionCommand() *Command {
	return Cmd("completion", "Сгенерировать скрипт автодополнения",
		func(ctx context.Context, o completionOpts) error {
			fmt.Fprintf(a.stdout, completionScripts[o.Shell], a.root.name)
			return nil
		})
}

type completeOpts struct {
	Words []string `arg:"..."`
}

// completeCommand — скрытый протокол для шелл-скриптов:
// app __complete -- <слова...> <текущий префикс>. Кандидаты выводятся по
// одному на строку, описание отделяется табуляцией.
func (a *App) completeCommand() *Command {
	return Cmd("__complete", "",
		func(ctx context.Context, o completeOpts) error {
			for _, c := range a.completions(o.Words) {
				fmt.Fprintln(a.stdout, c)
			}
			return nil
		}).With(HiddenCmd())
}

// completions вычисляет кандидатов: подкоманды, имена флагов, значения enum.
func (a *App) completions(words []string) []string {
	prefix := ""
	if len(words) > 0 {
		prefix = words[len(words)-1]
		words = words[:len(words)-1]
	}

	// Маршрутизация по уже введённым словам; помним последний флаг,
	// ожидающий значение.
	cur := a.root
	var pendingFlag *flagSpec
	for _, w := range words {
		if pendingFlag != nil {
			pendingFlag = nil
			continue
		}
		if looksLikeFlag(w) {
			if cur.sp == nil || strings.Contains(w, "=") {
				continue
			}
			var f *flagSpec
			if strings.HasPrefix(w, "--") {
				f = cur.sp.flag(strings.TrimPrefix(w, "--"))
			} else if len(w) == 2 {
				for _, fs := range cur.sp.flags {
					if fs.short == w[1:] {
						f = fs
						break
					}
				}
			}
			if f != nil && f.takesValue() {
				pendingFlag = f
			}
			continue
		}
		if child := cur.child(w); child != nil {
			cur = child
			continue
		}
		// Позиционный аргумент — дерево дальше не растёт.
	}

	var out []string
	emit := func(name, desc string) {
		if !strings.HasPrefix(name, prefix) {
			return
		}
		if desc != "" {
			out = append(out, name+"\t"+desc)
			return
		}
		out = append(out, name)
	}

	switch {
	case pendingFlag != nil:
		for _, v := range pendingFlag.enum {
			emit(v, "")
		}
	case strings.HasPrefix(prefix, "-"):
		if cur.sp != nil {
			for _, f := range cur.sp.flags {
				if f.hidden {
					continue
				}
				emit("--"+f.name, f.help)
			}
		}
		emit("--help", "Справка")
	default:
		for _, ch := range cur.children {
			if ch.hidden {
				continue
			}
			emit(ch.name, ch.desc)
		}
		// enum первого незаполненного позиционного аргумента.
		if cur.sp != nil {
			if arg := nextArg(cur.sp, words); arg != nil {
				for _, v := range arg.enum {
					emit(v, "")
				}
			}
		}
	}
	return out
}

// nextArg возвращает спеку позиционного аргумента, который будет заполнен
// следующим, с учётом уже введённых позиционных слов.
func nextArg(sp *spec, words []string) *argSpec {
	filled := 0
	skipNext := false
	for _, w := range words {
		if skipNext {
			skipNext = false
			continue
		}
		if looksLikeFlag(w) {
			if !strings.Contains(w, "=") {
				var f *flagSpec
				if strings.HasPrefix(w, "--") {
					f = sp.flag(strings.TrimPrefix(w, "--"))
				}
				if f != nil && f.takesValue() {
					skipNext = true
				}
			}
			continue
		}
		filled++
	}
	// Первое слово могло быть именем самой команды в пути — words сюда
	// приходят уже отмаршрутизированными, поэтому считаем как есть.
	pos := 0
	for _, arg := range sp.args {
		if arg.rest {
			return arg
		}
		if pos == filled {
			return arg
		}
		pos++
	}
	return nil
}

// completionScripts — шаблоны скриптов; %[1]s заменяется именем бинаря.
var completionScripts = map[string]string{
	"bash": `# bash completion для %[1]s
# Установка: source <(%[1]s completion bash)
_%[1]s_completions() {
    local cur="${COMP_WORDS[COMP_CWORD]}"
    local words=("${COMP_WORDS[@]:1:COMP_CWORD}")
    local IFS=$'\n'
    COMPREPLY=($(compgen -W "$(%[1]s __complete -- "${words[@]}" 2>/dev/null | cut -f1)" -- "$cur"))
}
complete -o default -F _%[1]s_completions %[1]s
`,
	"zsh": `#compdef %[1]s
# zsh completion для %[1]s
# Установка: %[1]s completion zsh > "${fpath[1]}/_%[1]s"
_%[1]s() {
    local -a completions lines
    lines=(${(f)"$(%[1]s __complete -- ${words[2,CURRENT]} 2>/dev/null)"})
    local l
    for l in $lines; do
        completions+=(${l/$'\t'/:})
    done
    _describe 'команда' completions
}
compdef _%[1]s %[1]s
`,
	"fish": `# fish completion для %[1]s
# Установка: %[1]s completion fish > ~/.config/fish/completions/%[1]s.fish
function __%[1]s_complete
    set -l words (commandline -opc)
    %[1]s __complete -- $words[2..-1] (commandline -ct) 2>/dev/null
end
complete -c %[1]s -f -a "(__%[1]s_complete)"
`,
	"powershell": `# PowerShell completion для %[1]s
# Установка: %[1]s completion powershell | Out-String | Invoke-Expression
Register-ArgumentCompleter -Native -CommandName %[1]s -ScriptBlock {
    param($wordToComplete, $commandAst, $cursorPosition)
    $words = @($commandAst.CommandElements | Select-Object -Skip 1 | ForEach-Object { $_.ToString() })
    if ($words.Count -eq 0 -or $words[-1] -ne $wordToComplete) { $words += "$wordToComplete" }
    & %[1]s __complete -- @($words) 2>$null | ForEach-Object {
        $parts = $_ -split "` + "`" + `t"
        $desc = if ($parts.Count -gt 1) { $parts[1] } else { $parts[0] }
        [System.Management.Automation.CompletionResult]::new($parts[0], $parts[0], 'ParameterValue', $desc)
    }
}
`,
}
