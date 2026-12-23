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
	"slices"
	"strings"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"github.com/sdcio/yang-go/yang"
)

func leafSchema(n *yang.Leaf, withDesc bool) (*sdcpb.LeafSchema, error) {
	t, err := leafType(n, n.Type())
	if err != nil {
		return nil, err
	}
	must, err := mustStatements(n)
	if err != nil {
		return nil, err
	}
	features, err := ifFeatures(n)
	if err != nil {
		return nil, err
	}
	def, _ := n.Default()
	return &sdcpb.LeafSchema{
		Name:           n.Name(),
		Description:    description(n, withDesc),
		Namespace:      n.Namespace(),
		Prefix:         n.Module().Prefix(),
		ModuleName:     n.Module().Name(),
		Type:           t,
		IsMandatory:    n.Mandatory(),
		Units:          n.Units(),
		Default:        def,
		MustStatements: must,
		IfFeature:      features,
		IsState:        !n.Config(),
		Reference:      references(n),
	}, nil
}

func leafListSchema(n *yang.LeafList, withDesc bool) (*sdcpb.LeafListSchema, error) {
	t, err := leafType(n, n.Type())
	if err != nil {
		return nil, err
	}
	must, err := mustStatements(n)
	if err != nil {
		return nil, err
	}
	features, err := ifFeatures(n)
	if err != nil {
		return nil, err
	}
	return &sdcpb.LeafListSchema{
		Name:           n.Name(),
		Description:    description(n, withDesc),
		Namespace:      n.Namespace(),
		Prefix:         n.Module().Prefix(),
		ModuleName:     n.Module().Name(),
		Type:           t,
		Units:          n.Units(),
		Defaults:       slices.Collect(n.Defaults()),
		MinElements:    n.MinElements(),
		MaxElements:    maxElements(n.MaxElements()),
		IsUserOrdered:  n.OrderedByUser(),
		MustStatements: must,
		IfFeature:      features,
		IsState:        !n.Config(),
	}, nil
}

// references returns the paths of the leaves and leaf-lists that have n as the
// target of their leafref. They begin with the module of the top-level node, which
// need not be that of the leaf. Clients have never got leafrefs that are members of
// a union.
func references(n *yang.Leaf) []string {
	var paths []string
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
			names = append(names, n.Name())
			module = n.Module()
		}
		names = append(names, module.Name())
		slices.Reverse(names)
		paths = append(paths, strings.Join(names, "/"))
	}
	return paths
}
