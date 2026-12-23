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

package persiststore_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"

	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/store"
	"github.com/sdcio/schema-server/pkg/store/persiststore"
)

func newStore(t *testing.T, cfg *config.SchemaPersistStoreCacheConfig) store.Store {
	t.Helper()
	s, err := persiststore.New(context.Background(), t.TempDir(), cfg, false)
	if err != nil {
		t.Fatalf("New() returned unexpected error: %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close() returned unexpected error: %v", err)
		}
	})
	return s
}

// writeModule writes a module with the single top level leaf "value" of the given type.
func writeModule(t *testing.T, file, leafType string) {
	t.Helper()
	module := fmt.Sprintf(`module small {
  namespace "urn:small";
  prefix s;
  leaf value { type %s; }
}
`, leafType)
	if err := os.WriteFile(file, []byte(module), 0o600); err != nil {
		t.Fatal(err)
	}
}

func createSchema(t *testing.T, s store.Store, version, file string) *sdcpb.Schema {
	t.Helper()
	sc := &sdcpb.Schema{Name: "small", Vendor: "test", Version: version}
	_, err := s.CreateSchema(context.Background(), &sdcpb.CreateSchemaRequest{Schema: sc, File: []string{file}})
	if err != nil {
		t.Fatalf("CreateSchema(%s) returned unexpected error: %v", version, err)
	}
	return sc
}

// leafType returns the type of the leaf "value" as the store reports it.
func leafType(t *testing.T, s store.Store, sc *sdcpb.Schema) string {
	t.Helper()
	rsp, err := s.GetSchema(context.Background(), &sdcpb.GetSchemaRequest{
		Schema: sc,
		Path:   &sdcpb.Path{Elem: []*sdcpb.PathElem{{Name: "value"}}},
	})
	if err != nil {
		t.Fatalf("GetSchema(%s) returned unexpected error: %v", sc.GetVersion(), err)
	}
	return rsp.GetSchema().GetField().GetType().GetType()
}

func deleteSchema(t *testing.T, s store.Store, sc *sdcpb.Schema) {
	t.Helper()
	if _, err := s.DeleteSchema(context.Background(), &sdcpb.DeleteSchemaRequest{Schema: sc}); err != nil {
		t.Fatalf("DeleteSchema() returned unexpected error: %v", err)
	}
}

func reloadSchema(t *testing.T, s store.Store, sc *sdcpb.Schema) {
	t.Helper()
	if _, err := s.ReloadSchema(context.Background(), &sdcpb.ReloadSchemaRequest{Schema: sc}); err != nil {
		t.Fatalf("ReloadSchema() returned unexpected error: %v", err)
	}
}

func TestDropKeepsSchemaWithLongerVersion(t *testing.T) {
	tests := map[string]struct {
		drop       func(*testing.T, store.Store, *sdcpb.Schema)
		wantExists bool
	}{
		"delete": {drop: deleteSchema, wantExists: false},
		"reload": {drop: reloadSchema, wantExists: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			s := newStore(t, nil)
			file := filepath.Join(t.TempDir(), "small.yang")
			writeModule(t, file, "string")
			short := createSchema(t, s, "24.10.1", file)
			long := createSchema(t, s, "24.10.10", file)

			tt.drop(t, s, short)

			got := s.HasSchema(store.SchemaKey{Name: "small", Vendor: "test", Version: "24.10.1"})
			if got != tt.wantExists {
				t.Errorf("HasSchema(24.10.1) = %t, want %t", got, tt.wantExists)
			}
			if got := leafType(t, s, long); got != "string" {
				t.Errorf("leaf type in 24.10.10 = %q, want %q", got, "string")
			}
		})
	}
}

func TestCloseWithoutCache(t *testing.T) {
	s, err := persiststore.New(context.Background(), t.TempDir(), nil, false)
	if err != nil {
		t.Fatalf("New() returned unexpected error: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Errorf("Close() returned unexpected error: %v", err)
	}
}

func TestNoStaleAnswersFromCache(t *testing.T) {
	tests := map[string]func(t *testing.T, s store.Store, sc *sdcpb.Schema, file string){
		"delete and create": func(t *testing.T, s store.Store, sc *sdcpb.Schema, file string) {
			deleteSchema(t, s, sc)
			createSchema(t, s, sc.GetVersion(), file)
		},
		"reload": func(t *testing.T, s store.Store, sc *sdcpb.Schema, _ string) {
			reloadSchema(t, s, sc)
		},
	}
	for name, replace := range tests {
		t.Run(name, func(t *testing.T) {
			s := newStore(t, &config.SchemaPersistStoreCacheConfig{TTL: time.Hour, Capacity: 10})
			file := filepath.Join(t.TempDir(), "small.yang")
			writeModule(t, file, "string")
			sc := createSchema(t, s, "1.0", file)
			// fills the cache
			if got := leafType(t, s, sc); got != "string" {
				t.Fatalf("leaf type = %q, want %q", got, "string")
			}

			writeModule(t, file, "boolean")
			replace(t, s, sc, file)

			if got := leafType(t, s, sc); got != "boolean" {
				t.Errorf("leaf type = %q, want %q", got, "boolean")
			}
		})
	}
}
