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
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// modelFS shows yang-go only the configured files and directories, and the YANG
// files directly beside a configured file. The directory of a file is a search
// path, but what is below it can be a whole home directory.
//
// A name in it is the absolute path without the leading slash. A file that is
// configured twice, such as by its name and by its directory, therefore has only
// one name, and the directory of a file is the same as on disk. The directories
// above the configured ones list only what leads to these.
type modelFS struct {
	// from names in the file system to paths as the user wrote them
	files map[string]string
	dirs  map[string]string
	// the directories above files and dirs, with their entries by name
	parents map[string]map[string]fs.DirEntry
	// the configured directories and those of the configured files
	searchPaths []string
}

// newModelFS fails if a file or directory does not exist. An entry of dirs can
// also be a file.
func newModelFS(files, dirs []string) (*modelFS, error) {
	fsys := &modelFS{
		files:   map[string]string{},
		dirs:    map[string]string{},
		parents: map[string]map[string]fs.DirEntry{".": {}},
	}
	beside := map[string]string{}
	for _, configured := range slices.Concat(files, dirs) {
		name, err := fsPath(configured)
		if err != nil {
			return nil, err
		}
		fi, err := os.Stat(osPath(name))
		if err != nil {
			return nil, err
		}
		names := fsys.files
		if fi.IsDir() {
			names = fsys.dirs
		} else if dir := path.Dir(name); beside[dir] == "" {
			beside[dir] = filepath.Dir(configured)
		}
		if _, ok := names[name]; ok {
			continue
		}
		names[name] = configured
		fsys.addToParents(name, fs.FileInfoToDirEntry(fi))
	}
	fsys.searchPaths = slices.Collect(maps.Keys(fsys.dirs))
	for dir, configured := range beside {
		if _, ok := fsys.dirs[dir]; ok {
			continue
		}
		fsys.searchPaths = append(fsys.searchPaths, dir)
		if _, ok := fsys.configured(dir); !ok {
			fsys.addFilesIn(dir, configured)
		}
	}
	slices.Sort(fsys.searchPaths)
	return fsys, nil
}

// addFilesIn adds the YANG files directly in dir, which the user wrote as
// configured. What cannot be read is left out, because nobody asked for it.
func (fsys *modelFS) addFilesIn(dir, configured string) {
	entries, _ := os.ReadDir(osPath(dir))
	for _, entry := range entries {
		name := path.Join(dir, entry.Name())
		if _, ok := fsys.files[name]; ok || path.Ext(name) != ".yang" {
			continue
		}
		// not the entry, because it can be a link to a file
		fi, err := os.Stat(osPath(name))
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		fsys.files[name] = filepath.Join(configured, entry.Name())
		fsys.addToParents(name, fs.FileInfoToDirEntry(fi))
	}
}

func (fsys *modelFS) addToParents(name string, entry fs.DirEntry) {
	for name != "." {
		dir := path.Dir(name)
		entries, known := fsys.parents[dir]
		if !known {
			entries = map[string]fs.DirEntry{}
			fsys.parents[dir] = entries
		}
		entries[path.Base(name)] = entry
		if known {
			return
		}
		name, entry = dir, fs.FileInfoToDirEntry(parentInfo(path.Base(dir)))
	}
}

// Open implements fs.FS.
func (fsys *modelFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if _, ok := fsys.configured(name); ok {
		return os.Open(osPath(name))
	}
	if entries, ok := fsys.parents[name]; ok {
		return &parentDir{
			info:    parentInfo(path.Base(name)),
			entries: slices.SortedFunc(maps.Values(entries), compareEntries),
		}, nil
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

// configured returns the path of a configured file, or of anything in a
// configured directory, as the user would write it.
func (fsys *modelFS) configured(name string) (string, bool) {
	if file, ok := fsys.files[name]; ok {
		return file, true
	}
	for dir := name; dir != "."; dir = path.Dir(dir) {
		if configured, ok := fsys.dirs[dir]; ok {
			return filepath.Join(configured, filepath.FromSlash(strings.TrimPrefix(name, dir))), true
		}
	}
	return "", false
}

// userPath turns a name from a diagnostic into a path that the user knows.
func (fsys *modelFS) userPath(name string) string {
	if configured, ok := fsys.configured(name); ok {
		return configured
	}
	return name
}

// fsPath returns the name that a configured path has in a modelFS.
func fsPath(configured string) (string, error) {
	abs, err := filepath.Abs(configured)
	if err != nil {
		return "", err
	}
	name := strings.TrimPrefix(filepath.ToSlash(abs), "/")
	if name == "" {
		return "", fmt.Errorf("%q cannot be used for models, because the whole disk would be searched", configured)
	}
	return name, nil
}

func osPath(name string) string {
	return filepath.FromSlash("/" + name)
}

func compareEntries(a, b fs.DirEntry) int {
	return strings.Compare(a.Name(), b.Name())
}

// parentDir is an open directory above the configured ones.
type parentDir struct {
	info    parentInfo
	entries []fs.DirEntry
}

func (d *parentDir) Stat() (fs.FileInfo, error) { return d.info, nil }
func (d *parentDir) Close() error               { return nil }

func (d *parentDir) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.info.Name(), Err: fs.ErrInvalid}
}

// ReadDir implements fs.ReadDirFile.
func (d *parentDir) ReadDir(n int) ([]fs.DirEntry, error) {
	if n <= 0 {
		n = len(d.entries)
	} else if len(d.entries) == 0 {
		return nil, io.EOF
	}
	n = min(n, len(d.entries))
	entries := d.entries[:n]
	d.entries = d.entries[n:]
	return entries, nil
}

// parentInfo is the name of a directory above the configured ones.
type parentInfo string

func (i parentInfo) Name() string     { return string(i) }
func (parentInfo) Size() int64        { return 0 }
func (parentInfo) Mode() fs.FileMode  { return fs.ModeDir | 0o555 }
func (parentInfo) ModTime() time.Time { return time.Time{} }
func (parentInfo) IsDir() bool        { return true }
func (parentInfo) Sys() any           { return nil }
