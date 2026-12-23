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
	"testing"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
)

const typesModule = `module types {
    yang-version 1.1; namespace "urn:types"; prefix t;
    import ids { prefix i; }

    typedef percent { type uint8 { range "1..100"; } default 7; }
    typedef parts { type percent { range "min..10 | 20..max"; } }
    typedef name { type string { length "1..64"; pattern "[a-z].*"; } }
    typedef short-name { type name { length "2..10"; pattern "[a-z].*"; pattern ".*x"; } }
    typedef flags { type bits { bit z { position 5; } bit y { position 2; } bit x; } }
    typedef dec { type decimal64 { fraction-digits 2; range "-1.5..3.25 | 10"; } }
    typedef id { type identityref { base i:base; } }
    typedef u8-ref { type leafref { path "/t:c/t:u8"; require-instance false; } }
    typedef inner { type union { type name; type enumeration { enum zz; enum aa; } } }
    typedef outer { type union { type inner; type int8; type leafref { path "../u8"; } type string; } }

    container c {
        leaf u8 { type uint8; } leaf u16 { type uint16; } leaf u32 { type uint32; } leaf u64 { type uint64; }
        leaf i8 { type int8; } leaf i16 { type int16; } leaf i32 { type int32; } leaf i64 { type int64; }
        leaf signed { type int8 { range "-10..-1 | 3..max"; } }
        leaf joined { type int8 { range "-10..-5 | -4..-1 | 0..3 | 4"; } }
        leaf parts { type parts; default 20; }
        leaf short-name { type short-name; }
        leaf length { type string { length "1 | 5..max"; } }
        leaf flags { type flags; }
        leaf enum { type enumeration { enum c { value 5; } enum a; enum b { value 1; } } }
        leaf d3 { type decimal64 { fraction-digits 3; } } leaf dec { type dec; }
        leaf binary { type binary { length "4..8"; } }
        leaf empty { type empty; } leaf boolean { type boolean; }
        leaf inst { type instance-identifier; }
        leaf opt-inst { type instance-identifier { require-instance false; } }
        leaf id { type id; default i:one; }
        leaf union { type outer; }
        leaf ref { type leafref { path "../list[key = current()/../u8]/value"; } }
        leaf ref-ref { type leafref { path "/t:c/ref"; require-instance false; } }
        leaf ref-typedef { type u8-ref; }
        list list { key key; leaf key { type uint8; } leaf value { type int16; } }
        leaf-list list-ref { type leafref { path "../list/key"; } }
        leaf-list many { type string; default b; default a; ordered-by user; max-elements 9; description "Many"; }
        leaf-list state { config false; type uint8; min-elements 2; }
    }
}`

const idsModule = `module ids {
    yang-version 1.1; namespace "urn:ids"; prefix i;
    identity base; identity one { base base; } identity two { base one; } identity other;
}`

const (
	fullUint8 = `range: {min: {} max: {value: 255}}`
	uint8Type = `type: "uint8" type_name: "uint8" ` + fullUint8
	int16Type = `type: "int16" type_name: "int16" range: {min: {value: 32768 negative: true} max: {value: 32767}}`
	strType   = `type: "string" type_name: "string"`
)

// testTypes compares the types and values of each kind of leaf.
func testTypes(t *testing.T, newStore NewStore) {
	const refType = `type: "leafref" type_name: "leafref" leafref: "../list[key = current()/../u8]/value" leafref_target_type: {` + int16Type + `}`
	runLeaves(t, newStore, map[string]string{"types.yang": typesModule, "ids.yang": idsModule}, map[string]string{
		"c/u8":  `type: {` + uint8Type + `} reference: "types/c/ref-typedef"`,
		"c/u16": `type: {type: "uint16" type_name: "uint16" range: {min: {} max: {value: 65535}}}`,
		"c/u32": `type: {type: "uint32" type_name: "uint32" range: {min: {} max: {value: 4294967295}}}`,
		"c/u64": `type: {type: "uint64" type_name: "uint64" range: {min: {} max: {value: 18446744073709551615}}}`,
		"c/i8":  `type: {type: "int8" type_name: "int8" range: {min: {value: 128 negative: true} max: {value: 127}}}`,
		"c/i16": `type: {` + int16Type + `}`,
		"c/i32": `type: {type: "int32" type_name: "int32" range: {min: {value: 2147483648 negative: true} max: {value: 2147483647}}}`,
		"c/i64": `type: {type: "int64" type_name: "int64" range: {min: {value: 9223372036854775808 negative: true} max: {value: 9223372036854775807}}}`,
		"c/signed": `type: {type: "int8" type_name: "int8"
			range: {min: {value: 10 negative: true} max: {value: 1 negative: true}} range: {min: {value: 3} max: {value: 127}}}`,
		// without a gap there is one interval
		"c/joined": `type: {type: "int8" type_name: "int8" range: {min: {value: 10 negative: true} max: {value: 4}}}`,
		"c/parts": `default: "20" type: {type: "uint8" type_name: "parts"
			range: {min: {value: 1} max: {value: 10}} range: {min: {value: 20} max: {value: 100}}}`,
		// a pattern that two levels have is there once
		"c/short-name": `type: {type: "string" type_name: "short-name" length: {min: {value: 2} max: {value: 10}}
			patterns: {pattern: "[a-z].*"} patterns: {pattern: ".*x"}}`,
		"c/length": `type: {` + strType + ` length: {min: {value: 1} max: {value: 1}}
			length: {min: {value: 5} max: {value: 18446744073709551615}}}`,
		"c/flags": `type: {type: "bits" type_name: "flags" bits: {name: "y" position: 2} bits: {name: "z" position: 5} bits: {name: "x" position: 6}}`,
		"c/enum":  `type: {type: "enumeration" type_name: "enumeration" enum_names: "a" enum_names: "b" enum_names: "c"}`,
		"c/d3": `type: {type: "decimal64" type_name: "decimal64"
			range: {min: {value: 9223372036854775808 negative: true} max: {value: 9223372036854775807}}}`,
		// without the decimal point
		"c/dec": `type: {type: "decimal64" type_name: "dec"
			range: {min: {value: 150 negative: true} max: {value: 325}} range: {min: {value: 1000} max: {value: 1000}}}`,
		"c/binary":   `type: {type: "binary" type_name: "binary" length: {min: {value: 4} max: {value: 8}}}`,
		"c/empty":    `type: {type: "empty" type_name: "empty"}`,
		"c/boolean":  `type: {type: "boolean" type_name: "boolean"}`,
		"c/inst":     `type: {type: "instance-identifier" type_name: "instance-identifier"}`,
		"c/opt-inst": `type: {type: "instance-identifier" type_name: "instance-identifier" optional_instance: true}`,
		"c/id": `default: "i:one" type: {type: "identityref" type_name: "id"
			identity_prefixes_map: {key: "one" value: "i"} identity_prefixes_map: {key: "two" value: "i"}
			module_prefix_map: {key: "one" value: "ids"} module_prefix_map: {key: "two" value: "ids"}}`,
		"c/union": `type: {type: "union" type_name: "outer"
			union_types: {type: "union" type_name: "inner"
				union_types: {type: "string" type_name: "name" length: {min: {value: 1} max: {value: 64}} patterns: {pattern: "[a-z].*"}}
				union_types: {type: "enumeration" type_name: "enumeration" enum_names: "aa" enum_names: "zz"}}
			union_types: {type: "int8" type_name: "int8" range: {min: {value: 128 negative: true} max: {value: 127}}}
			union_types: {type: "leafref" type_name: "leafref" leafref: "../u8" leafref_target_type: {` + uint8Type + `}}
			union_types: {` + strType + `}}`,
		"c/ref":         `type: {` + refType + `} reference: "types/c/ref-ref"`,
		"c/ref-ref":     `type: {type: "leafref" type_name: "leafref" leafref: "/t:c/ref" optional_instance: true leafref_target_type: {` + refType + `}}`,
		"c/ref-typedef": `type: {type: "leafref" type_name: "u8-ref" leafref: "/t:c/t:u8" optional_instance: true leafref_target_type: {` + uint8Type + `}}`,
		"c/list/key":    `type: {` + uint8Type + `} reference: "types/c/list-ref"`,
		"c/list/value":  `type: {` + int16Type + `} reference: "types/c/ref"`,
	})

	const common = `namespace: "urn:types" prefix: "t" module_name: "types" `
	runNodes(t, newStore, map[string]string{"types.yang": typesModule, "ids.yang": idsModule}, map[string]string{
		"c/list-ref": `leaflist: {name: "list-ref" max_elements: 18446744073709551615 ` + common + `
			type: {type: "leafref" type_name: "leafref" leafref: "../list/key" leafref_target_type: {` + uint8Type + `}}}`,
		"c/many": `leaflist: {name: "many" description: "Many" is_user_ordered: true max_elements: 9
			defaults: "b" defaults: "a" type: {` + strType + `} ` + common + `}`,
		"c/state": `leaflist: {name: "state" is_state: true min_elements: 2 max_elements: 18446744073709551615
			type: {` + uint8Type + `} ` + common + `}`,
	})
}

// testValueRules has the rules for values that depend on more than the type.
func testValueRules(t *testing.T, newStore NewStore) {
	for _, tt := range []struct {
		name, body string
		more       map[string]string // other files than m.yang
		want       map[string]string
	}{
		{
			name: "inverted pattern",
			body: `typedef p { type string { pattern "a.*" { modifier invert-match; } } }
				leaf a { type p { pattern "a.*"; } }`,
			want: map[string]string{
				"a": `type: {type: "string" type_name: "p" patterns: {pattern: "a.*" inverted: true} patterns: {pattern: "a.*"}}`,
			},
		},
		{
			name: "default of a typedef",
			body: `typedef d { type string; default "x"; }
				list l {
					key "k k-own";
					leaf k { type d; }
					leaf k-own { type d; default "y"; }
					leaf mandatory { type d; mandatory true; }
					leaf optional { type d; }
					leaf own { type d; default "y"; }
				}`,
			want: map[string]string{
				"l/k":         `type: {type: "string" type_name: "d"}`,
				"l/k-own":     `type: {type: "string" type_name: "d"}`,
				"l/mandatory": `type: {type: "string" type_name: "d"} is_mandatory: true`,
				"l/optional":  `type: {type: "string" type_name: "d"} default: "x"`,
				"l/own":       `type: {type: "string" type_name: "d"} default: "y"`,
			},
		},
		{
			name: "units",
			body: `typedef base { type string; units "ms"; } typedef derived { type base; }
				leaf a { type derived; } leaf own { type derived; units "s"; }`,
			want: map[string]string{
				"a":   `type: {type: "string" type_name: "derived" units: "ms"} units: "ms"`,
				"own": `type: {type: "string" type_name: "derived" units: "ms"} units: "s"`,
			},
		},
		{
			// RFC 7950 section 9.7.4.2
			name: "position of a bit in a restricted type",
			body: `typedef b { type bits { bit x; bit y; bit z; } } leaf a { type b { bit y; bit z; } }`,
			want: map[string]string{
				"a": `type: {type: "bits" type_name: "b" bits: {name: "y" position: 1} bits: {name: "z" position: 2}}`,
			},
		},
		{
			name: "members of a union",
			body: `typedef s { type string; }
				leaf a { type union { type bits { bit x; } type bits { bit y; } type string; type s; } }`,
			want: map[string]string{
				"a": `type: {type: "union" type_name: "union" union_types: {type: "bits" type_name: "bits" bits: {name: "x"}}
					union_types: {type: "bits" type_name: "bits" bits: {name: "y"}} union_types: {` + strType + `}}`,
			},
		},
		{
			// a target in another module, through a typedef and another leafref
			name: "leafref",
			body: `import n { prefix n; } typedef r { type leafref { path "/n:b"; } } leaf a { type r; }`,
			more: map[string]string{"n.yang": `module n { yang-version 1.1; namespace "urn:n"; prefix n;
				typedef i { type instance-identifier; } leaf b { type leafref { path "../c"; } } leaf c { type i; } }`},
			want: map[string]string{
				"a": `type: {type: "leafref" type_name: "r" leafref: "/n:b"
					leafref_target_type: {type: "leafref" type_name: "leafref" leafref: "../c"
						leafref_target_type: {type: "instance-identifier" type_name: "i"}}}`,
				"b": `type: {type: "leafref" type_name: "leafref" leafref: "../c"
					leafref_target_type: {type: "instance-identifier" type_name: "i"}} reference: "m/a"`,
				"c": `type: {type: "instance-identifier" type_name: "i"} reference: "n/b"`,
			},
		},
		{
			// RFC 7950 section 6.4.1: the prefix decides which c is meant
			name: "leafref to one of two nodes with the same name",
			body: `import n { prefix n; } container c { leaf a { type string; } }
				leaf other { type leafref { path "/n:c/n:a"; } } leaf own { type leafref { path "/c/a"; } }`,
			more: map[string]string{"n.yang": `module n { yang-version 1.1; namespace "urn:n"; prefix n;
				container c { leaf a { type boolean; } } }`},
			want: map[string]string{
				"other": `type: {type: "leafref" type_name: "leafref" leafref: "/n:c/n:a"
					leafref_target_type: {type: "boolean" type_name: "boolean"}}`,
				"own": `type: {type: "leafref" type_name: "leafref" leafref: "/c/a"
					leafref_target_type: {` + strType + `}}`,
			},
		},
		{
			// RFC 7950 section 7.20.3
			name: "deviation of one user of a grouping",
			body: `grouping g { leaf a { type boolean; } } container one { uses g; } container two { uses g; }`,
			more: map[string]string{"dev.yang": `module dev { yang-version 1.1; namespace "urn:dev"; prefix d; import m { prefix m; }
				deviation "/m:one/m:a" { deviate add { default true; units "x"; } } }`},
			want: map[string]string{
				"one/a": `type: {type: "boolean" type_name: "boolean"} default: "true" units: "x"`,
				"two/a": `type: {type: "boolean" type_name: "boolean"}`,
			},
		},
		{
			// ".." skips the case and the choice, which are no data nodes
			name: "relative leafref in a case",
			body: `container host { choice kind { case one { list detail {
				key id; leaf id { type string; }
				leaf source { type boolean; }
				leaf ref { type leafref { path "../source"; } }
				leaf up { type leafref { path "../../name"; } }
			} } } leaf name { type string; } }`,
			want: map[string]string{
				"host/detail/ref": `type: {type: "leafref" type_name: "leafref" leafref: "../source"
					leafref_target_type: {type: "boolean" type_name: "boolean"}}`,
				"host/detail/source": `type: {type: "boolean" type_name: "boolean"} reference: "m/host/detail/ref"`,
				"host/name":          `type: {` + strType + `} reference: "m/host/detail/up"`,
			},
		},
		{
			name: "identity of a submodule",
			body: `include sub; leaf a { type identityref { base b; } }`,
			more: map[string]string{"sub.yang": `submodule sub { yang-version 1.1; belongs-to m { prefix other; }
				identity b; identity one { base b; } }`},
			want: map[string]string{
				"a": `type: {type: "identityref" type_name: "identityref"
					identity_prefixes_map: {key: "one" value: "m"} module_prefix_map: {key: "one" value: "m"}}`,
			},
		},
		{
			// RFC 7950 section 9.10.2
			name: "identityref with two bases",
			body: `identity b1; identity b2; identity only { base b1; } identity both { base b2; base b1; }
				identity below { base both; } leaf a { type identityref { base b1; base b2; } }`,
			want: map[string]string{
				"a": `type: {type: "identityref" type_name: "identityref"
					identity_prefixes_map: {key: "both" value: "m"} identity_prefixes_map: {key: "below" value: "m"}
					module_prefix_map: {key: "both" value: "m"} module_prefix_map: {key: "below" value: "m"}}`,
			},
		},
		{
			name: "identities with the same name",
			body: `identity b; identity here { base b; } leaf a { type identityref { base b; } }`,
			more: map[string]string{
				"k.yang": `module k { yang-version 1.1; namespace "urn:k"; prefix k; import m { prefix m; }
					identity here { base m:b; } identity there { base m:b; } }`,
				"ietf-a.yang": `module ietf-a { yang-version 1.1; namespace "urn:ietf-a"; prefix ia; import m { prefix m; }
					identity there { base m:b; } }`,
			},
			want: map[string]string{
				"a": `type: {type: "identityref" type_name: "identityref"
					identity_prefixes_map: {key: "here" value: "m"} identity_prefixes_map: {key: "there" value: "k"}
					module_prefix_map: {key: "here" value: "m"} module_prefix_map: {key: "there" value: "k"}}`,
			},
		},
		{
			// also state, but no members of unions and no notifications; the paths
			// begin with the module of the top-level node
			name: "references",
			body: `container c {
					leaf a { type uint8; }
					leaf config { type leafref { path "../a"; } }
					leaf state { config false; type leafref { path "../a"; } }
					leaf union { type union { type leafref { path "../a"; } } }
				}
				notification n { leaf a { type leafref { path "/c/a"; } } }`,
			more: map[string]string{"n.yang": `module n { yang-version 1.1; namespace "urn:n"; prefix n; import m { prefix m; }
				augment "/m:c" { leaf b { type leafref { path "../m:a"; } } } }`},
			want: map[string]string{
				"c/a": `type: {` + uint8Type + `} reference: "m/c/config" reference: "m/c/state" reference: "m/c/b"`,
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{"m.yang": `module m { yang-version 1.1; namespace "urn:m"; prefix m; ` + tt.body + ` }`}
			for name, text := range tt.more {
				files[name] = text
			}
			runLeaves(t, newStore, files, tt.want)
		})
	}
}

// testLeafLists has the values that a leaf-list gets from its typedef. A default
// needs min-elements 0 (RFC 7950 section 7.7.2) and YANG 1.1.
func testLeafLists(t *testing.T, newStore NewStore) {
	const (
		body = `typedef d { type string; default "x"; units "ms"; } leaf-list a { type d; }
			leaf-list min { type d; min-elements 1; } leaf-list own { type d; default "y"; units "s"; }`
		values = `type: {type: "string" type_name: "d" units: "ms"} max_elements: 18446744073709551615 `
		m      = values + `namespace: "urn:m" prefix: "m" module_name: "m" `
	)
	runNodes(t, newStore, map[string]string{
		"m.yang":   `module m { yang-version 1.1; namespace "urn:m"; prefix m; ` + body + ` }`,
		"old.yang": `module old { namespace "urn:old"; prefix o; typedef d { type string; default "x"; units "ms"; } leaf-list b { type d; } }`,
	}, map[string]string{
		"a":   `leaflist: {name: "a" units: "ms" defaults: "x" ` + m + `}`,
		"min": `leaflist: {name: "min" units: "ms" min_elements: 1 ` + m + `}`,
		"own": `leaflist: {name: "own" units: "s" defaults: "y" ` + m + `}`,
		"b":   `leaflist: {name: "b" units: "ms" ` + values + `namespace: "urn:old" prefix: "o" module_name: "old"}`,
	})
}

// runLeaves compares the values of leaves that depend on their type.
func runLeaves(t *testing.T, newStore NewStore, files, want map[string]string) {
	s := newStore(t)
	if err := Create(s, WriteModules(t, files)); err != nil {
		t.Fatal(err)
	}
	for path, want := range want {
		t.Run(path, func(t *testing.T) {
			wantLeaf := &sdcpb.LeafSchema{}
			if err := prototext.Unmarshal([]byte(want), wantLeaf); err != nil {
				t.Fatal(err)
			}
			elem, err := Get(s, path)
			if err != nil {
				t.Fatal(err)
			}
			l := elem.GetField()
			got := &sdcpb.LeafSchema{
				Type: l.GetType(), Units: l.GetUnits(), Default: l.GetDefault(),
				IsMandatory: l.GetIsMandatory(), Reference: l.GetReference(),
			}
			if !proto.Equal(got, wantLeaf) {
				t.Errorf("got  %v\nwant %v", got, wantLeaf)
			}
		})
	}
}

// runNodes compares whole nodes.
func runNodes(t *testing.T, newStore NewStore, files, want map[string]string) {
	s := newStore(t)
	if err := Create(s, WriteModules(t, files)); err != nil {
		t.Fatal(err)
	}
	for path, want := range want {
		t.Run(path, func(t *testing.T) {
			wantElem := &sdcpb.SchemaElem{}
			if err := prototext.Unmarshal([]byte(want), wantElem); err != nil {
				t.Fatal(err)
			}
			got, err := Get(s, path)
			if err != nil {
				t.Fatal(err)
			}
			if !proto.Equal(got, wantElem) {
				t.Errorf("got  %v\nwant %v", got, wantElem)
			}
		})
	}
}
