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

package persiststore

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	badger "github.com/dgraph-io/badger/v4"
	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/store"
	"github.com/sdcio/schema-server/pkg/store/internal/storetest"
	"github.com/sdcio/schema-server/pkg/utils"
)

func open(t *testing.T, path string, cfg *config.SchemaPersistStoreCacheConfig, readOnly bool, opts ...store.Option) *persistStore {
	t.Helper()
	s, err := New(context.Background(), path, cfg, readOnly, opts...)
	if err != nil {
		t.Fatalf("New() returned unexpected error: %v", err)
	}
	return s.(*persistStore)
}

// openEmpty returns an empty store that is closed when the test ends.
func openEmpty(t *testing.T, cfg *config.SchemaPersistStoreCacheConfig, opts ...store.Option) *persistStore {
	t.Helper()
	s := open(t, t.TempDir(), cfg, false, opts...)
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close() returned unexpected error: %v", err)
		}
	})
	return s
}

func withCache() *config.SchemaPersistStoreCacheConfig {
	return &config.SchemaPersistStoreCacheConfig{TTL: time.Hour, Capacity: 1000, WithDescription: true}
}

func TestStore(t *testing.T) {
	t.Run("with cache", func(t *testing.T) { storetest.Run(t, openEmpty(t, withCache())) })
	t.Run("without cache", func(t *testing.T) { storetest.Run(t, openEmpty(t, nil)) })
}

func TestStore_Reopen(t *testing.T) {
	path := t.TempDir()
	s := open(t, path, nil, false)
	if _, err := s.CreateSchema(context.Background(), storetest.CreateRequest()); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open(t, path, nil, true)
	defer s.Close()
	storetest.RunQueries(t, s)
}

func TestStore_ReopenUnsupported(t *testing.T) {
	path := t.TempDir()
	s := open(t, path, nil, false)
	storetest.CreateUnsupported(t, s)
	want := dbKeys(t, s)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open(t, path, withCache(), false)
	defer s.Close()
	storetest.RunUnsupported(t, s)
	// opening a store removes what does not belong to a schema
	if got := dbKeys(t, s); !slices.Equal(got, want) {
		t.Errorf("keys = %q\nwant %q", got, want)
	}
}

// If the keys change, formatVersion has to change too.
func TestStore_Keys(t *testing.T) {
	s := openEmpty(t, nil)
	if _, err := s.CreateSchema(context.Background(), storetest.CreateRequest()); err != nil {
		t.Fatal(err)
	}
	var got []string
	err := s.db.View(func(txn *badger.Txn) error {
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()
		for it.Rewind(); it.Valid(); it.Next() {
			got = append(got, string(it.Item().Key()))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	const (
		nodes = "\x02test@sdcio@1.0:::"
		list  = nodes + "base:::/interfaces/interface"
	)
	want := []string{
		"\x01test@sdcio@1.0",
		nodes + "__root__",
		nodes + "base",
		nodes + "base:::/interfaces",
		list,
		list + "/mtu",
		list + "/name",
		list + "/peer",
		list + "/port",
		list + "/speed",
		list + "/statistics",
		list + "/statistics/packets",
		list + "/tag",
		list + "/tunnel",
		list + "/tunnel/source",
		nodes + "base:::/system",
		nodes + "base:::/system/hostname",
		nodes + "ietf-ext",
		nodes + "ietf-ext:::/system",
		nodes + "ietf-ext:::/system/contact",
		"\x03",
	}
	if !slices.Equal(got, want) {
		t.Errorf("keys = %q\nwant %q", got, want)
	}
}

func newStore(t *testing.T) store.Store { return openEmpty(t, withCache()) }

func TestStore_WhileLoading(t *testing.T) {
	for name, whileSaving := range map[string]bool{"compile": false, "save": true} {
		t.Run(name, func(t *testing.T) {
			gate := storetest.NewGate(whileSaving)
			// no cache, so that the queries read the db
			s := openEmpty(t, nil, store.WithCompiler(gate.Compile), store.WithMaxParallelLoads(1))
			storetest.RunWhileLoading(t, s, gate)
		})
	}
}

func TestDeleteSchema_UnknownLeavesNoLock(t *testing.T) {
	s := openEmpty(t, nil)
	_, err := s.DeleteSchema(context.Background(), &sdcpb.DeleteSchemaRequest{Schema: storetest.Schema()})
	if err == nil {
		t.Error("DeleteSchema() of an unknown schema has no error")
	}
	s.changes.Range(func(key, _ any) bool {
		t.Errorf("lock for %v is kept", key)
		return true
	})
}

func TestStore_Rules(t *testing.T) {
	storetest.RunRules(t, newStore)
}

func TestStore_Paths(t *testing.T) {
	storetest.RunPaths(t, newStore, true)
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
			s := openEmpty(t, nil)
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
	s, err := New(context.Background(), t.TempDir(), nil, false)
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
			s := openEmpty(t, &config.SchemaPersistStoreCacheConfig{TTL: time.Hour, Capacity: 10})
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

const listModule = `module lists {
  namespace "urn:lists";
  prefix li;
  anyxml any;
  list l {
    key "a b";
    leaf a { type string; }
    leaf b { type string; }
    leaf v { type string; }
  }
  container c {
    list l {
      key "a b";
      leaf a { type string; }
      leaf b { type string; }
      leaf v { type string; }
    }
  }
}
`

func createListSchema(t *testing.T, s store.Store) *sdcpb.Schema {
	t.Helper()
	file := filepath.Join(t.TempDir(), "lists.yang")
	if err := os.WriteFile(file, []byte(listModule), 0o600); err != nil {
		t.Fatal(err)
	}
	sc := &sdcpb.Schema{Name: "lists", Vendor: "test", Version: "1.0"}
	_, err := s.CreateSchema(context.Background(), &sdcpb.CreateSchemaRequest{Schema: sc, File: []string{file}})
	if err != nil {
		t.Fatalf("CreateSchema() returned unexpected error: %v", err)
	}
	return sc
}

func TestToPath(t *testing.T) {
	tests := map[string]struct {
		elems []string
		want  string
		// part of the expected error, no error if empty
		wantErr  string
		wantCode codes.Code
	}{
		"no elements":             {elems: nil, want: ""},
		"no key value":            {elems: []string{"l"}, want: "l"},
		"some key values":         {elems: []string{"l", "1"}, wantErr: `list "l": missing value for key(s): b`, wantCode: codes.InvalidArgument},
		"all key values":          {elems: []string{"l", "1", "2"}, want: "l[a=1][b=2]"},
		"leaf after keys":         {elems: []string{"l", "1", "2", "v"}, want: "l[a=1][b=2]/v"},
		"too many elements":       {elems: []string{"l", "1", "2", "v", "x"}, wantErr: "key not found", wantCode: codes.Unknown},
		"nested, no key value":    {elems: []string{"c", "l"}, want: "c/l"},
		"nested, some key values": {elems: []string{"c", "l", "1"}, wantErr: `list "l": missing value for key(s): b`, wantCode: codes.InvalidArgument},
		"nested, all key values":  {elems: []string{"c", "l", "1", "2"}, want: "c/l[a=1][b=2]"},
		"nested, leaf":            {elems: []string{"c", "l", "1", "2", "v"}, want: "c/l[a=1][b=2]/v"},
		"anyxml with module":      {elems: []string{"lists:any"}, want: "lists:any"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			s := openEmpty(t, nil)
			sc := createListSchema(t, s)
			rsp, err := s.ToPath(context.Background(), &sdcpb.ToPathRequest{Schema: sc, PathElement: tt.elems})
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("ToPath() error = %v, want one with %q", err, tt.wantErr)
				}
				if got := status.Code(err); got != tt.wantCode {
					t.Errorf("ToPath() code = %s, want %s", got, tt.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatalf("ToPath() returned unexpected error: %v", err)
			}
			if got := utils.ToXPath(rsp.GetPath(), false); got != tt.want {
				t.Errorf("ToPath() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestExpandPathWithoutPath(t *testing.T) {
	s := openEmpty(t, nil)
	sc := createListSchema(t, s)
	rsp, err := s.ExpandPath(context.Background(), &sdcpb.ExpandPathRequest{Schema: sc, Xpath: true})
	if err != nil {
		t.Fatalf("ExpandPath() returned unexpected error: %v", err)
	}
	want := []string{"lists/c/l[a=*][b=*]/v", "lists/l[a=*][b=*]/v"}
	if got := rsp.GetXpath(); !slices.Equal(got, want) {
		t.Errorf("ExpandPath() = %q, want %q", got, want)
	}
}
