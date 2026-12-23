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
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	badger "github.com/dgraph-io/badger/v4"
	sdcpb "github.com/sdcio/sdc-protos/sdcpb"

	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/store"
	"github.com/sdcio/schema-server/pkg/store/internal/storetest"
)

func TestStore_FailedLoads(t *testing.T) {
	for name, whileSaving := range map[string]bool{"compile": false, "save": true} {
		t.Run(name, func(t *testing.T) {
			fault := storetest.NewFault(whileSaving)
			s := openEmpty(t, withCache(), store.WithCompiler(fault.Compile))
			storetest.RunFailedLoads(t, s, fault)
		})
	}
}

func TestStore_ModelErrors(t *testing.T) {
	storetest.RunModelErrors(t, newStore)
}

func dbKeys(t *testing.T, s *persistStore) []string {
	t.Helper()
	var keys []string
	err := s.db.View(func(txn *badger.Txn) error {
		opts := badger.DefaultIteratorOptions
		opts.PrefetchValues = false
		it := txn.NewIterator(opts)
		defer it.Close()
		for it.Rewind(); it.Valid(); it.Next() {
			keys = append(keys, string(it.Item().Key()))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func compile(t *testing.T, version string) store.CompiledSchema {
	t.Helper()
	req := storetest.CreateRequest()
	sc, err := store.Compile(context.Background(), &config.SchemaConfig{
		Name: "test", Vendor: "sdcio", Version: version, Files: req.GetFile(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

func TestAddSchema_FailureLeavesNoKeys(t *testing.T) {
	s := openEmpty(t, nil)
	// its version starts with the one that fails
	if err := s.AddSchema(compile(t, "1.01")); err != nil {
		t.Fatal(err)
	}
	want := dbKeys(t, s)
	if err := s.AddSchema(storetest.FaultySchema{CompiledSchema: compile(t, "1.0")}); err == nil {
		t.Fatal("AddSchema() succeeded")
	}
	if got := dbKeys(t, s); !slices.Equal(got, want) {
		t.Errorf("%d keys after a failed load, want %d", len(got), len(want))
	}
}

// killWhileWriting leaves in the db what a process leaves that is killed while
// it writes a schema.
func killWhileWriting(t *testing.T, s *persistStore) {
	t.Helper()
	before := len(dbKeys(t, s))
	if err := s.writeSchema(storetest.FaultySchema{CompiledSchema: compile(t, "1.0")}); err == nil {
		t.Fatal("writeSchema() succeeded")
	}
	if len(dbKeys(t, s)) == before {
		t.Fatal("no nodes were written")
	}
}

func hasExtraNode(keys []string) bool {
	return slices.ContainsFunc(keys, func(k string) bool { return strings.Contains(k, "extra-") })
}

func TestNew_RemovesNodesWithoutSchema(t *testing.T) {
	path := t.TempDir()
	s := open(t, path, nil, false)
	for _, version := range []string{"0.9", "1.01"} {
		if err := s.AddSchema(compile(t, version)); err != nil {
			t.Fatal(err)
		}
	}
	want := dbKeys(t, s)
	killWhileWriting(t, s)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// a store that is only read stays as it is
	s = open(t, path, nil, true)
	if !hasExtraNode(dbKeys(t, s)) {
		t.Error("a read-only store was changed")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s = open(t, path, nil, false)
	defer s.Close()
	if got := dbKeys(t, s); !slices.Equal(got, want) {
		t.Errorf("%d keys after the store was opened again, want %d", len(got), len(want))
	}
}

func TestAddSchema_RemovesNodesWithoutSchema(t *testing.T) {
	s := openEmpty(t, nil)
	killWhileWriting(t, s)
	if err := s.AddSchema(compile(t, "1.0")); err != nil {
		t.Fatal(err)
	}
	if hasExtraNode(dbKeys(t, s)) {
		t.Error("the schema has nodes of an earlier load")
	}
}

// heldSchema waits after its last node until open is closed.
type heldSchema struct {
	store.CompiledSchema
	reached, open chan struct{}
}

func (sc heldSchema) Walk(fn func([]string, *sdcpb.SchemaElem) error) error {
	err := sc.CompiledSchema.Walk(fn)
	close(sc.reached)
	<-sc.open
	return err
}

// Two loads of one schema happen when a client repeats a request that timed out.
// The cleanup of the one that fails must not remove the nodes of the other one.
func TestAddSchema_SameSchemaAtOnce(t *testing.T) {
	s := openEmpty(t, nil)
	good := compile(t, "1.0")
	if err := s.AddSchema(good); err != nil {
		t.Fatal(err)
	}
	want := dbKeys(t, s)
	deleteSchema(t, s, storetest.Schema())

	held := heldSchema{storetest.FaultySchema{CompiledSchema: good}, make(chan struct{}), make(chan struct{})}
	failed, added := make(chan error, 1), make(chan error, 1)
	go func() { failed <- s.AddSchema(held) }()
	<-held.reached
	go func() { added <- s.AddSchema(good) }()
	// without a lock, the second load would finish in this time
	time.Sleep(100 * time.Millisecond)
	close(held.open)
	if err := <-failed; err == nil {
		t.Error("AddSchema() of a faulty schema succeeded")
	}
	if err := <-added; err != nil {
		t.Error(err)
	}
	if got := dbKeys(t, s); !slices.Equal(got, want) {
		t.Errorf("%d keys, want %d", len(got), len(want))
	}
}

// Badger's DropPrefix would make the writes of the other schemas fail.
func TestStore_ChangesOfOtherSchemas(t *testing.T) {
	s := openEmpty(t, nil)
	want := dbKeys(t, s)
	ctx := context.Background()
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := storetest.CreateRequest()
			req.Schema.Version = fmt.Sprint(i)
			for range 10 {
				_, err := s.CreateSchema(ctx, req)
				_, reloadErr := s.ReloadSchema(ctx, &sdcpb.ReloadSchemaRequest{Schema: req.Schema})
				_, deleteErr := s.DeleteSchema(ctx, &sdcpb.DeleteSchemaRequest{Schema: req.Schema})
				if err := errors.Join(err, reloadErr, deleteErr); err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	wg.Wait()
	if got := dbKeys(t, s); !slices.Equal(got, want) {
		t.Errorf("%d keys are left, want %d", len(got), len(want))
	}
}
