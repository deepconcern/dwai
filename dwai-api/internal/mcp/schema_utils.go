package mcp

import (
	"fmt"
	"reflect"

	"github.com/google/jsonschema-go/jsonschema"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// addTool applies DWAI's output schema defaults. Set OutputSchema explicitly
// for tools whose lists or list items can be null.
func addTool[In, Out any](server *mcpsdk.Server, tool mcpsdk.Tool, handler mcpsdk.ToolHandlerFor[In, Out]) error {
	if tool.OutputSchema == nil && reflect.TypeFor[Out]() != reflect.TypeFor[any]() {
		outputType := reflect.TypeFor[Out]()
		if outputType.Kind() == reflect.Pointer {
			outputType = outputType.Elem()
		}
		schema, err := jsonschema.ForType(outputType, nil)
		if err != nil {
			return fmt.Errorf("build output schema for %s: %w", tool.Name, err)
		}
		applyOutputSchemaDefaults(schema, false)
		tool.OutputSchema = schema
	}
	mcpsdk.AddTool(server, &tool, handler)
	return nil
}

func applyOutputSchemaDefaults(schema *jsonschema.Schema, arrayItem bool) {
	for _, property := range schema.Properties {
		applyOutputSchemaDefaults(property, false)
	}
	if schema.Items != nil {
		applyOutputSchemaDefaults(schema.Items, true)
	}

	// Inference emits a null-first type union for slices and pointers.
	if len(schema.Types) != 2 || schema.Types[0] != "null" {
		return
	}
	schema.Type = schema.Types[1]
	schema.Types = nil
	if schema.Type != "array" && !arrayItem {
		value := *schema
		*schema = jsonschema.Schema{
			AnyOf:       []*jsonschema.Schema{{Type: "null"}, &value},
			Description: value.Description,
		}
	}
}
