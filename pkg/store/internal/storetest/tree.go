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
	"maps"
	"slices"
	"testing"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"

	"github.com/sdcio/schema-server/pkg/store"
)

// testTree has the rules for names, choices and the shape of the tree.
func testTree(t *testing.T, newStore NewStore) {
	t.Run("grouping", func(t *testing.T) { testGrouping(t, newStore) })
	t.Run("submodule", func(t *testing.T) { testSubmodule(t, newStore) })
	t.Run("choices", func(t *testing.T) { testChoices(t, newStore) })
	t.Run("mandatory", func(t *testing.T) { testMandatory(t, newStore) })
	t.Run("conditions", func(t *testing.T) { testConditions(t, newStore) })
	t.Run("anydata", func(t *testing.T) { testAnydata(t, newStore) })
	t.Run("operations", func(t *testing.T) { testOperations(t, newStore) })
	t.Run("equal names", func(t *testing.T) { testEqualNames(t, newStore) })
	t.Run("equal names in choices", func(t *testing.T) { testEqualNamesInChoices(t, newStore) })
}

func newStoreWith(t *testing.T, newStore NewStore, modules map[string]string) store.Store {
	t.Helper()
	s := newStore(t)
	if err := Create(s, WriteModules(t, modules)); err != nil {
		t.Fatal(err)
	}
	return s
}

func mustGet(t *testing.T, s store.Store, path string) *sdcpb.SchemaElem {
	t.Helper()
	e, err := Get(s, path)
	if err != nil {
		t.Fatalf("GetSchema(%q) failed: %v", path, err)
	}
	return e
}

func checkNames(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	got = slices.Sorted(slices.Values(got))
	if !slices.Equal(got, want) {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

// module has the fields that containers, leaves and leaf-lists have in common.
type module interface {
	GetNamespace() string
	GetPrefix() string
	GetModuleName() string
}

func checkModule(t *testing.T, what string, m module, name string) {
	t.Helper()
	got := [3]string{m.GetModuleName(), m.GetPrefix(), m.GetNamespace()}
	if want := [3]string{name, name + "-prefix", "urn:" + name}; got != want {
		t.Errorf("module, prefix and namespace of %s = %q, want %q", what, got, want)
	}
}

// RFC 7950 section 7.13: the nodes belong to the module that uses the grouping.
func testGrouping(t *testing.T, newStore NewStore) {
	s := newStoreWith(t, newStore, map[string]string{
		"groups.yang": `module groups { yang-version 1.1; namespace "urn:groups"; prefix groups-prefix;
			grouping server {
				list server {
					key "port address";
					leaf address { type string; }
					leaf port { type string; }
					leaf note { type string; }
				}
				anydata extra;
			}
		}`,
		"user.yang": `module user { yang-version 1.1; namespace "urn:user"; prefix user-prefix;
			import groups { prefix g; }
			container servers { uses g:server; }
		}`,
		"other.yang": `module other { yang-version 1.1; namespace "urn:other"; prefix other-prefix;
			import groups { prefix g; }
			import user { prefix u; }
			augment "/u:servers" { container more { uses g:server; } }
		}`,
	})
	for path, want := range map[string]string{"servers": "user", "servers/more": "other"} {
		list := mustGet(t, s, path+"/server").GetContainer()
		checkModule(t, path+"/server", list, want)
		var keys []string
		for _, l := range list.GetKeys() {
			keys = append(keys, l.GetName())
			checkModule(t, "key "+l.GetName(), l, want)
		}
		if !slices.Equal(keys, []string{"port", "address"}) {
			t.Errorf("keys of %s = %q, want the order of the key statement", path, keys)
		}
		checkModule(t, path+"/server/note", mustGet(t, s, path+"/server/note").GetField(), want)
		checkModule(t, path+"/extra", mustGet(t, s, path+"/extra").GetContainer(), want)
	}
	if e, err := Get(s, "server"); err == nil {
		t.Errorf("GetSchema() of a grouping = %v, want an error", e)
	}
}

func testSubmodule(t *testing.T, newStore NewStore) {
	s := newStoreWith(t, newStore, map[string]string{
		"main.yang": `module main { yang-version 1.1; namespace "urn:main"; prefix main-prefix;
			include sub;
			description "The module";
		}`,
		"sub.yang": `submodule sub { yang-version 1.1; belongs-to main { prefix other; }
			description "The submodule";
			container c { leaf a { type string; } }
		}`,
	})
	root := mustGet(t, s, "").GetContainer()
	checkNames(t, "modules", root.GetChildren(), "main")
	if got := mustGet(t, s, "main").GetContainer().GetDescription(); got != "The module" {
		t.Errorf("description = %q", got)
	}
	checkModule(t, "c", mustGet(t, s, "c").GetContainer(), "main")
	checkModule(t, "c/a", mustGet(t, s, "c/a").GetField(), "main")
}

// checkChoices compares the choices of a node with want, which has the elements
// of each case of each choice.
func checkChoices(t *testing.T, s store.Store, path string, want map[string]map[string][]string) {
	t.Helper()
	choices := mustGet(t, s, path).GetContainer().GetChoiceInfo().GetChoice()
	checkNames(t, "choices of "+path, slices.Collect(maps.Keys(choices)), slices.Sorted(maps.Keys(want))...)
	for name, cases := range want {
		got := choices[name].GetCase()
		checkNames(t, "cases of "+name, slices.Collect(maps.Keys(got)), slices.Sorted(maps.Keys(cases))...)
		for c, elements := range cases {
			checkNames(t, "elements of "+name+"/"+c, got[c].GetElements(), elements...)
		}
	}
}

func testChoices(t *testing.T, newStore NewStore) {
	s := newStoreWith(t, newStore, map[string]string{
		"m.yang": `module m { yang-version 1.1; namespace "urn:m"; prefix m;
			choice top { leaf top-a { type string; } leaf top-b { type string; } }
			container c {
				leaf plain { type string; }
				choice kind {
					case one {
						leaf one-a { type string; default "x"; }
						choice inner {
							leaf inner-a { type string; }
							case inner-case {
								container inner-b { leaf below { type string; } }
								choice deep { anydata deep-a; }
							}
						}
					}
					case empty;
					container short { leaf below { type string; } }
				}
			}
			container none;
		}`,
		"n.yang": `module n { yang-version 1.1; namespace "urn:n"; prefix n;
			import m { prefix m; }
			augment "/m:top" { leaf top-n { type string; } }
			augment "/m:c/m:kind" { container added { leaf below { type string; } } }
			augment "/m:c/m:kind/m:one" { leaf one-n { type string; } }
		}`,
	})
	checkChoices(t, s, "m", map[string]map[string][]string{
		"top": {"top-a": {"top-a"}, "top-b": {"top-b"}, "top-n": {"top-n"}},
	})
	// An inner choice is not listed, but its nodes are elements of the outer case.
	checkChoices(t, s, "c", map[string]map[string][]string{
		"kind": {
			"one":   {"deep-a", "inner-a", "inner-b", "one-a", "one-n"},
			"empty": nil,
			"short": {"short"},
			"added": {"added"},
		},
	})
	if info := mustGet(t, s, "none").GetContainer().GetChoiceInfo(); info != nil {
		t.Errorf("choices of a container without any = %v, want nil", info)
	}

	c := mustGet(t, s, "c").GetContainer()
	checkNames(t, "children", c.GetChildren(), "added", "deep-a", "inner-b", "short")
	checkNames(t, "fields", names(c.GetFields()), "inner-a", "one-a", "one-n", "plain")
	checkNames(t, "children with defaults", c.GetChildsWithDefaults(), "one-a")
	// the module is that of the parent, the leaf belongs to the other one
	if got := mustGet(t, s, "m:top-n").GetField().GetModuleName(); got != "n" {
		t.Errorf("module of top-n = %q, want n", got)
	}
	mustGet(t, s, "c/inner-b/below")
	for _, path := range []string{"top", "c/kind", "c/one", "c/kind/one/one-a", "c/inner"} {
		if e, err := Get(s, path); err == nil {
			t.Errorf("GetSchema(%q) = %v, want an error", path, e)
		}
	}
}

func testMandatory(t *testing.T, newStore NewStore) {
	s := newStoreWith(t, newStore, map[string]string{
		"m.yang": `module m { yang-version 1.1; namespace "urn:m"; prefix m;
			leaf top { type string; mandatory true; }
			container c {
				leaf a { type string; mandatory true; }
				leaf optional { type string; }
				leaf state { config false; type string; mandatory true; }
				anydata data { mandatory true; }
				anyxml xml { mandatory true; }
				choice kind {
					mandatory true;
					case one {
						leaf in-case { type string; mandatory true; }
						choice inner { mandatory true; leaf inner-a { type string; } }
					}
				}
				choice state-kind { config false; mandatory true; leaf state-a { type string; } }
				choice unusable { mandatory true; case nothing; }
				container below { leaf not-here { type string; mandatory true; } }
			}
		}`,
	})
	for path, want := range map[string][]string{
		"m": {"top"},
		// Those in a case are mandatory only if the case is used.
		"c": {"a", "data", "kind", "state (state)", "state-kind (state)", "xml"},
	} {
		var got []string
		for _, m := range mustGet(t, s, path).GetContainer().GetMandatoryChildren() {
			name := m.GetName()
			if m.GetIsState() {
				name += " (state)"
			}
			got = append(got, name)
		}
		checkNames(t, "mandatory children of "+path, got, want...)
	}
	if !mustGet(t, s, "c/in-case").GetField().GetIsMandatory() {
		t.Error("the mandatory leaf in a case is not mandatory")
	}
}

// checkElem compares a node with a whole message.
func checkElem(t *testing.T, s store.Store, path, want string) {
	t.Helper()
	wantElem := &sdcpb.SchemaElem{}
	if err := prototext.Unmarshal([]byte(want), wantElem); err != nil {
		t.Fatal(err)
	}
	if got := mustGet(t, s, path); !proto.Equal(got, wantElem) {
		t.Errorf("GetSchema(%q)\ngot  %v\nwant %v", path, got, wantElem)
	}
}

const conditionsModule = `module m { yang-version 1.1; namespace "urn:m"; prefix m;
	feature f; feature g;
	grouping limits {
		container limits { if-feature f; must "low"; }
	}
	container c {
		if-feature "f and
		            not g";
		must "a = 'x' or
b" {
			error-message "Not both";
			error-app-tag "both";
		}
		must "b";
		uses limits {
			if-feature g;
			refine limits { presence "Limits"; must "high" { error-message "Too low"; } }
		}
		leaf leaf { type string; if-feature f; must "../b" { error-message "No b"; } }
		list state {
			config false;
			container below { presence ""; }
		}
	}
}`

// Conditions are returned, but they hide nothing.
func testConditions(t *testing.T, newStore NewStore) {
	s := newStoreWith(t, newStore, map[string]string{"m.yang": conditionsModule})
	const (
		common = `namespace: "urn:m" prefix: "m" module_name: "m" `
		leaf   = `name: "leaf" type: {type: "string" type_name: "string"} if_feature: "f"
			must_statements: {statement: "../b" error: "No b"} ` + common
	)
	// the protobuf has no place for the error-app-tag
	checkElem(t, s, "c", `container: {name: "c" if_feature: "f and\nnot g"
		must_statements: {statement: "a = 'x' or b" error: "Not both"} must_statements: {statement: "b"}
		children: "limits" children: "state" fields: {`+leaf+`} `+common+`}`)
	checkElem(t, s, "c/leaf", `field: {`+leaf+`}`)
	checkElem(t, s, "c/limits", `container: {name: "limits" is_presence: true if_feature: "f" if_feature: "g"
		must_statements: {statement: "low"} must_statements: {statement: "high" error: "Too low"} `+common+`}`)
	checkElem(t, s, "c/state", `container: {name: "state" is_state: true max_elements: 18446744073709551615
		children: "below" `+common+`}`)
	checkElem(t, s, "c/state/below", `container: {name: "below" is_state: true is_presence: true `+common+`}`)
}

// The protobuf has no kind for anydata and anyxml, so they are containers
// without children, as before.
func testAnydata(t *testing.T, newStore NewStore) {
	s := newStoreWith(t, newStore, map[string]string{
		"m.yang": `module m { yang-version 1.1; namespace "urn:m"; prefix m;
			feature f;
			anydata data { if-feature f; must "x"; config false; mandatory true; description "Any data"; }
			container c { anyxml xml { description "Any XML"; } }
		}`,
	})
	const common = `namespace: "urn:m" prefix: "m" module_name: "m" `
	checkNames(t, "children of m", mustGet(t, s, "m").GetContainer().GetChildren(), "c", "data")
	checkNames(t, "children of c", mustGet(t, s, "c").GetContainer().GetChildren(), "xml")
	checkElem(t, s, "data", `container: {name: "data" description: "Any data" is_state: true
		if_feature: "f" must_statements: {statement: "x"} `+common+`}`)
	checkElem(t, s, "c/xml", `container: {name: "xml" description: "Any XML" `+common+`}`)
	if e, err := Get(s, "c/xml/below"); err == nil {
		t.Errorf("GetSchema() below anyxml = %v, want an error", e)
	}
}

func testOperations(t *testing.T, newStore NewStore) {
	s := newStoreWith(t, newStore, map[string]string{
		"m.yang": `module m { yang-version 1.1; namespace "urn:m"; prefix m;
			rpc reset { input { leaf now { type string; } } }
			notification failed { leaf reason { type string; } }
			container c {
				action clear { output { leaf done { type string; } } }
				notification changed { leaf by { type string; } }
				leaf a { type string; }
			}
		}`,
	})
	checkNames(t, "children of m", mustGet(t, s, "m").GetContainer().GetChildren(), "c")
	checkNames(t, "children of c", mustGet(t, s, "c").GetContainer().GetChildren())
	for _, path := range []string{"reset", "failed", "failed/reason", "c/clear", "c/changed", "c/changed/by"} {
		if e, err := Get(s, path); err == nil {
			t.Errorf("GetSchema(%q) = %v, want an error", path, e)
		}
	}
}

// equalNames has a container in m that three other modules extend with the same
// names. In the order of their names, the module of the parent is not the first.
var equalNames = map[string]string{
	"m.yang": `module m { yang-version 1.1; namespace "urn:m"; prefix m;
		container c {
			leaf in-all { type string; }
			leaf only-m { type string; }
		}
		container shared { leaf in-m { type string; } }
	}`,
	"a.yang": `module a { yang-version 1.1; namespace "urn:a"; prefix a;
		import m { prefix m; }
		augment "/m:c" {
			container in-all { leaf below { type string; } }
		}
		container shared { leaf in-a { type string; } }
	}`,
	"ietf-b.yang": `module ietf-b { yang-version 1.1; namespace "urn:ietf-b"; prefix b;
		import m { prefix m; }
		augment "/m:c" {
			leaf in-all { type string; mandatory true; }
			container in-two { leaf in-ietf { type string; } }
		}
		container shared { leaf in-ietf { type string; } }
	}`,
	"z.yang": `module z { yang-version 1.1; namespace "urn:z"; prefix z;
		import m { prefix m; }
		augment "/m:c" {
			leaf in-all { type string; default "z"; }
			container in-two { leaf in-z { type string; } }
		}
	}`,
}

func testEqualNames(t *testing.T, newStore NewStore) {
	s := newStoreWith(t, newStore, equalNames)

	// The module of the parent wins, and nothing of the others is left.
	c := mustGet(t, s, "c").GetContainer()
	checkNames(t, "fields", names(c.GetFields()), "in-all", "only-m")
	checkNames(t, "children", c.GetChildren(), "in-two")
	checkNames(t, "children with defaults", c.GetChildsWithDefaults())
	if got := c.GetMandatoryChildren(); len(got) != 0 {
		t.Errorf("mandatory children = %v, want none", got)
	}
	for _, l := range c.GetFields() {
		if l.GetModuleName() != "m" {
			t.Errorf("module of the field %s = %q, want m", l.GetName(), l.GetModuleName())
		}
	}
	if got := mustGet(t, s, "c/in-all").GetField().GetModuleName(); got != "m" {
		t.Errorf("module of c/in-all = %q, want m", got)
	}

	// Without it, ietf modules come last.
	two := mustGet(t, s, "c/in-two").GetContainer()
	if two.GetModuleName() != "z" {
		t.Errorf("module of c/in-two = %q, want z", two.GetModuleName())
	}
	checkNames(t, "fields of c/in-two", names(two.GetFields()), "in-z")
	for _, path := range []string{"c/in-all/below", "c/in-two/in-ietf"} {
		if e, err := Get(s, path); err == nil {
			t.Errorf("GetSchema(%q) = %v, want an error", path, e)
		}
	}

	// At the top level every node can be reached, a plain name finds the first.
	for path, want := range map[string]string{
		"shared": "a", "a:shared": "a", "m:shared": "m", "ietf-b:shared": "ietf-b",
	} {
		if got := mustGet(t, s, path).GetContainer().GetModuleName(); got != want {
			t.Errorf("module of %s = %q, want %q", path, got, want)
		}
	}
	mustGet(t, s, "shared/in-m")
	mustGet(t, s, "shared/in-ietf")
}

func testEqualNamesInChoices(t *testing.T, newStore NewStore) {
	s := newStoreWith(t, newStore, map[string]string{
		"m.yang": `module m { yang-version 1.1; namespace "urn:m"; prefix m;
			container c {
				choice kind {
					case one { leaf x { type string; } }
					case two { leaf y { type string; } }
				}
			}
		}`,
		"a.yang": `module a { yang-version 1.1; namespace "urn:a"; prefix a;
			import m { prefix m; }
			augment "/m:c/m:kind" {
				case one { leaf one-a { type string; } }
				case three { leaf x { type string; } leaf z { type string; } }
			}
			augment "/m:c" {
				choice kind { mandatory true; leaf kind-a { type string; } }
				choice hidden { mandatory true; case all { container y { } } }
			}
		}`,
	})
	// A node that is hidden is not an element, or its name would select two cases.
	checkChoices(t, s, "c", map[string]map[string][]string{
		"kind":   {"one": {"x"}, "two": {"y"}, "three": {"z"}},
		"hidden": {"all": nil},
	})
	c := mustGet(t, s, "c").GetContainer()
	checkNames(t, "fields", names(c.GetFields()), "kind-a", "one-a", "x", "y", "z")
	checkNames(t, "children", c.GetChildren())
	// Nobody could satisfy the choice whose only node is hidden.
	if got := c.GetMandatoryChildren(); len(got) != 0 {
		t.Errorf("mandatory children = %v, want none", got)
	}
	for _, path := range []string{"c/x", "c/y"} {
		if got := mustGet(t, s, path).GetField().GetModuleName(); got != "m" {
			t.Errorf("module of %s = %q, want m", path, got)
		}
	}
}
