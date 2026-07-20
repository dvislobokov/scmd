package scmd

import (
	"reflect"
	"strings"
	"testing"
)

type fuzzOpts struct {
	Port    int               `flag:"port" short:"p" default:"8080"`
	Debug   bool              `flag:"debug" short:"d"`
	Verbose Count             `flag:"verbose" short:"v"`
	Tags    []string          `flag:"tag" short:"t"`
	Labels  map[string]string `flag:"label" short:"l"`
	Name    string            `arg:"name"`
	Rest    []string          `arg:"..."`
}

// FuzzParseArgs проверяет, что разбор argv никогда не паникует —
// на любом мусоре допустимы только ошибки использования.
func FuzzParseArgs(f *testing.F) {
	seeds := []string{
		"serve --port 8080 -- rest",
		"-p 1 -d -vvv -t a,b -l k=v name",
		"--port= -p= --=x - -- --",
		"---x --port --port 1 --port=2",
		"-pdv -p=8 -1 -.5 --tag=",
		"--label a=1,b --label =2 --label x",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	sp := mustSpec(reflect.TypeOf(fuzzOpts{}))
	f.Fuzz(func(t *testing.T, input string) {
		argv := strings.Fields(input)
		parseArgs(sp, argv, false, &LocaleRU)
		parseArgs(sp, argv, true, &LocaleEN)
	})
}
