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

package store

import (
	"context"
	"iter"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"

	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/schema"
)

// CompiledSchema is what a store needs from a YANG compiler. It has no types of
// the compiler, so that the compiler can be replaced.
//
// Choices and cases are not nodes here. An empty path is the root, whose
// children are the modules.
type CompiledSchema interface {
	// Config returns the configuration that the schema was compiled from, with
	// Files expanded to single files. It must not be modified.
	Config() *config.SchemaConfig

	// Elem returns the node at path. The first path element can have a prefix.
	// The error for an unsupported node says so.
	Elem(path *sdcpb.Path, withDesc bool) (*sdcpb.SchemaElem, error)
	// ElemsOnPath returns the nodes from the top level down to path. If there
	// is an error, it still returns the nodes that it found, with nil for a
	// node that could not be converted.
	ElemsOnPath(path *sdcpb.Path, withDesc bool) ([]*sdcpb.SchemaElem, error)
	// Walk calls fn for every node, in no particular order, and stops at the
	// first error. The path is the name of the module followed by those of the
	// node and its ancestors. The nodes have their descriptions.
	Walk(fn func(path []string, e *sdcpb.SchemaElem) error) error

	// Unsupported returns the paths of the nodes that the device does not
	// support, in the form that Walk has. Neither Walk nor lists of nodes have
	// them. Those below another one are left out.
	Unsupported() iter.Seq[[]string]

	// ToPath converts a list of node names and key values to a path.
	ToPath(elems []string) (*sdcpb.Path, error)
	// ExpandPath returns the paths of all leaves and leaf-lists below path.
	ExpandPath(path *sdcpb.Path, dt sdcpb.DataType) ([]*sdcpb.Path, error)
}

// CompileFunc compiles the modules of a configuration.
type CompileFunc func(ctx context.Context, cfg *config.SchemaConfig) (CompiledSchema, error)

// Compile is the CompileFunc that the stores use. This is the only place that
// chooses the compiler. It has no limit, so load schemas with a Loader.
func Compile(ctx context.Context, cfg *config.SchemaConfig) (CompiledSchema, error) {
	sc, err := schema.NewSchema(ctx, cfg)
	if err != nil {
		// not sc, a nil *Schema would be a non-nil interface
		return nil, err
	}
	return sc, nil
}
