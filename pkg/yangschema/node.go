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
	"strings"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"github.com/sdcio/yang-go/yang"
)

// parent is a module or a node with children.
type parent interface {
	DataChildren() iter.Seq[yang.Node]
	SchemaChildren() iter.Seq[yang.Node]
}

// children returns the data nodes below p that clients see. Everything that
// lists nodes uses it, and child to look up one of them.
//
// TODO(ticket 07): leave out unsupported nodes.
func (sc *Schema) children(p parent) ([]yang.Node, error) {
	var nodes []yang.Node
	for n := range p.DataChildren() {
		if n.DeviatedNotSupported() {
			return nil, notImplemented(n, "a node that is not supported", "07")
		}
		if !sc.hidden[n] {
			nodes = append(nodes, n)
		}
	}
	return nodes, nil
}

// child returns the one of children with this name, or nil.
func (sc *Schema) child(p parent, name string) (yang.Node, error) {
	for n := range p.DataChildren() {
		if n.Name() != name || sc.hidden[n] {
			continue
		}
		if n.DeviatedNotSupported() {
			return nil, notImplemented(n, "a node that is not supported", "07")
		}
		return n, nil
	}
	return nil, nil
}

func (sc *Schema) nodeElem(n yang.Node, withDesc bool) (*sdcpb.SchemaElem, error) {
	switch n := n.(type) {
	case *yang.Container:
		c, err := sc.containerSchema(n, withDesc)
		if err != nil {
			return nil, err
		}
		return containerElem(c), nil
	case *yang.List:
		c, err := sc.listSchema(n, withDesc)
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
		c, err := commonSchema(n, withDesc)
		if err != nil {
			return nil, err
		}
		return containerElem(c), nil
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

// mustStatements leaves out the error-app-tag, which the protobuf does not have.
// The error is always nil.
func mustStatements(n yang.Node) ([]*sdcpb.MustStatement, error) {
	var must []*sdcpb.MustStatement
	for m := range n.Must() {
		must = append(must, &sdcpb.MustStatement{
			// clients expect an expression on one line
			Statement: strings.ReplaceAll(m.Raw, "\n", " "),
			Error:     m.ErrorMessage,
		})
	}
	return must, nil
}

// ifFeatures returns the conditions of n, which do not hide it. The error is
// always nil.
func ifFeatures(n yang.Node) ([]string, error) {
	var features []string
	for f := range n.IfFeatures() {
		features = append(features, f.Raw)
	}
	return features, nil
}

// choiceInfo returns the choices directly below p. An inner choice is not listed,
// but its data nodes are elements of the case around it.
func (sc *Schema) choiceInfo(p parent) *sdcpb.ChoiceInfo {
	var info *sdcpb.ChoiceInfo
	for n := range p.SchemaChildren() {
		choice, ok := n.(*yang.Choice)
		if !ok || sc.hidden[n] {
			continue
		}
		if info == nil {
			info = &sdcpb.ChoiceInfo{Choice: map[string]*sdcpb.ChoiceInfoChoice{}}
		}
		cases := map[string]*sdcpb.ChoiceCase{}
		for c := range choice.Cases() {
			if sc.hidden[c] {
				continue
			}
			elements := &sdcpb.ChoiceCase{}
			for e := range c.DataChildren() {
				if !sc.hidden[e] {
					elements.Elements = append(elements.Elements, e.Name())
				}
			}
			cases[c.Name()] = elements
		}
		info.Choice[choice.Name()] = &sdcpb.ChoiceInfoChoice{Case: cases}
	}
	return info
}

// notImplemented is the error for what a later ticket adds, so that nothing
// wrong is returned until then.
func notImplemented(n yang.Node, what, ticket string) error {
	return fmt.Errorf("%s: %s is not implemented yet (ticket %s)", n.SchemaPath(), what, ticket)
}
