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
	// TODO(ticket 05): Reference
	for range n.ReferencedBy() {
		return nil, notImplemented(n, "the target of a leafref", "05")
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
	}, nil
}

// TODO(ticket 05)
func leafListSchema(n *yang.LeafList, _ bool) (*sdcpb.LeafListSchema, error) {
	return nil, notImplemented(n, "leaf-list", "05")
}
