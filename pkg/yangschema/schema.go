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

// Package yangschema compiles YANG with yang-go and maps the result to the
// current protobuf. It is the only package that knows both, and phase 2 of the
// migration deletes the mapping.
//
//	modules.go      which files are part of the schema
//	type.go         types of leaves
//	leafref.go      leafrefs without a target
//	identity.go     the values of an identityref
//	leaf.go         leaves and leaf-lists
//	container.go    containers, lists and their children
//	node.go         what all nodes have in common, choices
//	hidden.go       which nodes clients see, unsupported nodes
//	names.go        equal names from several modules
//	lookup.go       the node at a path, all nodes
//	paths.go        lists of nodes and path functions
//	diagnostics.go  errors and warnings of the compiler
package yangschema

import (
	"context"
	"slices"
	"time"

	"github.com/sdcio/logger"
	"github.com/sdcio/yang-go/yang"

	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/utils"
)

// RootName is the name of the root node, whose children are the modules.
const RootName = "__root__"

// Schema implements store.CompiledSchema. It is not changed after Compile, so it
// needs no lock.
type Schema struct {
	config *config.SchemaConfig
	// modules are the implemented ones, in the order in which a name is looked up
	modules []*yang.Module
	// hidden has the nodes that clients do not see, but not those below them
	hidden map[yang.Node]hiddenBy
}

// Compile compiles the modules of cfg, which it does not change.
func Compile(ctx context.Context, cfg *config.SchemaConfig) (*Schema, error) {
	log := logger.FromContext(ctx).WithValues(
		"schema-name", cfg.Name,
		"schema-vendor", cfg.Vendor,
		"schema-version", cfg.Version,
	)
	now := time.Now()

	expanded := *cfg
	var err error
	expanded.Files, err = expandFiles(cfg.Files)
	if err != nil {
		return nil, err
	}
	fsys, err := newModelFS(expanded.Files, expanded.Directories)
	if err != nil {
		return nil, err
	}
	set, err := selectModules(&expanded, fsys)
	if err != nil {
		return nil, err
	}
	compiled, diags := yang.Compile(set, yang.CompileOptions{
		Policy: yang.CompilePolicy{Mode: yang.PolicyTolerant},
	})
	if err := checkDiagnostics(log, fsys, diags); err != nil {
		return nil, err
	}

	indexIdentities(compiled)
	sc := &Schema{config: &expanded}
	for m := range compiled.Modules() {
		if m.Conformance() == yang.ConformanceImplemented {
			sc.modules = append(sc.modules, m)
		}
	}
	slices.SortFunc(sc.modules, func(a, b *yang.Module) int {
		if utils.SortModulesAB(a.Name(), b.Name(), config.DeprioritizedModules) {
			return -1
		}
		return 1
	})
	sc.hideNodes(log)
	sc.warnMissingTargets(log)
	log.Info("schema parsed", "duration", time.Since(now).String())
	return sc, nil
}

// Config returns the configuration with Files expanded to single files.
func (sc *Schema) Config() *config.SchemaConfig {
	return sc.config
}
