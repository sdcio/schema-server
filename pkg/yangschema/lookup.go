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

	"github.com/sdcio/schema-server/pkg/utils"
)

// Elem returns the node at path. The first name can have the name or the prefix
// of its module in front.
func (sc *Schema) Elem(path *sdcpb.Path, withDesc bool) (*sdcpb.SchemaElem, error) {
	names := utils.ToStrings(path, false, true)
	if len(names) == 0 {
		return containerElem(sc.rootSchema()), nil
	}
	nodes, err := sc.findPath(sc.modulesFor(names[0]), names)
	if err != nil {
		// a node wins over a module of the same name
		if m := sc.module(names[0]); m != nil && len(names) == 1 {
			return containerElem(sc.moduleSchema(m, withDesc)), nil
		}
		return nil, err
	}
	return sc.nodeElem(nodes[len(nodes)-1], withDesc), nil
}

// module returns the module with this name, or nil.
func (sc *Schema) module(name string) *yang.Module {
	for _, m := range sc.modules {
		if m.Name() == name {
			return m
		}
	}
	return nil
}

// modulesOf returns the module with this name, or else those with this prefix,
// which need not be unique.
func (sc *Schema) modulesOf(prefix string) []*yang.Module {
	if m := sc.module(prefix); m != nil {
		return []*yang.Module{m}
	}
	var modules []*yang.Module
	for _, m := range sc.modules {
		if m.Prefix() == prefix {
			modules = append(modules, m)
		}
	}
	return modules
}

// modulesFor returns the modules that can have the first name of a path.
func (sc *Schema) modulesFor(first string) []*yang.Module {
	if prefix, _, qualified := strings.Cut(first, ":"); qualified {
		return sc.modulesOf(prefix)
	}
	return sc.modules
}

// findPath returns the nodes at names, from the first of modules that has them
// all. With an error it returns the most that one module has.
func (sc *Schema) findPath(modules []*yang.Module, names []string) ([]yang.Node, error) {
	var longest []yang.Node
	unsupported := false
	for _, m := range modules {
		nodes, hidden := sc.findNodes(m, names)
		if len(nodes) == len(names) {
			return nodes, nil
		}
		if len(nodes) > len(longest) {
			longest = nodes
		}
		unsupported = unsupported || hidden
	}
	if unsupported {
		return longest, UnsupportedError(strings.Join(names, "/"))
	}
	return longest, notFound(names)
}

// findNodes returns the nodes at names below p, as far as they exist. If the device
// does not support the next one, unsupported is true. The function ignores
// prefixes, as clients can send those that only the file with a leafref knows.
func (sc *Schema) findNodes(p parent, names []string) (nodes []yang.Node, unsupported bool) {
	for _, name := range names {
		if p == nil {
			return nodes, false
		}
		if _, local, ok := strings.Cut(name, ":"); ok {
			name = local
		}
		n, unsupported := sc.child(p, name)
		if n == nil {
			return nodes, unsupported
		}
		nodes = append(nodes, n)
		// nil if n has no children
		p, _ = n.(yang.BranchNode)
	}
	return nodes, false
}

// Walk calls fn for the root, the modules and all nodes, parents first.
func (sc *Schema) Walk(fn func(path []string, e *sdcpb.SchemaElem) error) error {
	if err := fn(nil, containerElem(sc.rootSchema())); err != nil {
		return err
	}
	for _, m := range sc.modules {
		path := []string{m.Name()}
		if err := fn(path, containerElem(sc.moduleSchema(m, true))); err != nil {
			return err
		}
		if err := sc.walkChildren(m, path, fn); err != nil {
			return err
		}
	}
	return nil
}

func (sc *Schema) walkChildren(p parent, path []string, fn func(path []string, e *sdcpb.SchemaElem) error) error {
	for n := range sc.children(p) {
		// a copy, because fn can keep the path
		nodePath := append(slices.Clip(path), n.Name())
		if err := fn(nodePath, sc.nodeElem(n, true)); err != nil {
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
