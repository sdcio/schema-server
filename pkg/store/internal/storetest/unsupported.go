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

package storetest

import (
	"context"
	"fmt"
	"strings"
	"testing"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"

	"github.com/sdcio/schema-server/pkg/store"
)

var unsupportedModules = map[string]string{
	"m.yang": `module m { yang-version 1.1; namespace "urn:m"; prefix m;
		container c {
			leaf kept { type uint8; }
			leaf gone { type uint8 { range "1..5"; } default 3; }
			leaf gone-ref { type leafref { path "../gone"; } }
			leaf-list gone-list { type string; default "a"; }
			leaf gone-mandatory { type string; mandatory true; }
			container gone-tree { container inner { leaf below { type string; } } }
			list entries {
				key "one two";
				leaf one { type string; }
				leaf two { type string; }
			}
			choice kind {
				mandatory true;
				case explicit { leaf case-kept { type string; } leaf case-gone { type string; } }
				leaf short-gone { type string; }
				case all-gone { container case-tree { leaf below { type string; } } }
			}
			choice choice-gone { mandatory true; leaf choice-leaf { type string; } }
			choice empty { mandatory true; case only { leaf only-gone { type string; } } }
			leaf ref { type leafref { path "../gone"; } }
			leaf chain { type leafref { path "../gone-ref"; } }
			leaf in-union { type union { type leafref { path "../gone"; } type boolean; } }
			leaf referred { type string; }
			leaf ref-kept { type leafref { path "../referred"; } }
			leaf ref-gone { type leafref { path "../referred"; } }
			container state { config false; leaf ref-state { type leafref { path "../../referred"; } } }
			leaf both { type string; }
		}
		container top-gone { leaf below { type string; } }
		container shared { leaf in-m { type string; } }
	}`,
	// both and shared are also here, and those in m are not supported
	"n.yang": `module n { yang-version 1.1; namespace "urn:n"; prefix n; import m { prefix m; }
		augment "/m:c" { container both { leaf in-n { type string; } } }
		container shared { leaf in-n { type string; } }
	}`,
	"d.yang": `module d { yang-version 1.1; namespace "urn:d"; prefix d; import m { prefix m; } ` + notSupported(
		"c/gone", "c/gone-ref", "c/gone-list", "c/gone-mandatory", "c/gone-tree", "c/entries/two",
		"c/kind/explicit/case-gone", "c/kind/short-gone/short-gone", "c/kind/all-gone", "c/choice-gone",
		"c/empty/only/only-gone", "c/ref-gone", "c/both", "top-gone", "shared",
	) + `}`,
}

func notSupported(paths ...string) string {
	var text strings.Builder
	for _, p := range paths {
		fmt.Fprintf(&text, "deviation \"/m:%s\" { deviate not-supported; }\n", strings.ReplaceAll(p, "/", "/m:"))
	}
	return text.String()
}

func testUnsupported(t *testing.T, newStore NewStore) {
	s := newStore(t)
	CreateUnsupported(t, s)
	RunUnsupported(t, s)
}

// CreateUnsupported creates the schema for RunUnsupported.
func CreateUnsupported(t *testing.T, s store.Store) {
	t.Helper()
	if err := Create(s, WriteModules(t, unsupportedModules)); err != nil {
		t.Fatal(err)
	}
}

// RunUnsupported checks what clients see of nodes that a deviation marks as not
// supported.
func RunUnsupported(t *testing.T, s store.Store) {
	checkNames(t, "children of m", mustGet(t, s, "m").GetContainer().GetChildren(), "c")
	c := mustGet(t, s, "c").GetContainer()
	checkNames(t, "children", c.GetChildren(), "both", "entries", "state")
	checkNames(t, "fields", names(c.GetFields()),
		"case-kept", "chain", "in-union", "kept", "ref", "ref-kept", "referred")
	if got := c.GetLeaflists(); len(got) != 0 {
		t.Errorf("leaf-lists = %v, want none", got)
	}
	checkNames(t, "children with defaults", c.GetChildsWithDefaults())
	checkNames(t, "keys", names(mustGet(t, s, "c/entries").GetContainer().GetKeys()), "one")
	checkChoices(t, s, "c", map[string]map[string][]string{
		"kind":  {"explicit": {"case-kept"}},
		"empty": {"only": nil},
	})
	// nobody could satisfy a choice without nodes
	var mandatory []string
	for _, m := range c.GetMandatoryChildren() {
		mandatory = append(mandatory, m.GetName())
	}
	checkNames(t, "mandatory children", mandatory, "kind")

	// the supported node wins, although the other one is in the module of the parent
	checkModuleName(t, s, "c/both", "n")
	mustGet(t, s, "c/both/in-n")
	checkModuleName(t, s, "shared", "n")
	mustGet(t, s, "shared/in-n")

	for _, path := range []string{
		"c/gone", "c/gone-ref", "c/gone-list", "c/gone-mandatory", "c/gone-tree", "c/entries/two",
		"c/case-gone", "c/short-gone", "c/case-tree", "c/choice-leaf", "c/only-gone",
		"top-gone", "m:top-gone", "m:shared",
		// below one that is not supported
		"c/gone-tree/inner", "c/gone-tree/inner/below", "c/case-tree/below", "top-gone/below", "shared/in-m",
		"c/gone-tree/unknown",
	} {
		checkUnsupported(t, s, path)
	}
	for _, path := range []string{
		"unknown", "c/unknown", "c/kept/unknown", "c/both/unknown", "gone", "n:top-gone",
		// choices are no data nodes
		"c/choice-gone",
	} {
		_, err := Get(s, path)
		if err == nil || strings.Contains(err.Error(), "does not support") || status.Code(err) == codes.InvalidArgument {
			t.Errorf("GetSchema(%q) error = %v, want that of an unknown path", path, err)
		}
	}

	const gone = `{type: "uint8" type_name: "uint8" range: {min: {value: 1} max: {value: 5}}}`
	const ref = `type: "leafref" type_name: "leafref" leafref: "../gone" leafref_target_type: ` + gone
	checkTypes(t, s, map[string]string{
		"c/ref":   ref,
		"c/chain": `type: "leafref" type_name: "leafref" leafref: "../gone-ref" leafref_target_type: {` + ref + `}`,
		"c/in-union": `type: "union" type_name: "union" union_types: {` + ref + `}
			union_types: {type: "boolean" type_name: "boolean"}`,
	})
	checkNames(t, "references", mustGet(t, s, "c/referred").GetField().GetReference(), "m/c/ref-kept", "m/c/state/ref-state")
}

func checkModuleName(t *testing.T, s store.Store, path, want string) {
	t.Helper()
	if got := mustGet(t, s, path).GetContainer().GetModuleName(); got != want {
		t.Errorf("module of %s = %q, want %q", path, got, want)
	}
}

func checkUnsupported(t *testing.T, s store.Store, path string) {
	t.Helper()
	_, err := Get(s, path)
	checkUnsupportedError(t, "GetSchema("+path+")", err)
}

func checkUnsupportedError(t *testing.T, call string, err error) {
	t.Helper()
	switch {
	case err == nil:
		t.Errorf("%s succeeded, want an error", call)
	case !strings.Contains(err.Error(), "the device does not support") || status.Code(err) != codes.InvalidArgument:
		t.Errorf("%s error = %v, want one that says that the device does not support it", call, err)
	case strings.Contains(err.Error(), "not found"):
		// config-server takes that for an unknown datastore
		t.Errorf("%s error = %v, must not have the text \"not found\"", call, err)
	}
}

func checkTypes(t *testing.T, s store.Store, want map[string]string) {
	t.Helper()
	for path, want := range want {
		wantType := &sdcpb.SchemaLeafType{}
		unmarshalText(t, want, wantType)
		if got := mustGet(t, s, path).GetField().GetType(); !proto.Equal(got, wantType) {
			t.Errorf("type of %s\ngot  %v\nwant %v", path, got, wantType)
		}
	}
}

func unmarshalText(t *testing.T, text string, m proto.Message) {
	t.Helper()
	if err := prototext.Unmarshal([]byte(text), m); err != nil {
		t.Fatal(err)
	}
}

// testUnsupportedChanges checks that nothing of an old schema is left.
func testUnsupportedChanges(t *testing.T, newStore NewStore) {
	s := newStore(t)
	ctx := context.Background()
	CreateUnsupported(t, s)
	checkUnsupported(t, s, "top-gone")
	if _, err := s.DeleteSchema(ctx, &sdcpb.DeleteSchemaRequest{Schema: Schema()}); err != nil {
		t.Fatal(err)
	}
	if err := Create(s, WriteModules(t, map[string]string{"n.yang": `module n { yang-version 1.1; namespace "urn:n"; prefix n; }`})); err != nil {
		t.Fatal(err)
	}
	if _, err := Get(s, "top-gone"); err == nil || strings.Contains(err.Error(), "does not support") {
		t.Errorf("GetSchema() after the schema changed: error = %v, want that of an unknown path", err)
	}
}

// testMissingTargets has leafrefs whose target does not exist.
func testMissingTargets(t *testing.T, newStore NewStore) {
	dir := WriteModules(t, map[string]string{
		"m.yang": `module m { yang-version 1.1; namespace "urn:m"; prefix m;
			import excluded { prefix e; }
			typedef missing { type leafref { path "/m:nowhere"; } }
			typedef inner { type union { type missing; type leafref { path "/m:c/m:target"; } type uint8; } }
			container c {
				leaf target { type boolean; }
				leaf ref { type leafref { path "../nowhere"; } }
				leaf-list refs { type leafref { path "../nowhere"; } }
				leaf by-typedef { type missing; }
				leaf chain { type leafref { path "../ref"; } }
				leaf in-union { type union { type inner; type boolean; } }
				leaf excluded { type leafref { path "/e:there"; } }
			}
		}`,
		"excluded.yang": `module excluded { yang-version 1.1; namespace "urn:excluded"; prefix e; leaf there { type uint8; } }`,
	})
	s := newStore(t)
	_, err := s.CreateSchema(context.Background(), &sdcpb.CreateSchemaRequest{
		Schema: Schema(), File: []string{dir}, Exclude: []string{"excluded"},
	})
	if err != nil {
		t.Fatal(err)
	}
	const (
		str     = ` leafref_target_type: {type: "string" type_name: "string"} `
		ref     = `type: "leafref" type_name: "leafref" leafref: "../nowhere"` + str
		missing = `type: "leafref" type_name: "missing" leafref: "/m:nowhere"` + str
	)
	checkTypes(t, s, map[string]string{
		"c/ref":        ref,
		"c/by-typedef": missing,
		"c/chain":      `type: "leafref" type_name: "leafref" leafref: "../ref" leafref_target_type: {` + ref + `}`,
		"c/excluded":   `type: "leafref" type_name: "leafref" leafref: "/e:there"` + str,
		"c/in-union": `type: "union" type_name: "union"
			union_types: {type: "union" type_name: "inner"
				union_types: {` + missing + `}
				union_types: {type: "leafref" type_name: "leafref" leafref: "/m:c/m:target"
					leafref_target_type: {type: "boolean" type_name: "boolean"}}
				union_types: {type: "uint8" type_name: "uint8" range: {min: {} max: {value: 255}}}}
			union_types: {type: "boolean" type_name: "boolean"}`,
	})
	want := &sdcpb.SchemaLeafType{}
	unmarshalText(t, ref, want)
	if got := mustGet(t, s, "c/refs").GetLeaflist().GetType(); !proto.Equal(got, want) {
		t.Errorf("type of c/refs = %v, want %v", got, want)
	}
}
