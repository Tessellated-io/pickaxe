// Package config generates documented configuration files.
package config

import (
	"fmt"
	"reflect"
	"strings"

	"go.yaml.in/yaml/v3"
)

// MarshalWithComments encodes a struct or non-nil pointer to a struct as YAML.
// The optional header precedes the document. A field's comment tag is placed
// above its YAML key. Both the header and comments may span multiple lines.
//
// Comments follow nested structs, pointers, slices and arrays. Fields omitted
// by the YAML encoder produce no comments. Maps, interfaces, inline fields
// and custom YAML representations are encoded without inspecting their contents.
func MarshalWithComments(v any, header string) ([]byte, error) {
	value := reflect.ValueOf(v)
	for value.Kind() == reflect.Pointer {
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return nil, fmt.Errorf("config: expected a struct or non-nil struct pointer, got %T", v)
	}

	var root yaml.Node
	if err := root.Encode(v); err != nil {
		return nil, fmt.Errorf("encode configuration: %w", err)
	}
	root.HeadComment = header
	applyComments(&root, reflect.TypeOf(v))

	return yaml.Marshal(&root)
}

func applyComments(node *yaml.Node, typ reflect.Type) {
	if node.Kind == yaml.ScalarNode {
		return
	}
	// A custom marshaler may produce keys unrelated to its Go fields.
	if typ.Implements(reflect.TypeFor[yaml.Marshaler]()) {
		return
	}

	switch typ.Kind() {
	case reflect.Pointer:
		applyComments(node, typ.Elem())
	case reflect.Slice, reflect.Array:
		for _, item := range node.Content {
			applyComments(item, typ.Elem())
		}
	case reflect.Struct:
		if node.Kind != yaml.MappingNode {
			return
		}
		// Mapping nodes alternate keys and values. Match by name within this
		// mapping so omitted fields cannot shift comments onto the wrong key.
		fields := fieldsByYAMLKey(typ)
		for i := 0; i < len(node.Content); i += 2 {
			key := node.Content[i]
			if field, ok := fields[key.Value]; ok {
				key.HeadComment = field.Tag.Get("comment")
				applyComments(node.Content[i+1], field.Type)
			}
		}
	}
}

func fieldsByYAMLKey(typ reflect.Type) map[string]reflect.StructField {
	fields := make(map[string]reflect.StructField, typ.NumField())
	for i := range typ.NumField() {
		field := typ.Field(i)
		name, options, _ := strings.Cut(field.Tag.Get("yaml"), ",")
		if !field.IsExported() || name == "-" || strings.Contains(options, "inline") {
			continue
		}
		if name == "" {
			name = strings.ToLower(field.Name)
		}
		fields[name] = field
	}
	return fields
}
