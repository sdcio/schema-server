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
	"fmt"
	"iter"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"github.com/sdcio/yang-go/yang"
)

// parent is a module or a node with children.
type parent interface {
	DataChildren() iter.Seq[yang.Node]
	SchemaChildren() iter.Seq[yang.Node]
}

// children returns the data nodes below p that clients see. Everything that
// lists or looks up nodes uses it.
//
// TODO(ticket 06): choose one of several nodes with the same name.
// TODO(ticket 07): leave out unsupported nodes.
func children(p parent) ([]yang.Node, error) {
	var nodes []yang.Node
	names := map[string]bool{}
	for n := range p.DataChildren() {
		if n.DeviatedNotSupported() {
			return nil, notImplemented(n, "a node that is not supported", "07")
		}
		if names[n.Name()] {
			return nil, notImplemented(n, "a name that several modules use", "06")
		}
		names[n.Name()] = true
		nodes = append(nodes, n)
	}
	return nodes, nil
}

func nodeElem(n yang.Node, withDesc bool) (*sdcpb.SchemaElem, error) {
	switch n := n.(type) {
	case *yang.Container:
		c, err := containerSchema(n, withDesc)
		if err != nil {
			return nil, err
		}
		return containerElem(c), nil
	case *yang.List:
		c, err := listSchema(n, withDesc)
		if err != nil {
			return nil, err
		}
		return containerElem(c), nil
	case *yang.Leaf:
		l, err := leafSchema(n, withDesc)
		if err != nil {
			return nil, err
		}
		return &sdcpb.SchemaElem{Schema: &sdcpb.SchemaElem_Field{Field: l}}, nil
	case *yang.LeafList:
		l, err := leafListSchema(n, withDesc)
		if err != nil {
			return nil, err
		}
		return &sdcpb.SchemaElem{Schema: &sdcpb.SchemaElem_Leaflist{Leaflist: l}}, nil
	default:
		return nil, notImplemented(n, "anydata or anyxml", "06")
	}
}

func containerElem(c *sdcpb.ContainerSchema) *sdcpb.SchemaElem {
	return &sdcpb.SchemaElem{Schema: &sdcpb.SchemaElem_Container{Container: c}}
}

func description(n yang.Node, withDesc bool) string {
	if !withDesc {
		return ""
	}
	return n.Description()
}

// TODO(ticket 06)
func mustStatements(n yang.Node) ([]*sdcpb.MustStatement, error) {
	for range n.Must() {
		return nil, notImplemented(n, "must", "06")
	}
	return nil, nil
}

// TODO(ticket 06)
func ifFeatures(n yang.Node) ([]string, error) {
	for range n.IfFeatures() {
		return nil, notImplemented(n, "if-feature", "06")
	}
	return nil, nil
}

// TODO(ticket 06)
func choiceInfo(p parent) (*sdcpb.ChoiceInfo, error) {
	for n := range p.SchemaChildren() {
		if n.Kind() == yang.KindChoice {
			return nil, notImplemented(n, "choice", "06")
		}
	}
	return nil, nil
}

// notImplemented is the error for what a later ticket adds, so that nothing
// wrong is returned until then.
func notImplemented(n yang.Node, what, ticket string) error {
	return fmt.Errorf("%s: %s is not implemented yet (ticket %s)", n.SchemaPath(), what, ticket)
}
