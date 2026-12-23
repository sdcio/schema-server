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
	"testing"

	"github.com/sdcio/schema-server/pkg/store"
	"github.com/sdcio/schema-server/pkg/store/internal/storetest"
)

func TestStore(t *testing.T) {
	storetest.Run(t, New())
}

func newStore(compile store.CompileFunc) storetest.NewStore {
	return func(*testing.T) store.Store {
		s := New().(*memStore)
		s.compile = compile
		return s
	}
}

func TestStore_SmallModule(t *testing.T) {
	storetest.RunSmallModule(t, newStore(store.Compile))
}

func TestStore_YangGo(t *testing.T) {
	storetest.RunYangGo(t, newStore(storetest.CompileYangGo))
}
