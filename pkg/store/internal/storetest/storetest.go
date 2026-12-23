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

// Package storetest has the tests that every schema store must pass.
package storetest

import (
	"context"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"

	"github.com/sdcio/schema-server/pkg/store"
	"github.com/sdcio/schema-server/pkg/utils"
)

// CreateRequest returns a request for a schema of the modules in testdata.
func CreateRequest() *sdcpb.CreateSchemaRequest {
	return &sdcpb.CreateSchemaRequest{
		Schema:  Schema(),
		File:    []string{testdata("")},
		Exclude: []string{"no-such-module"},
	}
}

// Schema returns the reference to the schema that CreateRequest creates.
func Schema() *sdcpb.Schema {
	return &sdcpb.Schema{Name: "test", Vendor: "sdcio", Version: "1.0"}
}

// Run creates the schema in an empty store and tests every function on it.
func Run(t *testing.T, s store.Store) {
	ctx := context.Background()
	if _, err := s.CreateSchema(ctx, CreateRequest()); err != nil {
		t.Fatalf("CreateSchema() failed: %v", err)
	}
	if _, err := s.CreateSchema(ctx, CreateRequest()); err == nil {
		t.Error("CreateSchema() of an existing schema succeeded")
	}
	RunQueries(t, s)

	if _, err := s.ReloadSchema(ctx, &sdcpb.ReloadSchemaRequest{Schema: Schema()}); err != nil {
		t.Fatalf("ReloadSchema() failed: %v", err)
	}
	t.Run("after reload", func(t *testing.T) { RunQueries(t, s) })

	if _, err := s.DeleteSchema(ctx, &sdcpb.DeleteSchemaRequest{Schema: Schema()}); err != nil {
		t.Fatalf("DeleteSchema() failed: %v", err)
	}
	if s.HasSchema(store.SchemaKey{Name: "test", Vendor: "sdcio", Version: "1.0"}) {
		t.Error("HasSchema() is true after DeleteSchema()")
	}
	if _, err := s.ReloadSchema(ctx, &sdcpb.ReloadSchemaRequest{Schema: Schema()}); err == nil {
		t.Error("ReloadSchema() of a deleted schema succeeded")
	}

	bad := CreateRequest()
	bad.File = []string{testdata("no-such-file.yang")}
	if _, err := s.CreateSchema(ctx, bad); err == nil {
		t.Error("CreateSchema() with a missing file succeeded")
	}
	if s.HasSchema(store.SchemaKey{Name: "test", Vendor: "sdcio", Version: "1.0"}) {
		t.Error("HasSchema() is true after a failed CreateSchema()")
	}
}

// RunQueries tests the functions that only read, on a store that has the schema.
func RunQueries(t *testing.T, s store.Store) {
	t.Run("schemas", func(t *testing.T) { testSchemas(t, s) })
	t.Run("GetSchema", func(t *testing.T) { testGetSchema(t, s) })
	t.Run("GetSchemaElements", func(t *testing.T) { testGetSchemaElements(t, s) })
	t.Run("ToPath", func(t *testing.T) { testToPath(t, s) })
	t.Run("ExpandPath", func(t *testing.T) { testExpandPath(t, s) })
}

func testSchemas(t *testing.T, s store.Store) {
	ctx := context.Background()
	if !s.HasSchema(store.SchemaKey{Name: "test", Vendor: "sdcio", Version: "1.0"}) {
		t.Error("HasSchema() is false")
	}
	list, err := s.ListSchema(ctx, &sdcpb.ListSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if got := list.GetSchema(); len(got) != 1 || got[0].GetName() != "test" ||
		got[0].GetVendor() != "sdcio" || got[0].GetVersion() != "1.0" {
		t.Errorf("ListSchema() = %v", got)
	}
	details, err := s.GetSchemaDetails(ctx, &sdcpb.GetSchemaDetailsRequest{Schema: Schema()})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{testdata("base.yang"), testdata("ietf-ext.yang")}
	if got := details.GetFile(); !slices.Equal(got, want) {
		t.Errorf("GetSchemaDetails() files = %v, want %v", got, want)
	}
}

func testGetSchema(t *testing.T, s store.Store) {
	// The root has one container for each module.
	root := getSchema(t, s, "").GetContainer()
	if root.GetName() != "__root__" || !slices.Equal(root.GetChildren(), []string{"base", "ietf-ext"}) {
		t.Errorf("root = %v", root)
	}
	module := getSchema(t, s, "base").GetContainer()
	if module.GetName() != "base" || !slices.Equal(module.GetChildren(), []string{"interfaces", "system"}) {
		t.Errorf("module = %v", module)
	}

	list := getSchema(t, s, "interfaces/interface").GetContainer()
	if got := names(list.GetKeys()); !slices.Equal(got, []string{"name"}) {
		t.Errorf("list keys = %v", got)
	}
	if got := names(list.GetFields()); !slices.Equal(got, []string{"mtu", "peer", "port", "speed"}) {
		t.Errorf("list fields = %v", got)
	}
	if got := list.GetChildren(); !slices.Equal(got, []string{"statistics", "tunnel"}) {
		t.Errorf("list children = %v", got)
	}
	if got := list.GetLeaflists(); len(got) != 1 || got[0].GetName() != "tag" {
		t.Errorf("list leaf-lists = %v", got)
	}

	for _, tt := range []struct {
		path, module string
	}{
		{"interfaces/interface/name", "base"},
		{"interfaces/interface/mtu", "base"},
		{"base:interfaces/interface/mtu", "base"},
		{"interfaces/interface/port", "base"},
		{"interfaces/interface/tunnel/source", "base"},
		{"interfaces/interface/statistics/packets", "base"},
		{"interfaces/interface/speed", "ietf-ext"},
		{"system/hostname", "base"},
		{"system/contact", "ietf-ext"},
	} {
		field := getSchema(t, s, tt.path).GetField()
		name := path.Base(tt.path)
		if field.GetName() != name || field.GetModuleName() != tt.module {
			t.Errorf("GetSchema(%q) = %v, want module %q", tt.path, field, tt.module)
		}
	}
	if got := getSchema(t, s, "interfaces/interface/tag").GetLeaflist().GetName(); got != "tag" {
		t.Errorf("leaf-list name = %q", got)
	}
	if got := getSchema(t, s, "system").GetContainer().GetModuleName(); got != "base" {
		t.Errorf("module of the ambiguous container = %q, want base", got)
	}

	// Choices and cases are not data nodes.
	for _, p := range []string{"unknown", "interfaces/unknown", "interfaces/interface/kind", "interfaces/interface/physical"} {
		_, err := s.GetSchema(context.Background(), &sdcpb.GetSchemaRequest{Schema: Schema(), Path: toPath(p)})
		if err == nil {
			t.Errorf("GetSchema(%q) succeeded", p)
		}
	}

	rsp, err := s.GetSchema(context.Background(), &sdcpb.GetSchemaRequest{
		Schema: Schema(), Path: toPath("interfaces"), WithDescription: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := rsp.GetSchema().GetContainer().GetDescription(); got != "All interfaces" {
		t.Errorf("description = %q", got)
	}
}

func testGetSchemaElements(t *testing.T, s store.Store) {
	ch, err := s.GetSchemaElements(context.Background(), &sdcpb.GetSchemaRequest{
		Schema: Schema(), Path: toPath("interfaces/interface/tunnel/source"),
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for e := range ch {
		got = append(got, e.GetContainer().GetName()+e.GetField().GetName())
	}
	if want := []string{"interfaces", "interface", "tunnel", "source"}; !slices.Equal(got, want) {
		t.Errorf("GetSchemaElements() = %v, want %v", got, want)
	}
}

func testToPath(t *testing.T, s store.Store) {
	rsp, err := s.ToPath(context.Background(), &sdcpb.ToPathRequest{
		Schema:      Schema(),
		PathElement: []string{"interfaces", "interface", "eth0", "mtu"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := utils.ToXPath(rsp.GetPath(), false), "interfaces/interface[name=eth0]/mtu"; got != want {
		t.Errorf("ToPath() = %q, want %q", got, want)
	}
	_, err = s.ToPath(context.Background(), &sdcpb.ToPathRequest{
		Schema:      Schema(),
		PathElement: []string{"interfaces", "interface", "eth0", "unknown"},
	})
	if err == nil {
		t.Error("ToPath() of an unknown node succeeded")
	}
}

func testExpandPath(t *testing.T, s store.Store) {
	const list = "interfaces/interface[name=*]/"
	config := []string{list + "mtu", list + "peer", list + "port", list + "speed", list + "tag", list + "tunnel/source"}
	state := []string{list + "statistics/packets"}
	for _, tt := range []struct {
		dataType sdcpb.DataType
		want     []string
	}{
		{sdcpb.DataType_ALL, slices.Sorted(slices.Values(slices.Concat(config, state)))},
		{sdcpb.DataType_CONFIG, config},
		{sdcpb.DataType_STATE, state},
	} {
		req := &sdcpb.ExpandPathRequest{Schema: Schema(), Path: toPath("interfaces/interface"), DataType: tt.dataType}
		rsp, err := s.ExpandPath(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(rsp.GetPath()))
		for _, p := range rsp.GetPath() {
			got = append(got, utils.ToXPath(p, false))
		}
		slices.Sort(got)
		if !slices.Equal(got, tt.want) {
			t.Errorf("ExpandPath(%v) paths = %v, want %v", tt.dataType, got, tt.want)
		}

		req.Path, req.Xpath = toPath("interfaces/interface"), true
		rsp, err = s.ExpandPath(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.Sorted(slices.Values(rsp.GetXpath())); !slices.Equal(got, tt.want) {
			t.Errorf("ExpandPath(%v) xpaths = %v, want %v", tt.dataType, got, tt.want)
		}
	}
}

func getSchema(t *testing.T, s store.Store, path string) *sdcpb.SchemaElem {
	t.Helper()
	rsp, err := s.GetSchema(context.Background(), &sdcpb.GetSchemaRequest{Schema: Schema(), Path: toPath(path)})
	if err != nil {
		t.Fatalf("GetSchema(%q) failed: %v", path, err)
	}
	return rsp.GetSchema()
}

func toPath(s string) *sdcpb.Path {
	p := &sdcpb.Path{}
	if s == "" {
		return p
	}
	for _, name := range strings.Split(s, "/") {
		p.Elem = append(p.Elem, &sdcpb.PathElem{Name: name})
	}
	return p
}

func names(leaves []*sdcpb.LeafSchema) []string {
	rs := make([]string, 0, len(leaves))
	for _, l := range leaves {
		rs = append(rs, l.GetName())
	}
	slices.Sort(rs)
	return rs
}

// testdata returns an absolute path, because the tests of several packages use it.
func testdata(name string) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "testdata", name)
}
