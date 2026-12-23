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

package persiststore

import (
	"context"
	"slices"
	"testing"
	"time"

	badger "github.com/dgraph-io/badger/v4"

	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/store"
	"github.com/sdcio/schema-server/pkg/store/internal/storetest"
)

// open always configures a cache, because Close needs one.
func open(t *testing.T, path string, readOnly bool) store.Store {
	t.Helper()
	s, err := New(context.Background(), path,
		&config.SchemaPersistStoreCacheConfig{TTL: time.Minute, Capacity: 1000, WithDescription: true}, readOnly)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStore(t *testing.T) {
	s := open(t, t.TempDir(), false)
	defer s.Close()
	storetest.Run(t, s)
}

func TestStore_Reopen(t *testing.T) {
	path := t.TempDir()
	s := open(t, path, false)
	if _, err := s.CreateSchema(context.Background(), storetest.CreateRequest()); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open(t, path, true)
	defer s.Close()
	storetest.RunQueries(t, s)
}

// Stores of earlier releases must stay readable, so the keys must not change.
func TestStore_Keys(t *testing.T) {
	s := open(t, t.TempDir(), false)
	defer s.Close()
	if _, err := s.CreateSchema(context.Background(), storetest.CreateRequest()); err != nil {
		t.Fatal(err)
	}
	var got []string
	err := s.(*persistStore).db.View(func(txn *badger.Txn) error {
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
	}
	if !slices.Equal(got, want) {
		t.Errorf("keys = %q\nwant %q", got, want)
	}
}

func newStore(compile store.CompileFunc) storetest.NewStore {
	return func(t *testing.T) store.Store {
		s := open(t, t.TempDir(), false).(*persistStore)
		s.compile = compile
		t.Cleanup(func() { _ = s.Close() })
		return s
	}
}

func TestStore_SmallModule(t *testing.T) {
	storetest.RunSmallModule(t, newStore(store.Compile))
}

func TestStore_YangGo(t *testing.T) {
	storetest.RunYangGo(t, newStore(storetest.CompileYangGo))
}
