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
	"errors"
	"iter"
	"slices"

	"github.com/openconfig/goyang/pkg/yang"
	sdcpb "github.com/sdcio/sdc-protos/sdcpb"

	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/utils"
)

// The methods in this file implement store.CompiledSchema, which hides goyang
// from the stores.

func (sc *Schema) Config() *config.SchemaConfig {
	return sc.config
}

func (sc *Schema) Elem(path *sdcpb.Path, withDesc bool) (*sdcpb.SchemaElem, error) {
	e, err := sc.GetEntry(utils.ToStrings(path, false, true))
	if err != nil {
		return nil, err
	}
	return sc.SchemaElemFromYEntry(e, withDesc)
}

func (sc *Schema) ElemsOnPath(path *sdcpb.Path, withDesc bool) ([]*sdcpb.SchemaElem, error) {
	var elems []*sdcpb.SchemaElem
	var errs []error
	err := sc.visitPath(utils.ToStrings(path, false, true), func(e *yang.Entry) {
		elem, err := sc.SchemaElemFromYEntry(e, withDesc)
		if err != nil {
			errs = append(errs, err)
		}
		elems = append(elems, elem)
	})
	return elems, errors.Join(append(errs, err)...)
}

func (sc *Schema) Walk(fn func(path []string, e *sdcpb.SchemaElem) error) error {
	return sc.walk(sc.root, fn)
}

func (sc *Schema) walk(e *yang.Entry, fn func(path []string, e *sdcpb.SchemaElem) error) error {
	// skip choice and case from paths
	if !e.IsChoice() && !e.IsCase() {
		elem, err := sc.SchemaElemFromYEntry(e, true)
		if err != nil {
			return err
		}
		var path []string
		if e != sc.root {
			path = getEntryPath(e)
		}
		err = fn(path, elem)
		if err != nil {
			return err
		}
	}
	for _, ee := range e.Dir {
		err := sc.walk(ee, fn)
		if err != nil {
			return err
		}
	}
	return nil
}

// Unsupported returns nothing, because goyang deletes these nodes.
func (sc *Schema) Unsupported() iter.Seq[[]string] {
	return func(func([]string) bool) {}
}

func (sc *Schema) ToPath(elems []string) (*sdcpb.Path, error) {
	p := &sdcpb.Path{
		Elem: make([]*sdcpb.PathElem, 0),
	}
	err := sc.BuildPath(elems, p)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func getEntryPath(e *yang.Entry) []string {
	rs := make([]string, 0, 1)
	rs = append(rs, e.Name)
	for {
		// done
		if e.Parent == nil {
			break
		}
		// done
		if e.Parent.Name == RootName {
			break
		}
		// skip choice and case
		for e.Parent.IsCase() || e.Parent.IsChoice() {
			e = e.Parent
		}
		rs = append(rs, e.Parent.Name)
		e = e.Parent
	}
	slices.Reverse(rs)
	return rs
}
