// Copyright 2024 Nokia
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

package yangschema

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"

	"github.com/sdcio/schema-server/pkg/config"
)

// Whatever a later ticket adds must fail until then, and name the ticket.
// Each ticket removes its lines.
func TestNotImplemented(t *testing.T) {
	for name, tt := range map[string]struct{ body, ticket string }{
		"typedef":       {`typedef t { type string; } leaf a { type t; }`, "05"},
		"length":        {`leaf a { type string { length "1..2"; } }`, "05"},
		"pattern":       {`leaf a { type string { pattern "a"; } }`, "05"},
		"other type":    {`leaf a { type uint8; }`, "05"},
		"leaf-list":     {`leaf-list a { type string; }`, "05"},
		"leafref":       {`leaf a { type string; } leaf b { type leafref { path "/a"; } }`, "05"},
		"choice":        {`choice c { leaf a { type string; } }`, "06"},
		"must":          {`leaf a { type string; must "true()"; }`, "06"},
		"if-feature":    {`feature f; leaf a { type string; if-feature f; }`, "06"},
		"anydata":       {`anydata a;`, "06"},
		"not supported": {`leaf a { type string; }`, "07"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, "m.yang", `module m { yang-version 1.1; namespace "urn:m"; prefix m; `+tt.body+` }`)
			if tt.ticket == "07" {
				write(t, dir, "d.yang", `module d { yang-version 1.1; namespace "urn:d"; prefix d;
					import m { prefix m; } deviation "/m:a" { deviate not-supported; } }`)
			}
			sc, err := Compile(context.Background(), &config.SchemaConfig{Files: []string{dir}})
			if err != nil {
				t.Fatal(err)
			}
			err = sc.Walk(func([]string, *sdcpb.SchemaElem) error { return nil })
			if err == nil || !strings.Contains(err.Error(), "ticket "+tt.ticket) {
				t.Errorf("Walk() error = %v, want one that names ticket %s", err, tt.ticket)
			}
		})
	}
}

func TestCompile_SameNameTwice(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "m.yang", `module m { yang-version 1.1; namespace "urn:m"; prefix m; container c { leaf a { type string; } } }`)
	write(t, dir, "n.yang", `module n { yang-version 1.1; namespace "urn:n"; prefix n;
		import m { prefix m; } augment "/m:c" { leaf a { type string; } } }`)
	sc, err := Compile(context.Background(), &config.SchemaConfig{Files: []string{dir}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = sc.Elem(&sdcpb.Path{Elem: []*sdcpb.PathElem{{Name: "c"}, {Name: "a"}}}, false)
	if err == nil || !strings.Contains(err.Error(), "ticket 06") {
		t.Errorf("Elem() error = %v, want one that names ticket 06", err)
	}
}

func TestCompile_Config(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "m.yang", `module m { yang-version 1.1; namespace "urn:m"; prefix m; }`)
	write(t, dir, "README", "no YANG")
	file := filepath.Join(dir, "m.yang")

	cfg := &config.SchemaConfig{Name: "test", Files: []string{dir, file}}
	sc, err := Compile(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got := sc.Config().Files; !slices.Equal(got, []string{file, file}) {
		t.Errorf("files = %q", got)
	}
	if !slices.Equal(cfg.Files, []string{dir, file}) {
		t.Errorf("Compile() changed the configuration to %q", cfg.Files)
	}

	cfg.Excludes = []string{"m"}
	if _, err := Compile(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), "ticket 04") {
		t.Errorf("Compile() with excludes: error = %v, want one that names ticket 04", err)
	}
}

// goyang accepts this too.
func TestCompile_NoFiles(t *testing.T) {
	sc, err := Compile(context.Background(), &config.SchemaConfig{Name: "test"})
	if err != nil {
		t.Fatal(err)
	}
	root, err := sc.Elem(nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if c := root.GetContainer(); c.GetName() != RootName || len(c.GetChildren()) != 0 {
		t.Errorf("root = %v", root)
	}
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
