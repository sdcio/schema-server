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

	"github.com/go-logr/logr"
	"github.com/sdcio/logger"
	"github.com/sdcio/yang-go/yang"

	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/utils"
)

// maxExamples limits the length of a warning about nodes.
const maxExamples = 10

// equalNames finds nodes that have the same name and different modules. Clients
// use plain names, so they can reach only one of them.
type equalNames struct {
	log    logr.Logger
	hidden map[yang.Node]hiddenBy

	count    int
	examples []string
}

// reportTopLevel hides nothing, because the name of the module can be in front of
// that of a node at the top level. Without it, the first module that has the whole
// path is used.
func (e *equalNames) reportTopLevel(modules []*yang.Module) {
	top := map[string]yang.Node{}
	for _, m := range modules {
		for n := range m.DataChildren() {
			if e.hidden[n] != 0 {
				continue
			}
			if first, ok := top[n.Name()]; ok {
				e.report(first, n)
				continue
			}
			top[n.Name()] = n
		}
	}
}

func (e *equalNames) warn() {
	if e.count > 0 {
		e.log.Info("several modules use the same names, plain names refer to the first node",
			"count", e.count, "examples", e.examples)
	}
}

// choose hides all but one of the visible nodes with the same name. The one of
// module wins, then the first in the order of the modules.
func (e *equalNames) choose(nodes iter.Seq[yang.Node], module *yang.Module) {
	// the names within one module are unique
	if !hasOtherModule(nodes, module) {
		return
	}
	winners := map[string]yang.Node{}
	var losers []yang.Node
	for n := range nodes {
		if e.hidden[n] != 0 {
			continue
		}
		winner, ok := winners[n.Name()]
		switch {
		case !ok:
			winners[n.Name()] = n
		case comesBefore(n, winner, module):
			winners[n.Name()] = n
			losers = append(losers, winner)
		default:
			losers = append(losers, n)
		}
	}
	for _, n := range losers {
		e.hidden[n] = byEqualName
		e.report(winners[n.Name()], n)
	}
}

func hasOtherModule(nodes iter.Seq[yang.Node], module *yang.Module) bool {
	for n := range nodes {
		if n.Module() != module {
			return true
		}
	}
	return false
}

func comesBefore(a, b yang.Node, module *yang.Module) bool {
	if a.Module() == module || b.Module() == module {
		return a.Module() == module
	}
	return utils.SortModulesAB(a.Module().Name(), b.Module().Name(), config.DeprioritizedModules)
}

func (e *equalNames) report(winner, loser yang.Node) {
	e.count++
	if len(e.examples) < maxExamples {
		e.examples = append(e.examples, fmt.Sprintf("%s before %s", winner.SchemaPath(), loser.SchemaPath()))
	}
	if log := e.log.V(logger.VDebug); log.Enabled() {
		log.Info("several modules use the same name", "first", winner.SchemaPath(), "other", loser.SchemaPath())
	}
}
