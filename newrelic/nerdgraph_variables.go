package newrelic

// This file is shared by every resource that sends explicit values. It is copied as it is and never edited.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

var nerdgraphDeclaredVariable = regexp.MustCompile(`\$([A-Za-z_][A-Za-z0-9_]*)\s*:\s*([^,)=]+)`) //nolint:unused // shared helper

// checkNerdgraphVariables fails when the variables copied from a generated
// method do not match the variables its query text declares. Call it right
// before the raw call: after a regeneration adds or renames a variable in the
// query, a copied vars map would otherwise compile and silently omit it.
// An optional variable (its type does not end in "!") may be absent, since
// generated methods delete unset optional arguments from vars.
//
//nolint:unused // shared helper: resources call the functions they need
func checkNerdgraphVariables(query string, vars map[string]interface{}) error {
	header := query
	if i := strings.Index(query, "{"); i >= 0 {
		header = query[:i]
	}

	declared := map[string]bool{} // name to required
	for _, match := range nerdgraphDeclaredVariable.FindAllStringSubmatch(header, -1) {
		declared[match[1]] = strings.HasSuffix(strings.TrimSpace(match[2]), "!")
	}

	var problems []string
	for name, required := range declared {
		if _, ok := vars[name]; !ok && required {
			problems = append(problems, "missing "+name)
		}
	}
	for name := range vars {
		if _, ok := declared[name]; !ok {
			problems = append(problems, "undeclared "+name)
		}
	}

	if len(problems) > 0 {
		sort.Strings(problems)
		return fmt.Errorf("variables do not match the generated query: %s", strings.Join(problems, ", "))
	}

	return nil
}

// nerdgraphVariables turns the variables a generated Go Client method builds
// (the vars map literal in its body) into plain JSON values that can be edited
// by path. Numbers keep their exact text, so large IDs survive.
//
//nolint:unused // shared helper: resources call the functions they need
func nerdgraphVariables(vars map[string]interface{}) (map[string]interface{}, error) {
	raw, err := json.Marshal(vars)
	if err != nil {
		return nil, err
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()

	plain := map[string]interface{}{}
	if err := decoder.Decode(&plain); err != nil {
		return nil, err
	}

	return plain, nil
}

// setVariable sets the value at path, creating missing objects on the way. A
// path element is an object key, or an index when the value there is a list; a
// list is never created, so an index under a missing key is an error.
// An explicit false, 0, "", an empty list or nil (JSON null) is sent as given.
//
//nolint:unused // shared helper: resources call the functions they need
func setVariable(vars map[string]interface{}, path []string, value interface{}) error {
	if len(path) == 0 {
		return fmt.Errorf("empty variable path")
	}

	var current interface{} = vars
	for i, key := range path {
		last := i == len(path)-1

		switch node := current.(type) {
		case map[string]interface{}:
			if last {
				node[key] = value
				return nil
			}
			next, ok := node[key]
			if !ok || next == nil {
				if _, err := strconv.Atoi(path[i+1]); err == nil {
					return fmt.Errorf("variable path %v: %q is not in the variables, so it has no list item %q", path[:i+1], key, path[i+1])
				}
				next = map[string]interface{}{}
				node[key] = next
			}
			current = next
		case []interface{}:
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || index >= len(node) {
				return fmt.Errorf("variable path %v: no list item %q", path[:i+1], key)
			}
			if last {
				node[index] = value
				return nil
			}
			current = node[index]
		default:
			return fmt.Errorf("variable path %v: %q is not an object or a list", path[:i], path[i-1])
		}
	}

	return nil
}

// deleteVariable removes the key at path, for an optional value the user did
// not set that the typed input always sends (a struct value is never dropped by
// omitempty). A path that does not exist is not an error.
//
//nolint:unused // shared helper: resources call the functions they need
func deleteVariable(vars map[string]interface{}, path []string) error {
	if len(path) == 0 {
		return fmt.Errorf("empty variable path")
	}

	var current interface{} = vars
	for i, key := range path {
		last := i == len(path)-1

		switch node := current.(type) {
		case map[string]interface{}:
			if last {
				delete(node, key)
				return nil
			}
			current = node[key]
		case []interface{}:
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || index >= len(node) {
				return nil
			}
			if last {
				return fmt.Errorf("variable path %v: a list item cannot be deleted", path)
			}
			current = node[index]
		default:
			return nil
		}
	}

	return nil
}

// rawConfigValueSet reports whether the configuration holds a known, non-null
// value at path, so false, 0, "" and a list attribute written as [] count as set
// and an omitted argument does not. A path element is an attribute name, or an
// index into a list (a block with MaxItems 1 is a list: "block", "0", "attr").
// An omitted block reads as an empty list, so a block counts as set only when it
// has an item; for a removed block list compare d.Get with d.HasChange instead.
// It cannot index into a set-typed block (it returns false): use d.Get there.
// It is false when no raw configuration is available (import, destroy).
//
//nolint:unused // shared helper: resources call the functions they need
func rawConfigValueSet(d *schema.ResourceData, path ...string) bool {
	value := d.GetRawConfig()

	for _, key := range path {
		if value.IsNull() || !value.IsKnown() {
			return false
		}

		valueType := value.Type()
		switch {
		case valueType.IsObjectType():
			if !valueType.HasAttribute(key) {
				return false
			}
			value = value.GetAttr(key)
		case valueType.IsListType() || valueType.IsTupleType():
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || index >= value.LengthInt() {
				return false
			}
			value = value.Index(cty.NumberIntVal(int64(index)))
		default:
			return false
		}
	}

	if value.IsNull() || !value.IsKnown() {
		return false
	}

	valueType := value.Type()
	if (valueType.IsListType() || valueType.IsSetType()) && valueType.ElementType().IsObjectType() {
		return value.LengthInt() > 0
	}

	return true
}
