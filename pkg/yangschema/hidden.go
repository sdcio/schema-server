// Copyright 2026 Nokia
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
	"slices"

	"github.com/go-logr/logr"
	"github.com/sdcio/yang-go/yang"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// hiddenBy is the reason why clients do not see a node.
type hiddenBy uint8

const (
	// byEqualName is a node that loses its name to one of another module
	byEqualName hiddenBy = iota + 1
	// byDeviation is an unsupported node
	byDeviation
)

// UnsupportedError is the error for the path of a node that a deviation marks as
// not supported, or of one below it.
type UnsupportedError string

// The text must not have "not found", which config-server takes for a datastore
// that does not exist.
func (e UnsupportedError) Error() string {
	return fmt.Sprintf("the device does not support %q, a deviation marks it as not-supported", string(e))
}

// GRPCStatus has a code that clients do not try again, and that is not the one of
// an unknown path. NotFound would be a missing datastore for config-server.
func (e UnsupportedError) GRPCStatus() *status.Status {
	return status.New(codes.InvalidArgument, e.Error())
}

// hideNodes decides what clients see of the schema, once for all, so that lookups
// are fast and everything agrees. It has to run before the schema is used.
func (sc *Schema) hideNodes(log logr.Logger) {
	sc.hidden = map[yang.Node]hiddenBy{}
	e := &equalNames{log: log, hidden: sc.hidden}
	for _, m := range sc.modules {
		sc.hideBelow(e, m, m)
	}
	e.reportTopLevel(sc.modules)
	e.warn()
}

// hideBelow handles the nodes below p, which belongs to module. Those below a
// hidden node cannot be reached, so they do not matter.
func (sc *Schema) hideBelow(e *equalNames, p parent, module *yang.Module) {
	// before the names, so that an unsupported node hides no other one
	sc.hideUnsupported(p.DataChildren())
	sc.hideUnsupported(p.SchemaChildren())
	e.choose(p.DataChildren(), module)

	var choices []yang.Node
	for n := range p.SchemaChildren() {
		if n.Kind() == yang.KindChoice {
			choices = append(choices, n)
		}
	}
	e.choose(slices.Values(choices), module)
	for _, n := range choices {
		if choice := n.(*yang.Choice); sc.visible(n) {
			sc.hideUnsupported(choice.SchemaChildren())
			e.choose(choice.SchemaChildren(), choice.Module())
		}
	}

	for n := range p.DataChildren() {
		if branch, ok := n.(yang.BranchNode); ok && sc.visible(n) {
			sc.hideBelow(e, branch, branch.Module())
		}
	}
}

func (sc *Schema) hideUnsupported(nodes iter.Seq[yang.Node]) {
	for n := range nodes {
		if n.DeviatedNotSupported() {
			sc.hidden[n] = byDeviation
		}
	}
}

// visible reports whether clients see n. The nodes around n must be visible.
func (sc *Schema) visible(n yang.Node) bool {
	return sc.hidden[n] == 0
}

// children returns the data nodes below p that clients see. Everything that
// lists nodes uses it, and child to look up one of them.
func (sc *Schema) children(p parent) iter.Seq[yang.Node] {
	return func(yield func(yang.Node) bool) {
		for n := range p.DataChildren() {
			if sc.visible(n) && !yield(n) {
				return
			}
		}
	}
}

// keys returns the keys of n that clients see, in the order of the key statement.
func (sc *Schema) keys(n *yang.List) iter.Seq[*yang.Leaf] {
	return func(yield func(*yang.Leaf) bool) {
		for key := range n.Keys() {
			if sc.visible(key) && !yield(key) {
				return
			}
		}
	}
}

// child returns the one of children with this name. If it is nil, unsupported
// tells whether the device does not support the node.
func (sc *Schema) child(p parent, name string) (child yang.Node, unsupported bool) {
	for n := range p.DataChildren() {
		if n.Name() != name {
			continue
		}
		if sc.visible(n) {
			return n, false
		}
		unsupported = unsupported || sc.hidden[n] == byDeviation
	}
	return nil, unsupported
}

// Unsupported returns the paths of the unsupported nodes, as Walk does for the
// others, but not of those below another one.
func (sc *Schema) Unsupported() iter.Seq[[]string] {
	return func(yield func([]string) bool) {
		for _, m := range sc.modules {
			if !sc.unsupportedBelow(m, []string{m.Name()}, yield) {
				return
			}
		}
	}
}

func (sc *Schema) unsupportedBelow(p parent, path []string, yield func([]string) bool) bool {
	for n := range p.DataChildren() {
		// a copy, because yield can keep the path
		nodePath := append(slices.Clip(path), n.Name())
		if sc.visible(n) {
			if branch, ok := n.(yang.BranchNode); ok && !sc.unsupportedBelow(branch, nodePath, yield) {
				return false
			}
			continue
		}
		if other, unsupported := sc.child(p, n.Name()); other == nil && unsupported && !yield(nodePath) {
			return false
		}
	}
	return true
}
