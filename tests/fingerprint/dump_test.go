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

package main

import (
	"bytes"
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"

	"github.com/sdcio/schema-server/pkg/store/persiststore"
)

// testDir is where go test starts, before any test changes the directory.
var testDir, _ = os.Getwd()

func leaf(name string) *sdcpb.LeafSchema {
	return &sdcpb.LeafSchema{Name: name, Type: &sdcpb.SchemaLeafType{Type: "string"}}
}

func TestRenderIgnoresOrder(t *testing.T) {
	build := func(reverse bool) *sdcpb.SchemaElem {
		c := &sdcpb.ContainerSchema{
			Name:               "c",
			Children:           []string{"x", "y"},
			Keys:               []*sdcpb.LeafSchema{leaf("k1"), leaf("k2")},
			Fields:             []*sdcpb.LeafSchema{leaf("f1"), leaf("f2")},
			Leaflists:          []*sdcpb.LeafListSchema{{Name: "l1"}, {Name: "l2"}},
			ChildsWithDefaults: []string{"f1", "f2"},
			MandatoryChildren:  []*sdcpb.MandatoryChild{{Name: "f1"}, {Name: "f2", IsState: true}},
			ChoiceInfo: &sdcpb.ChoiceInfo{Choice: map[string]*sdcpb.ChoiceInfoChoice{
				"ch": {Case: map[string]*sdcpb.ChoiceCase{"ca": {Elements: []string{"x", "y"}}}},
			}},
		}
		if reverse {
			slices.Reverse(c.Children)
			slices.Reverse(c.Keys)
			slices.Reverse(c.Fields)
			slices.Reverse(c.Leaflists)
			slices.Reverse(c.ChildsWithDefaults)
			slices.Reverse(c.MandatoryChildren)
			slices.Reverse(c.ChoiceInfo.Choice["ch"].Case["ca"].Elements)
		}
		return &sdcpb.SchemaElem{Schema: &sdcpb.SchemaElem_Container{Container: c}}
	}
	want := []string{
		`kind: "container"`,
		`name: "c"`,
		`keys: ["k1","k2"]`,
		`fields: ["f1","f2"]`,
		`leaflists: ["l1","l2"]`,
		`children: ["x","y"]`,
		`mandatory_children: ["f1","f2 (state)"]`,
		`childs_with_defaults: ["f1","f2"]`,
		`choice_info.choice{ch}.case{ca}.elements: ["x","y"]`,
	}
	for _, reverse := range []bool{false, true} {
		if got := render(build(reverse)); !slices.Equal(got, want) {
			t.Errorf("reverse=%v:\ngot  %s\nwant %s", reverse, strings.Join(got, "\n     "), strings.Join(want, "\n     "))
		}
	}
}

func TestRenderLeaf(t *testing.T) {
	number := func(v uint64, negative bool) *sdcpb.Number { return &sdcpb.Number{Value: v, Negative: negative} }
	e := &sdcpb.SchemaElem{Schema: &sdcpb.SchemaElem_Field{Field: &sdcpb.LeafSchema{
		Name:        "l",
		Description: "a <b>\n\"c\"",
		IsMandatory: true,
		Reference:   []string{"z", "a"},
		Type: &sdcpb.SchemaLeafType{
			Type: "union",
			UnionTypes: []*sdcpb.SchemaLeafType{
				{Type: "int8", Range: []*sdcpb.SchemaMinMaxType{
					{Min: number(5, true), Max: number(0, false)},
					{Min: number(7, false), Max: number(7, false)},
				}},
				// The order of enum names is part of what the store returns.
				{Type: "enumeration", EnumNames: []string{"up", "down"}},
				{Type: "bits", Bits: []*sdcpb.Bit{{Name: "b0"}, {Name: "b1", Position: 1}}},
				{Type: "identityref", ModulePrefixMap: map[string]string{"dog": "m", "cat": "m"}},
				{Type: "string", Patterns: []*sdcpb.SchemaPattern{{Pattern: "a", Inverted: true}}},
			},
		},
	}}}
	want := []string{
		`kind: "field"`,
		`name: "l"`,
		`description: "a <b>\n\"c\""`,
		`type.type: "union"`,
		`type.union_types[0].type: "int8"`,
		`type.union_types[0].range: ["-5..0","7..7"]`,
		`type.union_types[1].type: "enumeration"`,
		`type.union_types[1].enum_names: ["up","down"]`,
		`type.union_types[2].type: "bits"`,
		`type.union_types[2].bits: ["b0=0","b1=1"]`,
		`type.union_types[3].type: "identityref"`,
		`type.union_types[3].module_prefix_map{cat}: "m"`,
		`type.union_types[3].module_prefix_map{dog}: "m"`,
		`type.union_types[4].type: "string"`,
		`type.union_types[4].patterns[0].pattern: "a"`,
		`type.union_types[4].patterns[0].inverted: true`,
		`is_mandatory: true`,
		`reference: ["a","z"]`,
	}
	if got := render(e); !slices.Equal(got, want) {
		t.Errorf("got  %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
}

func dumpSmall(t *testing.T) string {
	t.Helper()
	sets, err := loadSets("testdata/sets.yaml")
	if err != nil {
		t.Fatal(err)
	}
	set, err := sets.find("small")
	if err != nil {
		t.Fatal(err)
	}
	// The store is not closed, because Close panics on a store without a cache.
	st, err := persiststore.New(context.Background(), t.TempDir(), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir("testdata/models")
	var b bytes.Buffer
	if _, err := dump(context.Background(), st, set, &b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestDump(t *testing.T) {
	got := dumpSmall(t)

	var paths []string
	for line := range strings.Lines(got) {
		if strings.HasPrefix(line, "/") {
			paths = append(paths, strings.TrimSpace(line))
		}
	}
	want := []string{
		"/", "/small",
		"/small:box", "/small:box/colour",
		"/small:box/entry", "/small:box/entry/a", "/small:box/entry/b", "/small:box/entry/blob",
		"/small:box/first", "/small:box/name", "/small:box/paint", "/small:box/pet", "/small:box/radius", "/small:box/second",
		"/small:box/side", "/small:box/tag", "/small:box/temperature",
		"/small:small", "/small:small/inner",
		"/small:top",
		"/small-types",
	}
	if !slices.Equal(paths, want) {
		t.Errorf("paths:\ngot  %v\nwant %v", paths, want)
	}

	for _, s := range []string{
		"# names of anydata and anyxml in the models: blob paint\n",
		"# nodes: 21, not listed by the store: 0\n",
		`  description: "First line.\nSecond line."`,
		"/small:box/entry/blob\n  kind: \"container\"\n",
		`  reference: ["small/box/first","small/box/second"]`,
		`  type.range: ["-5..5","7..7"]`,
	} {
		if !strings.Contains(got, s) {
			t.Errorf("no %q in\n%s", s, got)
		}
	}
	for _, s := range []string{"unlisted: true", "lookup_failed", "in_parent"} {
		if strings.Contains(got, s) {
			t.Errorf("unexpected %q in\n%s", s, got)
		}
	}
}

func TestDumpIsRepeatable(t *testing.T) {
	first := dumpSmall(t)
	for range 5 {
		// The directory is set back only at the end of a test.
		t.Run("", func(t *testing.T) {
			t.Chdir(testDir)
			if got := dumpSmall(t); got != first {
				t.Errorf("another run gave\n%s\nwant\n%s", got, first)
			}
		})
	}
}

func TestSetsAreValid(t *testing.T) {
	sets, err := loadSets("")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sets {
		if s.Vendor == "" || s.Version == "" || len(s.Files) == 0 {
			t.Errorf("set %q is not complete: %+v", s.Name, s)
		}
	}
	if _, err := sets.find("none"); err == nil || !strings.Contains(err.Error(), "srlinux-24.3.1-native") {
		t.Errorf("the error for an unknown set does not list the sets: %v", err)
	}
}
