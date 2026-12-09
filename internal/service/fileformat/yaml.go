package fileformat

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// YAMLFormat handles YAML files using the yaml.v3 Node API for comment preservation.
// Supports multi-document YAML with doc(N) prefix for path addressing.
type YAMLFormat struct{}

// CanHandle reports whether the extension is .yaml or .yml.
func (f *YAMLFormat) CanHandle(ext string) bool {
	return ext == ".yaml" || ext == ".yml"
}

// Flatten returns dot-path key-value pairs from YAML content.
// Multi-document files use doc(N) prefix. Single-document files have no prefix.
func (f *YAMLFormat) Flatten(content []byte) ([]FlatValue, error) {
	if len(content) > MaxFileSize {
		return nil, fmt.Errorf("file size %d exceeds maximum %d bytes", len(content), MaxFileSize)
	}

	docs, err := parseYAMLDocuments(content)
	if err != nil {
		return nil, err
	}

	if len(docs) == 0 {
		return nil, nil
	}

	var values []FlatValue
	multiDoc := len(docs) > 1

	for i, doc := range docs {
		prefix := ""
		if multiDoc {
			prefix = fmt.Sprintf("doc(%d).", i)
		}
		flattenNode(doc, prefix, &values)
	}

	return values, nil
}

// Apply applies file operations to YAML content, preserving comments.
// Supports set, append, and delete operations.
// Performs type-aware coercion: errors on type mismatch unless ForceType is set.
func (f *YAMLFormat) Apply(content []byte, ops []FileOperation) ([]byte, []ValueChange, error) {
	if len(content) > MaxFileSize {
		return nil, nil, fmt.Errorf("file size %d exceeds maximum %d bytes", len(content), MaxFileSize)
	}

	docs, err := parseYAMLDocuments(content)
	if err != nil {
		return nil, nil, err
	}

	// For empty content, start with an empty mapping
	if len(docs) == 0 {
		emptyMap := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		docs = []*yaml.Node{emptyMap}
	}

	multiDoc := len(docs) > 1
	var changes []ValueChange

	for _, op := range ops {
		segments, err := ParseSetPath(op.Path)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid path %q: %w", op.Path, err)
		}
		if len(segments) == 0 {
			return nil, nil, fmt.Errorf("path %q has no key segments", op.Path)
		}

		// Determine which document to target
		targetDoc := docs[0]
		segStart := 0
		if len(segments) > 0 && segments[0].IsDocSelector {
			if segments[0].DocIndex >= len(docs) {
				return nil, nil, fmt.Errorf("document index %d out of range (have %d documents)", segments[0].DocIndex, len(docs))
			}
			targetDoc = docs[segments[0].DocIndex]
			segStart = 1
		} else if multiDoc {
			return nil, nil, fmt.Errorf("multi-document YAML requires doc(N) prefix in path %q", op.Path)
		}

		remaining := segments[segStart:]
		if len(remaining) == 0 {
			return nil, nil, fmt.Errorf("path %q has no key segments after document selector", op.Path)
		}

		switch op.Kind {
		case OpDelete:
			prev, delErr := deleteFromNode(targetDoc, remaining)
			if delErr != nil {
				return nil, nil, fmt.Errorf("failed to delete %q: %w", op.Path, delErr)
			}
			changes = append(changes, ValueChange{
				Kind:     OpDelete,
				Path:     op.Path,
				Previous: prev,
			})
		case OpAppend:
			if err := appendToNodeArray(targetDoc, remaining, op.Value); err != nil {
				return nil, nil, fmt.Errorf("failed to append at %q: %w", op.Path, err)
			}
			changes = append(changes, ValueChange{
				Kind: OpAppend,
				Path: op.Path,
				New:  op.Value,
			})
		case OpSet:
			prev, applyErr := applyToNode(targetDoc, remaining, op.Value, op.ForceType, op.Path)
			if applyErr != nil {
				return nil, nil, fmt.Errorf("failed to apply %q: %w", op.Path, applyErr)
			}
			changes = append(changes, ValueChange{
				Kind:     OpSet,
				Path:     op.Path,
				Previous: prev,
				New:      op.Value,
			})
		}
	}

	// If all operations were simple scalar sets (no structural changes),
	// do byte-level replacement to avoid yaml.v3 encoder re-formatting.
	// Uses the ORIGINAL content and a fresh parse (the node tree above has been modified).
	if allScalarSets(ops) && !multiDoc {
		origDocs, parseErr := parseYAMLDocuments(content)
		if parseErr == nil && len(origDocs) > 0 {
			result, replErr := applyScalarReplacements(content, origDocs[0], ops)
			if replErr == nil {
				return result, changes, nil
			}
		}
		// Fall through to full re-encoding if byte-level replacement fails
	}

	// For single-document YAML with only append/delete operations on existing nodes,
	// use surgical text editing to avoid re-encoding the whole document.
	// This preserves { } style, existing indentation, blank lines, and comments exactly.
	if !multiDoc && len(content) > 0 {
		if result, ok := trySurgicalEdits(content, ops); ok {
			return result, changes, nil
		}
	}

	// Full re-encode (for structural changes: add, delete, append)
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	for _, doc := range docs {
		if err := enc.Encode(doc); err != nil {
			return nil, nil, fmt.Errorf("failed to encode YAML: %w", err)
		}
	}
	if err := enc.Close(); err != nil {
		return nil, nil, fmt.Errorf("failed to close YAML encoder: %w", err)
	}

	// Restore blank lines that the encoder strips
	result := restoreBlankLines(content, buf.Bytes())

	return result, changes, nil
}

// allScalarSets returns true if all operations are simple set operations
// (no delete, no append, no forceType that changes structure).
func allScalarSets(ops []FileOperation) bool {
	for _, op := range ops {
		if op.Kind == OpDelete || op.Kind == OpAppend {
			return false
		}
	}
	return true
}

// applyScalarReplacements does byte-level replacement of scalar values in the
// original YAML content, preserving all formatting. Uses the yaml.Node's Line
// and Column to locate values in the raw bytes.
func applyScalarReplacements(content []byte, root *yaml.Node, ops []FileOperation) ([]byte, error) {
	lines := strings.Split(string(content), "\n")

	for _, op := range ops {
		segments, err := ParseSetPath(op.Path)
		if err != nil {
			return nil, err
		}

		// Navigate to the target node
		node := root
		for _, seg := range segments {
			if seg.IsDocSelector {
				continue
			}
			found := false
			if node.Kind == yaml.MappingNode {
				for i := 0; i < len(node.Content)-1; i += 2 {
					if node.Content[i].Value == seg.Key {
						node = node.Content[i+1]
						found = true
						break
					}
				}
			} else if node.Kind == yaml.SequenceNode && seg.IsIndex {
				if seg.Index < len(node.Content) {
					node = node.Content[seg.Index]
					found = true
				}
			}
			if !found {
				return nil, fmt.Errorf("node not found for path %q", op.Path)
			}
		}

		if node.Kind != yaml.ScalarNode {
			return nil, fmt.Errorf("non-scalar node at %q, falling back to re-encode", op.Path)
		}

		// Format the new value
		newVal := formatScalar(node, op.Value)

		// Replace in the line where this node lives (Line is 1-based)
		lineIdx := node.Line - 1
		if lineIdx < 0 || lineIdx >= len(lines) {
			return nil, fmt.Errorf("line %d out of range", node.Line)
		}
		colIdx := node.Column - 1 // Column is 1-based

		line := lines[lineIdx]
		if colIdx > len(line) {
			return nil, fmt.Errorf("column %d out of range in line %q", node.Column, line)
		}

		// Replace from the column position to end of the old value
		oldVal := node.Value
		// For quoted values, include the quotes
		switch node.Style {
		case yaml.DoubleQuotedStyle:
			oldVal = "\"" + node.Value + "\""
			newVal = "\"" + newVal + "\""
		case yaml.SingleQuotedStyle:
			oldVal = "'" + node.Value + "'"
			newVal = "'" + newVal + "'"
		default:
			// Plain, literal, folded, flow and tagged styles carry no quotes to
			// re-emit, so the raw value is already the on-disk text.
		}

		rest := line[colIdx:]
		if !strings.HasPrefix(rest, oldVal) {
			return nil, fmt.Errorf("expected %q at line %d col %d, got %q", oldVal, node.Line, node.Column, rest)
		}
		lines[lineIdx] = line[:colIdx] + newVal + line[colIdx+len(oldVal):]
	}

	return []byte(strings.Join(lines, "\n")), nil
}

// formatScalar returns the string representation of a value for YAML.
func formatScalar(_ *yaml.Node, value interface{}) string {
	switch v := value.(type) {
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	case string:
		return v
	case nil:
		return "null"
	default:
		return fmt.Sprintf("%v", v)
	}
}

// deleteFromNode navigates a yaml.Node tree and removes the target.
// For map keys: removes the key-value pair.
// For array indices: removes the element at the given index.
// Returns the previous value at the path.
func deleteFromNode(root *yaml.Node, segments []PathSegment) (interface{}, error) {
	if len(segments) == 0 {
		return nil, errors.New("empty path")
	}

	// Navigate to the parent of the target
	current := root
	for i := range len(segments) - 1 {
		seg := segments[i]
		if seg.IsIndex {
			if current.Kind != yaml.SequenceNode {
				return nil, fmt.Errorf("expected sequence at index [%d], got %s", seg.Index, nodeKindStr(current.Kind))
			}
			if seg.Index >= len(current.Content) {
				return nil, fmt.Errorf("array index %d out of range (len %d); to append a new entry use '+=' syntax: 'path += {\"key\": \"value\"}'", seg.Index, len(current.Content))
			}
			current = current.Content[seg.Index]
		} else {
			if current.Kind != yaml.MappingNode {
				return nil, fmt.Errorf("expected mapping for key %q, got %s; if this is an array, use '+=' to append: 'path += {\"key\": \"value\"}'", seg.Key, nodeKindStr(current.Kind))
			}
			found := false
			for j := 0; j+1 < len(current.Content); j += 2 {
				if current.Content[j].Value == seg.Key {
					current = current.Content[j+1]
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("key %q not found", seg.Key)
			}
		}
	}

	last := segments[len(segments)-1]

	if last.IsIndex {
		// Delete array element
		if current.Kind != yaml.SequenceNode {
			return nil, fmt.Errorf("expected sequence for index [%d], got %s", last.Index, nodeKindStr(current.Kind))
		}
		if last.Index >= len(current.Content) {
			return nil, fmt.Errorf("array index %d out of range (len %d); to append use '+=' syntax", last.Index, len(current.Content))
		}
		prev := nodeToGo(current.Content[last.Index])
		current.Content = append(current.Content[:last.Index], current.Content[last.Index+1:]...)
		return prev, nil
	}

	// Delete map key
	if current.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("expected mapping for key %q, got %s; if this is an array, use '+=' to append", last.Key, nodeKindStr(current.Kind))
	}
	for j := 0; j+1 < len(current.Content); j += 2 {
		if current.Content[j].Value == last.Key {
			prev := nodeToGo(current.Content[j+1])
			current.Content = append(current.Content[:j], current.Content[j+2:]...)
			return prev, nil
		}
	}
	return nil, fmt.Errorf("key %q not found", last.Key)
}

// nodeToGo converts a yaml.Node to a Go value for the "previous" field in ValueChange.
// For scalars, returns the typed Go value. For complex nodes, returns structured Go values.
func nodeToGo(node *yaml.Node) interface{} {
	switch node.Kind {
	case yaml.ScalarNode:
		return scalarToGo(node)
	case yaml.SequenceNode:
		result := make([]interface{}, len(node.Content))
		for i, child := range node.Content {
			result[i] = nodeToGo(child)
		}
		return result
	case yaml.MappingNode:
		result := make(map[string]interface{})
		for i := 0; i+1 < len(node.Content); i += 2 {
			key := node.Content[i].Value
			result[key] = nodeToGo(node.Content[i+1])
		}
		return result
	default:
		return node.Value
	}
}

// parseYAMLDocuments parses YAML content into individual document nodes.
func parseYAMLDocuments(content []byte) ([]*yaml.Node, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	var docs []*yaml.Node

	for {
		var doc yaml.Node
		err := decoder.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("failed to parse YAML: %w", err)
		}
		// The decoded node is a Document node; we want its content
		if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
			docs = append(docs, doc.Content[0])
		}
	}

	return docs, nil
}

// flattenNode recursively walks a yaml.Node tree and emits FlatValue entries.
func flattenNode(node *yaml.Node, prefix string, values *[]FlatValue) {
	if node == nil {
		return
	}

	switch node.Kind {
	case yaml.MappingNode:
		if len(node.Content) == 0 {
			// Empty map — emit an entry so the key is visible
			path := strings.TrimSuffix(prefix, ".")
			*values = append(*values, FlatValue{Path: path, Value: "{}"})
		}
		for i := 0; i+1 < len(node.Content); i += 2 {
			keyNode := node.Content[i]
			valNode := node.Content[i+1]
			key := keyNode.Value
			path := prefix + key
			flattenNode(valNode, path+".", values)
		}

	case yaml.SequenceNode:
		// Remove trailing dot from prefix for array paths
		arrayPath := strings.TrimSuffix(prefix, ".")
		if len(node.Content) == 0 {
			// Empty array — emit an entry so the key is visible
			*values = append(*values, FlatValue{Path: arrayPath, Value: "[]"})
		}
		for i, item := range node.Content {
			elemPrefix := fmt.Sprintf("%s[%d].", arrayPath, i)
			flattenNode(item, elemPrefix, values)
		}

	case yaml.ScalarNode:
		path := strings.TrimSuffix(prefix, ".")
		*values = append(*values, FlatValue{
			Path:  path,
			Value: scalarToGo(node),
		})

	case yaml.AliasNode:
		// Resolve alias and flatten the target
		flattenNode(node.Alias, prefix, values)

	case yaml.DocumentNode:
		// Callers normally pass doc.Content[0], but a document node reaching here
		// would otherwise flatten to nothing at all.
		for _, child := range node.Content {
			flattenNode(child, prefix, values)
		}
	}
}

// scalarToGo converts a YAML scalar node to the appropriate Go type.
func scalarToGo(node *yaml.Node) interface{} {
	switch node.Tag {
	case "!!int":
		if v, err := strconv.ParseInt(node.Value, 10, 64); err == nil {
			return int(v)
		}
	case "!!float":
		if v, err := strconv.ParseFloat(node.Value, 64); err == nil {
			return v
		}
	case "!!bool":
		switch strings.ToLower(node.Value) {
		case "true", "yes", "on":
			return true
		case "false", "no", "off":
			return false
		}
	case "!!null":
		return nil
	}
	return node.Value
}

// applyToNode navigates a yaml.Node tree and sets a value at the target path.
// Returns the previous value, or nil if the path didn't exist.
func applyToNode(root *yaml.Node, segments []PathSegment, value interface{}, forceType, path string) (interface{}, error) {
	current := root

	// Navigate to the parent of the target
	for i := range len(segments) - 1 {
		seg := segments[i]
		next := segments[i+1]

		if seg.IsIndex {
			if current.Kind != yaml.SequenceNode {
				return nil, fmt.Errorf("expected sequence at index [%d], got %s", seg.Index, nodeKindStr(current.Kind))
			}
			if seg.Index >= len(current.Content) {
				// Extend array
				for len(current.Content) <= seg.Index {
					current.Content = append(current.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"})
				}
			}
			current = current.Content[seg.Index]
		} else {
			if current.Kind != yaml.MappingNode {
				return nil, fmt.Errorf("expected mapping for key %q, got %s; if this is an array, use '+=' to append: 'path += {\"key\": \"value\"}'", seg.Key, nodeKindStr(current.Kind))
			}
			found := false
			for j := 0; j+1 < len(current.Content); j += 2 {
				if current.Content[j].Value == seg.Key {
					current = current.Content[j+1]
					found = true
					break
				}
			}
			if !found {
				// Create intermediate node
				keyNode := &yaml.Node{Kind: yaml.ScalarNode, Value: seg.Key, Tag: "!!str"}
				var valNode *yaml.Node
				if next.IsIndex {
					valNode = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
				} else {
					valNode = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
				}
				current.Content = append(current.Content, keyNode, valNode)
				current = valNode
			}
		}
	}

	// Apply the value at the last segment
	last := segments[len(segments)-1]

	if last.IsIndex {
		if current.Kind != yaml.SequenceNode {
			return nil, fmt.Errorf("expected sequence for index [%d], got %s", last.Index, nodeKindStr(current.Kind))
		}
		for len(current.Content) <= last.Index {
			current.Content = append(current.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"})
		}
		prev := scalarToGo(current.Content[last.Index])
		if err := checkTypeAndSet(current.Content[last.Index], value, forceType, path); err != nil {
			return nil, err
		}
		return prev, nil
	}

	// Map key
	if current.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("expected mapping for key %q, got %s; if this is an array, use '+=' to append: 'path += {\"key\": \"value\"}'", last.Key, nodeKindStr(current.Kind))
	}

	for j := 0; j+1 < len(current.Content); j += 2 {
		if current.Content[j].Value == last.Key {
			prev := scalarToGo(current.Content[j+1])
			if err := checkTypeAndSet(current.Content[j+1], value, forceType, path); err != nil {
				return nil, err
			}
			return prev, nil
		}
	}

	// Key doesn't exist — create it (no type check for new keys)
	keyNode := &yaml.Node{Kind: yaml.ScalarNode, Value: last.Key, Tag: "!!str"}
	valNode, err := goToYAMLNode(value)
	if err != nil {
		return nil, fmt.Errorf("failed to convert value for key %q: %w", last.Key, err)
	}
	current.Content = append(current.Content, keyNode, valNode)
	// First result is the PREVIOUS value at this path. The key was just created, so there
	// is no previous value, and that is not an error condition.
	return nil, nil //nolint:nilnil // newly created key has no previous value, deliberately
}

// checkTypeAndSet validates type compatibility and sets the value on a node.
// path is used for actionable error messages.
func checkTypeAndSet(node *yaml.Node, value interface{}, forceType, path string) error {
	if node.Kind != yaml.ScalarNode {
		// Replacing a complex node (map/seq) with a scalar — always allow
		setScalarValue(node, value)
		return nil
	}

	if forceType != "" {
		// Explicit type override — convert value to the forced type
		if forceType == "string" {
			value = fmt.Sprintf("%v", value)
		}
		setScalarValue(node, value)
		return nil
	}

	// Type-aware check: compare existing node type with incoming value type
	existingType := yamlTagToTypeName(node.Tag)
	incomingType := goValueToTypeName(value)

	if existingType != "" && incomingType != "" && existingType != incomingType {
		valStr := fmt.Sprintf("%v", value)
		return fmt.Errorf("type mismatch at %q: existing value is %s, but %q would be set as %s. To fix:\n  --set %s:%s=%s    (keep as %s)\n  --set %s:%s=%s    (change to %s)",
			path, existingType, valStr, incomingType,
			path, existingType, valStr, existingType,
			path, incomingType, valStr, incomingType)
	}

	setScalarValue(node, value)
	return nil
}

// setScalarValue updates a yaml.Node with a Go value, setting appropriate tag.
// Preserves the existing node.Style so formatting (block scalars, quotes, etc.)
// is not lost when updating an existing node in-place.
func setScalarValue(node *yaml.Node, value interface{}) {
	wasNonScalar := node.Kind != yaml.ScalarNode
	node.Kind = yaml.ScalarNode
	node.Content = nil // clear any children if replacing map/seq
	switch v := value.(type) {
	case int:
		node.Value = strconv.Itoa(v)
		node.Tag = "!!int"
	case int64:
		node.Value = strconv.FormatInt(v, 10)
		node.Tag = "!!int"
	case float64:
		node.Value = strconv.FormatFloat(v, 'f', -1, 64)
		node.Tag = "!!float"
	case bool:
		node.Value = strconv.FormatBool(v)
		node.Tag = "!!bool"
	case string:
		node.Value = v
		node.Tag = "!!str"
	case nil:
		node.Value = "null"
		node.Tag = "!!null"
	default:
		node.Value = fmt.Sprintf("%v", v)
		node.Tag = "!!str"
	}
	// Only reset style when converting from a non-scalar (map/seq) to scalar.
	// Existing scalar nodes keep their original style (block, quoted, etc.).
	if wasNonScalar {
		node.Style = 0
	}
}

// goToScalarNode creates a new yaml.Node from a Go value.
func goToScalarNode(value interface{}) *yaml.Node {
	node := &yaml.Node{Kind: yaml.ScalarNode}
	setScalarValue(node, value)
	return node
}

// goToYAMLNode creates a yaml.Node from a Go value, handling both scalars and complex types (maps, slices).
func goToYAMLNode(value interface{}) (*yaml.Node, error) {
	switch value.(type) {
	case *OrderedMap, map[string]interface{}, []interface{}:
		return valueToYAMLNode(value)
	default:
		return goToScalarNode(value), nil
	}
}

// yamlTagToTypeName converts a YAML tag to a human-readable type name.
func yamlTagToTypeName(tag string) string {
	switch tag {
	case "!!str":
		return "string"
	case "!!int":
		return "int"
	case "!!float":
		return "float"
	case "!!bool":
		return "bool"
	case "!!null":
		return ""
	default:
		return ""
	}
}

// goValueToTypeName returns the type name of a Go value.
func goValueToTypeName(v interface{}) string {
	switch v.(type) {
	case string:
		return "string"
	case int, int64:
		return "int"
	case float64:
		return "float"
	case bool:
		return "bool"
	case nil:
		return ""
	default:
		return ""
	}
}

// appendToNodeArray navigates to the target path and appends a value to the array there.
// If the path doesn't exist, creates intermediate mappings and the final array.
// If the target is not an array, returns error.
func appendToNodeArray(root *yaml.Node, segments []PathSegment, value interface{}) error {
	current := root

	// Navigate to the target array
	for i, seg := range segments {
		if seg.IsIndex {
			if current.Kind != yaml.SequenceNode || seg.Index >= len(current.Content) {
				return fmt.Errorf("cannot navigate to index [%d]", seg.Index)
			}
			current = current.Content[seg.Index]
		} else {
			if current.Kind != yaml.MappingNode {
				return fmt.Errorf("expected mapping for key %q, got %s; if this is an array, use '+=' to append: 'path += {\"key\": \"value\"}'", seg.Key, nodeKindStr(current.Kind))
			}
			found := false
			for j := 0; j+1 < len(current.Content); j += 2 {
				if current.Content[j].Value == seg.Key {
					current = current.Content[j+1]
					found = true
					break
				}
			}
			if !found {
				keyNode := &yaml.Node{Kind: yaml.ScalarNode, Value: seg.Key, Tag: "!!str"}
				var valNode *yaml.Node
				if i == len(segments)-1 {
					// Last segment: create the array we'll append to
					valNode = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
				} else {
					// Intermediate segment: create a mapping
					valNode = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
				}
				current.Content = append(current.Content, keyNode, valNode)
				current = valNode
			}
		}
	}

	if current.Kind != yaml.SequenceNode {
		return fmt.Errorf("cannot append to non-array at path (got %s)", nodeKindStr(current.Kind))
	}

	// Convert the Go value to a yaml.Node
	newNode, err := valueToYAMLNode(value)
	if err != nil {
		return fmt.Errorf("failed to convert append value: %w", err)
	}

	current.Content = append(current.Content, newNode)
	return nil
}

// valueToYAMLNode converts an arbitrary Go value to a yaml.Node.
// Handles *OrderedMap (preserving key order), map[string]interface{},
// []interface{}, and scalars.
func valueToYAMLNode(value interface{}) (*yaml.Node, error) {
	switch v := value.(type) {
	case *OrderedMap:
		node := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		for _, pair := range v.Pairs {
			keyNode := &yaml.Node{Kind: yaml.ScalarNode, Value: pair.Key, Tag: "!!str"}
			valNode, err := valueToYAMLNode(pair.Value)
			if err != nil {
				return nil, fmt.Errorf("key %q: %w", pair.Key, err)
			}
			node.Content = append(node.Content, keyNode, valNode)
		}
		return node, nil
	case map[string]interface{}:
		// Fallback for maps not from JSON parsing (no guaranteed order).
		yamlBytes, err := yaml.Marshal(v)
		if err != nil {
			return nil, err
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(yamlBytes, &doc); err != nil {
			return nil, err
		}
		if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
			return doc.Content[0], nil
		}
		return &doc, nil
	case []interface{}:
		node := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for i, item := range v {
			itemNode, err := valueToYAMLNode(item)
			if err != nil {
				return nil, fmt.Errorf("index [%d]: %w", i, err)
			}
			node.Content = append(node.Content, itemNode)
		}
		return node, nil
	default:
		return goToScalarNode(value), nil
	}
}

// restoreBlankLines reinserts blank lines from the original content into
// the encoder output. The yaml.v3 encoder preserves comments but strips all
// blank lines, producing noisy diffs. This function matches lines by their
// structural anchor (indent + key name) and reinserts blanks at the correct positions.
func restoreBlankLines(original, encoded []byte) []byte {
	if len(original) == 0 {
		return encoded
	}

	origLines := strings.Split(string(original), "\n")

	// Build a map of anchor keys that have blank lines before them.
	// We walk the original lines and whenever we see a non-blank line
	// preceded by one or more blank lines, we record it as an anchor.
	type anchor struct {
		key   string
		count int // number of blank lines before this anchor
	}
	var anchors []anchor
	blankCount := 0
	for _, line := range origLines {
		if strings.TrimSpace(line) == "" {
			blankCount++
			continue
		}
		if blankCount > 0 {
			if key := lineAnchorKey(line); key != "" {
				anchors = append(anchors, anchor{key: key, count: blankCount})
			}
		}
		blankCount = 0
	}

	if len(anchors) == 0 {
		return encoded
	}

	// Build a lookup from anchor key → blank line count.
	// Process in order so that if the same key appears twice,
	// the first match wins (then we delete it from the map).
	anchorMap := make(map[string]int, len(anchors))
	for _, a := range anchors {
		if _, exists := anchorMap[a.key]; !exists {
			anchorMap[a.key] = a.count
		}
	}

	encLines := strings.Split(string(encoded), "\n")
	result := make([]string, 0, len(encLines)+len(anchors))

	for _, line := range encLines {
		if strings.TrimSpace(line) != "" {
			if key := lineAnchorKey(line); key != "" {
				if count, ok := anchorMap[key]; ok {
					// Count how many trailing blank lines already exist
					existing := 0
					for j := len(result) - 1; j >= 0; j-- {
						if strings.TrimSpace(result[j]) != "" {
							break
						}
						existing++
					}
					// Insert only the additional blank lines needed
					for i := existing; i < count; i++ {
						result = append(result, "")
					}
					delete(anchorMap, key)
				}
			}
		}
		result = append(result, line)
	}

	return []byte(strings.Join(result, "\n"))
}

// lineAnchorKey extracts a structural identifier from a YAML line for
// blank-line matching. For key-value lines it returns indent+key+colon
// (which is stable across value changes). For comments it returns the
// full line (indent+content). For array items and other lines it
// returns the full line content.
func lineAnchorKey(line string) string {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return ""
	}

	indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]

	// Comments: use indent + full comment text
	if strings.HasPrefix(trimmed, "#") {
		return indent + trimmed
	}

	// Key-value pairs: use indent + key + colon (stable across value changes)
	if colonIdx := strings.Index(trimmed, ":"); colonIdx > 0 {
		return indent + trimmed[:colonIdx+1]
	}

	// Array items, document separators, etc.: use full line
	return line
}

func nodeKindStr(kind yaml.Kind) string {
	switch kind {
	case yaml.DocumentNode:
		return "document"
	case yaml.SequenceNode:
		return "sequence"
	case yaml.MappingNode:
		return "mapping"
	case yaml.ScalarNode:
		return "scalar"
	case yaml.AliasNode:
		return "alias"
	default:
		return "unknown"
	}
}

// trySurgicalEdits attempts to apply all operations via text surgery on the
// original content, preserving formatting exactly (no re-encode). Returns
// (result, true) on success, or (nil, false) to signal fallback to re-encode.
//
// Surgical edits are supported when:
//   - Each op is OpAppend targeting an existing sequence, OR
//   - Each op is OpDelete targeting an existing key/element
//   - No OpSet operations are mixed in (those use applyScalarReplacements)
//
// Multi-op combinations (e.g., two appends) are applied sequentially,
// each time re-parsing the intermediate result to get fresh line numbers.
func trySurgicalEdits(content []byte, ops []FileOperation) ([]byte, bool) {
	// Only handle pure append / pure delete / mixed append+delete batches.
	// If any OpSet is present, it's handled by applyScalarReplacements above.
	for _, op := range ops {
		if op.Kind == OpSet {
			return nil, false
		}
	}

	current := content
	for _, op := range ops {
		// Re-parse on each iteration so line numbers stay accurate after each edit.
		origDocs, parseErr := parseYAMLDocuments(current)
		if parseErr != nil || len(origDocs) == 0 {
			return nil, false
		}
		root := origDocs[0]

		segments, segErr := ParseSetPath(op.Path)
		if segErr != nil {
			return nil, false
		}

		var result []byte
		var ok bool
		switch op.Kind {
		case OpAppend:
			result, ok = surgicalAppend(current, root, segments, op.Value)
		case OpDelete:
			result, ok = surgicalDelete(current, root, segments)
		default:
			return nil, false
		}
		if !ok {
			return nil, false
		}
		current = result
	}
	return current, true
}

// surgicalAppend inserts a new item at the end of an existing sequence in the
// original YAML text without re-encoding the whole document. Returns the
// updated bytes and true on success, or nil/false to signal fallback.
//
// The new item is serialized independently with yaml.v3, then its indentation
// is adjusted to match the existing list items using their column position.
//
// Falls back when the target sequence does not exist in the current content
// (e.g., it was just created by appendToNodeArray in the same Apply call —
// those cases still require the full re-encode path).
func surgicalAppend(content []byte, root *yaml.Node, segments []PathSegment, value interface{}) ([]byte, bool) {
	// Navigate to the target sequence node using the pre-parsed AST.
	seqNode := root
	for _, seg := range segments {
		if seg.IsDocSelector {
			continue
		}
		if seg.IsIndex {
			if seqNode.Kind != yaml.SequenceNode || seg.Index >= len(seqNode.Content) {
				return nil, false
			}
			seqNode = seqNode.Content[seg.Index]
		} else {
			if seqNode.Kind != yaml.MappingNode {
				return nil, false
			}
			found := false
			for i := 0; i+1 < len(seqNode.Content); i += 2 {
				if seqNode.Content[i].Value == seg.Key {
					seqNode = seqNode.Content[i+1]
					found = true
					break
				}
			}
			if !found {
				// The sequence doesn't exist yet — needs full re-encode.
				return nil, false
			}
		}
	}

	if seqNode.Kind != yaml.SequenceNode {
		return nil, false
	}

	lines := strings.Split(string(content), "\n")

	// Determine the dash column (0-based) for items in this list.
	// yaml.v3 sets item.Column to the column of the first character of the
	// mapping/scalar content (1-based), which is 2 after the "- " prefix.
	var dashCol int
	if len(seqNode.Content) > 0 {
		firstItem := seqNode.Content[0]
		dashCol = firstItem.Column - 3 // Column is 1-based; mapping content starts 2 chars after dash
	} else {
		// Empty sequence: infer dash col from sequence node's own column.
		dashCol = seqNode.Column - 1
	}
	if dashCol < 0 {
		dashCol = 0
	}

	// Find the last line of the last item (or the sequence key line if empty).
	var insertAfterLine int // 0-based line index to insert after
	if len(seqNode.Content) == 0 {
		// Empty sequence: insert on the line of the sequence node itself.
		insertAfterLine = seqNode.Line - 1
	} else {
		lastItem := seqNode.Content[len(seqNode.Content)-1]
		itemStartLine0 := lastItem.Line - 1 // 0-based
		// The dash is at dashCol, so any line with indent > dashCol belongs to this item.
		insertAfterLine = itemStartLine0
		for lineIdx := itemStartLine0; lineIdx < len(lines); lineIdx++ {
			line := lines[lineIdx]
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				// Blank lines: don't extend the item boundary, just skip.
				continue
			}
			leadingSpaces := len(line) - len(strings.TrimLeft(line, " \t"))
			// Still inside this item, or the item start line itself (indented at
			// dashCol with a "- " prefix).
			if leadingSpaces <= dashCol && lineIdx != itemStartLine0 {
				// We've moved past this item.
				break
			}
			insertAfterLine = lineIdx
		}
	}

	// Convert the value to a yaml.Node and serialize it with yaml.v3 encoder.
	newNode, err := valueToYAMLNode(value)
	if err != nil {
		return nil, false
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(newNode); err != nil {
		return nil, false
	}
	_ = enc.Close()

	// The encoder emits a trailing newline; strip it so we control line endings.
	serialized := strings.TrimRight(buf.String(), "\n")

	// Re-indent the serialized item:
	// - First line: prefix with dashCol spaces + "- "
	// - Subsequent lines: prefix with dashCol+2 spaces (aligning with content after "- ")
	serializedLines := strings.Split(serialized, "\n")
	dashIndent := strings.Repeat(" ", dashCol)
	contentIndent := strings.Repeat(" ", dashCol+2)

	newItemLines := make([]string, 0, len(serializedLines))
	for i, sl := range serializedLines {
		if sl == "" {
			newItemLines = append(newItemLines, "")
			continue
		}
		if i == 0 {
			newItemLines = append(newItemLines, dashIndent+"- "+sl)
		} else {
			newItemLines = append(newItemLines, contentIndent+sl)
		}
	}

	// Splice the new item lines after insertAfterLine.
	result := make([]string, 0, len(lines)+len(newItemLines))
	result = append(result, lines[:insertAfterLine+1]...)
	result = append(result, newItemLines...)
	result = append(result, lines[insertAfterLine+1:]...)

	return []byte(strings.Join(result, "\n")), true
}

// surgicalDelete removes a key-value pair or array element from the original
// YAML text without re-encoding the whole document. Returns updated bytes and
// true on success, or nil/false to signal fallback.
//
// Uses yaml.v3 line/column metadata from the pre-parsed AST to locate the
// exact lines to remove. The key line and all continuation lines (deeper
// indented) are removed. Adjacent blank lines are preserved.
func surgicalDelete(content []byte, root *yaml.Node, segments []PathSegment) ([]byte, bool) {
	if len(segments) == 0 {
		return nil, false
	}

	lines := strings.Split(string(content), "\n")

	// Navigate to the parent node and identify the key line and value extent.
	current := root
	for i := range len(segments) - 1 {
		seg := segments[i]
		if seg.IsDocSelector {
			continue
		}
		if seg.IsIndex {
			if current.Kind != yaml.SequenceNode || seg.Index >= len(current.Content) {
				return nil, false
			}
			current = current.Content[seg.Index]
		} else {
			if current.Kind != yaml.MappingNode {
				return nil, false
			}
			found := false
			for j := 0; j+1 < len(current.Content); j += 2 {
				if current.Content[j].Value == seg.Key {
					current = current.Content[j+1]
					found = true
					break
				}
			}
			if !found {
				return nil, false
			}
		}
	}

	last := segments[len(segments)-1]
	var keyLine0 int // 0-based line of the key / dash
	var valCol int   // 0-based indent of the key (for determining extent)

	if last.IsIndex {
		if current.Kind != yaml.SequenceNode || last.Index >= len(current.Content) {
			return nil, false
		}
		item := current.Content[last.Index]
		keyLine0 = item.Line - 1
		valCol = item.Column - 3 // col of the "- " dash
		if valCol < 0 {
			valCol = 0
		}
	} else {
		if current.Kind != yaml.MappingNode {
			return nil, false
		}
		found := false
		for j := 0; j+1 < len(current.Content); j += 2 {
			if current.Content[j].Value != last.Key {
				continue
			}
			keyNode := current.Content[j]
			keyLine0 = keyNode.Line - 1
			valCol = keyNode.Column - 1 // 0-based col of key
			found = true
			break
		}
		if !found {
			return nil, false
		}
	}

	if keyLine0 < 0 || keyLine0 >= len(lines) {
		return nil, false
	}

	// Find the last line of this entry: scan forward while lines are more
	// indented than valCol (or blank).
	endLine0 := keyLine0
	for lineIdx := keyLine0 + 1; lineIdx < len(lines); lineIdx++ {
		line := lines[lineIdx]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			// Blank lines are ambiguous — don't extend the block boundary.
			break
		}
		leadingSpaces := len(line) - len(strings.TrimLeft(line, " \t"))
		if leadingSpaces <= valCol {
			break
		}
		endLine0 = lineIdx
	}

	// Remove lines [keyLine0 .. endLine0] inclusive.
	result := make([]string, 0, len(lines)-(endLine0-keyLine0+1))
	result = append(result, lines[:keyLine0]...)
	result = append(result, lines[endLine0+1:]...)

	return []byte(strings.Join(result, "\n")), true
}
