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
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// unordered are the lists whose order has no meaning. Several of them come from
// Go maps and have another order in every run.
var unordered = []protoreflect.Name{
	"children", "keys", "fields", "leaflists",
	"childs_with_defaults", "mandatory_children", "elements", "reference",
}

// render returns one line for each field that is set. It walks the protobuf by
// reflection, so that a new field cannot be forgotten.
func render(e *sdcpb.SchemaElem) []string {
	m := e.ProtoReflect()
	kind := m.WhichOneof(m.Descriptor().Oneofs().ByName("schema"))
	if kind == nil {
		return nil
	}
	lines := []string{"kind: " + quote(string(kind.Name()))}
	return appendMessage(lines, "", m.Get(kind).Message())
}

func appendMessage(lines []string, prefix string, m protoreflect.Message) []string {
	fields := m.Descriptor().Fields()
	for i := range fields.Len() {
		fd := fields.Get(i)
		if !m.Has(fd) {
			continue
		}
		name, v := prefix+string(fd.Name()), m.Get(fd)
		switch {
		case fd.IsMap():
			lines = appendMap(lines, name, fd, v.Map())
		case fd.IsList():
			lines = appendList(lines, name, fd, v.List())
		case fd.Message() != nil:
			lines = appendNested(lines, name, v.Message())
		default:
			lines = append(lines, name+": "+quote(v.Interface()))
		}
	}
	return lines
}

// appendNested keeps a message without any field visible.
func appendNested(lines []string, name string, m protoreflect.Message) []string {
	n := len(lines)
	lines = appendMessage(lines, name+".", m)
	if len(lines) == n {
		lines = append(lines, name+": {}")
	}
	return lines
}

func appendMap(lines []string, name string, fd protoreflect.FieldDescriptor, m protoreflect.Map) []string {
	var keys []protoreflect.MapKey
	m.Range(func(k protoreflect.MapKey, _ protoreflect.Value) bool {
		keys = append(keys, k)
		return true
	})
	slices.SortFunc(keys, func(a, b protoreflect.MapKey) int {
		return bytes.Compare([]byte(a.String()), []byte(b.String()))
	})
	for _, k := range keys {
		entry := name + "{" + k.String() + "}"
		if fd.MapValue().Message() != nil {
			lines = appendNested(lines, entry, m.Get(k).Message())
			continue
		}
		lines = append(lines, entry+": "+quote(m.Get(k).Interface()))
	}
	return lines
}

func appendList(lines []string, name string, fd protoreflect.FieldDescriptor, l protoreflect.List) []string {
	var values []string
	for i := range l.Len() {
		if fd.Message() == nil {
			values = append(values, fmt.Sprint(l.Get(i).Interface()))
		} else if s, ok := short(l.Get(i).Message().Interface()); ok {
			values = append(values, s)
		} else {
			lines = appendNested(lines, name+"["+strconv.Itoa(i)+"]", l.Get(i).Message())
		}
	}
	if values == nil {
		return lines
	}
	if slices.Contains(unordered, fd.Name()) {
		slices.Sort(values)
	}
	return append(lines, name+": "+quote(values))
}

// short gives a single text for small messages. Leaves and leaf-lists are
// written as nodes of their own, so their parent only has their names.
func short(m any) (string, bool) {
	switch m := m.(type) {
	case *sdcpb.LeafSchema:
		return m.GetName(), true
	case *sdcpb.LeafListSchema:
		return m.GetName(), true
	case *sdcpb.MandatoryChild:
		if m.GetIsState() {
			return m.GetName() + " (state)", true
		}
		return m.GetName(), true
	case *sdcpb.Bit:
		return fmt.Sprintf("%s=%d", m.GetName(), m.GetPosition()), true
	case *sdcpb.SchemaMinMaxType:
		return number(m.GetMin()) + ".." + number(m.GetMax()), true
	}
	return "", false
}

func number(n *sdcpb.Number) string {
	s := strconv.FormatUint(n.GetValue(), 10)
	if n.GetNegative() {
		return "-" + s
	}
	return s
}

// quote writes a value as JSON, which keeps it on one line.
func quote(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(err) // only strings, numbers and booleans get here
	}
	return string(bytes.TrimSpace(b.Bytes()))
}
