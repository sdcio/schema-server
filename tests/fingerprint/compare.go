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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
)

var (
	listIndex = regexp.MustCompile(`\[\d+\]`)
	mapKey    = regexp.MustCompile(`\{[^}]*\}`)
	// pathOrder makes a parent and its subtree come before its next sibling:
	// "/a/b" is before "/a-b", although "-" is before "/" in ASCII.
	pathOrder = strings.NewReplacer("/", "\x00", ":", "\x01")
)

type node struct {
	path, key string
	fields    map[string]string
}

// reader returns the nodes of one file in turn. Large models do not fit into
// memory twice.
type reader struct {
	r    *bufio.Reader
	next string // the path of the next node, already read
	last string // the key of the last node
	n    int
	done bool
}

func (r *reader) line() (string, error) {
	s, err := r.r.ReadString('\n')
	if errors.Is(err, io.EOF) {
		return "", errors.New("the file is not complete, its last line is missing")
	}
	return strings.TrimSuffix(s, "\n"), err
}

// read returns nil after the last node.
func (r *reader) read() (*node, error) {
	n := &node{path: r.next, fields: map[string]string{}}
	r.next = ""
	for !r.done {
		s, err := r.line()
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(s, "# nodes: ") {
			r.done = true
			var want int
			if _, err := fmt.Sscanf(s, "# nodes: %d,", &want); err != nil {
				return nil, fmt.Errorf("line %q: %w", s, err)
			}
			got := r.n
			if n.path != "" {
				got++
			}
			if got != want {
				return nil, fmt.Errorf("the file has %d nodes instead of %d", got, want)
			}
			break
		}
		if strings.HasPrefix(s, "#") {
			continue
		}
		if strings.HasPrefix(s, "/") {
			if n.path == "" {
				n.path = s
				continue
			}
			r.next = s
			break
		}
		field, value, ok := strings.Cut(strings.TrimPrefix(s, "  "), ": ")
		if !ok || n.path == "" {
			return nil, fmt.Errorf("unexpected line %q", s)
		}
		n.fields[field] = value
	}
	if n.path == "" {
		return nil, nil
	}
	n.key = pathOrder.Replace(strings.TrimPrefix(n.path, "/"))
	if r.n > 0 && n.key <= r.last {
		return nil, fmt.Errorf("node %s is not in order", n.path)
	}
	r.n++
	r.last = n.key
	return n, nil
}

// missing are the nodes that only one of the files has.
type missing struct {
	nodes    int
	byModule map[string]int
	top      []*missingTop
	topCount int
	current  *missingTop
}

type missingTop struct {
	path, key string
	below     int
}

func (m *missing) add(n *node, examples int) {
	m.nodes++
	if m.byModule == nil {
		m.byModule = map[string]int{}
	}
	module, _, _ := strings.Cut(strings.TrimPrefix(n.path, "/"), ":")
	m.byModule[module]++
	// Only the topmost node is an example. The key of a module ends where that
	// of its nodes goes on with another separator.
	if m.current != nil && (strings.HasPrefix(n.key, m.current.key+"\x00") || strings.HasPrefix(n.key, m.current.key+"\x01")) {
		m.current.below++
		return
	}
	m.current = &missingTop{path: n.path, key: n.key}
	m.topCount++
	if examples == 0 || len(m.top) < examples {
		m.top = append(m.top, m.current)
	}
}

type difference struct {
	path, old, new string
}

// group are the differences of one field. The position in a list and the key of
// a map are not part of its name.
type group struct {
	count    int
	examples []difference
}

type report struct {
	oldNodes, newNodes int
	onlyOld, onlyNew   missing
	groups             map[string]*group
}

func (r *report) equal() bool {
	return r.onlyOld.nodes == 0 && r.onlyNew.nodes == 0 && len(r.groups) == 0
}

// compare reads two files of dump. It keeps the given number of examples for
// each group, or all of them for 0.
func compare(before, after io.Reader, examples int) (*report, error) {
	a, b := &reader{r: bufio.NewReader(before)}, &reader{r: bufio.NewReader(after)}
	r := &report{groups: map[string]*group{}}
	readOld := func() (*node, error) {
		n, err := a.read()
		if err != nil {
			err = fmt.Errorf("old file: %w", err)
		}
		return n, err
	}
	readNew := func() (*node, error) {
		n, err := b.read()
		if err != nil {
			err = fmt.Errorf("new file: %w", err)
		}
		return n, err
	}

	x, err := readOld()
	if err != nil {
		return nil, err
	}
	y, err := readNew()
	if err != nil {
		return nil, err
	}
	for x != nil || y != nil {
		inOld := y == nil || x != nil && x.key <= y.key
		inNew := x == nil || y != nil && y.key <= x.key
		switch {
		case inOld && inNew:
			r.node(x, y, examples)
		case inOld:
			r.onlyOld.add(x, examples)
		default:
			r.onlyNew.add(y, examples)
		}
		if inOld {
			if x, err = readOld(); err != nil {
				return nil, err
			}
		}
		if inNew {
			if y, err = readNew(); err != nil {
				return nil, err
			}
		}
	}
	r.oldNodes, r.newNodes = a.n, b.n
	return r, nil
}

func (r *report) node(x, y *node, examples int) {
	fields := maps.Clone(x.fields)
	maps.Copy(fields, y.fields)
	for _, field := range slices.Sorted(maps.Keys(fields)) {
		before, inOld := x.fields[field]
		after, inNew := y.fields[field]
		if inOld && inNew && before == after {
			continue
		}
		how := "changed"
		switch {
		case !inNew:
			how = "only in old"
		case !inOld:
			how = "only in new"
		case sameElements(before, after):
			how = "other order"
		}
		name := mapKey.ReplaceAllString(listIndex.ReplaceAllString(field, "[]"), "{}") + ", " + how
		g := r.groups[name]
		if g == nil {
			g = &group{}
			r.groups[name] = g
		}
		g.count++
		if examples == 0 || len(g.examples) < examples {
			g.examples = append(g.examples, difference{path: x.path, old: before, new: after})
		}
	}
}

// list returns the elements of a value that is a list.
func list(value string) ([]string, bool) {
	var l []string
	if !strings.HasPrefix(value, "[") || json.Unmarshal([]byte(value), &l) != nil {
		return nil, false
	}
	return l, true
}

func sameElements(before, after string) bool {
	x, ok := list(before)
	y, ok2 := list(after)
	if !ok || !ok2 {
		return false
	}
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

func (r *report) print(w io.Writer) {
	fmt.Fprintf(w, "nodes: %d old, %d new\n", r.oldNodes, r.newNodes)
	r.onlyOld.print(w, "only in old")
	r.onlyNew.print(w, "only in new")
	for _, name := range slices.Sorted(maps.Keys(r.groups)) {
		g := r.groups[name]
		fmt.Fprintf(w, "\n%s: %d\n", name, g.count)
		for _, d := range g.examples {
			fmt.Fprintf(w, "  %s\n", d.path)
			d.print(w)
		}
	}
}

func (m *missing) print(w io.Writer, title string) {
	if m.nodes == 0 {
		return
	}
	fmt.Fprintf(w, "\n%s: %d nodes\n", title, m.nodes)
	for _, module := range slices.Sorted(maps.Keys(m.byModule)) {
		fmt.Fprintf(w, "  %d in %s\n", m.byModule[module], module)
	}
	for _, t := range m.top {
		if t.below == 0 {
			fmt.Fprintf(w, "  %s\n", t.path)
			continue
		}
		fmt.Fprintf(w, "  %s and %d below\n", t.path, t.below)
	}
	if n := m.topCount - len(m.top); n > 0 {
		fmt.Fprintf(w, "  and %d more\n", n)
	}
}

func (d difference) print(w io.Writer) {
	x, ok := list(d.old)
	y, ok2 := list(d.new)
	if ok && ok2 && !sameElements(d.old, d.new) {
		// Only the elements that differ, because some lists are very long.
		for _, s := range x {
			if !slices.Contains(y, s) {
				fmt.Fprintf(w, "    - %s\n", quote(s))
			}
		}
		for _, s := range y {
			if !slices.Contains(x, s) {
				fmt.Fprintf(w, "    + %s\n", quote(s))
			}
		}
		return
	}
	if d.old != "" {
		fmt.Fprintf(w, "    old: %s\n", d.old)
	}
	if d.new != "" {
		fmt.Fprintf(w, "    new: %s\n", d.new)
	}
}
