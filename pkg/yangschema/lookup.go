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
	"slices"
	"strings"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"github.com/sdcio/yang-go/yang"

	"github.com/sdcio/schema-server/pkg/utils"
)

// Elem returns the node at path. The first name can have the name or the prefix
// of its module in front.
func (sc *Schema) Elem(path *sdcpb.Path, withDesc bool) (*sdcpb.SchemaElem, error) {
	names := utils.ToStrings(path, false, true)
	if len(names) == 0 {
		return containerElem(sc.rootSchema()), nil
	}
	prefix, _, qualified := strings.Cut(names[0], ":")
	modules := sc.modules
	if qualified {
		modules = sc.modulesOf(prefix)
	}
	for _, m := range modules {
		n, err := sc.findNode(m, names)
		if err != nil {
			return nil, err
		}
		if n != nil {
			return sc.nodeElem(n, withDesc)
		}
	}
	// a node wins over a module of the same name
	if len(names) == 1 && !qualified {
		for _, m := range modules {
			if m.Name() == names[0] {
				return sc.moduleElem(m, withDesc)
			}
		}
	}
	return nil, fmt.Errorf("schema entry %q not found", strings.Join(names, "/"))
}

// modulesOf returns the module with this name, or else those with this prefix,
// which need not be unique.
func (sc *Schema) modulesOf(prefix string) []*yang.Module {
	var modules []*yang.Module
	for _, m := range sc.modules {
		if m.Name() == prefix {
			return []*yang.Module{m}
		}
		if m.Prefix() == prefix {
			modules = append(modules, m)
		}
	}
	return modules
}

// findNode returns the node at names below p, or nil. It ignores prefixes, as
// clients can send those that only the file with a leafref knows.
func (sc *Schema) findNode(p parent, names []string) (yang.Node, error) {
	name := names[0]
	if _, local, ok := strings.Cut(name, ":"); ok {
		name = local
	}
	n, err := sc.child(p, name)
	if n == nil || err != nil || len(names) == 1 {
		return n, err
	}
	branch, ok := n.(yang.BranchNode)
	if !ok {
		return nil, nil
	}
	return sc.findNode(branch, names[1:])
}

func (sc *Schema) moduleElem(m *yang.Module, withDesc bool) (*sdcpb.SchemaElem, error) {
	c, err := sc.moduleSchema(m, withDesc)
	if err != nil {
		return nil, err
	}
	return containerElem(c), nil
}

// Walk calls fn for the root, the modules and all nodes, parents first.
func (sc *Schema) Walk(fn func(path []string, e *sdcpb.SchemaElem) error) error {
	if err := fn(nil, containerElem(sc.rootSchema())); err != nil {
		return err
	}
	for _, m := range sc.modules {
		e, err := sc.moduleElem(m, true)
		if err != nil {
			return err
		}
		path := []string{m.Name()}
		if err := fn(path, e); err != nil {
			return err
		}
		if err := sc.walkChildren(m, path, fn); err != nil {
			return err
		}
	}
	return nil
}

func (sc *Schema) walkChildren(p parent, path []string, fn func(path []string, e *sdcpb.SchemaElem) error) error {
	nodes, err := sc.children(p)
	if err != nil {
		return err
	}
	for _, n := range nodes {
		e, err := sc.nodeElem(n, true)
		if err != nil {
			return err
		}
		// a copy, because fn can keep the path
		nodePath := append(slices.Clip(path), n.Name())
		if err := fn(nodePath, e); err != nil {
			return err
		}
		if branch, ok := n.(yang.BranchNode); ok {
			if err := sc.walkChildren(branch, nodePath, fn); err != nil {
				return err
			}
		}
	}
	return nil
}
