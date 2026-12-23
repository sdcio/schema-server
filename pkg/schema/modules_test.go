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
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-logr/logr"
	"github.com/go-logr/logr/funcr"
	"github.com/sdcio/logger"
	"github.com/sdcio/schema-server/pkg/config"
	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
)

// module returns a YANG module with a container that has its name.
func module(name, body string) string {
	return "module " + name + ` { yang-version 1.1; namespace "urn:` + name + `"; prefix ` + name + `; ` +
		body + ` container ` + name + ` { leaf a { type string; } } }`
}

func TestNewSchema_Modules(t *testing.T) {
	const (
		importLib = `import lib { prefix l; } `
		usesType  = importLib + `leaf typed { type l:t; }`
		usesPath  = importLib + `leaf ref { type leafref { path "/l:lib/l:a"; } }`
		augments  = importLib + `augment "/l:lib" { leaf b { type string; } }`
		deviates  = importLib + `deviation "/l:lib/l:a" { deviate add { config false; } }`
		typedef   = `typedef t { type string; } `
		old       = `revision 2020-01-01; container old { }`
		newer     = `revision 2024-01-01; revision 2020-01-01; container new { }`
	)
	lib := module("lib", typedef)
	for name, tt := range map[string]struct {
		models                map[string]string
		files, dirs, excludes []string
		want                  []string // the children of the root
		nodes                 []string // the data nodes of the first module
		err                   string
	}{
		"import": {
			models: map[string]string{"files/m.yang": module("m", usesType), "dir/lib.yang": lib, "dir/unused.yang": module("unused", "")},
			files:  []string{"files"}, dirs: []string{"dir"},
			want: []string{"m"},
		},
		"import through a directory below": {
			models: map[string]string{
				"files/m.yang":     module("m", usesType),
				"dir/a/lib.yang":   module("lib", `import other { prefix o; } `+typedef),
				"dir/b/other.yang": module("other", ""),
			},
			files: []string{"files"}, dirs: []string{"dir"},
			want: []string{"m"},
		},
		"broken module that nothing imports": {
			models: map[string]string{"files/m.yang": module("m", usesType), "dir/lib.yang": lib, "dir/bad.yang": "module {"},
			files:  []string{"files"}, dirs: []string{"dir"},
			want: []string{"m"},
		},
		"leafref": {
			models: map[string]string{"files/m.yang": module("m", usesPath), "dir/lib.yang": lib},
			files:  []string{"files"}, dirs: []string{"dir"},
			want: []string{"lib", "m"},
		},
		"augment": {
			models: map[string]string{"files/m.yang": module("m", augments), "dir/lib.yang": lib},
			files:  []string{"files"}, dirs: []string{"dir"},
			want: []string{"lib", "m"},
		},
		"deviation": {
			models: map[string]string{"files/m.yang": module("m", deviates), "dir/lib.yang": lib},
			files:  []string{"files"}, dirs: []string{"dir"},
			want: []string{"lib", "m"},
		},

		"exclude": {
			models: map[string]string{"files/m.yang": module("m", ""), "files/tools.yang": module("tools", "")},
			files:  []string{"files"}, excludes: []string{"tools"},
			want: []string{"m"},
		},
		"exclude by the directory": {
			models: map[string]string{"files/m.yang": module("m", ""), "files/tools/n.yang": module("n", "")},
			files:  []string{"files"}, excludes: []string{"files/tools/.*"},
			want: []string{"m"},
		},
		"exclude that matches only the name of the module": {
			models: map[string]string{"files/m.yang": module("m", ""), "files/other.yang": module("tools", "")},
			files:  []string{"files"}, excludes: []string{"tools"},
			want: []string{"m", "tools"},
		},
		"broken excluded file": {
			models: map[string]string{"files/m.yang": module("m", ""), "files/tools.yang": "module {"},
			files:  []string{"files"}, excludes: []string{"tools"},
			want: []string{"m"},
		},
		"excluded file that is imported": {
			models: map[string]string{"files/m.yang": module("m", usesType), "files/lib.yang": lib},
			files:  []string{"files"}, excludes: []string{`lib\.yang$`},
			want: []string{"m"},
		},
		"excluded file that is augmented": {
			models: map[string]string{"files/m.yang": module("m", augments), "files/lib.yang": lib},
			files:  []string{"files"}, excludes: []string{`lib\.yang$`},
			want: []string{"m"},
		},
		"excluded file in a directory": {
			models: map[string]string{"files/m.yang": module("m", usesPath), "dir/lib.yang": lib},
			files:  []string{"files"}, dirs: []string{"dir"}, excludes: []string{`dir/lib\.yang$`},
			want: []string{"m"},
		},
		"excluded file beside a listed one": {
			models: map[string]string{"files/m.yang": module("m", usesPath), "files/lib.yang": lib},
			files:  []string{"files/m.yang"}, excludes: []string{`files/lib\.yang$`},
			want: []string{"m"},
		},
		"excluded submodule": {
			models: map[string]string{
				"files/m.yang":   module("m", "include sub;"),
				"files/sub.yang": `submodule sub { yang-version 1.1; belongs-to m { prefix m; } container inner { } }`,
			},
			files: []string{"files"}, excludes: []string{"sub"},
			want: []string{"m"}, nodes: []string{"m", "inner"},
		},
		"bad exclude": {
			models: map[string]string{"files/m.yang": module("m", "")},
			files:  []string{"files"}, excludes: []string{"("},
			err: "error parsing regexp",
		},

		"beside a listed file": {
			models: map[string]string{"files/m.yang": module("m", usesType), "files/lib.yang": lib, "files/other.yang": module("other", "")},
			files:  []string{"files/m.yang"},
			want:   []string{"m"},
		},
		"below the directory of a listed file": {
			models: map[string]string{"files/m.yang": module("m", usesType), "files/sub/lib.yang": lib},
			files:  []string{"files/m.yang"},
			err:    `"lib" is not in`,
		},
		"file in directories": {
			models: map[string]string{"files/m.yang": module("m", usesType), "dir/lib.yang": lib, "dir/other.yang": module("other", "")},
			files:  []string{"files"}, dirs: []string{"dir/other.yang"},
			want: []string{"m"},
		},

		"revisions, oldest first": {
			models: map[string]string{"files/a.yang": module("m", old), "files/b.yang": module("m", newer)},
			files:  []string{"files/a.yang", "files/b.yang"},
			want:   []string{"m"}, nodes: []string{"new", "m"},
		},
		"revisions, newest first": {
			models: map[string]string{"files/a.yang": module("m", old), "files/b.yang": module("m", newer)},
			files:  []string{"files/b.yang", "files/a.yang"},
			want:   []string{"m"}, nodes: []string{"new", "m"},
		},
		"file name with a wrong revision": {
			models: map[string]string{"files/m@2025-01-01.yang": module("m", old), "files/m@2019-01-01.yang": module("m", newer)},
			files:  []string{"files"},
			want:   []string{"m"}, nodes: []string{"new", "m"},
		},
		"newest revision excluded": {
			models: map[string]string{"files/a.yang": module("m", old), "files/b.yang": module("m", newer)},
			files:  []string{"files"}, excludes: []string{`b\.yang`},
			want: []string{"m"}, nodes: []string{"old", "m"},
		},
		"newer revision in a directory": {
			models: map[string]string{
				"files/a.yang": module("m", old), "dir/m.yang": module("m", newer),
				"files/n.yang": module("n", `import m { prefix m; } augment "/m:m" { leaf b { type string; } }`),
			},
			files: []string{"files"}, dirs: []string{"dir"},
			want: []string{"m", "n"}, nodes: []string{"old", "m"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for file, text := range tt.models {
				if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(file)), 0o755); err != nil {
					t.Fatal(err)
				}
				write(t, dir, file, text)
			}
			// relative paths, so that excludes cannot match the temporary directory
			t.Chdir(dir)
			sc, err := NewSchema(context.Background(), &config.SchemaConfig{
				Files: tt.files, Directories: tt.dirs, Excludes: tt.excludes,
			})
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("NewSchema() error = %v, want %q", err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			root, err := sc.Elem(nil, false)
			if err != nil {
				t.Fatal(err)
			}
			if got := root.GetContainer().GetChildren(); !slices.Equal(got, tt.want) {
				t.Errorf("modules = %q, want %q", got, tt.want)
			}
			if tt.nodes == nil || t.Failed() {
				return
			}
			var nodes []string
			for n := range sc.modules[0].DataChildren() {
				nodes = append(nodes, n.Name())
			}
			slices.Sort(nodes)
			slices.Sort(tt.nodes)
			if !slices.Equal(nodes, tt.nodes) {
				t.Errorf("nodes = %q, want %q", nodes, tt.nodes)
			}
		})
	}
}

// An import of a revision that is not there uses the newest one, with a warning.
func TestNewSchema_ImportOfMissingRevision(t *testing.T) {
	dir, libs := t.TempDir(), t.TempDir()
	write(t, dir, "m.yang", module("m", `import lib { prefix l; revision-date 2022-01-01; } leaf typed { type l:t; }`))
	write(t, libs, "a.yang", module("lib", `revision 2020-01-01; typedef t { type string; }`))
	write(t, libs, "b.yang", module("lib", `revision 2024-01-01; typedef t { type boolean; }`))
	var lines []string
	log := logr.New(funcr.New(func(_, args string) { lines = append(lines, args) }, funcr.Options{}).GetSink())
	ctx := logger.IntoContext(context.Background(), log)
	sc, err := NewSchema(ctx, &config.SchemaConfig{
		Files: []string{filepath.Join(dir, "m.yang")}, Directories: []string{libs},
	})
	if err != nil {
		t.Fatal(err)
	}
	e, err := sc.Elem(&sdcpb.Path{Elem: []*sdcpb.PathElem{{Name: "typed"}}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := e.GetField().GetType().GetType(); got != "boolean" {
		t.Errorf("type = %q, want boolean of the newest revision", got)
	}
	if got := linesWith(lines, "warnings"); len(got) != 1 {
		t.Errorf("log = %q, want one line for the warning", lines)
	}
}

func TestNewSchema_LinkToDirectory(t *testing.T) {
	dir, link := t.TempDir(), filepath.Join(t.TempDir(), "link")
	write(t, dir, "m.yang", module("m", ""))
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	sc, err := NewSchema(context.Background(), &config.SchemaConfig{Files: []string{link}})
	if err != nil {
		t.Fatal(err)
	}
	if len(sc.modules) != 1 {
		t.Errorf("got %d modules, want 1", len(sc.modules))
	}
}

// The same file can be configured by several paths. It is excluded only if all
// of them are, because the user lists it by the other one.
func TestNewSchema_ExcludeOnePathOfAFile(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "m.yang", module("m", ""))
	t.Chdir(dir)
	sc, err := NewSchema(context.Background(), &config.SchemaConfig{
		Files:       []string{"m.yang", filepath.Join(dir, "m.yang")},
		Directories: []string{dir},
		Excludes:    []string{"^/"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(sc.modules) != 1 {
		t.Errorf("got %d modules, want 1", len(sc.modules))
	}
}
