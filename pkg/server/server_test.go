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
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	badger "github.com/dgraph-io/badger/v4"
	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/store"
)

func testConfig(t *testing.T) *config.Config {
	return &config.Config{
		GRPCServer: &config.GRPCServer{
			MaxRecvMsgSize: 1 << 20,
			RPCTimeout:     time.Minute,
			SchemaServer:   &config.SchemaServer{SchemasDirectory: t.TempDir()},
		},
		SchemaStore: &config.SchemaStoreConfig{Type: config.StoreTypeMemory},
	}
}

func TestNewServer_LimitsLoads(t *testing.T) {
	c := testConfig(t)
	c.SchemaStore.MaxParallelLoads = 3
	const schemas = 7
	for i := range schemas {
		c.SchemaStore.Schemas = append(c.SchemaStore.Schemas,
			&config.SchemaConfig{Name: strconv.Itoa(i), Vendor: "test", Version: "1.0"})
	}
	synctest.Test(t, func(t *testing.T) {
		started, release := make(chan struct{}, schemas), make(chan struct{})
		created := make(chan *Server, 1)
		go func() {
			s, err := newServer(t.Context(), c, store.WithCompiler(
				func(ctx context.Context, cfg *config.SchemaConfig) (store.CompiledSchema, error) {
					started <- struct{}{}
					<-release
					return store.Compile(ctx, cfg)
				}))
			if err != nil {
				t.Error(err)
			}
			created <- s
		}()
		for finished := range schemas {
			synctest.Wait()
			if got, want := len(started), min(finished+3, schemas); got != want {
				t.Errorf("%d schemas started after %d finished, want %d", got, finished, want)
			}
			if len(created) != 0 {
				t.Fatalf("the server is ready after %d of %d schemas", finished, schemas)
			}
			release <- struct{}{}
		}
		s := <-created
		if s == nil {
			return
		}
		defer s.Stop()
		rsp, err := s.ListSchema(t.Context(), &sdcpb.ListSchemaRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if got := len(rsp.GetSchema()); got != schemas {
			t.Errorf("%d schemas are loaded, want %d", got, schemas)
		}
	})
}

func TestNewServer_RefusesOldStore(t *testing.T) {
	c := testConfig(t)
	c.SchemaStore.Type = config.StoreTypePersistent
	c.SchemaStore.Path = t.TempDir()
	db, err := badger.Open(badger.DefaultOptions(c.SchemaStore.Path).WithLoggingLevel(badger.WARNING))
	if err != nil {
		t.Fatal(err)
	}
	err = db.Update(func(txn *badger.Txn) error { return txn.Set([]byte("\x01srl@Nokia@23.10.1"), []byte("{}")) })
	if err := errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
	if _, err := NewServer(context.Background(), c); err == nil || !strings.Contains(err.Error(), "another release") {
		t.Errorf("NewServer() error = %v, want that another release wrote the store", err)
	}
}

func TestServer_RequestsWhileLoading(t *testing.T) {
	const module = `module small { namespace "urn:small"; prefix s; leaf value { type string; } }`
	file := filepath.Join(t.TempDir(), "small.yang")
	if err := os.WriteFile(file, []byte(module), 0o600); err != nil {
		t.Fatal(err)
	}
	c := testConfig(t)
	c.GRPCServer.RPCTimeout = 100 * time.Millisecond
	c.SchemaStore.MaxParallelLoads = 1
	c.SchemaStore.Schemas = []*config.SchemaConfig{
		{Name: "small", Vendor: "test", Version: "1.0", Files: []string{file}},
	}
	reached, release := make(chan struct{}), make(chan struct{})
	s, err := newServer(context.Background(), c, store.WithCompiler(
		func(ctx context.Context, cfg *config.SchemaConfig) (store.CompiledSchema, error) {
			if cfg.Name == "held" {
				close(reached)
				<-release
			}
			return store.Compile(ctx, cfg)
		}))
	if err != nil {
		t.Fatal(err)
	}
	client := connect(t, s)

	held := make(chan error, 1)
	go func() {
		held <- s.SchemaStore().LoadSchema(context.Background(),
			&config.SchemaConfig{Name: "held", Vendor: "test", Version: "1.0"})
	}()
	<-reached

	ctx := context.Background()
	small := &sdcpb.Schema{Name: "small", Vendor: "test", Version: "1.0"}
	other := &sdcpb.Schema{Name: "other", Vendor: "test", Version: "1.0"}
	requests := map[string]func() error{
		"CreateSchema": func() error {
			_, err := client.CreateSchema(ctx, &sdcpb.CreateSchemaRequest{Schema: other, File: []string{file}})
			return err
		},
		"ReloadSchema": func() error {
			_, err := client.ReloadSchema(ctx, &sdcpb.ReloadSchemaRequest{Schema: small})
			return err
		},
		"UploadSchema": func() error {
			return upload(ctx, client, &sdcpb.Schema{Name: "uploaded", Vendor: "test", Version: "1.0"}, module)
		},
	}
	for name, request := range requests {
		err := request()
		if status.Code(err) != codes.DeadlineExceeded || !strings.Contains(err.Error(), "waiting") {
			t.Errorf("%s() error = %v, want DeadlineExceeded and that it was waiting", name, err)
		}
	}
	rsp, err := client.GetSchema(ctx, &sdcpb.GetSchemaRequest{
		Schema: small,
		Path:   &sdcpb.Path{Elem: []*sdcpb.PathElem{{Name: "value"}}},
	})
	if err != nil || rsp.GetSchema().GetField().GetName() != "value" {
		t.Errorf("GetSchema() = %v, %v while another schema loads", rsp, err)
	}

	close(release)
	if err := <-held; err != nil {
		t.Fatal(err)
	}
	for name, request := range requests {
		if err := request(); err != nil {
			t.Errorf("%s() after the held schema: %v", name, err)
		}
	}
}

// connect serves s in memory until the test ends.
func connect(t *testing.T, s *Server, opts ...grpc.DialOption) sdcpb.SchemaServerClient {
	t.Helper()
	l := bufconn.Listen(1 << 20)
	go func() { _ = s.srv.Serve(l) }()
	t.Cleanup(s.Stop)
	opts = append(opts,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return l.DialContext(ctx) }))
	conn, err := grpc.NewClient("passthrough:///server", opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return sdcpb.NewSchemaServerClient(conn)
}

func upload(ctx context.Context, client sdcpb.SchemaServerClient, sc *sdcpb.Schema, module string) error {
	stream, err := client.UploadSchema(ctx)
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(module))
	for _, req := range []*sdcpb.UploadSchemaRequest{
		{Upload: &sdcpb.UploadSchemaRequest_CreateSchema{CreateSchema: &sdcpb.CreateSchemaRequest{Schema: sc}}},
		{Upload: &sdcpb.UploadSchemaRequest_SchemaFile{SchemaFile: &sdcpb.UploadSchemaFile{
			FileName: "small.yang",
			FileType: sdcpb.UploadSchemaFile_MODULE,
			Contents: []byte(module),
			Hash:     &sdcpb.Hash{Method: sdcpb.Hash_SHA256, Hash: sum[:]},
		}}},
		{Upload: &sdcpb.UploadSchemaRequest_Finalize{Finalize: &sdcpb.UploadSchemaFinalize{}}},
	} {
		if err := stream.Send(req); err != nil {
			return err
		}
	}
	_, err = stream.CloseAndRecv()
	return err
}
