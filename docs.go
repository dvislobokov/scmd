package scmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// GenMarkdownTree пишет в dir по одному markdown-файлу на каждую видимую
// команду (аналог doc.GenMarkdownTree в cobra). Имя файла — путь команды
// через подчёркивание: depl_secrets_set.md.
func (a *App) GenMarkdownTree(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return a.walkVisible(a.root, []string{a.root.name}, func(c *Command, path []string) error {
		file := filepath.Join(dir, strings.Join(path, "_")+".md")
		return os.WriteFile(file, []byte(a.markdownFor(c, path)), 0o644)
	})
}

// GenManTree пишет в dir man-страницы (секция 1) для каждой видимой
// команды: depl-secrets-set.1.
func (a *App) GenManTree(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return a.walkVisible(a.root, []string{a.root.name}, func(c *Command, path []string) error {
		file := filepath.Join(dir, strings.Join(path, "-")+".1")
		return os.WriteFile(file, []byte(a.manFor(c, path)), 0o644)
	})
}

func (a *App) walkVisible(c *Command, path []string, fn func(*Command, []string) error) error {
	if c.hidden {
		return nil
	}
	if err := fn(c, path); err != nil {
		return err
	}
	for _, ch := range c.children {
		if ch.name == "completion" || ch.name == "__complete" {
			continue
		}
		if err := a.walkVisible(ch, append(append([]string{}, path...), ch.name), fn); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) markdownFor(c *Command, path []string) string {
	loc := &a.loc
	title := func(s string) string { return strings.TrimSuffix(s, ":") }
	full := strings.Join(path, " ")
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", full)
	if c.desc != "" {
		fmt.Fprintf(&b, "%s\n\n", c.desc)
	}
	if c.deprecated != "" {
		fmt.Fprintf(&b, "> **"+loc.DocsDeprecated+"**\n\n", c.deprecated)
	}
	if len(c.aliases) > 0 {
		fmt.Fprintf(&b, loc.Aliases+"\n\n", "`"+strings.Join(c.aliases, "`, `")+"`")
	}

	fmt.Fprintf(&b, "## %s\n\n```\n", title(loc.Usage))
	if c.sp != nil {
		fmt.Fprintf(&b, "%s%s%s\n", full, usageFlags(c.sp, loc), usageArgs(c.sp))
	}
	if len(c.children) > 0 {
		fmt.Fprintf(&b, "%s %s\n", full, loc.CommandPlaceholder)
	}
	b.WriteString("```\n")

	if c.sp != nil && len(c.sp.args) > 0 {
		fmt.Fprintf(&b, "\n## %s\n\n| | |\n|---|---|\n", title(loc.Arguments))
		for _, arg := range c.sp.args {
			name := "`<" + arg.name + ">`"
			if arg.rest {
				name = "`[" + arg.name + "...]`"
			} else if !arg.required {
				name = "`[" + arg.name + "]`"
			}
			desc := arg.help
			if len(arg.enum) > 0 {
				desc = strings.TrimSpace(desc + " " + fmt.Sprintf(loc.AnnOneOf, strings.Join(arg.enum, ", ")))
			}
			fmt.Fprintf(&b, "| %s | %s |\n", name, desc)
		}
	}

	if c.sp != nil {
		var rows []string
		for _, f := range c.sp.flags {
			if f.hidden {
				continue
			}
			rows = append(rows, fmt.Sprintf("| `%s` | %s |", flagLeft(f, loc), flagRight(f, loc)))
		}
		if len(rows) > 0 {
			fmt.Fprintf(&b, "\n## %s\n\n| | |\n|---|---|\n", title(loc.Flags))
			b.WriteString(strings.Join(rows, "\n") + "\n")
		}
	}

	if len(c.constraints) > 0 {
		fmt.Fprintf(&b, "\n## %s\n\n", title(loc.Constraints))
		for _, con := range c.constraints {
			fmt.Fprintf(&b, "- %s\n", constraintText(con, loc))
		}
	}

	var visible []*Command
	for _, ch := range c.children {
		if !ch.hidden && ch.name != "completion" && ch.name != "__complete" {
			visible = append(visible, ch)
		}
	}
	if len(visible) > 0 {
		fmt.Fprintf(&b, "\n## %s\n\n", title(loc.Subcommands))
		for _, ch := range visible {
			link := strings.Join(append(append([]string{}, path...), ch.name), "_") + ".md"
			fmt.Fprintf(&b, "- [%s %s](%s) — %s\n", full, ch.name, link, ch.desc)
		}
	}
	return b.String()
}

func (a *App) manFor(c *Command, path []string) string {
	full := strings.Join(path, " ")
	dashed := strings.ToUpper(strings.Join(path, "-"))
	var b strings.Builder
	fmt.Fprintf(&b, ".TH %s 1 %q\n", dashed, time.Now().Format("2006-01-02"))
	fmt.Fprintf(&b, ".SH NAME\n%s \\- %s\n", strings.Join(path, "-"), manEscape(c.desc))
	b.WriteString(".SH SYNOPSIS\n")
	if c.sp != nil {
		fmt.Fprintf(&b, ".B %s\n%s%s\n", full, usageFlags(c.sp, &a.loc), usageArgs(c.sp))
	}
	if len(c.children) > 0 {
		fmt.Fprintf(&b, ".B %s\n%s\n", full, a.loc.CommandPlaceholder)
	}
	if c.sp != nil && len(c.sp.flags) > 0 {
		b.WriteString(".SH OPTIONS\n")
		for _, f := range c.sp.flags {
			if f.hidden {
				continue
			}
			fmt.Fprintf(&b, ".TP\n\\fB%s\\fR\n%s\n", manEscape(flagLeft(f, &a.loc)), manEscape(flagRight(f, &a.loc)))
		}
	}
	return b.String()
}

func manEscape(s string) string {
	return strings.ReplaceAll(s, "-", "\\-")
}
