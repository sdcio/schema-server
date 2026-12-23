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
	"bytes"
	"strings"
	"testing"
)

const compareOld = `# set: a
/
  kind: "container"
  children: ["m"]
/m
  kind: "container"
/m:a
  kind: "container"
  children: ["x","y"]
/m:a/gone
  kind: "container"
/m:a/gone/below
  kind: "field"
/m:a/x
  kind: "field"
  type.union_types[0].type: "string"
  type.union_types[1].type: "string"
  units: "ms"
/m:a-b
  kind: "field"
  type.enum_names: ["up","down"]
# nodes: 7, not listed by the store: 0
`

const compareNew = `# set: a
/
  kind: "container"
  children: ["m"]
/m
  kind: "container"
/m:a
  kind: "container"
  children: ["y","z"]
/m:a/x
  kind: "field"
  type.union_types[0].type: "int8"
  type.union_types[1].type: "int8"
  default: "1"
/m:a/z
  kind: "field"
/m:a-b
  kind: "field"
  type.enum_names: ["down","up"]
# nodes: 6, not listed by the store: 0
`

func TestCompareGroupsByField(t *testing.T) {
	r, err := compare(strings.NewReader(compareOld), strings.NewReader(compareNew), 1)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	r.print(&b)
	want := `nodes: 7 old, 6 new

only in old: 2 nodes
  2 in m
  /m:a/gone and 1 below

only in new: 1 nodes
  1 in m
  /m:a/z

children, changed: 1
  /m:a
    - "x"
    + "z"

default, only in new: 1
  /m:a/x
    new: "1"

type.enum_names, other order: 1
  /m:a-b
    old: ["up","down"]
    new: ["down","up"]

type.union_types[].type, changed: 2
  /m:a/x
    old: "string"
    new: "int8"

units, only in old: 1
  /m:a/x
    old: "ms"
`
	if got := b.String(); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if r.equal() {
		t.Error("the files are reported as equal")
	}
}

func TestCompareEqual(t *testing.T) {
	r, err := compare(strings.NewReader(compareOld), strings.NewReader(compareOld), 1)
	if err != nil {
		t.Fatal(err)
	}
	if !r.equal() {
		t.Errorf("a file differs from itself: %+v", r)
	}
}

func TestCompareRejectsBrokenFiles(t *testing.T) {
	for name, s := range map[string]string{
		"cut off":     strings.Split(compareOld, "# nodes")[0],
		"wrong count": strings.Replace(compareOld, "# nodes: 7", "# nodes: 8", 1),
		"not sorted":  "/m:b\n/m:a\n# nodes: 2, not listed by the store: 0\n",
		"no node":     "  kind: \"field\"\n",
	} {
		if _, err := compare(strings.NewReader(s), strings.NewReader(compareNew), 1); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
