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

	"github.com/go-logr/logr"
	"github.com/sdcio/yang-go/yang"
)

// missingTargets finds the leafrefs without a target, for which clients get the
// type string.
type missingTargets struct {
	seen     map[yang.Node]bool
	count    int
	examples []string
}

func (sc *Schema) warnMissingTargets(log logr.Logger) {
	m := &missingTargets{seen: map[yang.Node]bool{}}
	for _, module := range sc.modules {
		m.below(sc, module)
	}
	if m.count > 0 {
		log.Info("leafrefs have no target, the type string is used for it",
			"count", m.count, "examples", m.examples)
	}
}

func (m *missingTargets) below(sc *Schema, p parent) {
	for n := range sc.children(p) {
		if t := leafTypeOf(n); t != nil {
			m.leaf(n, t)
		}
		if branch, ok := n.(yang.BranchNode); ok {
			m.below(sc, branch)
		}
	}
}

func (m *missingTargets) leaf(n yang.Node, t *yang.Type) {
	if !m.seen[n] {
		m.seen[n] = true
		m.find(n, t)
	}
}

// find also follows the targets, because clients see their types even if the
// nodes are hidden.
func (m *missingTargets) find(n yang.Node, t *yang.Type) {
	switch t.BuiltinKind() {
	case yang.BuiltinUnion:
		for member := range t.Effective().UnionMembers() {
			m.find(n, member)
		}
	case yang.BuiltinLeafRef:
		path := t.LeafrefPath()
		if path.Target != nil {
			m.leaf(path.Target, leafTypeOf(path.Target))
			return
		}
		m.count++
		if len(m.examples) < maxExamples {
			example := fmt.Sprintf("%s to %s", n.SchemaPath(), path.Raw)
			if td := t.Typedef(); td != nil {
				example += fmt.Sprintf(" from typedef %s:%s", td.Module().Name(), td.Name())
			}
			m.examples = append(m.examples, example)
		}
	}
}
