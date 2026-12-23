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
	"path/filepath"
	"slices"
	"strings"
	"testing"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"

	"github.com/sdcio/schema-server/pkg/store"
	"github.com/sdcio/schema-server/pkg/utils"
)

var pathModules = map[string]string{
	"m.yang": `module m { yang-version 1.1; namespace "urn:m"; prefix mp;
		container c {
			list l {
				key "name area";
				leaf area { type string; }
				leaf name { type string; }
				leaf v { type string; }
				leaf-list tags { type string; }
				choice kind {
					case one {
						leaf in-case { type string; }
						container box { leaf deep { type string; } list inner { key id; leaf id { type string; } leaf x { type string; } } }
					}
					leaf short { type string; }
				}
				container st { config false; leaf up { type string; } leaf-list ups { type string; } }
			}
			list keyless { config false; leaf t { type string; } }
			anydata any;
		}
		leaf top { type string; }
	}`,
	"n.yang": `module n { yang-version 1.1; namespace "urn:n"; prefix np; import m { prefix m; }
		augment "/m:c" { leaf added { type string; } }
		augment "/m:c/m:l/m:kind" { case two { leaf in-n { type string; } } }
		container other { leaf o { type string; } }
	}`,
}

// The two kinds of stores have their own path functions, which differ in some
// cases. A test then has the result of the persistent one apart.
type pathTest struct {
	in   string
	want string
	// persistent is the result of the persistent store if it is not want
	persistent *string
}

func (tt pathTest) result(persistent bool) string {
	if persistent && tt.persistent != nil {
		return *tt.persistent
	}
	return tt.want
}

const failed = "error"

// RunPaths checks the functions for paths and lists of nodes. Both compilers pass
// it. The names in a list, the nodes and the paths are separated by a space.
func RunPaths(t *testing.T, newStore NewStore, persistent bool) {
	s := newStoreWith(t, newStore, pathModules)
	t.Run("ToPath", func(t *testing.T) {
		runPathTests(t, persistent, func(in string) string { return callToPath(s, in) }, []pathTest{
			{in: "", want: ""},
			{in: "top", want: "top"},
			{in: "c", want: "c"},
			{in: "c added", want: "c/added"},
			{in: "m:c added", want: "m:c/added"},
			{in: "n:other o", want: "n:other/o"},
			{in: "c l", want: "c/l"},
			// The memory store takes the values in the order of the names of the
			// keys, the persistent one in that of the key statement.
			{in: "c l 1 2", want: "c/l[area=1][name=2]", persistent: new("c/l[area=2][name=1]")},
			{in: "c l 1 2 v", want: "c/l[area=1][name=2]/v", persistent: new("c/l[area=2][name=1]/v")},
			{in: "c l 1 1 name", want: "c/l[area=1][name=1]/name"},
			{in: "c l 1 1 tags", want: "c/l[area=1][name=1]/tags"},
			{in: "c l 1 1 tags red", want: "c/l[area=1][name=1]/tags[tags=red]"},
			{in: "c l 1 1 st up", want: "c/l[area=1][name=1]/st/up"},
			{in: "c l 1 1 in-case", want: "c/l[area=1][name=1]/in-case"},
			{in: "c l 1 1 short", want: "c/l[area=1][name=1]/short"},
			{in: "c l 1 1 in-n", want: "c/l[area=1][name=1]/in-n"},
			{in: "c l 1 1 box inner 7 x", want: "c/l[area=1][name=1]/box/inner[id=7]/x"},
			{in: "c keyless t", want: "c/keyless/t"},
			{in: "unknown", want: failed},
			{in: "m:unknown", want: failed},
			{in: "n:c", want: failed},
			{in: "c unknown", want: failed},
			{in: "c l 1 1 unknown", want: failed},
			{in: "c l 1 1 tags red blue", want: failed},
			{in: "top value", want: failed},
		})
	})
	t.Run("ExpandPath", func(t *testing.T) { testExpandPaths(t, s, persistent) })
	t.Run("GetSchemaElements", func(t *testing.T) {
		runPathTests(t, persistent, func(in string) string { return callElements(s, in) }, []pathTest{
			{in: "c", want: "c"},
			{in: "c/added", want: "c added"},
			{in: "c/any", want: "c any"},
			{in: "m:c/l/name", want: "c l name"},
			{in: "c/l/in-n", want: "c l in-n"},
			{in: "c/l/box/inner/id", want: "c l box inner id"},
			{in: "c/l/tags", want: "c l tags"},
			{in: "other/o", want: "other o"},
			// the root and the modules
			{in: "", want: "__root__", persistent: new("")},
			{in: "m", want: "", persistent: new("m")},
			{in: "m/c/added", want: "c added", persistent: new("m c added")},
			// The memory store returns what it finds.
			{in: "c/l/unknown/x", want: "c l", persistent: new(failed)},
			{in: "unknown", want: "", persistent: new(failed)},
		})
	})
	t.Run("GetSchemaDetails", func(t *testing.T) { testDetails(t, newStore(t), persistent) })
}

func testExpandPaths(t *testing.T, s store.Store, persistent bool) {
	const (
		list   = "c/l[area=*][name=*]/"
		config = list + "box/deep " + list + "box/inner[id=*]/x " + list + "in-case " + list + "in-n " + list + "short " + list + "tags " + list + "v"
		state  = list + "st/up " + list + "st/ups"
	)
	for dt, tests := range map[sdcpb.DataType][]pathTest{
		sdcpb.DataType_ALL: {
			{in: "c", want: "c/added c/keyless/t " + sorted(config, state)},
			{in: "c/l", want: sorted(config, state)},
			{in: "c/keyless", want: "c/keyless/t"},
			{in: "c/any", want: ""},
			{in: "m", want: "m/" + strings.ReplaceAll("c/added c/keyless/t "+sorted(config, state)+" top", " ", " m/")},
			{in: "n", want: "n/other/o"},
			{in: "", want: "m/" + strings.ReplaceAll("c/added c/keyless/t "+sorted(config, state)+" top", " ", " m/") + " n/other/o"},
			// Only the memory store keeps the values of keys and adds those that
			// are missing above the last node.
			{in: "c/l[area=1][name=2]/st", want: "c/l[area=1][name=2]/st/up c/l[area=1][name=2]/st/ups"},
			{in: "c/l[name=2]/st", want: "c/l[area=*][name=2]/st/up c/l[area=*][name=2]/st/ups",
				persistent: new("c/l[name=2]/st/up c/l[name=2]/st/ups")},
			{in: "c/l/v", want: list + "v", persistent: new("c/l/v")},
			// a path to a leaf-list is empty in the memory store
			{in: "c/l/tags", want: "", persistent: new("c/l/tags")},
			{in: "unknown", want: failed},
			{in: "c/unknown", want: failed},
		},
		sdcpb.DataType_CONFIG: {
			{in: "c", want: "c/added " + config},
			{in: "c/l/st", want: ""},
		},
		sdcpb.DataType_STATE: {
			{in: "c", want: "c/keyless/t " + state},
			{in: "c/l[area=1][name=2]", want: strings.ReplaceAll(state, "[area=*][name=*]", "[area=1][name=2]"), persistent: new(state)},
			// the memory store returns a leaf whatever it is
			{in: "top", want: "top", persistent: new("")},
		},
	} {
		t.Run(dt.String(), func(t *testing.T) {
			for _, xpath := range []bool{false, true} {
				runPathTests(t, persistent, func(in string) string { return sorted(callExpandPath(s, in, dt, xpath)) }, tests)
			}
		})
	}
}

func testDetails(t *testing.T, s store.Store, persistent bool) {
	dir := WriteModules(t, map[string]string{
		"files/a.yang":        `module a { yang-version 1.1; namespace "urn:a"; prefix a; import b { prefix b; } }`,
		"files/a-tools.yang":  `module a-tools { yang-version 1.1; namespace "urn:t"; prefix t; }`,
		"imports/b.yang":      `module b { yang-version 1.1; namespace "urn:b"; prefix b; }`,
		"imports/unused.yang": `module unused { yang-version 1.1; namespace "urn:u"; prefix u; }`,
	})
	ctx := context.Background()
	imports := filepath.Join(dir, "imports")
	_, err := s.CreateSchema(ctx, &sdcpb.CreateSchemaRequest{
		Schema: Schema(), File: []string{filepath.Join(dir, "files")}, Directory: []string{imports}, Exclude: []string{".*tools.*"},
	})
	if err != nil {
		t.Fatal(err)
	}
	details, err := s.GetSchemaDetails(ctx, &sdcpb.GetSchemaDetailsRequest{Schema: Schema()})
	if err != nil {
		t.Fatal(err)
	}
	// Reload uses the result, so nothing of the configuration may be missing.
	files := []string{filepath.Join(dir, "files", "a-tools.yang"), filepath.Join(dir, "files", "a.yang")}
	if got := details.GetFile(); !slices.Equal(got, files) {
		t.Errorf("files = %q, want %q", got, files)
	}
	if got := details.GetDirectory(); !slices.Equal(got, []string{imports}) {
		t.Errorf("directories = %q, want %q", got, imports)
	}
	var excludes []string
	if persistent {
		// the memory store does not return them
		excludes = []string{".*tools.*"}
	}
	if got := details.GetExclude(); !slices.Equal(got, excludes) {
		t.Errorf("excludes = %q, want %q", got, excludes)
	}
	if _, err := s.GetSchemaDetails(ctx, &sdcpb.GetSchemaDetailsRequest{Schema: &sdcpb.Schema{Name: "x", Vendor: "y", Version: "z"}}); err == nil {
		t.Error("GetSchemaDetails() of an unknown schema succeeded")
	}
}

// RunYangGoPaths has what is different with the new compiler. goyang chooses one
// of several modules at random, does not find nodes in inner choices, counts a
// choice as a node when it adds the keys above it, and leaves anydata out of paths.
func RunYangGoPaths(t *testing.T, newStore NewStore, persistent bool) {
	t.Run("same as goyang", func(t *testing.T) { RunPaths(t, newStore, persistent) })
	t.Run("names", func(t *testing.T) {
		s := newStoreWith(t, newStore, map[string]string{
			"m.yang": `module m { yang-version 1.1; namespace "urn:m"; prefix m;
				choice top { case one { container in-top { leaf a { type string; } } } }
				container shared { leaf in-m { type string; } }
				anydata any;
				container same { leaf same { type string; } leaf other { type string; } }
				list l {
					key k; leaf k { type string; }
					choice outer { case o { choice inner { case i { container box { leaf inner { type string; } } } } } }
				}
			}`,
			"a.yang": `module a { yang-version 1.1; namespace "urn:a"; prefix a; container shared { leaf in-a { type string; } } }`,
		})
		runPathTests(t, persistent, func(in string) string { return callToPath(s, in) }, []pathTest{
			{in: "in-top a", want: "in-top/a"},
			{in: "any", want: "any"},
			{in: "any below", want: failed},
			// the first module that has the whole path
			{in: "shared in-m", want: "shared/in-m"},
			{in: "shared in-a", want: "shared/in-a"},
			{in: "m:shared in-m", want: "m:shared/in-m"},
			{in: "m:shared in-a", want: failed},
			{in: "same same", want: "same/same"},
			{in: "same other", want: "same/other"},
			{in: "l 1 box inner", want: "l[k=1]/box/inner"},
			// choices are no data nodes
			{in: "top in-top a", want: failed},
			{in: "l 1 outer", want: failed},
		})
		runPathTests(t, persistent, func(in string) string { return callElements(s, in) }, []pathTest{
			{in: "in-top/a", want: "in-top a"},
			{in: "shared/in-m", want: "shared in-m"},
			{in: "l/box/inner", want: "l box inner"},
		})
		runPathTests(t, persistent, func(in string) string { return callExpandPath(s, in, sdcpb.DataType_ALL, true) }, []pathTest{
			{in: "in-top", want: "in-top/a"},
			{in: "shared", want: "shared/in-a"},
			{in: "m:shared", want: "m:shared/in-m"},
			{in: "l/box", want: "l[k=*]/box/inner", persistent: new("l/box/inner")},
		})
	})
	t.Run("unsupported nodes", func(t *testing.T) { testUnsupportedPaths(t, newStore, persistent) })
	t.Run("order", func(t *testing.T) {
		first := callExpandPath(newStoreWith(t, newStore, pathModules), "", sdcpb.DataType_ALL, false)
		for range 5 {
			if got := callExpandPath(newStoreWith(t, newStore, pathModules), "", sdcpb.DataType_ALL, false); got != first {
				t.Fatalf("ExpandPath() = %q, before %q", got, first)
			}
		}
	})
}

func testUnsupportedPaths(t *testing.T, newStore NewStore, persistent bool) {
	s := newStore(t)
	CreateUnsupported(t, s)
	const want = "c/both/in-n c/case-kept c/chain c/in-union c/kept c/ref c/ref-kept c/referred c/state/ref-state"
	if got := sorted(callExpandPath(s, "c", sdcpb.DataType_ALL, false)); got != want {
		t.Errorf("ExpandPath() = %q, want %q", got, want)
	}
	// a key that is not supported takes no value
	if got := callToPath(s, "c entries 1 one"); got != "c/entries[one=1]/one" {
		t.Errorf("ToPath() = %q", got)
	}
	ctx := context.Background()
	for _, path := range []string{"c/gone", "c/gone-tree/inner/below", "m:top-gone", "shared/in-m"} {
		_, err := s.ToPath(ctx, &sdcpb.ToPathRequest{Schema: Schema(), PathElement: strings.Split(path, "/")})
		checkUnsupportedError(t, "ToPath("+path+")", err)
		_, err = s.ExpandPath(ctx, &sdcpb.ExpandPathRequest{Schema: Schema(), Path: toPath(path)})
		checkUnsupportedError(t, "ExpandPath("+path+")", err)
		if persistent {
			_, err = s.GetSchemaElements(ctx, &sdcpb.GetSchemaRequest{Schema: Schema(), Path: toPath(path)})
			checkUnsupportedError(t, "GetSchemaElements("+path+")", err)
		}
	}
	if got := callElements(s, "c/gone-tree/inner"); !persistent && got != "c" {
		t.Errorf("GetSchemaElements() = %q, want the nodes above the unsupported one", got)
	}
}

func runPathTests(t *testing.T, persistent bool, call func(string) string, tests []pathTest) {
	t.Helper()
	for _, tt := range tests {
		if got, want := call(tt.in), tt.result(persistent); got != want {
			t.Errorf("%q: got %q, want %q", tt.in, got, want)
		}
	}
}

func callToPath(s store.Store, in string) string {
	rsp, err := s.ToPath(context.Background(), &sdcpb.ToPathRequest{Schema: Schema(), PathElement: strings.Fields(in)})
	if err != nil {
		return failed
	}
	return utils.ToXPath(rsp.GetPath(), false)
}

func callExpandPath(s store.Store, in string, dt sdcpb.DataType, xpath bool) string {
	p, err := utils.ParsePath(in)
	if err != nil {
		return err.Error()
	}
	rsp, err := s.ExpandPath(context.Background(), &sdcpb.ExpandPathRequest{Schema: Schema(), Path: p, DataType: dt, Xpath: xpath})
	if err != nil {
		return failed
	}
	paths := rsp.GetXpath()
	for _, p := range rsp.GetPath() {
		paths = append(paths, utils.ToXPath(p, false))
	}
	return strings.Join(paths, " ")
}

func callElements(s store.Store, in string) string {
	ch, err := s.GetSchemaElements(context.Background(), &sdcpb.GetSchemaRequest{Schema: Schema(), Path: toPath(in)})
	if err != nil {
		return failed
	}
	var names []string
	for e := range ch {
		names = append(names, e.GetContainer().GetName()+e.GetField().GetName()+e.GetLeaflist().GetName())
	}
	return strings.Join(names, " ")
}

func sorted(paths ...string) string {
	fields := strings.Fields(strings.Join(paths, " "))
	slices.Sort(fields)
	return strings.Join(fields, " ")
}
