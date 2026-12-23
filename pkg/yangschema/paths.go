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
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"github.com/sdcio/yang-go/yang"
	"google.golang.org/protobuf/proto"

	"github.com/sdcio/schema-server/pkg/utils"
)

// The persistent store does not use the functions in this file. It has its own,
// which read the db.

// ElemsOnPath returns the nodes from the top level down to path, also if only some
// of them exist. The name of a module can be in front, but the module is not one of
// the nodes.
func (sc *Schema) ElemsOnPath(path *sdcpb.Path, withDesc bool) ([]*sdcpb.SchemaElem, error) {
	names := utils.ToStrings(path, false, true)
	if len(names) == 0 {
		return []*sdcpb.SchemaElem{containerElem(sc.rootSchema())}, nil
	}
	var nodes []yang.Node
	var err error
	m := sc.module(names[0])
	if m != nil {
		nodes, err = sc.findPath([]*yang.Module{m}, names[1:])
	}
	// it can also be a node with the name of a module
	if m == nil || err != nil && len(nodes) == 0 {
		nodes, err = sc.findPath(sc.modulesFor(names[0]), names)
	}
	elems := make([]*sdcpb.SchemaElem, 0, len(nodes))
	for _, n := range nodes {
		elems = append(elems, sc.nodeElem(n, withDesc))
	}
	return elems, err
}

// ToPath converts names of nodes, each followed by the values of its keys or by
// the value of a leaf-list, to a path. The values of keys are in the order of the
// names of the keys, and the last ones can be missing.
func (sc *Schema) ToPath(elems []string) (*sdcpb.Path, error) {
	if len(elems) == 0 {
		return &sdcpb.Path{}, nil
	}
	prefix, name, qualified := strings.Cut(elems[0], ":")
	module := sc.module(prefix)
	modules := sc.modules
	if qualified {
		// clients can send a prefix that only the file with a leafref knows
		if ms := sc.modulesOf(prefix); len(ms) > 0 {
			modules = ms
		}
	} else {
		name = prefix
		// a node with the name of its module gets the module in front
		if module != nil {
			if n, _ := sc.child(module, name); n != nil {
				modules = []*yang.Module{module}
			} else {
				module = nil
			}
		}
	}

	elems = slices.Concat([]string{name}, elems[1:])
	var firstErr error
	for _, m := range modules {
		p, err := sc.toPath(m, elems)
		if err == nil {
			if module != nil {
				p.Elem[0].Name = module.Name() + ":" + name
			}
			return p, nil
		}
		if firstErr == nil || isUnsupported(err) && !isUnsupported(firstErr) {
			firstErr = err
		}
	}
	return nil, cmp.Or(firstErr, notFound(elems))
}

func (sc *Schema) toPath(p parent, elems []string) (*sdcpb.Path, error) {
	path := &sdcpb.Path{}
	var names []string
	for len(elems) > 0 {
		name := elems[0]
		elems = elems[1:]
		names = append(names, name)
		if p == nil {
			return nil, notFound(names)
		}
		n, unsupported := sc.child(p, name)
		if unsupported {
			return nil, UnsupportedError(strings.Join(names, "/"))
		}
		if n == nil {
			return nil, notFound(names)
		}
		pe := &sdcpb.PathElem{Name: name, Key: map[string]string{}}
		path.Elem = append(path.Elem, pe)
		var keys []string
		switch n := n.(type) {
		case *yang.List:
			keys = sc.keyNames(n)
			slices.Sort(keys)
		case *yang.LeafList:
			keys = []string{name}
		}
		for _, key := range keys[:min(len(keys), len(elems))] {
			pe.Key[key] = elems[0]
			elems = elems[1:]
		}
		// nil if n has no children
		p, _ = n.(yang.BranchNode)
	}
	return path, nil
}

// ExpandPath returns the paths of the leaves and leaf-lists below path that have
// the type dt, without the keys of lists. Keys without a value get a wildcard, also
// those in path. A path to a leaf is returned whatever its type is, and one to a
// leaf-list has no result.
func (sc *Schema) ExpandPath(path *sdcpb.Path, dt sdcpb.DataType) ([]*sdcpb.Path, error) {
	e := &expansion{sc: sc, dataType: dt}
	names := utils.ToStrings(path, false, true)
	if len(names) == 0 {
		for _, m := range sc.modules {
			e.below(m, []*sdcpb.PathElem{{Name: m.Name()}})
		}
		return e.paths, nil
	}
	path = proto.Clone(path).(*sdcpb.Path)
	nodes, err := sc.findPath(sc.modulesFor(names[0]), names)
	if err != nil {
		// a node wins over a module of the same name
		if m := sc.module(names[0]); m != nil && len(names) == 1 {
			e.below(m, path.GetElem())
			return e.paths, nil
		}
		return nil, err
	}
	for i, n := range nodes {
		if list, ok := n.(*yang.List); ok {
			sc.addKeys(path.GetElem()[i], list)
		}
	}
	switch n := nodes[len(nodes)-1].(type) {
	case *yang.Leaf:
		return []*sdcpb.Path{path}, nil
	case yang.BranchNode:
		e.below(n, path.GetElem())
	}
	return e.paths, nil
}

type expansion struct {
	sc       *Schema
	dataType sdcpb.DataType
	paths    []*sdcpb.Path
}

// below adds the paths below p, whose own path is elems.
func (e *expansion) below(p parent, elems []*sdcpb.PathElem) {
	for n := range e.sc.children(p) {
		pe := &sdcpb.PathElem{Name: n.Name()}
		// a copy, because the siblings use the same elements
		path := append(slices.Clip(elems), pe)
		switch n := n.(type) {
		case *yang.Leaf:
			if !n.IsKey() {
				e.add(n, path)
			}
		case *yang.LeafList:
			e.add(n, path)
		case yang.BranchNode:
			if list, ok := n.(*yang.List); ok {
				e.sc.addKeys(pe, list)
			}
			e.below(n, path)
		}
	}
}

func (e *expansion) add(n yang.Node, elems []*sdcpb.PathElem) {
	if e.dataType == sdcpb.DataType_CONFIG && !n.Config() || e.dataType == sdcpb.DataType_STATE && n.Config() {
		return
	}
	e.paths = append(e.paths, &sdcpb.Path{Elem: elems})
}

// addKeys adds a wildcard for each key of n that pe does not have.
func (sc *Schema) addKeys(pe *sdcpb.PathElem, n *yang.List) {
	for _, key := range sc.keyNames(n) {
		if pe.Key == nil {
			pe.Key = map[string]string{}
		}
		if _, ok := pe.Key[key]; !ok {
			pe.Key[key] = "*"
		}
	}
}

func (sc *Schema) keyNames(n *yang.List) []string {
	var names []string
	for key := range sc.keys(n) {
		names = append(names, key.Name())
	}
	return names
}

func notFound(names []string) error {
	return fmt.Errorf("schema entry %q not found", strings.Join(names, "/"))
}

func isUnsupported(err error) bool {
	var unsupported UnsupportedError
	return errors.As(err, &unsupported)
}
