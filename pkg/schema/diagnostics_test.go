// Copyright 2026 Nokia
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package schema

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/go-logr/logr"
	"github.com/go-logr/logr/funcr"
	"github.com/sdcio/logger"

	"github.com/sdcio/schema-server/pkg/config"
)

// compileLogged compiles modules by file name and returns the lines of the log.
func compileLogged(t *testing.T, modules map[string]string, verbosity int) ([]string, error) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range modules {
		write(t, dir, name, text)
	}
	var lines []string
	add := func(prefix, args string) { lines = append(lines, strings.ReplaceAll(args, dir, "DIR")) }
	log := logr.New(funcr.New(add, funcr.Options{Verbosity: verbosity}).GetSink())
	ctx := logger.IntoContext(context.Background(), log)
	_, err := NewSchema(ctx, &config.SchemaConfig{Name: "test", Files: []string{dir}})
	return lines, err
}

func linesWith(lines []string, text string) []string {
	var found []string
	for _, line := range lines {
		if strings.Contains(line, text) {
			found = append(found, line)
		}
	}
	return found
}

func TestNewSchema_Warnings(t *testing.T) {
	modules := map[string]string{"m.yang": `module m { yang-version 1.1; namespace "urn:m"; prefix m;
		list a { config false; }
		list b { config false; }
		leaf c { type string { length 1; } default "too long"; } }`}

	lines, err := compileLogged(t, modules, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := linesWith(lines, "warnings")
	if len(got) != 1 {
		t.Fatalf("log = %q, want one line for all warnings", got)
	}
	for _, want := range []string{`"count"=3`, `"empty_list"=2`, `"default_violates_restriction"=1`} {
		if !strings.Contains(got[0], want) {
			t.Errorf("log = %s, want %s in it", got[0], want)
		}
	}
	if got := linesWith(lines, "m.yang"); len(got) != 0 {
		t.Errorf("single warnings are logged: %q", got)
	}

	lines, err = compileLogged(t, modules, logger.VDebug)
	if err != nil {
		t.Fatal(err)
	}
	if got := linesWith(lines, "DIR/m.yang:"); len(got) < 3 {
		t.Errorf("debug log has %q, want all three warnings", got)
	}
}

func TestNewSchema_ManyErrors(t *testing.T) {
	const count = 3000
	modules := map[string]string{}
	for _, name := range []string{"a", "b"} {
		var text strings.Builder
		fmt.Fprintf(&text, "module %s { yang-version 1.1; namespace \"urn:%[1]s\"; prefix p;\n", name)
		for i := range count / 2 {
			fmt.Fprintf(&text, "leaf l%d { type unknown; }\n", i)
		}
		modules[name+".yang"] = text.String() + "}"
	}
	lines, err := compileLogged(t, modules, 0)
	if err == nil {
		t.Fatal("NewSchema() succeeded")
	}
	if got := sentSize(err.Error()); got > maxErrorSize {
		t.Errorf("the error is sent with %d bytes, the limit is %d", got, maxErrorSize)
	}
	errLines := strings.Split(err.Error(), "\n")
	if want := fmt.Sprintf("the YANG models have %d errors:", count); errLines[0] != want {
		t.Errorf("first line = %q, want %q", errLines[0], want)
	}
	shown := errLines[1 : len(errLines)-1]
	if len(shown) < 20 {
		t.Errorf("only %d errors are shown", len(shown))
	}
	for i, line := range shown {
		if want := fmt.Sprintf("%s:%d: ", "a.yang", i+2); !strings.Contains(line, want) {
			t.Errorf("line %d = %q, want %q in it", i, line, want)
		}
	}
	if want := fmt.Sprintf("%d more in the log", count-len(shown)); !strings.HasPrefix(errLines[len(errLines)-1], want) {
		t.Errorf("last line = %q, want %q", errLines[len(errLines)-1], want)
	}
	if got, want := len(linesWith(lines, "(unknown_type)")), count-len(shown); got != want {
		t.Errorf("%d errors in the log, want %d", got, want)
	}
}

func TestNewSchema_LongMessage(t *testing.T) {
	_, err := compileLogged(t, map[string]string{
		"m.yang": `module m { yang-version 1.1; namespace "urn:m"; prefix m; leaf a { type ` + strings.Repeat("x", 20000) + `; } }`,
	}, 0)
	if err == nil {
		t.Fatal("NewSchema() succeeded")
	}
	if got := err.Error(); len(got) > 1000 || !strings.HasSuffix(got, "... (unknown_type)") {
		t.Errorf("error with %d bytes = %.100q", len(got), got)
	}
}
