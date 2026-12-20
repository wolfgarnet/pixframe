package recipe

import (
	"encoding"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
)

// Schema is a JSON Schema, of the few words a recipe's needs: what a
// recipe and each kind's options may hold, for an editor's checks and
// completion, and for describing a kind.
type Schema struct {
	Schema               string             `json:"$schema,omitempty"`
	Title                string             `json:"title,omitempty"`
	Description          string             `json:"description,omitempty"`
	Type                 string             `json:"type,omitempty"`
	Properties           map[string]*Schema `json:"properties,omitempty"`
	Required             []string           `json:"required,omitempty"`
	Items                *Schema            `json:"items,omitempty"`
	AdditionalProperties any                `json:"additionalProperties,omitempty"`
	Default              any                `json:"default,omitempty"`
	Enum                 []string           `json:"enum,omitempty"`
	Const                string             `json:"const,omitempty"`
	AllOf                []*Schema          `json:"allOf,omitempty"`
	If                   *Schema            `json:"if,omitempty"`
	Then                 *Schema            `json:"then,omitempty"`
	// Go names the Go field a property is read into, as
	// "path/to/package.Type.Field", so its comment can describe it.
	Go string `json:"x-go,omitempty"`
}

var (
	textMarshaler = reflect.TypeFor[encoding.TextMarshaler]()
	jsonMarshaler = reflect.TypeFor[json.Marshaler]()
	rawMessage    = reflect.TypeFor[json.RawMessage]()
)

// SchemaOf is the schema of a value's type, as encoding/json reads it,
// with the value's own as defaults: a kind's options, holding theirs.
func SchemaOf(value any) *Schema {
	return schemaOf(reflect.ValueOf(value), map[reflect.Type]bool{})
}

func schemaOf(value reflect.Value, seen map[reflect.Type]bool) *Schema {
	for value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface {
		if value.IsNil() {
			if value.Kind() == reflect.Interface {
				return &Schema{}
			}
			value = reflect.New(value.Type().Elem()).Elem()
			continue
		}
		value = value.Elem()
	}
	if !value.IsValid() {
		return &Schema{}
	}
	kind := value.Type()
	switch {
	case kind == rawMessage:
		return &Schema{}
	case kind.Implements(jsonMarshaler) || reflect.PointerTo(kind).Implements(jsonMarshaler):
		// Its own JSON: nothing known of it.
		return &Schema{}
	case kind.Implements(textMarshaler) || reflect.PointerTo(kind).Implements(textMarshaler):
		return &Schema{Type: "string"}
	}
	switch kind.Kind() {
	case reflect.Bool:
		return &Schema{Type: "boolean"}
	case reflect.String:
		return &Schema{Type: "string"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return &Schema{Type: "integer"}
	case reflect.Float32, reflect.Float64:
		return &Schema{Type: "number"}
	case reflect.Slice, reflect.Array:
		return &Schema{Type: "array", Items: schemaOf(reflect.New(kind.Elem()).Elem(), seen)}
	case reflect.Map:
		return &Schema{Type: "object", AdditionalProperties: schemaOf(reflect.New(kind.Elem()).Elem(), seen)}
	case reflect.Struct:
		if seen[kind] {
			return &Schema{Type: "object"}
		}
		seen[kind] = true
		defer delete(seen, kind)
		schema := &Schema{Type: "object", Properties: map[string]*Schema{}, AdditionalProperties: false}
		addFields(schema, value, seen)
		return schema
	}
	return &Schema{}
}

// addFields adds a struct's fields to a schema's properties, an embedded
// struct's as its own, as encoding/json reads them.
func addFields(schema *Schema, value reflect.Value, seen map[reflect.Type]bool) {
	kind := value.Type()
	for index := range kind.NumField() {
		field := kind.Field(index)
		tag := field.Tag.Get("json")
		if tag == "-" || !field.IsExported() && !field.Anonymous {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		fieldValue := value.Field(index)
		if field.Anonymous && name == "" && field.Type.Kind() == reflect.Struct {
			addFields(schema, fieldValue, seen)
			continue
		}
		if name == "" {
			name = field.Name
		}
		property := schemaOf(fieldValue, seen)
		property.Go = kind.PkgPath() + "." + kind.Name() + "." + field.Name
		if !fieldValue.IsZero() && property.Type != "object" && property.Type != "" {
			property.Default = fieldValue.Interface()
		}
		schema.Properties[name] = property
	}
}

// KindSchema is the schema of a kind's options, holding their defaults.
func KindSchema(kind Kind) *Schema {
	schema := SchemaOf(kind.Options())
	schema.Title = kind.Name
	return schema
}

// RecipeSchema is the schema of a recipe whose parts are of kinds: each
// part's options as its kind's.
func RecipeSchema(kinds []Kind) *Schema {
	schema := SchemaOf(&Recipe{})
	schema.Schema = "https://json-schema.org/draft/2020-12/schema"
	schema.Title = "pixframe recipe"
	schema.Required = []string{"recipe", "id", "name", "parts"}
	layout := schema.Properties["layout"]
	for _, name := range []string{"parts", "tabs", "switch"} {
		// A layout holds layouts: said once, not over and over.
		layout.Properties[name] = &Schema{Type: "array", Items: &Schema{Type: "object"}, Go: layout.Properties[name].Go}
	}
	part := schema.Properties["parts"].Items
	part.Required = []string{"id", "kind"}
	names := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		names = append(names, kind.Name)
	}
	slices.Sort(names)
	if len(names) > 0 {
		part.Properties["kind"].Enum = names
	}
	for _, kind := range kinds {
		part.AllOf = append(part.AllOf, &Schema{
			If:   &Schema{Properties: map[string]*Schema{"kind": {Const: kind.Name}}},
			Then: &Schema{Properties: map[string]*Schema{"options": KindSchema(kind)}},
		})
	}
	return schema
}

// Describe walks a schema's properties, by their paths, as
// "engine.enabled", in order: for a kind's options told as lines.
func (schema *Schema) Describe(visit func(path string, property *Schema)) {
	schema.describe("", visit)
}

func (schema *Schema) describe(prefix string, visit func(path string, property *Schema)) {
	names := make([]string, 0, len(schema.Properties))
	for name := range schema.Properties {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		property := schema.Properties[name]
		visit(prefix+name, property)
		property.describe(prefix+name+".", visit)
	}
}

// Walk visits a schema and every schema in it.
func (schema *Schema) Walk(visit func(*Schema)) {
	if schema == nil {
		return
	}
	visit(schema)
	for _, property := range schema.Properties {
		property.Walk(visit)
	}
	schema.Items.Walk(visit)
	if more, ok := schema.AdditionalProperties.(*Schema); ok {
		more.Walk(visit)
	}
	for _, each := range schema.AllOf {
		each.Walk(visit)
	}
	schema.If.Walk(visit)
	schema.Then.Walk(visit)
}
