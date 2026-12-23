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
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/sdcio/schema-server/pkg/config"
)

// startServer serves a server with an empty memory store until the test ends.
func startServer(t *testing.T, schemasDir string) sdcpb.SchemaServerClient {
	t.Helper()
	s, err := NewServer(context.Background(), &config.Config{
		GRPCServer: &config.GRPCServer{
			MaxRecvMsgSize: 1 << 20,
			RPCTimeout:     time.Minute,
			SchemaServer:   &config.SchemaServer{SchemasDirectory: schemasDir},
		},
		SchemaStore: &config.SchemaStoreConfig{Type: config.StoreTypeMemory},
	})
	if err != nil {
		t.Fatal(err)
	}
	l := bufconn.Listen(1 << 20)
	go func() { _ = s.srv.Serve(l) }()
	t.Cleanup(s.Stop)
	conn, err := grpc.NewClient("passthrough:///server",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return l.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return sdcpb.NewSchemaServerClient(conn)
}

// uploadFile uploads a schema with one file.
func uploadFile(t *testing.T, client sdcpb.SchemaServerClient, sc *sdcpb.Schema, file *sdcpb.UploadSchemaFile) error {
	t.Helper()
	stream, err := client.UploadSchema(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, req := range []*sdcpb.UploadSchemaRequest{
		{Upload: &sdcpb.UploadSchemaRequest_CreateSchema{CreateSchema: &sdcpb.CreateSchemaRequest{Schema: sc}}},
		{Upload: &sdcpb.UploadSchemaRequest_SchemaFile{SchemaFile: file}},
		{Upload: &sdcpb.UploadSchemaRequest_Finalize{Finalize: &sdcpb.UploadSchemaFinalize{}}},
	} {
		// io.EOF means that the server has answered already
		if err := stream.Send(req); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
	}
	_, err = stream.CloseAndRecv()
	return err
}

// A client with a newer protobuf can send a hash method that the server does not
// know. The server must refuse the file and keep running.
func TestUploadSchema_UnknownHashMethod(t *testing.T) {
	client := startServer(t, t.TempDir())
	err := uploadFile(t, client, &sdcpb.Schema{Name: "n", Vendor: "v", Version: "1"},
		&sdcpb.UploadSchemaFile{FileName: "m.yang", Contents: []byte("x"), Hash: &sdcpb.Hash{Method: 9}})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("UploadSchema() error = %v, want code InvalidArgument", err)
	}
}

// Clients send the paths of their files as the user wrote them. Whatever they
// are, the files must end up in the directory of the schema.
func TestUploadSchema_FileNames(t *testing.T) {
	const module = `module m { namespace "urn:m"; prefix m; leaf a { type string; } }`
	sum := sha256.Sum256([]byte(module))
	for _, name := range []string{"m.yang", "a/m.yang", "/abs/m.yang", "../m.yang", "../../../m.yang", "a/../../../m.yang"} {
		t.Run(name, func(t *testing.T) {
			top := t.TempDir()
			client := startServer(t, filepath.Join(top, "a", "schemas"))
			err := uploadFile(t, client, &sdcpb.Schema{Name: "n", Vendor: "v", Version: "1"}, &sdcpb.UploadSchemaFile{
				FileName: name, Contents: []byte(module), Hash: &sdcpb.Hash{Method: sdcpb.Hash_SHA256, Hash: sum[:]},
			})
			if err != nil {
				t.Errorf("UploadSchema() error = %v", err)
			}
			want := filepath.Join("a", "schemas", "n_v_1") + string(filepath.Separator)
			files := filesIn(t, top)
			if len(files) != 1 || !strings.HasPrefix(files[0], want) {
				t.Errorf("files = %q, want one in %s", files, want)
			}
		})
	}
}

// The name of the directory of a schema comes from the client, and an upload
// removes what is there.
func TestUploadSchema_SchemaNames(t *testing.T) {
	for _, sc := range []*sdcpb.Schema{
		{Name: "../other", Vendor: "v", Version: "1"},
		{Name: "../../other", Vendor: "v", Version: "1"},
		{Name: "n", Vendor: "/../../other_v", Version: "1"},
		{Name: "n", Vendor: "v", Version: "/../../other_v_1"},
		{Name: "n", Vendor: "v", Version: "1/../n2_v_1"},
	} {
		t.Run(sc.String(), func(t *testing.T) {
			top := t.TempDir()
			schemas := filepath.Join(top, "a", "schemas")
			keep := []string{"a/other_v_1/keep", "a/schemas/n2_v_1/keep", "other_v_1/keep"}
			for _, name := range keep {
				name = filepath.Join(top, name)
				if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			err := uploadFile(t, startServer(t, schemas), sc, &sdcpb.UploadSchemaFile{FileName: "m.yang", Contents: []byte("x")})
			if status.Code(err) != codes.InvalidArgument {
				t.Errorf("UploadSchema() error = %v, want code InvalidArgument", err)
			}
			if got := filesIn(t, top); !slices.Equal(got, keep) {
				t.Errorf("files = %q, want %q", got, keep)
			}
		})
	}
}

// filesIn returns the files in and below dir, relative to it and sorted.
func filesIn(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(dir, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, name)
		files = append(files, rel)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}
