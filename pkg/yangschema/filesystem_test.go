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

package yangschema

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
)

func TestModelFS(t *testing.T) {
	dir := t.TempDir()
	for _, file := range []string{"files/a.yang", "files/beside.yang", "files/README", "files/sub/hidden.yang", "dir/sub/b.yang", "dir/c.yang", "hidden/d.yang"} {
		file = filepath.Join(dir, file)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("text"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)

	// a relative file, an absolute directory, and a file that is also in it
	c := filepath.Join(dir, "dir", "c.yang")
	fsys, err := newModelFS([]string{"files/a.yang", c}, []string{filepath.Join(dir, "dir")})
	if err != nil {
		t.Fatal(err)
	}
	root, err := fsPath(dir)
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	err = fs.WalkDir(fsys, ".", func(name string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			got = append(got, name)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{root + "/dir/c.yang", root + "/dir/sub/b.yang", root + "/files/a.yang", root + "/files/beside.yang"}
	if !slices.Equal(got, want) {
		t.Errorf("files = %q, want %q", got, want)
	}
	if err := fstest.TestFS(fsys, want...); err != nil {
		t.Error(err)
	}
	for _, name := range []string{"/files/README", "/files/sub", "/files/sub/hidden.yang", "/hidden", "/hidden/d.yang"} {
		if _, err := fs.Stat(fsys, root+name); err == nil {
			t.Errorf("%s is visible", name)
		}
	}

	for name, want := range map[string]string{
		root + "/files/a.yang":      "files/a.yang",
		root + "/files/beside.yang": "files/beside.yang",
		root + "/dir/c.yang":        c,
		root + "/dir/sub/b.yang":    filepath.Join(dir, "dir", "sub", "b.yang"),
	} {
		if got := fsys.userPath(name); got != want {
			t.Errorf("userPath(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestModelFS_Errors(t *testing.T) {
	if _, err := newModelFS(nil, []string{"/"}); err == nil {
		t.Error("the root of the disk is accepted")
	}
	if _, err := newModelFS(nil, []string{filepath.Join(t.TempDir(), "missing")}); err == nil {
		t.Error("a missing directory is accepted")
	}
}
