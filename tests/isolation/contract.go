package isolation

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ContractOperation is what the suite needs to know about one operation of the contract.
type ContractOperation struct {
	ID     string
	Method string // upper case
	Path   string
	// Params are the path and query parameters (not headers), sorted.
	Params  []string
	HasBody bool
	// BodyUUIDs are the properties of the request body with format uuid, as "a",
	// "a.b" (nested object) or "a[]" (array), sorted.
	BodyUUIDs []string
	// Forbidden is the name of the shared response of its 403, if any.
	Forbidden string
}

type document struct {
	Paths      map[string]pathItem `yaml:"paths"`
	Components struct {
		Schemas       map[string]*schema      `yaml:"schemas"`
		Parameters    map[string]parameter    `yaml:"parameters"`
		RequestBodies map[string]*requestBody `yaml:"requestBodies"`
	} `yaml:"components"`
}

type pathItem struct {
	Parameters []parameter `yaml:"parameters"`
	Get        *operation  `yaml:"get"`
	Put        *operation  `yaml:"put"`
	Post       *operation  `yaml:"post"`
	Delete     *operation  `yaml:"delete"`
	Patch      *operation  `yaml:"patch"`
	Head       *operation  `yaml:"head"`
	Options    *operation  `yaml:"options"`
}

type operation struct {
	ID          string       `yaml:"operationId"`
	Parameters  []parameter  `yaml:"parameters"`
	RequestBody *requestBody `yaml:"requestBody"`
	Responses   map[string]struct {
		Ref string `yaml:"$ref"`
	} `yaml:"responses"`
}

type parameter struct {
	Ref  string `yaml:"$ref"`
	Name string `yaml:"name"`
	In   string `yaml:"in"`
}

type requestBody struct {
	Ref     string `yaml:"$ref"`
	Content map[string]struct {
		Schema *schema `yaml:"schema"`
	} `yaml:"content"`
}

type schema struct {
	Ref        string             `yaml:"$ref"`
	Format     string             `yaml:"format"`
	Properties map[string]*schema `yaml:"properties"`
	Items      *schema            `yaml:"items"`
	AllOf      []*schema          `yaml:"allOf"`
	OneOf      []*schema          `yaml:"oneOf"`
	AnyOf      []*schema          `yaml:"anyOf"`
}

// ParseContract reads a bundled OpenAPI document and returns its operations, sorted by
// id. It follows $ref: without that, the ids inside a referenced body would be missed.
func ParseContract(data []byte) ([]ContractOperation, error) {
	var doc document
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("isolation: contract: %w", err)
	}
	var out []ContractOperation
	for path, item := range doc.Paths {
		for method, op := range map[string]*operation{
			"GET": item.Get, "PUT": item.Put, "POST": item.Post, "DELETE": item.Delete,
			"PATCH": item.Patch, "HEAD": item.Head, "OPTIONS": item.Options,
		} {
			if op == nil {
				continue
			}
			c := ContractOperation{ID: op.ID, Method: method, Path: path}
			c.Forbidden = refName(op.Responses["403"].Ref)
			for _, p := range slices.Concat(item.Parameters, op.Parameters) {
				if p.Ref != "" {
					shared, ok := doc.Components.Parameters[refName(p.Ref)]
					if !ok {
						return nil, fmt.Errorf("isolation: contract: %s: unknown parameter %s", op.ID, p.Ref)
					}
					p = shared
				}
				if p.In == "path" || p.In == "query" {
					c.Params = append(c.Params, p.Name)
				}
			}
			slices.Sort(c.Params)
			if b := op.RequestBody; b != nil {
				if b.Ref != "" {
					if b = doc.Components.RequestBodies[refName(b.Ref)]; b == nil {
						return nil, fmt.Errorf("isolation: contract: %s: unknown request body %s", op.ID, op.RequestBody.Ref)
					}
				}
				c.HasBody = true
				found := map[string]bool{}
				for _, media := range b.Content {
					if err := doc.uuids(media.Schema, "", nil, found); err != nil {
						return nil, fmt.Errorf("isolation: contract: %s: %w", op.ID, err)
					}
				}
				c.BodyUUIDs = slices.Sorted(maps.Keys(found))
			}
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b ContractOperation) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

// uuids adds to found the path of every property of s with format uuid. seen are the
// $ref being followed, to stop at recursive schemas.
func (d *document) uuids(s *schema, at string, seen []string, found map[string]bool) error {
	if s == nil {
		return nil
	}
	if s.Ref != "" {
		if slices.Contains(seen, s.Ref) {
			return nil
		}
		target, ok := d.Components.Schemas[refName(s.Ref)]
		if !ok {
			return fmt.Errorf("unknown schema %s", s.Ref)
		}
		return d.uuids(target, at, append(slices.Clone(seen), s.Ref), found)
	}
	if s.Format == "uuid" && at != "" {
		found[at] = true
	}
	for _, part := range slices.Concat(s.AllOf, s.OneOf, s.AnyOf) {
		if err := d.uuids(part, at, seen, found); err != nil {
			return err
		}
	}
	for name, p := range s.Properties {
		child := name
		if at != "" {
			child = at + "." + name
		}
		if err := d.uuids(p, child, seen, found); err != nil {
			return err
		}
	}
	if s.Items != nil {
		return d.uuids(s.Items, at+"[]", seen, found)
	}
	return nil
}

func refName(ref string) string { return ref[strings.LastIndex(ref, "/")+1:] }
