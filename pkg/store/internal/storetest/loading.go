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

package storetest

import (
	"context"
	"strings"
	"testing"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"

	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/store"
)

// Gate holds the load of the schema with the name "held", either while it
// compiles or while it is saved.
type Gate struct {
	reached, open chan struct{}
	whileSaving   bool
}

func NewGate(whileSaving bool) *Gate {
	return &Gate{reached: make(chan struct{}), open: make(chan struct{}), whileSaving: whileSaving}
}

func (g *Gate) hold() {
	close(g.reached)
	<-g.open
}

// Compile is a CompileFunc.
func (g *Gate) Compile(ctx context.Context, cfg *config.SchemaConfig) (store.CompiledSchema, error) {
	held := cfg.Name == "held"
	if held && !g.whileSaving {
		g.hold()
	}
	sc, err := store.Compile(ctx, cfg)
	if err != nil || !held || !g.whileSaving {
		return sc, err
	}
	return heldSchema{sc, g}, nil
}

// heldSchema is held in Walk, which only the persistent store calls.
type heldSchema struct {
	store.CompiledSchema
	gate *Gate
}

func (sc heldSchema) Walk(fn func([]string, *sdcpb.SchemaElem) error) error {
	first := true
	return sc.CompiledSchema.Walk(func(path []string, e *sdcpb.SchemaElem) error {
		if first {
			first = false
			sc.gate.hold()
		}
		return fn(path, e)
	})
}

// RunWhileLoading tests an empty store that loads one schema at a time with the
// compiler of the gate.
func RunWhileLoading(t *testing.T, s store.Store, gate *Gate) {
	ctx := context.Background()
	if _, err := s.CreateSchema(ctx, CreateRequest()); err != nil {
		t.Fatal(err)
	}
	loaded := make(chan error, 1)
	go func() {
		loaded <- s.LoadSchema(ctx, &config.SchemaConfig{
			Name: "held", Vendor: "sdcio", Version: "1.0", Files: []string{testdata("")},
		})
	}()
	select {
	case <-gate.reached:
	case err := <-loaded:
		t.Fatalf("LoadSchema() was not held, error %v", err)
	}

	t.Run("queries", func(t *testing.T) { RunQueries(t, s) })

	// whatever has to wait fails at once
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	other := CreateRequest()
	other.Schema.Name = "other"
	for name, load := range map[string]func() error{
		"CreateSchema": func() error {
			_, err := s.CreateSchema(cancelled, other)
			return err
		},
		"ReloadSchema": func() error {
			_, err := s.ReloadSchema(cancelled, &sdcpb.ReloadSchemaRequest{Schema: Schema()})
			return err
		},
		"LoadSchema": func() error {
			return s.LoadSchema(cancelled, &config.SchemaConfig{Name: "other", Vendor: "sdcio", Version: "1.0"})
		},
	} {
		if err := load(); err == nil || !strings.Contains(err.Error(), "waiting") {
			t.Errorf("%s() error = %v, want one that says that it was waiting", name, err)
		}
	}

	close(gate.open)
	if err := <-loaded; err != nil {
		t.Fatal(err)
	}
	if !s.HasSchema(store.SchemaKey{Name: "held", Vendor: "sdcio", Version: "1.0"}) {
		t.Error("the held schema is missing")
	}
	if _, err := s.CreateSchema(ctx, other); err != nil {
		t.Errorf("CreateSchema() after the held schema: %v", err)
	}
	if _, err := s.ReloadSchema(ctx, &sdcpb.ReloadSchemaRequest{Schema: Schema()}); err != nil {
		t.Errorf("ReloadSchema() after the held schema: %v", err)
	}
}
