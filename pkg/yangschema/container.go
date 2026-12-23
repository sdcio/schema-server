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
func moduleSchema(m *yang.Module, withDesc bool) (*sdcpb.ContainerSchema, error) {
	c := &sdcpb.ContainerSchema{
		Name:       m.Name(),
		Namespace:  m.Namespace(),
		Prefix:     m.Prefix(),
		ModuleName: m.Name(),
	}
	if withDesc {
		c.Description = moduleDescription(m)
	}
	if err := addChildren(c, m, withDesc); err != nil {
		return nil, err
	}
	return c, nil
}

// moduleDescription reads the source, because yang-go has no function for it.
func moduleDescription(m *yang.Module) string {
	for source := range m.Statements() {
		for _, s := range source.Substatements {
			if s.Prefix == "" && s.Keyword == "description" {
				return s.Argument
			}
		}
		// the sources that follow are submodules
		break
	}
	return ""
}

func containerSchema(n *yang.Container, withDesc bool) (*sdcpb.ContainerSchema, error) {
	c, err := branchSchema(n, withDesc)
	if err != nil {
		return nil, err
	}
	_, c.IsPresence = n.Presence()
	return c, nil
}

func listSchema(n *yang.List, withDesc bool) (*sdcpb.ContainerSchema, error) {
	c, err := branchSchema(n, withDesc)
	if err != nil {
		return nil, err
	}
	for key := range n.Keys() {
		l, err := leafSchema(key, withDesc)
		if err != nil {
			return nil, err
		}
		c.Keys = append(c.Keys, l)
	}
	c.MinElements = n.MinElements()
	c.MaxElements = maxElements(n.MaxElements())
	c.IsUserOrdered = n.OrderedByUser()
	return c, nil
}

// maxElements returns the largest number if there is no limit, as clients expect.
func maxElements(n uint64, bounded bool) uint64 {
	if !bounded {
		return math.MaxUint64
	}
	return n
}

// branchSchema returns what containers and lists have in common.
func branchSchema(n yang.BranchNode, withDesc bool) (*sdcpb.ContainerSchema, error) {
	must, err := mustStatements(n)
	if err != nil {
		return nil, err
	}
	features, err := ifFeatures(n)
	if err != nil {
		return nil, err
	}
	c := &sdcpb.ContainerSchema{
		Name:           n.Name(),
		Description:    description(n, withDesc),
		Namespace:      n.Namespace(),
		Prefix:         n.Module().Prefix(),
		ModuleName:     n.Module().Name(),
		MustStatements: must,
		IfFeature:      features,
		IsState:        !n.Config(),
	}
	if err := addChildren(c, n, withDesc); err != nil {
		return nil, err
	}
	return c, nil
}

// addChildren sets everything in c that comes from the nodes below p, except the
// keys, whose order only the list knows.
func addChildren(c *sdcpb.ContainerSchema, p parent, withDesc bool) error {
	var err error
	c.ChoiceInfo, err = choiceInfo(p)
	if err != nil {
		return err
	}
	nodes, err := children(p)
	if err != nil {
		return err
	}
	for _, n := range nodes {
		switch n := n.(type) {
		case *yang.Leaf:
			if n.Mandatory() {
				c.MandatoryChildren = append(c.MandatoryChildren,
					&sdcpb.MandatoryChild{Name: n.Name(), IsState: !n.Config()})
			}
			if n.IsKey() {
				continue
			}
			l, err := leafSchema(n, withDesc)
			if err != nil {
				return err
			}
			c.Fields = append(c.Fields, l)
			if l.Default != "" {
				c.ChildsWithDefaults = append(c.ChildsWithDefaults, l.Name)
			}
		case *yang.LeafList:
			l, err := leafListSchema(n, withDesc)
			if err != nil {
				return err
			}
			c.Leaflists = append(c.Leaflists, l)
			if len(l.Defaults) > 0 {
				c.ChildsWithDefaults = append(c.ChildsWithDefaults, l.Name)
			}
		case *yang.Container, *yang.List:
			c.Children = append(c.Children, n.Name())
		default:
			return notImplemented(n, "anydata or anyxml", "06")
		}
	}
	slices.Sort(c.Children)
	return nil
}
