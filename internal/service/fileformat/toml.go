package fileformat

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

// TOMLFormat handles TOML files. Uses pelletier/go-toml/v2 for parsing
// and line-level editing for Apply to preserve comments and formatting.
type TOMLFormat struct{}

// CanHandle reports whether the extension is .toml.
func (f *TOMLFormat) CanHandle(ext string) bool {
	return ext == ".toml"
}

// Flatten returns dot-path key-value pairs from TOML content.
func (f *TOMLFormat) Flatten(content []byte) ([]FlatValue, error) {
	if len(content) > MaxFileSize {
		return nil, fmt.Errorf("file size %d exceeds maximum %d bytes", len(content), MaxFileSize)
	}

	if len(bytes.TrimSpace(content)) == 0 {
		return nil, nil
	}

	var data map[string]interface{}
	if err := toml.Unmarshal(content, &data); err != nil {
		return nil, fmt.Errorf("failed to parse TOML: %w", err)
	}

	var values []FlatValue
	flattenTOML(data, "", &values)
	return values, nil
}

// Apply applies file operations to TOML content using line-level editing
// to preserve comments and formatting. Parses the TOML to find existing values
// for type checking, then modifies the original text in place.
// Note: TOML delete only supports map key deletion (not array index deletion)
// because TOML uses simple dot-path navigation, not ParseSetPath.
func (f *TOMLFormat) Apply(content []byte, ops []FileOperation) ([]byte, []ValueChange, error) {
	if len(content) > MaxFileSize {
		return nil, nil, fmt.Errorf("file size %d exceeds maximum %d bytes", len(content), MaxFileSize)
	}

	// Parse for type checking and previous values
	var data map[string]interface{}
	if len(bytes.TrimSpace(content)) == 0 {
		data = make(map[string]interface{})
	} else {
		if err := toml.Unmarshal(content, &data); err != nil {
			return nil, nil, fmt.Errorf("failed to parse TOML: %w", err)
		}
	}

	lines := strings.Split(string(content), "\n")
	var changes []ValueChange

	for _, op := range ops {
		switch op.Kind {
		case OpDelete:
			prev := getNestedValue(data, op.Path)
			if prev == nil {
				return nil, nil, fmt.Errorf("key %q not found", op.Path)
			}
			if !deleteTOMLLine(&lines, op.Path) {
				return nil, nil, fmt.Errorf("failed to delete %q from TOML content", op.Path)
			}
			deleteNestedValue(data, op.Path)
			changes = append(changes, ValueChange{Kind: OpDelete, Path: op.Path, Previous: prev})

		case OpAppend:
			return nil, nil, fmt.Errorf("append (+=) is not supported for TOML files (path %q); use YAML format instead", op.Path)

		case OpSet:
			// Find the existing value for type checking
			prev := getNestedValue(data, op.Path)

			// Convert *OrderedMap to native map before TOML processing
			// (OrderedMap is produced by CoerceValue for JSON objects but TOML
			// serializers don't understand it)
			opValue := orderedMapToNative(op.Value)

			// Coerce the new value with type awareness
			newVal, err := coerceTOMLValue(prev, opValue, op.ForceType)
			if err != nil {
				existType := tomlTypeName(prev)
				incomType := tomlTypeName(opValue)
				valStr := fmt.Sprintf("%v", opValue)
				return nil, nil, fmt.Errorf("type mismatch at %q: existing value is %s, but %q would be set as %s. To fix:\n  --set %s:%s=%s    (keep as %s)\n  --set %s:%s=%s    (change to %s)",
					op.Path, existType, valStr, incomType,
					op.Path, existType, valStr, existType,
					op.Path, incomType, valStr, incomType)
			}

			// Find and replace the line in the original content
			found := replaceTOMLLine(lines, op.Path, newVal, data)
			if !found {
				// Key doesn't exist — append it
				lines = appendTOMLKey(lines, op.Path, newVal, data)
			}

			// Update the parsed data too (for subsequent operations)
			setNestedValue(data, op.Path, newVal)

			changes = append(changes, ValueChange{
				Kind:     OpSet,
				Path:     op.Path,
				Previous: prev,
				New:      newVal,
			})
		}
	}

	result := strings.Join(lines, "\n")
	return []byte(result), changes, nil
}

// deleteTOMLLine finds and removes a key line from TOML content.
// Returns true if the key was found and removed.
func deleteTOMLLine(lines *[]string, path string) bool {
	parts := strings.Split(path, ".")
	keyName := parts[len(parts)-1]
	sectionPath := parts[:len(parts)-1]

	keyRegex := regexp.MustCompile(`^(\s*)` + regexp.QuoteMeta(keyName) + `\s*=\s*(.*)$`)

	inSection := len(sectionPath) == 0
	sectionHeader := ""
	if len(sectionPath) > 0 {
		sectionHeader = "[" + strings.Join(sectionPath, ".") + "]"
	}

	for i, line := range *lines {
		trimmed := strings.TrimSpace(line)

		if strings.HasPrefix(trimmed, "[") && !strings.HasPrefix(trimmed, "[[") {
			if len(sectionPath) == 0 {
				if inSection {
					break
				}
			} else {
				inSection = trimmed == sectionHeader
			}
			continue
		}

		if !inSection {
			continue
		}

		if keyRegex.MatchString(line) {
			*lines = append((*lines)[:i], (*lines)[i+1:]...)
			return true
		}
	}
	return false
}

// deleteNestedValue removes a value from a nested map using dot-separated path.
func deleteNestedValue(data map[string]interface{}, path string) {
	parts := strings.Split(path, ".")
	current := data
	for i := range len(parts) - 1 {
		next, ok := current[parts[i]].(map[string]interface{})
		if !ok {
			return
		}
		current = next
	}
	delete(current, parts[len(parts)-1])
}

// replaceTOMLLine finds a key in the TOML lines and replaces its value.
// Handles both top-level keys and keys under [section] headers.
// Returns true if the key was found and replaced.
func replaceTOMLLine(lines []string, path string, value interface{}, _ map[string]interface{}) bool {
	parts := strings.Split(path, ".")
	keyName := parts[len(parts)-1]
	sectionPath := parts[:len(parts)-1]

	// Build regex to match the key line
	keyRegex := regexp.MustCompile(`^(\s*)` + regexp.QuoteMeta(keyName) + `\s*=\s*(.*)$`)

	// Find the section
	inSection := len(sectionPath) == 0 // top-level if no section
	sectionHeader := ""
	if len(sectionPath) > 0 {
		sectionHeader = "[" + strings.Join(sectionPath, ".") + "]"
	}

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Track which section we're in
		if strings.HasPrefix(trimmed, "[") && !strings.HasPrefix(trimmed, "[[") {
			if len(sectionPath) == 0 {
				// We were in top-level, now entering a section — stop looking
				if inSection {
					break
				}
			} else {
				inSection = trimmed == sectionHeader
			}
			continue
		}

		if !inSection {
			continue
		}

		if m := keyRegex.FindStringSubmatch(line); m != nil {
			indent := m[1]
			lines[i] = indent + keyName + " = " + formatTOMLValue(value)
			return true
		}
	}

	return false
}

// appendTOMLKey adds a new key to the TOML content.
// If the path has a section, appends under that section. Otherwise appends at the top.
func appendTOMLKey(lines []string, path string, value interface{}, _ map[string]interface{}) []string {
	parts := strings.Split(path, ".")
	keyName := parts[len(parts)-1]
	sectionPath := parts[:len(parts)-1]

	newLine := keyName + " = " + formatTOMLValue(value)

	if len(sectionPath) == 0 {
		// Top-level: insert before first section header
		for i, line := range lines {
			if !strings.HasPrefix(strings.TrimSpace(line), "[") {
				continue
			}
			result := make([]string, 0, len(lines)+1)
			result = append(result, lines[:i]...)
			result = append(result, newLine)
			result = append(result, lines[i:]...)
			return result
		}
		// No sections — append at end
		return append(lines, newLine)
	}

	// Find or create the section
	sectionHeader := "[" + strings.Join(sectionPath, ".") + "]"
	for i, line := range lines {
		if strings.TrimSpace(line) != sectionHeader {
			continue
		}
		// Insert after the section header
		result := make([]string, 0, len(lines)+1)
		result = append(result, lines[:i+1]...)
		result = append(result, newLine)
		result = append(result, lines[i+1:]...)
		return result
	}

	// Section doesn't exist — append section + key at end
	return append(lines, "", sectionHeader, newLine)
}

// formatTOMLValue formats a Go value as a TOML value string.
func formatTOMLValue(v interface{}) string {
	switch val := v.(type) {
	case string:
		return fmt.Sprintf("%q", val)
	case int:
		return strconv.Itoa(val)
	case int64:
		return strconv.FormatInt(val, 10)
	case float64:
		return fmt.Sprintf("%v", val)
	case bool:
		if val {
			return "true"
		}
		return "false"
	case time.Time:
		return val.Format(time.RFC3339)
	case nil:
		return `""`
	default:
		return fmt.Sprintf("%q", fmt.Sprintf("%v", val))
	}
}

// getNestedValue retrieves a value from a nested map using dot-separated path.
func getNestedValue(data map[string]interface{}, path string) interface{} {
	parts := strings.Split(path, ".")
	var current interface{} = data
	for _, part := range parts {
		m, ok := current.(map[string]interface{})
		if !ok {
			return nil
		}
		current = m[part]
	}
	return current
}

// setNestedValue sets a value in a nested map using dot-separated path.
func setNestedValue(data map[string]interface{}, path string, value interface{}) {
	if data == nil {
		return // an unparsed document has nothing to update; the line edit above is authoritative
	}
	parts := strings.Split(path, ".")
	current := data
	for i := range len(parts) - 1 {
		next, ok := current[parts[i]].(map[string]interface{})
		if !ok {
			next = make(map[string]interface{})
			current[parts[i]] = next
		}
		current = next
	}
	current[parts[len(parts)-1]] = value
}

func flattenTOML(data interface{}, prefix string, values *[]FlatValue) {
	switch v := data.(type) {
	case map[string]interface{}:
		for key, val := range v {
			path := prefix + key
			flattenTOML(val, path+".", values)
		}
	case []interface{}:
		arrayPath := strings.TrimSuffix(prefix, ".")
		for i, item := range v {
			elemPrefix := fmt.Sprintf("%s[%d].", arrayPath, i)
			flattenTOML(item, elemPrefix, values)
		}
	default:
		path := strings.TrimSuffix(prefix, ".")
		*values = append(*values, FlatValue{Path: path, Value: v})
	}
}

// coerceTOMLValue handles type-aware coercion, including TOML datetime.
func coerceTOMLValue(existing, incoming interface{}, forceType string) (interface{}, error) {
	if forceType == "datetime" {
		s, ok := incoming.(string)
		if !ok {
			s = fmt.Sprintf("%v", incoming)
		}
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return nil, fmt.Errorf("cannot parse %q as datetime (RFC3339): %w", s, err)
		}
		return t, nil
	}

	if forceType != "" {
		// Convert the value to the forced type
		switch forceType {
		case "string":
			return fmt.Sprintf("%v", incoming), nil
		case "number", "int":
			// Already a number from CoerceValue, pass through
			return incoming, nil
		case "bool":
			return incoming, nil
		default:
			return incoming, nil
		}
	}

	// Type-aware: if existing is time.Time, try to parse incoming as datetime
	if _, isTime := existing.(time.Time); isTime {
		if s, ok := incoming.(string); ok {
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				return t, nil
			}
		}
		return nil, errors.New("type mismatch: existing value is datetime, but new value cannot be parsed as datetime. Use --set key:datetime=<RFC3339> or --set key:string=<value>")
	}

	// For other types, check compatibility
	if existing != nil {
		existType := tomlTypeName(existing)
		incomType := tomlTypeName(incoming)
		if existType != "" && incomType != "" && existType != incomType {
			return nil, fmt.Errorf("type mismatch: existing value is %s, but new value would be %s. To fix:\n  use :%s suffix to keep the existing type\n  use :%s suffix to change the type", existType, incomType, existType, incomType)
		}
	}

	return incoming, nil
}

func tomlTypeName(v interface{}) string {
	switch v.(type) {
	case string:
		return "string"
	case int, int64, float64:
		return "number"
	case bool:
		return "bool"
	case time.Time:
		return "datetime"
	case nil:
		return ""
	default:
		return ""
	}
}
