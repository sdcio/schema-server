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
	"runtime"
	"slices"
	"sync"
	"weak"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"github.com/sdcio/yang-go/yang"

	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/utils"
)

// identity is what clients see of an identity.
type identity struct{ name, module, prefix string }

// derivedIdentities has a []identity for each base, as yang-go can only tell
// whether one identity is derived from another. It is global because a type does
// not lead to its schema. An entry holds no part of the schema and goes with it.
var derivedIdentities sync.Map // by weak.Pointer[yang.Identity]

// indexIdentities must run before the types of s are read.
func indexIdentities(s *yang.Schema) {
	modules := slices.SortedStableFunc(s.Modules(), func(a, b *yang.Module) int {
		switch {
		case a.Name() == b.Name():
			return 0
		case utils.SortModulesAB(a.Name(), b.Name(), config.DeprioritizedModules):
			return -1
		}
		return 1
	})
	derived := map[*yang.Identity][]identity{}
	for _, m := range modules {
		for id := range m.Identities() {
			// Module is the main module, also for an identity of a submodule
			entry := identity{id.Name(), id.Module().Name(), id.Module().Prefix()}
			for base := range basesOf(id) {
				derived[base] = append(derived[base], entry)
			}
		}
	}
	for base, ids := range derived {
		key := weak.Make(base)
		derivedIdentities.Store(key, ids)
		runtime.AddCleanup(base, func(key weak.Pointer[yang.Identity]) { derivedIdentities.Delete(key) }, key)
	}
}

// basesOf returns all identities that id is derived from.
func basesOf(id *yang.Identity) map[*yang.Identity]bool {
	bases := map[*yang.Identity]bool{}
	pending := slices.Collect(id.Bases())
	for len(pending) > 0 {
		base := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if !bases[base] {
			bases[base] = true
			pending = slices.AppendSeq(pending, base.Bases())
		}
	}
	return bases
}

// setIdentities adds the values of the identityref type t of n: the identities
// that are derived from every base (RFC 7950 section 9.10.2). Clients look them up
// without their module. Of several with the same name, they get the one that needs
// no module in JSON, which is that of the module of n, or else the first by module.
func setIdentities(slt *sdcpb.SchemaLeafType, n yang.Node, t *yang.Type) {
	var valid []identity
	first := true
	for base := range t.Effective().IdentityBases() {
		ids, _ := derivedIdentities.Load(weak.Make(base))
		derived, _ := ids.([]identity)
		if first {
			valid, first = slices.Clone(derived), false
			continue
		}
		valid = slices.DeleteFunc(valid, func(id identity) bool { return !slices.Contains(derived, id) })
	}
	slt.IdentityPrefixesMap = make(map[string]string, len(valid))
	slt.ModulePrefixMap = make(map[string]string, len(valid))
	for _, id := range valid {
		if _, taken := slt.ModulePrefixMap[id.name]; taken && id.module != n.Module().Name() {
			continue
		}
		slt.IdentityPrefixesMap[id.name] = id.prefix
		slt.ModulePrefixMap[id.name] = id.module
	}
}
