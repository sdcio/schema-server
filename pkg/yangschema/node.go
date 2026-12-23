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

func (sc *Schema) nodeElem(n yang.Node, withDesc bool) *sdcpb.SchemaElem {
	switch n := n.(type) {
	case *yang.Container:
		return containerElem(sc.containerSchema(n, withDesc))
	case *yang.List:
		return containerElem(sc.listSchema(n, withDesc))
	case *yang.Leaf:
		return &sdcpb.SchemaElem{Schema: &sdcpb.SchemaElem_Field{Field: sc.leafSchema(n, withDesc)}}
	case *yang.LeafList:
		return &sdcpb.SchemaElem{Schema: &sdcpb.SchemaElem_Leaflist{Leaflist: leafListSchema(n, withDesc)}}
	default:
		return containerElem(commonSchema(n, withDesc))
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
func mustStatements(n yang.Node) []*sdcpb.MustStatement {
	var must []*sdcpb.MustStatement
	for m := range n.Must() {
		must = append(must, &sdcpb.MustStatement{
			// clients expect an expression on one line
			Statement: strings.ReplaceAll(m.Raw, "\n", " "),
			Error:     m.ErrorMessage,
		})
	}
	return must
}

// ifFeatures returns the conditions of n, which do not hide it.
func ifFeatures(n yang.Node) []string {
	var features []string
	for f := range n.IfFeatures() {
		features = append(features, f.Raw)
	}
	return features
}

// choiceInfo returns the choices directly below p. An inner choice is not listed,
// but its data nodes are elements of the case around it.
func (sc *Schema) choiceInfo(p parent) *sdcpb.ChoiceInfo {
	var info *sdcpb.ChoiceInfo
	for n := range p.SchemaChildren() {
		choice, ok := n.(*yang.Choice)
		if !ok || !sc.visible(n) {
			continue
		}
		if info == nil {
			info = &sdcpb.ChoiceInfo{Choice: map[string]*sdcpb.ChoiceInfoChoice{}}
		}
		cases := map[string]*sdcpb.ChoiceCase{}
		for c := range choice.Cases() {
			if !sc.visible(c) {
				continue
			}
			elements := &sdcpb.ChoiceCase{}
			for e := range c.DataChildren() {
				if sc.visible(e) {
					elements.Elements = append(elements.Elements, e.Name())
				}
			}
			cases[c.Name()] = elements
		}
		info.Choice[choice.Name()] = &sdcpb.ChoiceInfoChoice{Case: cases}
	}
	return info
}
