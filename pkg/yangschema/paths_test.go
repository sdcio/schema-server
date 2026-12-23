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

package yangschema

import (
	"context"
	"testing"

	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/utils"
)

func TestSchema_ToPath(t *testing.T) {
	tests := map[string]struct {
		config *config.SchemaConfig
		paths  []pathTest
	}{
		"SR Linux": {
			config: &config.SchemaConfig{
				Files:       []string{"../schema/testdata/srl-latest-yang-models/srl_nokia/models"},
				Directories: []string{"../schema/testdata/srl-latest-yang-models/ietf"},
				Excludes:    []string{".*tools.*"},
			},
			paths: []pathTest{
				{[]string{"interface", "mgmt0"}, "interface[name=mgmt0]"},
				{[]string{"interface", "mgmt0", "subinterface"}, "interface[name=mgmt0]/subinterface"},
				{
					[]string{"interface", "mgmt0", "subinterface", "0", "admin-state"},
					"interface[name=mgmt0]/subinterface[index=0]/admin-state",
				},
				// in a case
				{
					[]string{"acl", "cpm-filter", "ipv4-filter", "entry", "0", "action", "accept"},
					"acl/cpm-filter/ipv4-filter/entry[sequence-id=0]/action/accept",
				},
			},
		},
		"dummy": {
			config: &config.SchemaConfig{Files: []string{"../schema/testdata/dummy"}},
			paths: []pathTest{
				{[]string{"foo"}, "foo"},
				// The key statement is "k2 k1". The last values can be missing.
				{[]string{"foo", "bar", "kv1"}, "foo/bar[k1=kv1]"},
				{[]string{"foo", "bar", "kv1", "kv2"}, "foo/bar[k1=kv1][k2=kv2]"},
				{[]string{"foo", "bar", "kv1", "kv2", "attr1"}, "foo/bar[k1=kv1][k2=kv2]/attr1"},
				{[]string{"foo", "bar", "kv1", "kv2", "subbar"}, "foo/bar[k1=kv1][k2=kv2]/subbar"},
				{[]string{"foo", "bar", "kv1", "kv2", "subbar", "subattr1"}, "foo/bar[k1=kv1][k2=kv2]/subbar/subattr1"},
				// cases without a case statement
				{[]string{"foo", "foo1", "case1-container", "cas1_leaf"}, "foo/foo1/case1-container/cas1_leaf"},
				{[]string{"foo", "foo1", "case2-container", "cas2_leaf"}, "foo/foo1/case2-container/cas2_leaf"},
				{[]string{"foo", "foo1", "cas3-leaf"}, "foo/foo1/cas3-leaf"},
				{[]string{"foo", "bar", "kv1", "kv2", "ch11"}, "foo/bar[k1=kv1][k2=kv2]/ch11"},
				// cases with one
				{[]string{"foo", "foo2", "c2-1"}, "foo/foo2/c2-1"},
				{[]string{"foo", "foo2", "c2-1", "leaf-c2-1"}, "foo/foo2/c2-1/leaf-c2-1"},
				{[]string{"foo", "bar", "kv1", "kv2", "ch21"}, "foo/bar[k1=kv1][k2=kv2]/ch21"},
			},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			sc, err := Compile(context.Background(), tt.config)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range tt.paths {
				got, err := sc.ToPath(p.elems)
				if err != nil {
					t.Errorf("ToPath(%q) failed: %v", p.elems, err)
					continue
				}
				if xpath := utils.ToXPath(got, false); xpath != p.want {
					t.Errorf("ToPath(%q) = %q, want %q", p.elems, xpath, p.want)
				}
			}
		})
	}
}

type pathTest struct {
	elems []string
	want  string
}
