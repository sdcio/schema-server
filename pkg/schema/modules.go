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

package schema

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/sdcio/yang-go/yang"

	"github.com/sdcio/schema-server/pkg/config"
)

// selectModules decides which modules are part of the schema. The files of cfg
// must be expanded.
//
// Of several revisions of a listed module yang-go implements the newest, by the
// revision statements in the files. The others stay importable.
func selectModules(cfg *config.SchemaConfig, fsys *modelFS) (yang.SchemaSet, error) {
	excluded, err := excludeFunc(cfg.Excludes)
	if err != nil {
		return yang.SchemaSet{}, err
	}
	set := yang.SchemaSet{FS: fsys, SearchPaths: fsys.searchPaths}
	// whether the file is implemented, by its name in fsys
	listed := make(map[string]bool, len(cfg.Files))
	for _, file := range cfg.Files {
		name, err := fsPath(file)
		if err != nil {
			return yang.SchemaSet{}, err
		}
		// A file can be configured by several paths, such as a relative and an
		// absolute one. It is excluded only if all of them are.
		implemented := !excluded(file)
		if implemented && !listed[name] {
			set.Modules = append(set.Modules, yang.ModuleInput{Path: name, Conformance: yang.ConformanceImplemented})
		}
		listed[name] = listed[name] || implemented
	}
	for name, implemented := range listed {
		if !implemented {
			set.NeverImplemented = append(set.NeverImplemented, name)
		}
	}
	if len(cfg.Excludes) == 0 {
		return set, nil
	}
	// Excludes also apply to files that are only in search paths, or else these
	// could be promoted.
	for _, dir := range set.SearchPaths {
		err := fs.WalkDir(fsys, dir, func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				return fs.SkipDir // yang-go also takes it as empty
			}
			if _, ok := listed[name]; ok || entry.IsDir() || path.Ext(name) != ".yang" {
				return nil
			}
			if excluded(fsys.userPath(name)) {
				listed[name] = false // search paths can be inside of others
				set.NeverImplemented = append(set.NeverImplemented, name)
			}
			return nil
		})
		if err != nil {
			return yang.SchemaSet{}, err
		}
	}
	return set, nil
}

// excludeFunc returns a function that reports whether the path of a file, as the
// user wrote it, matches one of the regular expressions.
func excludeFunc(excludes []string) (func(file string) bool, error) {
	patterns := make([]*regexp.Regexp, 0, len(excludes))
	for _, e := range excludes {
		r, err := regexp.Compile(e)
		if err != nil {
			return nil, err
		}
		patterns = append(patterns, r)
	}
	return func(file string) bool {
		return slices.ContainsFunc(patterns, func(r *regexp.Regexp) bool { return r.MatchString(file) })
	}, nil
}

// expandFiles replaces each directory by the YANG files in and below it, and
// leaves out files that are not YANG files.
func expandFiles(files []string) ([]string, error) {
	expanded := make([]string, 0, len(files))
	for _, file := range files {
		// WalkDir does not follow a link to a directory, except with a separator at the end
		if fi, err := os.Stat(file); err == nil && fi.IsDir() && !os.IsPathSeparator(file[len(file)-1]) {
			file += string(filepath.Separator)
		}
		err := filepath.WalkDir(file, func(name string, _ fs.DirEntry, err error) error {
			if err != nil || filepath.Ext(name) != ".yang" {
				return err
			}
			// not the DirEntry, because name can be a link to a file
			fi, err := os.Stat(name)
			if err != nil {
				return err
			}
			if fi.Mode().IsRegular() {
				expanded = append(expanded, name)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return expanded, nil
}
