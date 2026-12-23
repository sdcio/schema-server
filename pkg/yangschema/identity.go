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
	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"github.com/sdcio/yang-go/yang"

	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/utils"
)

// setIdentities adds the values of the identityref type t of n. Clients look them
// up without their module. Of several with the same name, they get the one that
// needs no module in JSON, which is that of the module of n, or else the first by
// module.
func setIdentities(slt *sdcpb.SchemaLeafType, n yang.Node, t *yang.Type) {
	slt.IdentityPrefixesMap = map[string]string{}
	slt.ModulePrefixMap = map[string]string{}
	for id := range t.Identities() {
		// Module is the main module, also for an identity of a submodule
		module := id.Module().Name()
		if other, taken := slt.ModulePrefixMap[id.Name()]; taken && !replaces(module, other, n.Module().Name()) {
			continue
		}
		slt.IdentityPrefixesMap[id.Name()] = id.Module().Prefix()
		slt.ModulePrefixMap[id.Name()] = module
	}
}

// replaces reports whether the identity of module is used in place of an earlier
// one of the module other, for a leaf of the module own.
func replaces(module, other, own string) bool {
	switch {
	case module == other:
		// the newer revisions come later
		return true
	case module == own || other == own:
		return module == own
	}
	return utils.SortModulesAB(module, other, config.DeprioritizedModules)
}
