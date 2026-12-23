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
	"runtime"
	"testing"
	"time"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"

	"github.com/sdcio/schema-server/pkg/config"
)

// The index of identities is global, so it must not grow with every reload.
func TestIndexIdentities_Released(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "m.yang", `module m { yang-version 1.1; namespace "urn:m"; prefix m;
		identity b; identity i { base b; } leaf a { type identityref { base b; } } }`)
	sc, err := Compile(context.Background(), &config.SchemaConfig{Files: []string{dir}})
	if err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	e, err := sc.Elem(&sdcpb.Path{Elem: []*sdcpb.PathElem{{Name: "a"}}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := e.GetField().GetType().GetModulePrefixMap(); got["i"] != "m" {
		t.Errorf("identities = %v", got)
	}

	sc = nil
	left := 0
	for range 100 {
		runtime.GC()
		left = 0
		derivedIdentities.Range(func(any, any) bool { left++; return true })
		if left == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Errorf("%d identities are left after the schema is gone", left)
}
