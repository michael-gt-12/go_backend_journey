package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	domain "opsagent/Domain"
)

// Registry stores registered tools and validates arguments and roles before execution.
type Registry struct {
	tools map[string]domain.Tool
	order []string
}

// NewRegistry creates an empty tool Registry.
func NewRegistry() *Registry {
	return &Registry{
		tools: make(map[string]domain.Tool),
	}
}

// Register adds a tool to the registry, failing on empty or duplicate names (FR-11).
func (r *Registry) Register(t domain.Tool) error {
	name := strings.TrimSpace(t.Name)
	if name == "" {
		return fmt.Errorf("%w: tool name is required", domain.ErrInvalidInput)
	}
	if t.Handler == nil {
		return fmt.Errorf("%w: tool %q handler is required", domain.ErrInvalidInput, name)
	}
	if _, exists := r.tools[name]; exists {
		return fmt.Errorf("%w: %s", domain.ErrDuplicateTool, name)
	}
	t.Name = name
	r.tools[name] = t
	r.order = append(r.order, name)
	return nil
}

// MustRegister registers a tool and panics on error (used at startup per FR-11).
func (r *Registry) MustRegister(t domain.Tool) {
	if err := r.Register(t); err != nil {
		panic(err)
	}
}

// Specs returns ordered ToolSpecs for the LLM provider.
func (r *Registry) Specs() []domain.ToolSpec {
	specs := make([]domain.ToolSpec, 0, len(r.order))
	for _, name := range r.order {
		t := r.tools[name]
		specs = append(specs, domain.ToolSpec{
			Name:        t.Name,
			Description: t.Description,
			Schema:      t.Schema,
		})
	}
	return specs
}

// Execute validates tool existence, caller role, and JSON schema arguments before invoking the handler.
func (r *Registry) Execute(ctx context.Context, caller domain.Caller, name string, rawArgs json.RawMessage) (any, error) {
	t, ok := r.tools[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", domain.ErrUnknownTool, name)
	}
	if len(t.Roles) > 0 && !slices.Contains(t.Roles, caller.Role) {
		return nil, fmt.Errorf("%w: role %q cannot invoke %s", domain.ErrForbidden, caller.Role, name)
	}
	if err := validateArgsAgainstSchema(t.Schema, rawArgs); err != nil {
		return nil, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
	}
	return t.Handler(ctx, caller, rawArgs)
}

type jsonSchema struct {
	Type                 string                    `json:"type"`
	Properties           map[string]schemaProperty `json:"properties"`
	Required             []string                  `json:"required"`
	AdditionalProperties *bool                     `json:"additionalProperties"`
}

type schemaProperty struct {
	Type string `json:"type"`
}

func validateArgsAgainstSchema(rawSchema, rawArgs json.RawMessage) error {
	if len(bytes.TrimSpace(rawSchema)) == 0 {
		return nil
	}
	var schema jsonSchema
	if err := json.Unmarshal(rawSchema, &schema); err != nil {
		return fmt.Errorf("invalid tool schema: %w", err)
	}

	if len(bytes.TrimSpace(rawArgs)) == 0 {
		rawArgs = json.RawMessage(`{}`)
	}

	dec := json.NewDecoder(bytes.NewReader(rawArgs))
	dec.UseNumber()
	var args map[string]any
	if err := dec.Decode(&args); err != nil {
		return fmt.Errorf("arguments must be a JSON object: %w", err)
	}
	if args == nil {
		return fmt.Errorf("arguments must be a JSON object")
	}

	rejectUnknown := schema.AdditionalProperties == nil || !*schema.AdditionalProperties
	if rejectUnknown {
		for k := range args {
			if _, ok := schema.Properties[k]; !ok {
				return fmt.Errorf("unknown field %q", k)
			}
		}
	}

	for _, reqField := range schema.Required {
		val, ok := args[reqField]
		if !ok || val == nil {
			return fmt.Errorf("missing required field %q", reqField)
		}
	}

	for field, val := range args {
		prop, ok := schema.Properties[field]
		if !ok {
			continue
		}
		if err := validateFieldType(field, val, prop.Type); err != nil {
			return err
		}
	}
	return nil
}

func validateFieldType(field string, val any, expected string) error {
	switch expected {
	case "integer":
		num, ok := val.(json.Number)
		if !ok {
			return fmt.Errorf("field %q must be an integer", field)
		}
		if f, err := num.Float64(); err != nil || math.Trunc(f) != f {
			return fmt.Errorf("field %q must be an integer", field)
		}
		if _, err := num.Int64(); err != nil {
			return fmt.Errorf("field %q must be an integer", field)
		}
	case "string":
		s, ok := val.(string)
		if !ok || strings.TrimSpace(s) == "" {
			return fmt.Errorf("field %q must be a non-empty string", field)
		}
	}
	return nil
}

func isAllowedStaffOrManager(role string) bool {
	return role == "staff" || role == "manager"
}
