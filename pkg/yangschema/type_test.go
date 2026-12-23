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
	"path/filepath"
	"testing"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"

	"github.com/sdcio/schema-server/pkg/config"
)

// An import can name an old revision while the schema also has a newer one.
func TestIdentities_Revisions(t *testing.T) {
	files, imports := t.TempDir(), t.TempDir()
	write(t, files, "m.yang", `module m { yang-version 1.1; namespace "urn:m"; prefix m;
		import base { prefix b; } import ids { prefix i; revision-date 2020-01-01; }
		leaf a { type identityref { base b:base; } } }`)
	write(t, files, "n.yang", `module n { yang-version 1.1; namespace "urn:n"; prefix n;
		import ids { prefix i; revision-date 2021-01-01; } }`)
	write(t, imports, "base.yang", `module base { yang-version 1.1; namespace "urn:base"; prefix b; identity base; }`)
	for _, year := range []string{"2020", "2021"} {
		write(t, imports, "ids@"+year+"-01-01.yang", `module ids { yang-version 1.1; namespace "urn:ids"; prefix i`+year+`;
			import base { prefix b; } revision `+year+`-01-01; identity one { base b:base; } identity in-`+year+` { base b:base; } }`)
	}
	sc, err := Compile(context.Background(), &config.SchemaConfig{
		Files: []string{filepath.Join(files, "m.yang"), filepath.Join(files, "n.yang")}, Directories: []string{imports},
	})
	if err != nil {
		t.Fatal(err)
	}
	e, err := sc.Elem(&sdcpb.Path{Elem: []*sdcpb.PathElem{{Name: "a"}}}, false)
	if err != nil {
		t.Fatal(err)
	}
	got := e.GetField().GetType().GetIdentityPrefixesMap()
	if len(got) != 3 || got["one"] != "i2021" || got["in-2020"] != "i2020" || got["in-2021"] != "i2021" {
		t.Errorf("identities = %v", got)
	}
}
