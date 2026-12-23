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
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/go-logr/logr/funcr"
	"github.com/sdcio/logger"
	sdcpb "github.com/sdcio/sdc-protos/sdcpb"

	"github.com/sdcio/schema-server/pkg/config"
)

// compileWithLog returns the messages with this text, also those that are logged
// after NewSchema.
func compileWithLog(t *testing.T, text string, modules map[string]string) (*Schema, *[]string) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range modules {
		write(t, dir, name+".yang", fmt.Sprintf(`module %s { yang-version 1.1; namespace "urn:%s"; prefix %s; %s }`,
			name, name, name, body))
	}
	var messages []string
	log := funcr.New(func(_, args string) {
		if strings.Contains(args, text) {
			messages = append(messages, args)
		}
	}, funcr.Options{})
	sc, err := NewSchema(logger.IntoContext(context.Background(), log), &config.SchemaConfig{Files: []string{dir}})
	if err != nil {
		t.Fatal(err)
	}
	return sc, &messages
}

func TestEqualNames_Warning(t *testing.T) {
	sc, messages := compileWithLog(t, "several modules", map[string]string{
		"m": `container c { leaf x { type string; } } container top { }`,
		"n": `import m { prefix m; } augment "/m:c" { leaf x { type string; } } container top { }`,
		"o": `import m { prefix m; } augment "/m:c" { leaf x { type string; } }`,
	})
	for range 3 {
		if _, err := sc.Elem(&sdcpb.Path{Elem: []*sdcpb.PathElem{{Name: "c"}, {Name: "x"}}}, false); err != nil {
			t.Fatal(err)
		}
	}
	if len(*messages) != 1 {
		t.Fatalf("%d warnings, want 1: %q", len(*messages), *messages)
	}
	for _, want := range []string{`"count"=3`, "/m:c/x before /m:c/n:x", "/m:c/x before /m:c/o:x", "/m:top before /n:top"} {
		if !strings.Contains((*messages)[0], want) {
			t.Errorf("warning %s does not have %q", (*messages)[0], want)
		}
	}

	_, messages = compileWithLog(t, "several modules", map[string]string{
		"m": `container c { leaf x { type string; } }`,
		"n": `import m { prefix m; } augment "/m:c" { leaf y { type string; } }`,
	})
	if len(*messages) != 0 {
		t.Errorf("warnings without equal names: %q", *messages)
	}
}

// The persistent store has one key for each path, and clients follow the lists of
// the parents. So all ways to a node must lead to the same one.
func TestEqualNames_WalkAgrees(t *testing.T) {
	sc, _ := compileWithLog(t, "several modules", map[string]string{
		"m": `container c {
				leaf x { type string; }
				choice k { case one { container y { leaf in-m { type string; } } } }
			}`,
		"a": `import m { prefix m; }
			augment "/m:c" { container x { leaf in-a { type string; } } leaf z { type string; } }
			augment "/m:c/m:k" { case two { container z2 { leaf in-a { type string; } } } }`,
		"ietf-a": `import m { prefix m; }
			augment "/m:c" { container z { } container y { leaf in-ietf { type string; } } container z2 { } }`,
	})
	walked := map[string]*sdcpb.SchemaElem{}
	err := sc.Walk(func(names []string, e *sdcpb.SchemaElem) error {
		p := path.Join(names...)
		if walked[p] != nil {
			t.Errorf("Walk() has %s twice", p)
		}
		walked[p] = e
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	listed := []string{"", "a", "ietf-a", "m"}
	for p, e := range walked {
		if !strings.HasPrefix(p, "m") {
			continue
		}
		c := e.GetContainer()
		for _, name := range c.GetChildren() {
			listed = append(listed, path.Join(p, name))
		}
		for _, l := range c.GetFields() {
			listed = append(listed, path.Join(p, l.GetName()))
			if got := walked[path.Join(p, l.GetName())].GetField().GetModuleName(); got != l.GetModuleName() {
				t.Errorf("%s/%s is of module %s in the parent and %s in Walk()", p, l.GetName(), l.GetModuleName(), got)
			}
		}
	}
	slices.Sort(listed)
	if got := slices.Sorted(maps.Keys(walked)); !slices.Equal(got, listed) {
		t.Errorf("Walk() has %q, the parents list %q", got, listed)
	}

	for p, want := range walked {
		names := strings.Split(p, "/")
		if len(names) < 2 {
			continue
		}
		req := &sdcpb.Path{}
		for _, name := range names[1:] {
			req.Elem = append(req.Elem, &sdcpb.PathElem{Name: name})
		}
		got, err := sc.Elem(req, true)
		if err != nil {
			t.Errorf("Elem(%s) failed: %v", p, err)
			continue
		}
		if got.String() != want.String() {
			t.Errorf("Elem(%s) = %v, Walk() has %v", p, got, want)
		}
	}
}
