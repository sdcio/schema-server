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

// Command fingerprint writes everything that schema-server returns for a set of
// models as text, and compares two such texts. See README.md.
//
// It uses only the interface of the store and the protobuf, so that the same
// source also builds with another YANG compiler.
package main

import (
	"compress/gzip"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v2"

	"github.com/sdcio/schema-server/pkg/store/persiststore"
)

//go:embed sets.yaml
var defaultSets []byte

// modelSet names the models of one device. The paths are relative to the
// directory with all models.
type modelSet struct {
	Name        string   `yaml:"name"`
	Vendor      string   `yaml:"vendor"`
	Version     string   `yaml:"version"`
	Files       []string `yaml:"files"`
	Directories []string `yaml:"directories"`
	Excludes    []string `yaml:"excludes"`
}

type modelSets []*modelSet

// loadSets reads the sets from a file, or those of this repository if there is
// no file name.
func loadSets(file string) (modelSets, error) {
	b := defaultSets
	if file != "" {
		var err error
		if b, err = os.ReadFile(file); err != nil {
			return nil, err
		}
	}
	var sets modelSets
	if err := yaml.UnmarshalStrict(b, &sets); err != nil {
		return nil, err
	}
	return sets, nil
}

func (sets modelSets) find(name string) (*modelSet, error) {
	var names []string
	for _, s := range sets {
		if s.Name == name {
			return s, nil
		}
		names = append(names, s.Name)
	}
	return nil, fmt.Errorf("unknown set %q, known are: %s", name, strings.Join(names, ", "))
}

func main() {
	root := &cobra.Command{Use: "fingerprint", SilenceUsage: true}
	root.AddCommand(dumpCmd(), compareCmd())
	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}

func dumpCmd() *cobra.Command {
	var models, setsFile, setName, output string
	cmd := &cobra.Command{
		Use:   "dump",
		Short: "write all nodes of a set of models",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			sets, err := loadSets(setsFile)
			if err != nil {
				return err
			}
			set, err := sets.find(setName)
			if err != nil {
				return err
			}
			return dumpToFile(cmd.Context(), models, set, output)
		},
	}
	cmd.Flags().StringVar(&models, "models", ".", "directory with the models")
	cmd.Flags().StringVar(&setsFile, "sets", "", "file with the sets, instead of the built-in one")
	cmd.Flags().StringVar(&setName, "set", "", "name of the set")
	cmd.Flags().StringVarP(&output, "output", "o", "", "file to write, compressed if it ends in .gz")
	_ = cmd.MarkFlagRequired("set")
	_ = cmd.MarkFlagRequired("output")
	return cmd
}

func dumpToFile(ctx context.Context, models string, set *modelSet, output string) (err error) {
	f, err := os.Create(output)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	var w io.Writer = f
	if filepath.Ext(output) == ".gz" {
		gz := gzip.NewWriter(f)
		defer func() { err = errors.Join(err, gz.Close()) }()
		w = gz
	}

	dir, err := os.MkdirTemp("", "fingerprint")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	// The persistent store, because the one in memory has the prefix instead of
	// the name of the module in paths. It is not closed: Close panics on a store
	// without a cache.
	st, err := persiststore.New(ctx, dir, nil, false)
	if err != nil {
		return err
	}
	// Excludes match the whole path of a file. With relative paths, the place of
	// the models cannot change what they match.
	if err := os.Chdir(models); err != nil {
		return err
	}
	s, err := dump(ctx, st, set, w)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "%s: %d nodes, %d of them not listed by the store, %d listed but not found\n",
		set.Name, s.nodes, s.unlisted, s.failed)
	return nil
}

var errDifferent = errors.New("the files differ")

func compareCmd() *cobra.Command {
	var examples int
	cmd := &cobra.Command{
		Use:   "compare OLD NEW",
		Short: "compare two files of dump, grouped by field",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			before, err := open(args[0])
			if err != nil {
				return err
			}
			defer before.Close()
			after, err := open(args[1])
			if err != nil {
				return err
			}
			defer after.Close()
			r, err := compare(before, after, examples)
			if err != nil {
				return err
			}
			r.print(cmd.OutOrStdout())
			if !r.equal() {
				return errDifferent
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&examples, "examples", 3, "examples for each group, 0 for all")
	return cmd
}

// open also reads compressed files.
func open(name string) (io.ReadCloser, error) {
	f, err := os.Open(name)
	if err != nil || filepath.Ext(name) != ".gz" {
		return f, err
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("%s: %w", name, err), f.Close())
	}
	return struct {
		io.Reader
		io.Closer
	}{gz, f}, nil
}
