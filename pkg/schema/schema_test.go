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

package schema

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sdcio/schema-server/pkg/config"
)

func TestNewSchema_Config(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "m.yang", `module m { yang-version 1.1; namespace "urn:m"; prefix m; }`)
	write(t, dir, "README", "no YANG")
	file := filepath.Join(dir, "m.yang")

	cfg := &config.SchemaConfig{Name: "test", Files: []string{dir, file}}
	sc, err := NewSchema(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got := sc.Config().Files; !slices.Equal(got, []string{file, file}) {
		t.Errorf("files = %q", got)
	}
	if !slices.Equal(cfg.Files, []string{dir, file}) {
		t.Errorf("NewSchema() changed the configuration to %q", cfg.Files)
	}
}

// This is an empty schema and no error.
func TestNewSchema_NoFiles(t *testing.T) {
	sc, err := NewSchema(context.Background(), &config.SchemaConfig{Name: "test"})
	if err != nil {
		t.Fatal(err)
	}
	root, err := sc.Elem(nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if c := root.GetContainer(); c.GetName() != RootName || len(c.GetChildren()) != 0 {
		t.Errorf("root = %v", root)
	}
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
