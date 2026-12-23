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
	"math"
	"slices"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"github.com/sdcio/yang-go/yang"
)

// rootSchema has one child for each module.
func (sc *Schema) rootSchema() *sdcpb.ContainerSchema {
	c := &sdcpb.ContainerSchema{Name: RootName}
	for _, m := range sc.modules {
		c.Children = append(c.Children, m.Name())
	}
	slices.Sort(c.Children)
	return c
}

// moduleSchema returns a module as the container of its top-level nodes.
func (sc *Schema) moduleSchema(m *yang.Module, withDesc bool) *sdcpb.ContainerSchema {
	c := &sdcpb.ContainerSchema{
		Name:       m.Name(),
		Namespace:  m.Namespace(),
		Prefix:     m.Prefix(),
		ModuleName: m.Name(),
	}
	if withDesc {
		c.Description = m.Description()
	}
	sc.addChildren(c, m, withDesc)
	return c
}

func (sc *Schema) containerSchema(n *yang.Container, withDesc bool) *sdcpb.ContainerSchema {
	c := sc.branchSchema(n, withDesc)
	_, c.IsPresence = n.Presence()
	return c
}

func (sc *Schema) listSchema(n *yang.List, withDesc bool) *sdcpb.ContainerSchema {
	c := sc.branchSchema(n, withDesc)
	for key := range n.Keys() {
		if sc.visible(key) {
			c.Keys = append(c.Keys, sc.leafSchema(key, withDesc))
		}
	}
	c.MinElements = n.MinElements()
	c.MaxElements = maxElements(n.MaxElements())
	c.IsUserOrdered = n.OrderedByUser()
	return c
}

// maxElements returns the largest number if there is no limit, as clients expect.
func maxElements(n uint64, bounded bool) uint64 {
	if !bounded {
		return math.MaxUint64
	}
	return n
}

// branchSchema returns what containers and lists have in common.
func (sc *Schema) branchSchema(n yang.BranchNode, withDesc bool) *sdcpb.ContainerSchema {
	c := commonSchema(n, withDesc)
	sc.addChildren(c, n, withDesc)
	return c
}

// commonSchema returns what does not depend on the children. This is all there
// is for anydata and anyxml, which the protobuf can only show as containers.
func commonSchema(n yang.Node, withDesc bool) *sdcpb.ContainerSchema {
	return &sdcpb.ContainerSchema{
		Name:           n.Name(),
		Description:    description(n, withDesc),
		Namespace:      n.Namespace(),
		Prefix:         n.Module().Prefix(),
		ModuleName:     n.Module().Name(),
		MustStatements: mustStatements(n),
		IfFeature:      ifFeatures(n),
		IsState:        !n.Config(),
	}
}

// addChildren sets everything in c that comes from the nodes below p, except the
// keys, whose order only the list knows.
func (sc *Schema) addChildren(c *sdcpb.ContainerSchema, p parent, withDesc bool) {
	c.ChoiceInfo = sc.choiceInfo(p)
	c.MandatoryChildren = sc.mandatoryChildren(p)
	for n := range sc.children(p) {
		switch n := n.(type) {
		case *yang.Leaf:
			if n.IsKey() {
				continue
			}
			l := sc.leafSchema(n, withDesc)
			c.Fields = append(c.Fields, l)
			if l.Default != "" {
				c.ChildsWithDefaults = append(c.ChildsWithDefaults, l.Name)
			}
		case *yang.LeafList:
			l := leafListSchema(n, withDesc)
			c.Leaflists = append(c.Leaflists, l)
			if len(l.Defaults) > 0 {
				c.ChildsWithDefaults = append(c.ChildsWithDefaults, l.Name)
			}
		default:
			c.Children = append(c.Children, n.Name())
		}
	}
	slices.Sort(c.Children)
}

// mandatoryChildren returns the mandatory leaves, choices, anydata and anyxml
// directly below p. Those in a case are left out, because they are mandatory only
// if the case is used, and clients expect all in this list to exist. For the same
// reason a choice is left out if clients see none of its nodes.
func (sc *Schema) mandatoryChildren(p parent) []*sdcpb.MandatoryChild {
	var mandatory []*sdcpb.MandatoryChild
	for n := range p.SchemaChildren() {
		m, ok := n.(interface{ Mandatory() bool })
		if !ok || !m.Mandatory() || !sc.visible(n) {
			continue
		}
		if choice, ok := n.(*yang.Choice); !ok || sc.hasVisibleNode(choice) {
			mandatory = append(mandatory, &sdcpb.MandatoryChild{Name: n.Name(), IsState: !n.Config()})
		}
	}
	return mandatory
}

func (sc *Schema) hasVisibleNode(choice *yang.Choice) bool {
	for n := range choice.DataChildren() {
		if sc.visible(n) {
			return true
		}
	}
	return false
}
