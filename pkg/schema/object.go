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
	"fmt"
	"sort"
	"strings"

	"github.com/go-logr/logr"
	"github.com/openconfig/goyang/pkg/yang"
	"github.com/sdcio/logger"
	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/utils"
	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
)

func (sc *Schema) SchemaElemFromYEntry(e *yang.Entry, withDesc bool) (*sdcpb.SchemaElem, error) {
	switch {
	case e.IsLeaf():
		leaf, err := sc.leafFromYEntry(e, withDesc)
		if err != nil {
			return nil, err
		}
		return &sdcpb.SchemaElem{
			Schema: &sdcpb.SchemaElem_Field{
				Field: leaf,
			},
		}, nil
	case e.IsLeafList():
		leaflist, err := sc.leafListFromYEntry(e, withDesc)
		if err != nil {
			return nil, err
		}
		return &sdcpb.SchemaElem{
			Schema: &sdcpb.SchemaElem_Leaflist{
				Leaflist: leaflist,
			},
		}, nil
	default:
		container, err := sc.containerFromYEntry(e, withDesc)
		if err != nil {
			return nil, err
		}
		return &sdcpb.SchemaElem{
			Schema: &sdcpb.SchemaElem_Container{
				Container: container,
			},
		}, nil
	}
}

func (sc *Schema) GetEntry(pe []string) (*yang.Entry, error) {
	return sc.GetEntryWithOrigin(pe, "")
}

func (sc *Schema) FindPossibleModulesForPathElement(e *yang.Entry, pathElement string) ([]*yang.Entry, error) {
	if e == nil {
		return nil, errors.New("nil yang entry")
	}

	prefix, path, foundPrefix := strings.Cut(pathElement, ":")
	if !foundPrefix {
		path = prefix
		prefix = ""
	}
	// try to shortcut by returning the module directly if pathElement matches the name/prefix
	if mod, ok := e.Dir[path]; ok && (!foundPrefix || moduleHintMatches(mod, prefix)) {
		return []*yang.Entry{mod}, nil
	}

	switch {
	case e.Node == nil && e.Name != RootName:
		return nil, fmt.Errorf("entry has no Node but is not root, instead is %s", e.Name)
	case e.Node == nil:
		entries := make([]*yang.Entry, 0)
		for _, entry := range sc.root.Dir {
			if _, ok := entry.Dir[path]; ok && (!foundPrefix || moduleHintMatches(entry, prefix)) {
				entries = append(entries, entry)
			}
		}
		if len(entries) == 0 {
			return nil, fmt.Errorf("unable to find entry for prefix %q, path %q in root", prefix, path)
		}
		sort.Slice(entries, func(i, j int) bool {
			return utils.SortModulesAB(entries[i].Name, entries[j].Name, config.DeprioritizedModules)
		})
		return entries, nil

	default:
		mod := yang.RootNode(e.Node)
		if prefix == mod.GetPrefix() {
			foundEntry, ok := sc.root.Dir[mod.Name]
			if !ok {
				return nil, fmt.Errorf("module %q not found in loaded modules", mod.Name)
			}
			if _, ok := foundEntry.Dir[path]; ok {
				return []*yang.Entry{foundEntry}, nil
			}
		}

		for _, i := range mod.Import {
			if prefix == i.Prefix.Name {
				foundEntry, ok := sc.root.Dir[i.Name]
				if !ok {
					return nil, fmt.Errorf("module %q not found in loaded modules", i.Name)
				}
				if _, ok := foundEntry.Dir[path]; ok {
					return []*yang.Entry{foundEntry}, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("error getting Element for pathElement %q", pathElement)
}

// ownerModule returns the name of the YANG module that defines e (the module containing the
// statement e was compiled from), or "" if unknown. For an augmented child this is the
// *augmenting* module, not the module owning the augment's target -- which is what a caller
// needs in order to disambiguate two same-named children retained via yang.Entry.Collisions
// (see SS-2 / ticket 10 in sdcio/data-server's .scratch/cisco-ios-xr-schema-collision).
func ownerModule(e *yang.Entry) string {
	if e == nil || e.Node == nil {
		return ""
	}
	mod := yang.RootNode(e.Node)
	if mod == nil {
		return ""
	}
	return mod.Name
}

// lookupChild resolves a single path element (optionally "module:name"-prefixed) against e's
// children, honoring augment-merge collisions retained via yang.Entry.Collisions/Candidates
// instead of only ever seeing the winner in e.Dir[name] (see GY-1 in sdcio/goyang and ticket 10
// in sdcio/data-server's .scratch/cisco-ios-xr-schema-collision).
//
// Return contract (mirrors the existing "e.Dir[x]" two-value lookups this replaces, plus an
// error channel for ambiguity):
//   - (nil, nil):  no child by that local name -- caller should fall back to its next strategy
//     (e.g. findChoiceCase), exactly as a failed map lookup did before.
//   - (entry, nil): exactly one candidate (the common case: no collision, or a module prefix
//     picked one candidate unambiguously).
//   - (nil, err):  more than one candidate and no (or non-matching) module prefix -- caller
//     must propagate err (an *AmbiguousPathError) rather than silently picking one.
func lookupChild(e *yang.Entry, pathElem string) (*yang.Entry, error) {
	if e == nil {
		return nil, nil
	}
	prefix, name, hasPrefix := strings.Cut(pathElem, ":")
	if !hasPrefix {
		name = prefix
		prefix = ""
	}
	candidates := e.Candidates(name)
	if len(candidates) == 0 {
		return nil, nil
	}
	if hasPrefix {
		for _, c := range candidates {
			if ownerModule(c) == prefix {
				return c, nil
			}
		}
		return nil, nil
	}
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	mods := make([]string, 0, len(candidates))
	for _, c := range candidates {
		mods = append(mods, ownerModule(c))
	}
	sort.Slice(mods, func(i, j int) bool {
		return utils.SortModulesAB(mods[i], mods[j], config.DeprioritizedModules)
	})
	return nil, &AmbiguousPathError{PathPrefix: name, Modules: mods}
}

func getEntry(log logr.Logger, e *yang.Entry, pe []string) (*yang.Entry, error) {
	log.V(logger.VTrace).Info("getEntry",
		"name", e.Name,
		"dir", e.IsDir(),
		"choice", e.IsChoice(),
		"case", e.IsCase(),
		"path", pe,
	)
	switch len(pe) {
	case 0:
		switch {
		case e.IsCase(), e.IsChoice():
			if ee := e.Dir[e.Name]; ee != nil {
				return ee, nil
			}
			// case e.IsContainer():
			// 	if ee := e.Dir[e.Name]; ee != nil {
			// 		if ee.IsCase() || ee.IsChoice() {
			// 			return ee, nil
			// 		}
			// 	}
		}
		return e, nil
	default:
		if e.Dir == nil {
			return nil, errors.New("not found")
		}
		// Direct children of a container/list may include augment-merge collisions (ticket 10):
		// check lookupChild first so an ambiguous local name errors out instead of silently
		// resolving to whichever candidate goyang's merge() happened to keep as the Dir winner.
		if e.IsContainer() || e.IsList() {
			if ee, err := lookupChild(e, pe[0]); err != nil {
				return nil, err
			} else if ee != nil {
				return getEntry(log, ee, pe[1:])
			}
		}
		for _, ee := range getChildren(e) {
			// fmt.Printf("entry %s, child %s | %s\n", e.Name, ee.Name, pe)

			// prefix will be in [0] if exists, so path will always be in last index
			// compare name without prefix
			pathElements := strings.SplitN(pe[0], ":", 2)
			if ee.Name != pathElements[len(pathElements)-1] {
				continue
			}
			return getEntry(log, ee, pe[1:])
		}
		// fmt.Println("entry name", e.Name, pe)
		return nil, fmt.Errorf("%q not a child entry of %v", pe[0], e.Name)
	}
}

func (sc *Schema) BuildPath(pe []string, p *sdcpb.Path) error {
	if len(pe) == 0 {
		return nil
	}
	sc.m.RLock()
	defer sc.m.RUnlock()
	if p.GetElem() == nil {
		p.Elem = make([]*sdcpb.PathElem, 0, 1)
	}

	parsed := ParsePathElems(pe, "")
	names := UnprefixedNames(parsed)
	firstElem := pe[0]
	if parsed[0].Module != "" {
		firstElem = parsed[0].Module + ":" + parsed[0].Name
	}

	mods, err := sc.FindPossibleModulesForPathElement(sc.root, firstElem)
	if err != nil {
		return err
	}

	type buildWinner struct {
		moduleName string
	}
	winners := make([]buildWinner, 0, len(mods))
	savedElem := make([]*sdcpb.PathElem, 0)

	for _, mod := range mods {
		child, ok := mod.Dir[names[0]]
		if !ok {
			continue
		}
		trial := &sdcpb.Path{Elem: make([]*sdcpb.PathElem, 0, len(names))}
		if err := sc.buildPath(names, trial, child); err != nil {
			// Same rule as resolvePath (matchpath.go): a candidate module's subtree simply not
			// containing this path is an expected miss, but an *AmbiguousPathError means this
			// candidate module's subtree contains a nested augment-merge collision (ticket 10 /
			// SS-2) -- surface it instead of silently discarding it as a failed trial.
			var amb *AmbiguousPathError
			if errors.As(err, &amb) {
				return err
			}
			continue
		}
		winners = append(winners, buildWinner{moduleName: mod.Name})
		if len(savedElem) == 0 {
			savedElem = trial.Elem
		}
	}

	if len(winners) == 0 {
		return fmt.Errorf("path %v does not exist in schema %s", pe, sc.config.GetSchema().String())
	}
	if len(winners) > 1 {
		moduleNames := make([]string, len(winners))
		for i, w := range winners {
			moduleNames[i] = w.moduleName
		}
		sort.Slice(moduleNames, func(i, j int) bool {
			return utils.SortModulesAB(moduleNames[i], moduleNames[j], config.DeprioritizedModules)
		})
		return &AmbiguousPathError{PathPrefix: strings.Join(names, "/"), Modules: moduleNames}
	}

	p.Elem = savedElem
	if parsed[0].Module != "" {
		if len(p.Elem) > 0 {
			p.Elem[0].Name = parsed[0].Module + ":" + p.Elem[0].GetName()
		}
	}
	return nil
}

func (sc *Schema) buildPath(pe []string, p *sdcpb.Path, e *yang.Entry) error {
	sc.log.V(logger.VTrace).Info("buildPath",
		"remaining-path", pe,
		"path", p,
		"entry-name", e.Name,
		"is-choice", e.IsChoice(),
		"is-case", e.IsCase(),
		"children", e.Dir,
	)

	lpe := len(pe)
	cpe := &sdcpb.PathElem{
		Name: e.Name,
		Key:  make(map[string]string),
	}
	if lpe == 0 {
		p.Elem = append(p.Elem, cpe)
		return nil
	}

	switch {
	case e.IsList():
		if cpe.GetKey() == nil {
			cpe.Key = make(map[string]string)
		}
		p.Elem = append(p.Elem, cpe)
		keys := strings.Fields(e.Key)
		sort.Strings(keys)
		count := 1
		for i, k := range keys {
			if i+1 >= lpe {
				break
			}
			count++
			cpe.Key[k] = pe[i+1]
		}
		if lpe == count {
			return nil
		}
		nxt := pe[count]
		if ee, err := lookupChild(e, nxt); err != nil {
			return err
		} else if ee != nil {
			return sc.buildPath(pe[count:], p, ee)
		}
		// find choices/cases
		ee, err := sc.findChoiceCase(e, pe[count-1:])
		if err != nil {
			return fmt.Errorf("list %s - %v", e.Name, err)
		}
		return sc.buildPath(pe[count:], p, ee)
	case e.IsChoice():
		p.Elem = append(p.Elem, cpe)
		for _, entry := range e.Dir {
			if entry.IsCase() {
				if ee, ok := entry.Dir[pe[0]]; ok {
					return sc.buildPath(pe[1:], p, ee)
				}
			} else {
				if ee, ok := e.Dir[pe[0]]; ok {
					return sc.buildPath(pe[1:], p, ee)
				}
			}
		}
		return fmt.Errorf("choice %s - unknown element %s", e.Name, pe[0])
	case e.IsCase():
		// RFC7950 7.9.2: A case node does not exist in the data tree.
		// p.Elem = append(p.Elem, cpe)
		if ee, ok := e.Dir[pe[0]]; ok {
			return sc.buildPath(pe[1:], p, ee)
		}
		if ee, ok := e.Dir[e.Name]; ok {
			return sc.buildPath(pe, p, ee)
		}
		return fmt.Errorf("case %s - unknown element %s", e.Name, pe[0])
	case e.IsContainer():
		// implicit case: child with same name which is a choice
		if ee, err := lookupChild(e, pe[0]); err != nil {
			return err
		} else if ee != nil && ee.IsChoice() {
			return sc.buildPath(pe[1:], p, ee)
		}

		p.Elem = append(p.Elem, cpe)
		if ee, err := lookupChild(e, pe[0]); err != nil {
			return err
		} else if ee != nil {
			return sc.buildPath(pe, p, ee)
		}
		if lpe == 1 {
			return nil
		}
		if ee, err := lookupChild(e, pe[1]); err != nil {
			return err
		} else if ee != nil {
			return sc.buildPath(pe[1:], p, ee)
		}
		// find choice/case
		ee, err := sc.findChoiceCase(e, pe)
		if err != nil {
			return fmt.Errorf("container %s - %v", e.Name, err)
		}
		return sc.buildPath(pe[1:], p, ee)
	case e.IsLeaf():
		if lpe != 1 {
			return fmt.Errorf("leaf %s - unknown element %v", e.Name, pe[0])
		}
		p.Elem = append(p.Elem, cpe)
	case e.IsLeafList():
		p.Elem = append(p.Elem, cpe)
		switch lpe {
		case 1:
		case 2:
			cpe.Key[cpe.Name] = pe[1]
		default:
			return fmt.Errorf("leafList %s - unknown element %q", e.Name, pe[2])
		}
	}
	return nil
}

func getChildren(e *yang.Entry) []*yang.Entry {
	switch {
	case e.IsChoice(), e.IsCase(), e.IsContainer(), e.IsList():
		rs := make([]*yang.Entry, 0, len(e.Dir))
		for _, ee := range e.Dir {
			if ee.IsChoice() || ee.IsCase() {
				rs = append(rs, getChildren(ee)...)
				continue
			}
			rs = append(rs, ee)
		}
		//sort.Slice(rs, sortFn(rs))
		return rs
		// case e.IsCase():
		// 	rs := make([]*yang.Entry, 0, len(e.Dir))
		// 	// if len(e.Dir) == 0 {
		// 	// 	rs = append(rs, e)
		// 	// 	return rs
		// 	// }

		// 	for _, ee := range e.Dir {
		// 		if ee.IsChoice() || ee.IsCase() {
		// 			rs = append(rs, getChildren(ee)...)
		// 			continue
		// 		}
		// 		rs = append(rs, ee)
		// 	}
		// 	//sort.Slice(rs, sortFn(rs))
		// 	return rs
		// case e.IsContainer():
		// 	rs := make([]*yang.Entry, 0, len(e.Dir))
		// 	for _, ee := range e.Dir {
		// 		if ee.IsChoice() || ee.IsCase() {
		// 			rs = append(rs, getChildren(ee)...)
		// 			continue
		// 		}
		// 		rs = append(rs, ee)
		// 	}
		// 	//sort.Slice(rs, sortFn(rs))
		// 	return rs
		// case e.IsList():
		// 	rs := make([]*yang.Entry, 0, len(e.Dir))
		// 	for _, ee := range e.Dir {
		// 		if ee.IsChoice() || ee.IsCase() {
		// 			rs = append(rs, getChildren(ee)...)
		// 			continue
		// 		}
		// 		rs = append(rs, ee)
		// 	}
		// 	//sort.Slice(rs, sortFn(rs))
		// 	return rs
	default:
		return nil
	}
}

func getParent(e *yang.Entry) *yang.Entry {
	if e == nil {
		return nil
	}
	if e.Parent != nil && e.Parent.Name == RootName {
		return nil
	}
	// if !e.IsChoice() && !e.IsCase() {
	// 	return e.Parent
	// }
	// if e.Parent.IsCase() || e.Parent.IsChoice() {
	// 	fmt.Println("getParent Parent", e.Parent.Name, e.Parent.IsChoice(), e.Parent.IsCase())
	// 	return getParent(e.Parent)
	// }
	return e.Parent
}

func sortFn(rs []*yang.Entry) func(i, j int) bool {
	return func(i, j int) bool {
		switch {
		case rs[i].IsLeaf():
			switch {
			case rs[j].IsLeaf():
				return rs[i].Name < rs[j].Name
			default:
				return true
			}
		case rs[i].IsChoice():
			switch {
			case rs[j].IsLeaf():
				return false
			case rs[j].IsChoice():
				return rs[i].Name < rs[j].Name
			default:
				return true
			}
		case rs[i].IsCase():
			switch {
			case rs[j].IsLeaf():
				return false
			case rs[j].IsChoice():
				return false
			// case rs[j].IsLeafList():
			// 	return false
			case rs[j].IsCase():
				return rs[i].Name < rs[j].Name
			default:
				return true
			}
		case rs[i].IsContainer():
			switch {
			case rs[j].IsContainer():
				return rs[i].Name < rs[j].Name
			default:
				return false
			}
		default:
			return false
		}
	}
}

// ch

func (sc *Schema) GetEntryCh(pe []string, ch chan *yang.Entry) error {
	return sc.GetEntryChWithOrigin(pe, "", ch)
}

func (sc *Schema) GetEntryChWithOrigin(pe []string, origin string, ch chan *yang.Entry) error {
	defer close(ch)
	if len(pe) == 0 {
		sc.m.RLock()
		defer sc.m.RUnlock()
		ch <- sc.root
		return nil
	}

	sc.m.RLock()
	defer sc.m.RUnlock()
	winners, names, err := sc.resolvePath(pe, origin)
	if err != nil {
		return err
	}
	mod := winners[0].module
	entry := winners[0].entry
	if len(names) == 1 && entry == mod {
		ch <- mod
		return nil
	}
	return getEntryCh(sc.log, mod, names, ch)
}

func getEntryCh(log logr.Logger, e *yang.Entry, pe []string, ch chan *yang.Entry) error {
	log.V(logger.VTrace).Info("getEntryCh",
		"path", pe,
		"name", e.Name,
		"dir", e.IsDir(),
		"choice", e.IsChoice(),
		"case", e.IsCase(),
	)
	switch len(pe) {
	case 0:
		switch {
		case e.IsCase(), e.IsChoice():
			if ee := e.Dir[e.Name]; ee != nil {
				ch <- ee
				return nil
			}
			// case e.IsContainer():
			// 	if ee := e.Dir[e.Name]; ee != nil {
			// 		if ee.IsCase() || ee.IsChoice() {
			// 			//ch <- ee
			// 			return nil
			// 		}
			// 	}
		}
		return nil
	default:
		if e.Dir == nil {
			return errors.New("not found")
		}
		// Same augment-merge collision guard as getEntry (ticket 10): don't let getChildren's
		// choice/case-flattening loop below silently pick the Dir winner when pe[0] is ambiguous.
		if e.IsContainer() || e.IsList() {
			if ee, err := lookupChild(e, pe[0]); err != nil {
				return err
			} else if ee != nil {
				ch <- ee
				return getEntryCh(log, ee, pe[1:], ch)
			}
		}
		for _, ee := range getChildren(e) {
			// fmt.Printf("entry %s, child %s | %s\n", e.Name, ee.Name, pe)
			if ee.Name != pe[0] {
				continue
			}
			log.V(logger.VDebug).Info("getEntryCh child match",
				"path", pe,
				"child", ee.Name,
				"dir", e.IsDir(),
				"container", e.IsContainer(),
				"choice", e.IsChoice(),
				"case", e.IsCase(),
			)

			ch <- ee
			return getEntryCh(log, ee, pe[1:], ch)
		}
		// fmt.Println("entry name", e.Name, pe)
		return fmt.Errorf("%q not found", pe[0])
	}
}

// findChoiceCase finds an entry nested in a choice and potentially a case statement
func (sc *Schema) findChoiceCase(e *yang.Entry, pe []string) (*yang.Entry, error) {
	if len(pe) == 0 {
		return e, nil
	}
	for _, ee := range e.Dir {
		if !ee.IsChoice() {
			continue
		}
		if eee, ok := ee.Dir[pe[1]]; ok && !eee.IsCase() {
			return eee, nil
		}
		// assume there was a case obj,
		// search one step deeper
		for _, eee := range ee.Dir {
			if !eee.IsCase() {
				continue
			}
			if eeee, ok := eee.Dir[pe[1]]; ok {
				return eeee, nil
			}
		}
	}
	return nil, fmt.Errorf("unknown element %s", pe[1])
}
