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
	"net"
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

// A client with a newer protobuf can send a hash method that the server does not
// know. The server must refuse the file and keep running.
func TestUploadSchema_UnknownHashMethod(t *testing.T) {
	s, err := NewServer(context.Background(), &config.Config{
		GRPCServer: &config.GRPCServer{
			MaxRecvMsgSize: 1 << 20,
			RPCTimeout:     time.Minute,
			SchemaServer:   &config.SchemaServer{SchemasDirectory: t.TempDir()},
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

	stream, err := sdcpb.NewSchemaServerClient(conn).UploadSchema(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, req := range []*sdcpb.UploadSchemaRequest{
		{Upload: &sdcpb.UploadSchemaRequest_CreateSchema{CreateSchema: &sdcpb.CreateSchemaRequest{
			Schema: &sdcpb.Schema{Name: "n", Vendor: "v", Version: "1"},
		}}},
		{Upload: &sdcpb.UploadSchemaRequest_SchemaFile{SchemaFile: &sdcpb.UploadSchemaFile{
			FileName: "m.yang", Contents: []byte("x"), Hash: &sdcpb.Hash{Method: 9},
		}}},
	} {
		if err := stream.Send(req); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := stream.CloseAndRecv(); status.Code(err) != codes.InvalidArgument {
		t.Errorf("UploadSchema() error = %v, want code InvalidArgument", err)
	}
}
