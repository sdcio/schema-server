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
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/sdcio/yang-go/yang"

	"github.com/sdcio/schema-server/pkg/config"
)

// selectModules decides which modules are part of the schema. The files of cfg
// must be expanded.
//
// TODO(ticket 04): SearchPaths and NeverImplemented. Until then an import that is
// found only in cfg.Directories is reported as missing.
func selectModules(cfg *config.SchemaConfig, fsys *modelFS) (yang.SchemaSet, error) {
	if len(cfg.Excludes) > 0 {
		return yang.SchemaSet{}, errors.New("excludes are not implemented yet (ticket 04)")
	}
	set := yang.SchemaSet{FS: fsys}
	listed := make(map[string]bool, len(cfg.Files))
	for _, file := range cfg.Files {
		name, err := fsPath(file)
		if err != nil {
			return yang.SchemaSet{}, err
		}
		// a file can be configured by its name and again by its directory
		if listed[name] {
			continue
		}
		listed[name] = true
		set.Modules = append(set.Modules, yang.ModuleInput{Path: name, Conformance: yang.ConformanceImplemented})
	}
	return set, nil
}

// expandFiles replaces each directory by the YANG files in and below it, and
// leaves out files that are not YANG files.
func expandFiles(files []string) ([]string, error) {
	expanded := make([]string, 0, len(files))
	for _, file := range files {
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
