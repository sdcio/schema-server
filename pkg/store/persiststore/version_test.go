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
	"maps"
	"path/filepath"
	"strings"
	"testing"

	badger "github.com/dgraph-io/badger/v4"
	sdcpb "github.com/sdcio/sdc-protos/sdcpb"

	"github.com/sdcio/schema-server/pkg/store/internal/storetest"
)

// changeDB opens the db at path without the store, applies change to it and
// returns its content.
func changeDB(t *testing.T, path string, change map[string]string) map[string]string {
	t.Helper()
	db, err := badger.Open(badger.DefaultOptions(path).WithLoggingLevel(badger.WARNING))
	if err != nil {
		t.Fatal(err)
	}
	content := map[string]string{}
	err = db.Update(func(txn *badger.Txn) error {
		for k, v := range change {
			if err := txn.Set([]byte(k), []byte(v)); err != nil {
				return err
			}
		}
		it := txn.NewIterator(badger.DefaultIteratorOptions)
		defer it.Close()
		for it.Rewind(); it.Valid(); it.Next() {
			v, err := it.Item().ValueCopy(nil)
			if err != nil {
				return err
			}
			content[string(it.Item().Key())] = string(v)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return content
}

func TestNew_RefusesOtherFormats(t *testing.T) {
	// The keys are written out, because they are those of earlier releases.
	const (
		schemaKey = "\x01test@sdcio@1.0"
		strayNode = "\x02test@sdcio@0.9:::__root__"
	)
	for name, content := range map[string]map[string]string{
		"schema without version": {schemaKey: `{"files":[]}`, "\x02test@sdcio@1.0:::__root__": "", strayNode: ""},
		"node without version":   {strayNode: ""},
		"other version":          {"\x03": "\x02", schemaKey: `{"files":[]}`, strayNode: ""},
		"only another version":   {"\x03": "\x02"},
	} {
		t.Run(name, func(t *testing.T) {
			path := t.TempDir()
			want := changeDB(t, path, content)
			for _, readOnly := range []bool{true, false} {
				s, err := New(context.Background(), path, nil, readOnly)
				if err == nil {
					_ = s.Close()
					t.Fatalf("New() with readOnly = %t succeeded", readOnly)
				}
				for _, part := range []string{path, "another release", "delete", "create the schemas again"} {
					if !strings.Contains(err.Error(), part) {
						t.Errorf("error %q does not have %q", err, part)
					}
				}
			}
			// also fails if New did not release the db
			if got := changeDB(t, path, nil); !maps.Equal(got, want) {
				t.Errorf("content = %q\nwant %q", got, want)
			}
		})
	}
}

func TestNew_WritesVersionToEmptyStore(t *testing.T) {
	// the directory does not have to exist
	path := filepath.Join(t.TempDir(), "store")
	want := map[string]string{"\x03": "\x01"}
	s := open(t, path, nil, false)
	list, err := s.ListSchema(context.Background(), &sdcpb.ListSchemaRequest{})
	if err != nil || len(list.GetSchema()) != 0 {
		t.Errorf("ListSchema() of an empty store = %v, %v", list, err)
	}
	if _, err := s.CreateSchema(context.Background(), storetest.CreateRequest()); err != nil {
		t.Fatal(err)
	}
	deleteSchema(t, s, storetest.Schema())
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if got := changeDB(t, path, nil); !maps.Equal(got, want) {
		t.Errorf("content after the only schema was deleted = %q, want %q", got, want)
	}
	for _, readOnly := range []bool{true, false} {
		if err := open(t, path, nil, readOnly).Close(); err != nil {
			t.Fatal(err)
		}
	}
}
