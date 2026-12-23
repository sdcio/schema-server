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

package storetest

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"

	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/store"
	"github.com/sdcio/schema-server/pkg/yangschema"
)

// CompileYangGo is the CompileFunc of the new compiler, which only tests use
// until ticket 11.
func CompileYangGo(ctx context.Context, cfg *config.SchemaConfig) (store.CompiledSchema, error) {
	sc, err := yangschema.Compile(ctx, cfg)
	if err != nil {
		// not sc, a nil *Schema would be a non-nil interface
		return nil, err
	}
	return sc, nil
}

// NewStore returns an empty store that is closed when the test ends.
type NewStore func(t *testing.T) store.Store

// RunYangGo has the tests that only stores with the new compiler pass.
func RunYangGo(t *testing.T, newStore NewStore) {
	t.Run("small module", func(t *testing.T) { RunSmallModule(t, newStore) })
	t.Run("prefix", func(t *testing.T) { testPrefix(t, newStore) })
	t.Run("configured files", func(t *testing.T) { testConfiguredFiles(t, newStore) })
	t.Run("modules", func(t *testing.T) { testModules(t, newStore) })
	t.Run("types", func(t *testing.T) { RunTypes(t, newStore) })
	t.Run("value rules", func(t *testing.T) { testValueRules(t, newStore) })
	t.Run("leaf-lists", func(t *testing.T) { testLeafLists(t, newStore) })
	t.Run("tree", func(t *testing.T) { testTree(t, newStore) })
	t.Run("unsupported nodes", func(t *testing.T) { testUnsupported(t, newStore) })
	t.Run("unsupported nodes of a replaced schema", func(t *testing.T) { testUnsupportedChanges(t, newStore) })
	t.Run("leafrefs without a target", func(t *testing.T) { testMissingTargets(t, newStore) })
}

const smallModule = `module small {
    yang-version 1.1;
    namespace "urn:small";
    prefix "s";
    description "A small module
                 with a list";

    container servers {
        presence "Servers are enabled";
        description "All servers,
                     of any kind";
        list server {
            key "name area";
            min-elements 1;
            max-elements 8;
            ordered-by user;
            description "One server";
            leaf area { type string; }
            leaf name { type string; description "Its name"; }
            leaf enabled { type boolean; default "true"; }
            leaf owner { type string; mandatory true; }
            container state {
                config false;
                leaf up { type boolean; }
            }
        }
        list note {
            config false;
            leaf text { type string; }
        }
    }
}`

// RunSmallModule compares every node of a small module with the whole message
// that is expected. Both compilers pass it, so these are the messages of today.
func RunSmallModule(t *testing.T, newStore NewStore) {
	s := newStore(t)
	dir := WriteModules(t, map[string]string{"small.yang": smallModule})
	if err := Create(s, dir); err != nil {
		t.Fatal(err)
	}

	const (
		common   = `namespace: "urn:small" prefix: "s" module_name: "small" `
		str      = `type: {type: "string" type_name: "string"} `
		boolean  = `type: {type: "boolean" type_name: "boolean"} `
		area     = `name: "area" ` + common + str
		name     = `name: "name" description: "Its name" ` + common + str
		enabled  = `name: "enabled" default: "true" ` + common + boolean
		owner    = `name: "owner" is_mandatory: true ` + common + str
		up       = `name: "up" is_state: true ` + common + boolean
		text     = `name: "text" is_state: true ` + common + str
		noLimits = `max_elements: 18446744073709551615 `
	)
	for path, want := range map[string]string{
		"":      `container: {name: "__root__" children: "small"}`,
		"small": `container: {name: "small" description: "A small module\nwith a list" children: "servers" ` + common + `}`,
		"servers": `container: {name: "servers" description: "All servers,\nof any kind" is_presence: true
			children: "note" children: "server" ` + common + `}`,
		// the keys are in the order of the key statement
		"servers/server": `container: {name: "server" description: "One server"
			min_elements: 1 max_elements: 8 is_user_ordered: true
			keys: {` + name + `} keys: {` + area + `}
			fields: {` + enabled + `} fields: {` + owner + `}
			children: "state" childs_with_defaults: "enabled" mandatory_children: {name: "owner"} ` + common + `}`,
		"servers/server/area":     `field: {` + area + `}`,
		"servers/server/name":     `field: {` + name + `}`,
		"servers/server/enabled":  `field: {` + enabled + `}`,
		"servers/server/owner":    `field: {` + owner + `}`,
		"servers/server/state":    `container: {name: "state" is_state: true fields: {` + up + `} ` + common + `}`,
		"servers/server/state/up": `field: {` + up + `}`,
		"servers/note":            `container: {name: "note" is_state: true fields: {` + text + `} ` + noLimits + common + `}`,
		"servers/note/text":       `field: {` + text + `}`,
	} {
		t.Run(path, func(t *testing.T) {
			wantElem := &sdcpb.SchemaElem{}
			if err := prototext.Unmarshal([]byte(want), wantElem); err != nil {
				t.Fatal(err)
			}
			got, err := Get(s, path)
			if err != nil {
				t.Fatal(err)
			}
			// goyang returns the fields in a random order
			slices.SortFunc(got.GetContainer().GetFields(), func(a, b *sdcpb.LeafSchema) int {
				return strings.Compare(a.GetName(), b.GetName())
			})
			if !proto.Equal(got, wantElem) {
				t.Errorf("got  %v\nwant %v", got, wantElem)
			}
		})
	}
	for _, path := range []string{"server", "servers/unknown", "servers/server/name/unknown", "unknown:servers"} {
		if got, err := Get(s, path); err == nil {
			t.Errorf("GetSchema(%q) = %v, want an error", path, got)
		}
	}
}

// testPrefix has only the new compiler because goyang wants the YANG prefix in
// the memory store and the persistent store wants the name of the module.
func testPrefix(t *testing.T, newStore NewStore) {
	s := newStore(t)
	if err := Create(s, WriteModules(t, map[string]string{"small.yang": smallModule})); err != nil {
		t.Fatal(err)
	}
	got, err := Get(s, "small:servers/server/name")
	if err != nil {
		t.Fatal(err)
	}
	if got.GetField().GetName() != "name" {
		t.Errorf("got %v", got)
	}
}

// The compiler searches its file system for submodules, so this shows that it
// sees the configured files and nothing else.
func testConfiguredFiles(t *testing.T, newStore NewStore) {
	dir := WriteModules(t, map[string]string{
		"main.yang": `module main {
			yang-version 1.1; namespace "urn:main"; prefix m;
			include sub;
		}`,
		"below/sub.yang": `submodule sub {
			yang-version 1.1;
			belongs-to main { prefix m; }
			container inner { leaf a { type string; } }
		}`,
	})
	s := newStore(t)
	if err := Create(s, dir); err != nil {
		t.Fatal(err)
	}
	got, err := Get(s, "inner/a")
	if err != nil {
		t.Fatal(err)
	}
	if got.GetField().GetModuleName() != "main" {
		t.Errorf("got %v, want a leaf of the module main", got)
	}

	s = newStore(t)
	file := filepath.Join(dir, "main.yang")
	err = Create(s, file)
	if err == nil {
		t.Fatal("CreateSchema() found a submodule that is not configured")
	}
	if want := file + ":3:"; !strings.Contains(err.Error(), want) {
		t.Errorf("error %q does not have the place %q", err, want)
	}
	if s.HasSchema(store.SchemaKey{Name: "test", Vendor: "sdcio", Version: "1.0"}) {
		t.Error("HasSchema() is true after a failed CreateSchema()")
	}
}

// WriteModules writes files to a new directory and returns it.
func WriteModules(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// Create creates the schema that Schema refers to from files and directories.
func Create(s store.Store, files ...string) error {
	_, err := s.CreateSchema(context.Background(), &sdcpb.CreateSchemaRequest{Schema: Schema(), File: files})
	return err
}

// Get returns the node at a path such as "a/b", with its description.
func Get(s store.Store, path string) (*sdcpb.SchemaElem, error) {
	rsp, err := s.GetSchema(context.Background(), &sdcpb.GetSchemaRequest{
		Schema: Schema(), Path: toPath(path), WithDescription: true,
	})
	return rsp.GetSchema(), err
}
