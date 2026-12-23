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

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
)

// TODO(ticket 08): the functions in this file. The persistent store does not use
// them.
var errPaths = errors.New("paths and lists of nodes are not implemented yet (ticket 08)")

func (sc *Schema) ElemsOnPath(*sdcpb.Path, bool) ([]*sdcpb.SchemaElem, error) {
	return nil, errPaths
}

func (sc *Schema) ToPath([]string) (*sdcpb.Path, error) {
	return nil, errPaths
}

func (sc *Schema) ExpandPath(*sdcpb.Path, sdcpb.DataType) ([]*sdcpb.Path, error) {
	return nil, errPaths
}
