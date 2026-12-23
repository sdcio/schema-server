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
	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"github.com/sdcio/yang-go/yang"
)

// leafType returns the type t of the leaf or leaf-list n, which is only needed
// for errors.
//
// TODO(ticket 05): all other types, typedefs and restrictions.
func leafType(n yang.Node, t *yang.Type) (*sdcpb.SchemaLeafType, error) {
	if t.Typedef() != nil {
		return nil, notImplemented(n, "a typedef", "05")
	}
	for range t.Lengths() {
		return nil, notImplemented(n, "length", "05")
	}
	for range t.Patterns() {
		return nil, notImplemented(n, "pattern", "05")
	}
	var name string
	switch t.BuiltinKind() {
	case yang.BuiltinString:
		name = "string"
	case yang.BuiltinBoolean:
		name = "boolean"
	default:
		return nil, notImplemented(n, "a type other than string and boolean", "05")
	}
	return &sdcpb.SchemaLeafType{Type: name, TypeName: name}, nil
}
