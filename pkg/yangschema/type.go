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
	"cmp"
	"iter"
	"math"
	"slices"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"github.com/sdcio/yang-go/yang"
	"google.golang.org/protobuf/proto"
)

var builtinNames = map[yang.BuiltinKind]string{
	yang.BuiltinBinary:             "binary",
	yang.BuiltinBits:               "bits",
	yang.BuiltinBoolean:            "boolean",
	yang.BuiltinDecimal64:          "decimal64",
	yang.BuiltinEmpty:              "empty",
	yang.BuiltinEnumeration:        "enumeration",
	yang.BuiltinIdentityRef:        "identityref",
	yang.BuiltinInstanceIdentifier: "instance-identifier",
	yang.BuiltinInt8:               "int8",
	yang.BuiltinInt16:              "int16",
	yang.BuiltinInt32:              "int32",
	yang.BuiltinInt64:              "int64",
	yang.BuiltinLeafRef:            "leafref",
	yang.BuiltinString:             "string",
	yang.BuiltinUint8:              "uint8",
	yang.BuiltinUint16:             "uint16",
	yang.BuiltinUint32:             "uint32",
	yang.BuiltinUint64:             "uint64",
	yang.BuiltinUnion:              "union",
}

// fullRanges has the range of each numeric type. That of decimal64 is without
// the decimal point, like all its ranges.
var fullRanges = map[yang.BuiltinKind]yang.Range{
	yang.BuiltinInt8:      signedRange(math.MaxInt8),
	yang.BuiltinInt16:     signedRange(math.MaxInt16),
	yang.BuiltinInt32:     signedRange(math.MaxInt32),
	yang.BuiltinInt64:     signedRange(math.MaxInt64),
	yang.BuiltinDecimal64: signedRange(math.MaxInt64),
	yang.BuiltinUint8:     {Max: yang.Number{Value: math.MaxUint8}},
	yang.BuiltinUint16:    {Max: yang.Number{Value: math.MaxUint16}},
	yang.BuiltinUint32:    {Max: yang.Number{Value: math.MaxUint32}},
	yang.BuiltinUint64:    {Max: yang.Number{Value: math.MaxUint64}},
}

func signedRange(limit uint64) yang.Range {
	return yang.Range{Min: yang.Number{Negative: true, Value: limit + 1}, Max: yang.Number{Value: limit}}
}

// leafType returns the type t of the leaf or leaf-list n, or a member of it.
func leafType(n yang.Node, t *yang.Type) (*sdcpb.SchemaLeafType, error) {
	slt := &sdcpb.SchemaLeafType{Type: builtinNames[t.BuiltinKind()]}
	slt.TypeName = slt.Type
	if td := t.Typedef(); td != nil {
		slt.TypeName = td.Name()
		slt.Units = td.Units()
	}

	switch t.BuiltinKind() {
	case yang.BuiltinLeafRef:
		// not the Effective Type, which is that of the target
		return slt, setLeafref(slt, n, t)
	case yang.BuiltinInstanceIdentifier:
		slt.OptionalInstance = !t.RequireInstance()
	case yang.BuiltinUnion:
		return slt, setUnion(slt, n, t)
	case yang.BuiltinIdentityRef:
		setIdentities(slt, n, t)
	}

	t = t.Effective()
	slt.Range = intervals(t.Ranges())
	if full, ok := fullRanges[t.BuiltinKind()]; ok && len(slt.Range) == 0 {
		slt.Range = append(slt.Range, minMax(full))
	}
	slt.Length = intervals(t.Lengths())
	for p := range t.Patterns() {
		pattern := &sdcpb.SchemaPattern{Pattern: p.Raw, Inverted: p.InvertMatch}
		// a typedef and the type that it restricts can have the same one
		if !slices.ContainsFunc(slt.Patterns, func(other *sdcpb.SchemaPattern) bool { return proto.Equal(pattern, other) }) {
			slt.Patterns = append(slt.Patterns, pattern)
		}
	}
	for e := range t.Enums() {
		slt.EnumNames = append(slt.EnumNames, e.Name())
	}
	slices.Sort(slt.EnumNames)
	for b := range t.Bits() {
		slt.Bits = append(slt.Bits, &sdcpb.Bit{Name: b.Name(), Position: b.Position()})
	}
	// clients check the order of the bits in a value with it
	slices.SortFunc(slt.Bits, func(a, b *sdcpb.Bit) int { return cmp.Compare(a.Position, b.Position) })
	return slt, nil
}

// setLeafref adds the path as written, because clients resolve it themselves,
// and the type of the target, which can be a leafref again.
func setLeafref(slt *sdcpb.SchemaLeafType, n yang.Node, t *yang.Type) error {
	path := t.LeafrefPath()
	slt.Leafref = path.Raw
	slt.OptionalInstance = !t.RequireInstance()
	// TODO(ticket 07)
	if path.Target == nil {
		return notImplemented(n, "a leafref without a target", "07")
	}
	if path.Target.DeviatedNotSupported() {
		return notImplemented(n, "a leafref to a node that is not supported", "07")
	}
	var err error
	slt.LeafrefTargetType, err = leafType(path.Target, leafTypeOf(path.Target))
	return err
}

// setUnion adds the members in their order, without those that only repeat an
// earlier one, perhaps by another name.
func setUnion(slt *sdcpb.SchemaLeafType, n yang.Node, t *yang.Type) error {
	for member := range t.Effective().UnionMembers() {
		m, err := leafType(n, member)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(slt.UnionTypes, func(other *sdcpb.SchemaLeafType) bool { return sameValues(m, other) }) {
			slt.UnionTypes = append(slt.UnionTypes, m)
		}
	}
	return nil
}

// sameValues compares everything but the names of two types.
func sameValues(a, b *sdcpb.SchemaLeafType) bool {
	if a.Type != b.Type {
		return false
	}
	name := a.TypeName
	defer func() { a.TypeName = name }()
	a.TypeName = b.TypeName
	return proto.Equal(a, b)
}

// leafTypeOf returns nil if n is neither a leaf nor a leaf-list.
func leafTypeOf(n yang.Node) *yang.Type {
	switch n := n.(type) {
	case *yang.Leaf:
		return n.Type()
	case *yang.LeafList:
		return n.Type()
	}
	return nil
}

// intervals joins those without a gap between them, as in 1..4|5..10.
func intervals(ranges iter.Seq[yang.Range]) []*sdcpb.SchemaMinMaxType {
	var joined []yang.Range
	for r := range ranges {
		if last := len(joined) - 1; last >= 0 && isNext(joined[last].Max, r.Min) {
			joined[last].Max = r.Max
		} else {
			joined = append(joined, r)
		}
	}
	var is []*sdcpb.SchemaMinMaxType
	for _, r := range joined {
		is = append(is, minMax(r))
	}
	return is
}

// isNext reports whether there is no value between a and the larger b.
func isNext(a, b yang.Number) bool {
	switch {
	case !a.Negative:
		return b.Value-a.Value == 1
	case b.Negative:
		return a.Value-b.Value == 1
	}
	return a.Value == 1 && b.Value == 0
}

func minMax(r yang.Range) *sdcpb.SchemaMinMaxType {
	return &sdcpb.SchemaMinMaxType{Min: number(r.Min), Max: number(r.Max)}
}

func number(n yang.Number) *sdcpb.Number {
	return &sdcpb.Number{Value: n.Value, Negative: n.Negative}
}
