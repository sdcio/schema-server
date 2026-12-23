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

package server

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/store"
	"github.com/sdcio/schema-server/pkg/yangschema"
)

// Some clients accept only 8 KB of headers, and gRPC sends the error in one.
func TestServer_ErrorFitsIntoHeaders(t *testing.T) {
	var module strings.Builder
	module.WriteString("module m { yang-version 1.1; namespace \"urn:m\"; prefix m;\n")
	for i := range 2000 {
		fmt.Fprintf(&module, "leaf l%d { type unknown; }\n", i)
	}
	module.WriteString("}")
	// every character is sent as six bytes
	file := filepath.Join(t.TempDir(), "äöü.yang")
	if err := os.WriteFile(file, []byte(module.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := newServer(context.Background(), testConfig(t), store.WithCompiler(
		func(ctx context.Context, cfg *config.SchemaConfig) (store.CompiledSchema, error) {
			sc, err := yangschema.Compile(ctx, cfg)
			if err != nil {
				return nil, err
			}
			return sc, nil
		}))
	if err != nil {
		t.Fatal(err)
	}
	client := connect(t, s, grpc.WithMaxHeaderListSize(8*1024))
	_, err = client.CreateSchema(context.Background(), &sdcpb.CreateSchemaRequest{
		Schema: &sdcpb.Schema{Name: "m", Vendor: "test", Version: "1.0"}, File: []string{file},
	})
	if status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), "2000 errors") ||
		!strings.Contains(err.Error(), file+":2: ") {
		t.Errorf("CreateSchema() error = %v", err)
	}
}
