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

package schema

import (
	"slices"
	"strings"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"github.com/sdcio/yang-go/yang"
)

func (sc *Schema) leafSchema(n *yang.Leaf, withDesc bool) *sdcpb.LeafSchema {
	// RFC 7950 section 7.8.2: a default of a key is ignored
	def := ""
	if !n.IsKey() {
		def, _ = n.Default()
	}
	return &sdcpb.LeafSchema{
		Name:           n.Name(),
		Description:    description(n, withDesc),
		Namespace:      n.Namespace(),
		Prefix:         n.Module().Prefix(),
		ModuleName:     n.Module().Name(),
		Type:           leafType(n, n.Type()),
		IsMandatory:    n.Mandatory(),
		Units:          n.Units(),
		Default:        def,
		MustStatements: mustStatements(n),
		IfFeature:      ifFeatures(n),
		IsState:        !n.Config(),
		Reference:      sc.references(n),
	}
}

func leafListSchema(n *yang.LeafList, withDesc bool) *sdcpb.LeafListSchema {
	return &sdcpb.LeafListSchema{
		Name:           n.Name(),
		Description:    description(n, withDesc),
		Namespace:      n.Namespace(),
		Prefix:         n.Module().Prefix(),
		ModuleName:     n.Module().Name(),
		Type:           leafType(n, n.Type()),
		Units:          n.Units(),
		Defaults:       slices.Collect(n.Defaults()),
		MinElements:    n.MinElements(),
		MaxElements:    maxElements(n.MaxElements()),
		IsUserOrdered:  n.OrderedByUser(),
		MustStatements: mustStatements(n),
		IfFeature:      ifFeatures(n),
		IsState:        !n.Config(),
	}
}

// references returns the paths of the leaves and leaf-lists that have n as the
// target of their leafref. They begin with the module of the top-level node, which
// need not be that of the leaf. Clients have never got leafrefs that are members of
// a union, and do not see hidden nodes.
func (sc *Schema) references(n *yang.Leaf) []string {
	var paths []string
references:
	for from := range n.ReferencedBy() {
		if leafTypeOf(from).BuiltinKind() != yang.BuiltinLeafRef {
			continue
		}
		// nodes of RPCs and notifications are not part of the schema
		if from.DataPath() == "" {
			continue
		}
		var names []string
		module := from.Module()
		for n := from; n != nil; n = n.DataParent() {
			if !sc.visible(n) {
				continue references
			}
			names = append(names, n.Name())
			module = n.Module()
		}
		names = append(names, module.Name())
		slices.Reverse(names)
		paths = append(paths, strings.Join(names, "/"))
	}
	return paths
}
