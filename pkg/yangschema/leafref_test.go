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

package yangschema

import (
	"strings"
	"testing"
)

func TestMissingTargets_Warning(t *testing.T) {
	_, messages := compileWithLog(t, "no target", map[string]string{
		"m": `typedef missing { type leafref { path "/m:nowhere"; } }
			container c {
				leaf ref { type leafref { path "../nowhere"; } }
				leaf by-typedef { type missing; }
				leaf in-union { type union { type missing; type string; } }
				leaf gone { type leafref { path "../gone-target"; } }
				leaf gone-unused { type leafref { path "../nowhere"; } }
				leaf chain { type leafref { path "../ref"; } }
				leaf to-gone { type leafref { path "../gone"; } }
				leaf good { type leafref { path "../ref"; } }
			}`,
		"d": `import m { prefix m; }
			deviation "/m:c/m:gone" { deviate not-supported; }
			deviation "/m:c/m:gone-unused" { deviate not-supported; }`,
	})
	if len(*messages) != 1 {
		t.Fatalf("%d warnings, want 1: %q", len(*messages), *messages)
	}
	for _, want := range []string{
		`"count"=4`, "/m:c/ref to ../nowhere", "/m:c/by-typedef to /m:nowhere from typedef m:missing",
		"/m:c/in-union to /m:nowhere from typedef m:missing", "/m:c/gone to ../gone-target",
	} {
		if !strings.Contains((*messages)[0], want) {
			t.Errorf("warning %s does not have %q", (*messages)[0], want)
		}
	}

	_, messages = compileWithLog(t, "no target", map[string]string{
		"m": `leaf a { type string; } leaf b { type leafref { path "/m:a"; } }`,
	})
	if len(*messages) != 0 {
		t.Errorf("warnings without such a leafref: %q", *messages)
	}
}
