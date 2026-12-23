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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/store"
)

var errFault = errors.New("injected fault")

// Fault makes loads fail while Active is set.
type Fault struct {
	Active      bool
	whileSaving bool
}

// NewFault returns a fault in the compiler or, if whileSaving is set, in the
// last nodes that the store reads to save them.
func NewFault(whileSaving bool) *Fault {
	return &Fault{whileSaving: whileSaving}
}

func (f *Fault) Compile(ctx context.Context, cfg *config.SchemaConfig) (store.CompiledSchema, error) {
	if f.Active && !f.whileSaving {
		return nil, errFault
	}
	sc, err := store.Compile(ctx, cfg)
	if err != nil || !f.Active {
		return sc, err
	}
	return FaultySchema{sc}, nil
}

// FaultySchema has extra nodes, and Walk fails after them. They are larger than
// a transaction of Badger, so that some are in the database by then.
type FaultySchema struct {
	store.CompiledSchema
}

func (sc FaultySchema) Walk(fn func([]string, *sdcpb.SchemaElem) error) error {
	if err := sc.CompiledSchema.Walk(fn); err != nil {
		return err
	}
	description := strings.Repeat("x", 1<<19)
	for i := range 40 {
		name := fmt.Sprintf("extra-%d", i)
		err := fn([]string{"base", name}, &sdcpb.SchemaElem{Schema: &sdcpb.SchemaElem_Container{
			Container: &sdcpb.ContainerSchema{Name: name, Description: description},
		}})
		if err != nil {
			return err
		}
	}
	return errFault
}

// RunFailedLoads checks that a failed load changes nothing. The store must
// compile with fault, and have no schemas.
func RunFailedLoads(t *testing.T, s store.Store, fault *Fault) {
	ctx := context.Background()
	fault.Active = true
	if _, err := s.CreateSchema(ctx, CreateRequest()); !errors.Is(err, errFault) {
		t.Fatalf("CreateSchema() error = %v, want %v", err, errFault)
	}
	testNoSchema(t, s)

	fault.Active = false
	if _, err := s.CreateSchema(ctx, CreateRequest()); err != nil {
		t.Fatal(err)
	}
	t.Run("after a failed create", func(t *testing.T) { testComplete(t, s) })

	fault.Active = true
	if _, err := s.ReloadSchema(ctx, &sdcpb.ReloadSchemaRequest{Schema: Schema()}); !errors.Is(err, errFault) {
		t.Fatalf("ReloadSchema() error = %v, want %v", err, errFault)
	}
	t.Run("after a failed reload", func(t *testing.T) { testComplete(t, s) })
}

func testComplete(t *testing.T, s store.Store) {
	RunQueries(t, s)
	if got, err := Get(s, "base:extra-0"); err == nil {
		t.Errorf("the store has the node %s of a failed load", got.GetContainer().GetName())
	}
}

func testNoSchema(t *testing.T, s store.Store) {
	t.Helper()
	ctx := context.Background()
	if s.HasSchema(store.SchemaKey{Name: "test", Vendor: "sdcio", Version: "1.0"}) {
		t.Error("HasSchema() is true after a failed load")
	}
	list, err := s.ListSchema(ctx, &sdcpb.ListSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if got := list.GetSchema(); len(got) != 0 {
		t.Errorf("ListSchema() = %v after a failed load", got)
	}
	if got, err := s.GetSchemaDetails(ctx, &sdcpb.GetSchemaDetailsRequest{Schema: Schema()}); err == nil {
		t.Errorf("GetSchemaDetails() = %v after a failed load", got)
	}
	if got, err := Get(s, ""); err == nil {
		t.Errorf("GetSchema() = %v after a failed load", got)
	}
}

// RunModelErrors checks what clients get for models with errors. The stores
// must compile with yang-go.
func RunModelErrors(t *testing.T, newStore NewStore) {
	s := newStore(t)
	dir := WriteModules(t, map[string]string{
		"a.yang": `module a {
			yang-version 1.1; namespace "urn:a"; prefix a;
			import missing { prefix m; }
		}`,
		"b.yang": `module b {
			yang-version 1.1; namespace "urn:b"; prefix b;
			container c {
				leaf l { type unknown; }
			}
		}`,
	})
	err := Create(s, dir)
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("status code = %v, want InvalidArgument", status.Code(err))
	}
	for _, want := range []string{
		"2 errors",
		filepath.Join(dir, "a.yang") + ":3: ", "(missing_import)",
		filepath.Join(dir, "b.yang") + ":4: ", "(unknown_type)",
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not have %q", err, want)
		}
	}
	testNoSchema(t, s)

	// a valid module that only the Tolerant policy accepts
	fixed := `module %s { yang-version 1.1; namespace "urn:%[1]s"; prefix p; container c { leaf l { type string; } } }`
	for _, name := range []string{"a", "b"} {
		text := fmt.Sprintf(fixed, name)
		if name == "b" {
			text = strings.TrimSuffix(text, "}") + `list empty { config false; } }`
		}
		if err := os.WriteFile(filepath.Join(dir, name+".yang"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := Create(s, dir); err != nil {
		t.Errorf("CreateSchema() of the corrected models: %v", err)
	}
}
