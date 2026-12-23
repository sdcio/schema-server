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

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNew_MaxParallelLoads(t *testing.T) {
	for name, tt := range map[string]struct {
		text    string
		want    int
		wantErr bool
	}{
		"no schema store": {text: "", want: 2},
		"not set":         {text: "schema-store: {type: memory}", want: 2},
		"zero":            {text: "schema-store: {max-parallel-loads: 0}", want: 2},
		"set":             {text: "schema-store: {max-parallel-loads: 5}", want: 5},
		"negative":        {text: "schema-store: {max-parallel-loads: -1}", wantErr: true},
		"no number":       {text: "schema-store: {max-parallel-loads: many}", wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(file, []byte(tt.text), 0o600); err != nil {
				t.Fatal(err)
			}
			c, err := New(file)
			if (err != nil) != tt.wantErr {
				t.Fatalf("New() error = %v, want an error: %t", err, tt.wantErr)
			}
			if err == nil && c.SchemaStore.MaxParallelLoads != tt.want {
				t.Errorf("MaxParallelLoads = %d, want %d", c.SchemaStore.MaxParallelLoads, tt.want)
			}
		})
	}
}
