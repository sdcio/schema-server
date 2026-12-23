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
	"testing"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
)

// testModules has files, directories and excludes in one request. The rules for
// each of them are tested in pkg/schema.
func testModules(t *testing.T, newStore NewStore) {
	dir := WriteModules(t, map[string]string{
		"files/main.yang": `module main {
			yang-version 1.1; namespace "urn:main"; prefix m;
			import types { prefix t; }
			import target { prefix g; }
			container inner { uses t:names; }
			augment "/g:outer" { leaf added { type string; } }
		}`,
		"files/main-tools.yang": `module main-tools {
			yang-version 1.1; namespace "urn:tools"; prefix mt;
			container tools { }
		}`,
		"imports/types.yang": `module types {
			yang-version 1.1; namespace "urn:types"; prefix t;
			grouping names { leaf name { type string; } }
			container not-implemented { }
		}`,
		"imports/target.yang": `module target {
			yang-version 1.1; namespace "urn:target"; prefix g;
			container outer { }
		}`,
	})
	s := newStore(t)
	_, err := s.CreateSchema(context.Background(), &sdcpb.CreateSchemaRequest{
		Schema:    Schema(),
		File:      []string{filepath.Join(dir, "files")},
		Directory: []string{filepath.Join(dir, "imports")},
		Exclude:   []string{".*tools.*"},
	})
	if err != nil {
		t.Fatal(err)
	}
	root, err := Get(s, "")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := root.GetContainer().GetChildren(), []string{"main", "target"}; !slices.Equal(got, want) {
		t.Errorf("modules = %q, want %q", got, want)
	}
	for _, path := range []string{"inner/name", "outer/added"} {
		if _, err := Get(s, path); err != nil {
			t.Errorf("GetSchema(%q) failed: %v", path, err)
		}
	}
	for _, path := range []string{"tools", "not-implemented"} {
		if got, err := Get(s, path); err == nil {
			t.Errorf("GetSchema(%q) = %v, want an error", path, got)
		}
	}
}
