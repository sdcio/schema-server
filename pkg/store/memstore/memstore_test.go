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

package memstore_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/sdcio/schema-server/pkg/store"
	"github.com/sdcio/schema-server/pkg/store/memstore"
	"github.com/sdcio/schema-server/pkg/utils"
)

func TestReloadSchemaAfterFailedReload(t *testing.T) {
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

	s := memstore.New()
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
		"no elements":  {elems: nil, want: ""},
		"no key value": {elems: []string{"l"}, want: "l"},
		// unlike the persistent store, this one accepts a list with some of its keys
		"some key values":         {elems: []string{"l", "1"}, want: "l[a=1]"},
		"all key values":          {elems: []string{"l", "1", "2"}, want: "l[a=1][b=2]"},
		"leaf after keys":         {elems: []string{"l", "1", "2", "v"}, want: "l[a=1][b=2]/v"},
		"too many elements":       {elems: []string{"l", "1", "2", "v", "x"}, wantErr: "unknown element", wantCode: codes.Internal},
		"nested, no key value":    {elems: []string{"c", "l"}, want: "c/l"},
		"nested, some key values": {elems: []string{"c", "l", "1"}, want: "c/l[a=1]"},
		"nested, all key values":  {elems: []string{"c", "l", "1", "2"}, want: "c/l[a=1][b=2]"},
		"nested, leaf":            {elems: []string{"c", "l", "1", "2", "v"}, want: "c/l[a=1][b=2]/v"},
		"anyxml with module":      {elems: []string{"lists:any"}, wantErr: `unsupported element "any" in module "lists"`, wantCode: codes.Internal},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			s := memstore.New()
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
