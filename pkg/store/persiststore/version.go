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
	"bytes"
	"errors"
	"fmt"

	badger "github.com/dgraph-io/badger/v4"
)

// formatVersion must change if a release cannot use the stores of the ones before
// it, also if only the values of nodes are different. It is one for the whole db.
const formatVersion uint8 = 1

// versionKey is one byte that no key of a schema or a node starts with. Whatever
// lists, looks up or deletes these therefore never finds it.
var versionKey = []byte{versionPrefix}

// checkVersion returns an error if another release wrote the db, and changes
// nothing then. An empty db gets the current version.
func (s *persistStore) checkVersion() error {
	var version []byte
	empty := true
	err := s.db.View(func(txn *badger.Txn) error {
		opts := badger.DefaultIteratorOptions
		opts.PrefetchValues = false
		it := txn.NewIterator(opts)
		defer it.Close()
		it.Rewind()
		empty = !it.Valid()

		item, err := txn.Get(versionKey)
		if errors.Is(err, badger.ErrKeyNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		version, err = item.ValueCopy(nil)
		return err
	})
	if err != nil {
		return err
	}
	current := []byte{formatVersion}
	switch {
	case bytes.Equal(version, current):
		return nil
	case !empty:
		return fmt.Errorf("the schema store in %s was written by another release of schema-server and cannot be used: "+
			"delete the content of this directory, start again and create the schemas again", s.path)
	case s.readOnly:
		return nil
	}
	return s.db.Update(func(txn *badger.Txn) error { return txn.Set(versionKey, current) })
}
