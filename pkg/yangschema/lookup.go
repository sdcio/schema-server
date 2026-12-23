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
	unsupported := false
	for _, m := range modules {
		n, hidden := sc.findNode(m, names)
		if n != nil {
			return sc.nodeElem(n, withDesc), nil
		}
		unsupported = unsupported || hidden
	}
	// a node wins over a module of the same name
	if len(names) == 1 && !qualified {
		for _, m := range modules {
			if m.Name() == names[0] {
				return containerElem(sc.moduleSchema(m, withDesc)), nil
			}
		}
	}
	if unsupported {
		return nil, UnsupportedError(strings.Join(names, "/"))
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

// findNode returns the node at names below p. If it is nil, unsupported tells
// whether the device does not support it or a node around it. The function ignores
// prefixes, as clients can send those that only the file with a leafref knows.
func (sc *Schema) findNode(p parent, names []string) (n yang.Node, unsupported bool) {
	name := names[0]
	if _, local, ok := strings.Cut(name, ":"); ok {
		name = local
	}
	n, unsupported = sc.child(p, name)
	if n == nil || len(names) == 1 {
		return n, unsupported
	}
	branch, ok := n.(yang.BranchNode)
	if !ok {
		return nil, false
	}
	return sc.findNode(branch, names[1:])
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
