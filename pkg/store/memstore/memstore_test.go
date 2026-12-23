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

package memstore

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"

	"github.com/sdcio/schema-server/pkg/store"
	"github.com/sdcio/schema-server/pkg/store/internal/storetest"
)

func TestStore(t *testing.T) {
	storetest.Run(t, New())
	t.Run("yang-go", func(t *testing.T) { storetest.Run(t, New(store.WithCompiler(storetest.CompileYangGo))) })
}

func newStore(compile store.CompileFunc) storetest.NewStore {
	return func(*testing.T) store.Store {
		return New(store.WithCompiler(compile))
	}
}

func TestStore_WhileLoading(t *testing.T) {
	gate := storetest.NewGate(false)
	storetest.RunWhileLoading(t, New(store.WithCompiler(gate.Compile), store.WithMaxParallelLoads(1)), gate)
}

func TestStore_SmallModule(t *testing.T) {
	storetest.RunSmallModule(t, newStore(store.Compile))
}

func TestStore_Types(t *testing.T) {
	storetest.RunTypes(t, newStore(store.Compile))
}

func TestStore_Paths(t *testing.T) {
	t.Run("goyang", func(t *testing.T) { storetest.RunPaths(t, newStore(store.Compile), false) })
	t.Run("yang-go", func(t *testing.T) { storetest.RunYangGoPaths(t, newStore(storetest.CompileYangGo), false) })
}

func TestStore_YangGo(t *testing.T) {
	storetest.RunYangGo(t, newStore(storetest.CompileYangGo))
}

// Reload compiles the configuration of the schema that it replaces, so neither
// compiler may spoil it.
func TestReloadSchemaAfterFailedReload(t *testing.T) {
	t.Run("goyang", func(t *testing.T) { testReloadAfterFailedReload(t, newStore(store.Compile)) })
	t.Run("yang-go", func(t *testing.T) { testReloadAfterFailedReload(t, newStore(storetest.CompileYangGo)) })
}

func testReloadAfterFailedReload(t *testing.T, newStore storetest.NewStore) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "small.yang")
	writeModule := func() {
		t.Helper()
		module := `module small { namespace "urn:small"; prefix s; leaf value { type string; } }`
		if err := os.WriteFile(file, []byte(module), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeModule()

	s := newStore(t)
	sc := &sdcpb.Schema{Name: "small", Vendor: "test", Version: "1.0"}
	if _, err := s.CreateSchema(ctx, &sdcpb.CreateSchemaRequest{Schema: sc, File: []string{file}}); err != nil {
		t.Fatalf("CreateSchema() returned unexpected error: %v", err)
	}

	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReloadSchema(ctx, &sdcpb.ReloadSchemaRequest{Schema: sc}); err == nil {
		t.Fatal("ReloadSchema() expected an error for a missing file, got nil")
	}

	writeModule()
	if _, err := s.ReloadSchema(ctx, &sdcpb.ReloadSchemaRequest{Schema: sc}); err != nil {
		t.Fatalf("ReloadSchema() returned unexpected error: %v", err)
	}
	_, err := s.GetSchema(ctx, &sdcpb.GetSchemaRequest{
		Schema: sc,
		Path:   &sdcpb.Path{Elem: []*sdcpb.PathElem{{Name: "value"}}},
	})
	if err != nil {
		t.Errorf("GetSchema() after the second reload returned unexpected error: %v", err)
	}
}
