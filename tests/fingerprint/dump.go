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

package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/sdcio/logger"
	sdcpb "github.com/sdcio/sdc-protos/sdcpb"

	"github.com/sdcio/schema-server/pkg/store"
)

// anydataStatement finds the names of anydata and anyxml nodes in a model.
var anydataStatement = regexp.MustCompile(`\b(?:anydata|anyxml)\s+["']?([\w.-]+)["']?\s*[{;]`)

type dumper struct {
	ctx    context.Context
	store  store.Store
	schema *sdcpb.Schema
	w      *bufio.Writer

	// anydata are the names of anydata and anyxml nodes. They are looked up in
	// every container, in case the store has such a node without listing it.
	anydata []string

	stats stats
}

type stats struct {
	nodes, unlisted, failed int
}

// dump loads the models of a set into the store and writes every node.
func dump(ctx context.Context, st store.Store, set *modelSet, w io.Writer) (stats, error) {
	d := &dumper{
		ctx:    ctx,
		store:  st,
		schema: &sdcpb.Schema{Name: set.Name, Vendor: set.Vendor, Version: set.Version},
		w:      bufio.NewWriter(w),
	}
	var err error
	if d.anydata, err = anydataNames(slices.Concat(set.Files, set.Directories)); err != nil {
		return d.stats, err
	}
	_, err = st.CreateSchema(ctx, &sdcpb.CreateSchemaRequest{
		Schema:    d.schema,
		File:      slices.Clone(set.Files),
		Directory: slices.Clone(set.Directories),
		Exclude:   slices.Clone(set.Excludes),
	})
	if err != nil {
		return d.stats, err
	}

	fmt.Fprintf(d.w, "# set: %s\n", set.Name)
	fmt.Fprintf(d.w, "# files: %s\n", strings.Join(set.Files, " "))
	fmt.Fprintf(d.w, "# directories: %s\n", strings.Join(set.Directories, " "))
	fmt.Fprintf(d.w, "# excludes: %s\n", strings.Join(set.Excludes, " "))
	fmt.Fprintf(d.w, "# The store has no kind for anydata and anyxml, it returns them as containers.\n")
	fmt.Fprintf(d.w, "# Nodes with one of their names that no parent lists are marked as unlisted.\n")
	fmt.Fprintf(d.w, "# names of anydata and anyxml in the models: %s\n", strings.Join(d.anydata, " "))

	root, err := d.get(nil)
	if err != nil {
		return d.stats, fmt.Errorf("root: %w", err)
	}
	d.write("/", root, nil, false)
	modules := slices.Clone(root.GetContainer().GetChildren())
	slices.Sort(modules)
	for _, module := range slices.Compact(modules) {
		d.module(module)
	}

	fmt.Fprintf(d.w, "# nodes: %d, not listed by the store: %d\n", d.stats.nodes, d.stats.unlisted)
	return d.stats, d.w.Flush()
}

func (d *dumper) module(name string) {
	e, err := d.get([]string{name})
	if err != nil {
		d.fail("/"+name, err)
		return
	}
	d.write("/"+name, e, nil, false)
	d.children("/"+name+":", e, func(child string) []string {
		if child == name {
			// The store reads "m:m" as the module m. A second element gives
			// the node of that name.
			return []string{name + ":" + name, name}
		}
		return []string{name + ":" + child}
	})
}

// children writes the nodes below e. The path in the text starts with prefix,
// lookup returns the path for the store.
func (d *dumper) children(prefix string, e *sdcpb.SchemaElem, lookup func(child string) []string) {
	c := e.GetContainer()
	if c == nil {
		return
	}
	// inParent has the copies of the leaves that are part of the container.
	inParent := map[string]*sdcpb.SchemaElem{}
	names := slices.Clone(c.GetChildren())
	for _, l := range slices.Concat(c.GetKeys(), c.GetFields()) {
		names = append(names, l.GetName())
		inParent[l.GetName()] = &sdcpb.SchemaElem{Schema: &sdcpb.SchemaElem_Field{Field: l}}
	}
	for _, l := range c.GetLeaflists() {
		names = append(names, l.GetName())
		inParent[l.GetName()] = &sdcpb.SchemaElem{Schema: &sdcpb.SchemaElem_Leaflist{Leaflist: l}}
	}
	listed := map[string]bool{}
	for _, name := range names {
		listed[name] = true
	}
	for _, name := range d.anydata {
		if !listed[name] {
			names = append(names, name)
		}
	}
	slices.Sort(names)

	for _, name := range slices.Compact(names) {
		path := lookup(name)
		child, err := d.get(path)
		if err != nil {
			if listed[name] {
				d.fail(prefix+name, err)
			}
			continue
		}
		d.write(prefix+name, child, inParent[name], !listed[name])
		d.children(prefix+name+"/", child, func(child string) []string {
			return append(slices.Clone(path), child)
		})
	}
}

func (d *dumper) get(path []string) (*sdcpb.SchemaElem, error) {
	p := &sdcpb.Path{}
	for _, name := range path {
		p.Elem = append(p.Elem, &sdcpb.PathElem{Name: name})
	}
	r, err := d.store.GetSchema(d.ctx, &sdcpb.GetSchemaRequest{Schema: d.schema, Path: p, WithDescription: true})
	return r.GetSchema(), err
}

func (d *dumper) write(path string, e, inParent *sdcpb.SchemaElem, unlisted bool) {
	d.stats.nodes++
	fmt.Fprintln(d.w, path)
	if unlisted {
		d.stats.unlisted++
		fmt.Fprintln(d.w, "  unlisted: true")
	}
	lines := render(e)
	for _, line := range lines {
		fmt.Fprintln(d.w, "  "+line)
	}
	if inParent == nil {
		return
	}
	// The parent has a full copy of the leaf. Clients use both, so a copy that
	// is not the same must show.
	copied := render(inParent)
	if slices.Equal(copied, lines) {
		return
	}
	for _, line := range copied {
		if !slices.Contains(lines, line) {
			fmt.Fprintln(d.w, "  in_parent."+line)
		}
	}
	for _, line := range lines {
		if !slices.Contains(copied, line) {
			field, _, _ := strings.Cut(line, ": ")
			fmt.Fprintln(d.w, "  not_in_parent."+field+": true")
		}
	}
}

// fail records a node that is listed, but that the store does not find.
func (d *dumper) fail(path string, err error) {
	d.stats.nodes++
	d.stats.failed++
	fmt.Fprintf(d.w, "%s\n  lookup_failed: true\n", path)
	logger.FromContext(d.ctx).Error(err, "node is listed, but not found", "path", path)
}

// anydataNames returns the names of all anydata and anyxml nodes in the models.
// The store does not tell them from containers.
func anydataNames(paths []string) ([]string, error) {
	var names []string
	for _, root := range paths {
		if filepath.Ext(root) == ".yang" {
			// The store also searches the directory of a file.
			root = filepath.Dir(root)
		}
		err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() || filepath.Ext(path) != ".yang" {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, m := range anydataStatement.FindAllSubmatch(b, -1) {
				names = append(names, string(m[1]))
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}
