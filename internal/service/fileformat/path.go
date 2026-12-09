package fileformat

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// MaxArrayIndex is the maximum allowed array index in --set paths to prevent abuse.
const MaxArrayIndex = 1024

// MaxSetItems is the maximum number of --set operations per request.
const MaxSetItems = 50

// MaxPathLength is the maximum length of a --set path string.
const MaxPathLength = 512

// MaxValueLength is the maximum length of a --set value string.
const MaxValueLength = 65536

// PathSegment represents one segment of a parsed --set path.
type PathSegment struct {
	Key           string // map key (empty if IsIndex or IsDocSelector)
	Index         int    // array index (-1 if not an index)
	IsIndex       bool   // true if this is an array index segment
	IsDocSelector bool   // true if this is a doc(N) multi-document selector
	DocIndex      int    // document index (only valid if IsDocSelector)
}

// arrayIndexRegexp matches key[N] patterns.
var arrayIndexRegexp = regexp.MustCompile(`^(.+)\[(\d+)\]$`)

// docSelectorRegexp matches doc(N) patterns for multi-document YAML.
var docSelectorRegexp = regexp.MustCompile(`^doc\((\d+)\)$`)

// ParseSetResult is the result of parsing a --set flag.
type ParseSetResult struct {
	Path   string
	Value  string
	Append bool // true for += operator
	Err    error
}

// ParseSetFlag parses a single "--set key.path=value" or "--set key += value" string.
// Detects += for array append operations. Returns ParseSetResult.
func ParseSetFlag(s string) ParseSetResult {
	// Check for += (append) before checking =
	appendIdx := strings.Index(s, "+=")
	eqIdx := strings.Index(s, "=")

	if appendIdx >= 0 && (eqIdx == -1 || appendIdx < eqIdx || eqIdx == appendIdx+1) {
		path := strings.TrimSpace(s[:appendIdx])
		value := strings.TrimSpace(s[appendIdx+2:])
		if path == "" {
			return ParseSetResult{Err: errors.New("empty path in += operation")}
		}
		return ParseSetResult{Path: path, Value: value, Append: true}
	}

	// Split on the first equals sign.
	parts := strings.SplitN(s, "=", 2)
	if len(parts) != 2 {
		return ParseSetResult{Err: fmt.Errorf("invalid --set format %q: must be key=value or key += value", s)}
	}
	return ParseSetResult{Path: strings.TrimSpace(parts[0]), Value: parts[1]}
}

// ParseTypeHint parses a set flag with optional type hint: "key:type=value".
// Also detects += append operations. Type hints are not supported with +=.
// Returns ParseSetResult with Path, Value, Append, and additionally typeHint via the dedicated return.
func ParseTypeHint(setFlag string) (path, rawValue, typeHint string, isAppend bool, err error) {
	// First check for += (append) — type hints are not supported with +=
	result := ParseSetFlag(setFlag)
	if result.Err != nil {
		return "", "", "", false, result.Err
	}
	if result.Append {
		// Reject type hints with += (e.g., "path:string += value")
		for i := len(result.Path) - 1; i >= 0; i-- {
			if result.Path[i] == ':' {
				if i > 0 && result.Path[i-1] == '\\' {
					continue
				}
				hint := result.Path[i+1:]
				switch hint {
				case "string", "int", "float", "bool", "datetime":
					return "", "", "", false, fmt.Errorf("type hints cannot be used with += append operator in %q", setFlag)
				}
				break
			}
		}
		return result.Path, result.Value, "", true, nil
	}

	// Regular set — check for type hint
	lhs := result.Path
	rawValue = result.Value

	// Find the last ":" in lhs that is not preceded by "\" (escaped)
	lastColonIdx := -1
	for i := len(lhs) - 1; i >= 0; i-- {
		if lhs[i] == ':' {
			if i > 0 && lhs[i-1] == '\\' {
				continue
			}
			lastColonIdx = i
			break
		}
	}

	if lastColonIdx > 0 {
		potentialHint := lhs[lastColonIdx+1:]
		switch potentialHint {
		case "string", "int", "float", "bool", "datetime":
			path = lhs[:lastColonIdx]
			typeHint = potentialHint
			return path, rawValue, typeHint, false, nil
		}
	}

	path = lhs
	return path, rawValue, "", false, nil
}

// ParseSetPath splits a dot-separated path into segments, handling:
// - Escaped dots (\.) as literal dots in key names
// - Array indices: key[0] → PathSegment{Key: "key"} + PathSegment{Index: 0, IsIndex: true}
// - Document selectors: doc(0) → PathSegment{IsDocSelector: true, DocIndex: 0}.
func ParseSetPath(path string) ([]PathSegment, error) {
	if path == "" {
		return nil, errors.New("empty path")
	}

	// Split on unescaped dots
	var rawParts []string
	var current strings.Builder
	for i := 0; i < len(path); i++ {
		switch {
		case path[i] == '\\' && i+1 < len(path) && path[i+1] == '.':
			current.WriteByte('.')
			i++ // skip the dot
		case path[i] == '.':
			rawParts = append(rawParts, current.String())
			current.Reset()
		default:
			current.WriteByte(path[i])
		}
	}
	rawParts = append(rawParts, current.String())

	var segments []PathSegment
	for _, part := range rawParts {
		if part == "" {
			return nil, fmt.Errorf("empty segment in path %q", path)
		}

		// Check for doc(N) selector
		if m := docSelectorRegexp.FindStringSubmatch(part); m != nil {
			idx, err := strconv.Atoi(m[1])
			if err != nil {
				return nil, fmt.Errorf("invalid document index in %q: %w", part, err)
			}
			segments = append(segments, PathSegment{IsDocSelector: true, DocIndex: idx})
			continue
		}

		// Check for array index: key[N]
		if m := arrayIndexRegexp.FindStringSubmatch(part); m != nil {
			idx, err := strconv.Atoi(m[2])
			if err != nil {
				return nil, fmt.Errorf("invalid array index in %q: %w", part, err)
			}
			if idx > MaxArrayIndex {
				return nil, fmt.Errorf("array index %d exceeds maximum %d", idx, MaxArrayIndex)
			}
			segments = append(segments,
				PathSegment{Key: m[1]},
				PathSegment{Index: idx, IsIndex: true},
			)
		} else {
			segments = append(segments, PathSegment{Key: part})
		}
	}

	return segments, nil
}

// CoerceValue converts a string value to the appropriate Go type following Helm conventions.
func CoerceValue(s string) interface{} {
	if s == "" {
		return ""
	}

	// Explicitly quoted → string
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}

	// null
	if s == "null" {
		return nil
	}

	// boolean
	if s == "true" {
		return true
	}
	if s == "false" {
		return false
	}

	// integer
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		return int(v)
	}

	// float (only if contains a dot to avoid matching "3" as float)
	if strings.Contains(s, ".") {
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			return v
		}
	}

	// JSON object or array (order-preserving)
	if (strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}")) ||
		(strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]")) {
		if jsonVal, err := unmarshalJSONOrdered([]byte(s)); err == nil {
			return jsonVal
		}
	}

	return s
}

// ValidateSetValue validates a raw value string for security.
// Rejects Helm template expressions, null bytes, and oversized values.
func ValidateSetValue(value string) error {
	if strings.Contains(value, "{{") && strings.Contains(value, "}}") {
		return errors.New("value contains template expression which is not allowed")
	}
	if strings.ContainsRune(value, '\x00') {
		return errors.New("value contains null byte")
	}
	if len(value) > MaxValueLength {
		return fmt.Errorf("value exceeds maximum length of %d bytes", MaxValueLength)
	}
	return nil
}

// ParseDeleteFlag parses a single "--delete path" string.
// Returns the trimmed path or an error if empty.
func ParseDeleteFlag(s string) (string, error) {
	path := strings.TrimSpace(s)
	if path == "" {
		return "", errors.New("empty --delete path")
	}
	if err := ValidateSetPath(path); err != nil {
		return "", err
	}
	return path, nil
}

// BuildOperations combines --set and --delete flags into a unified ordered operation list.
// Order: all deletes first, then all sets/appends.
// At least one operation must be provided.
func BuildOperations(setFlags, deleteFlags []string) ([]FileOperation, error) {
	if len(setFlags) == 0 && len(deleteFlags) == 0 {
		return nil, errors.New("at least one --set or --delete flag is required")
	}

	var ops []FileOperation

	// Deletes first
	for _, d := range deleteFlags {
		path, err := ParseDeleteFlag(d)
		if err != nil {
			return nil, fmt.Errorf("invalid --delete flag %q: %w", d, err)
		}
		ops = append(ops, FileOperation{Kind: OpDelete, Path: path})
	}

	// Then sets/appends
	if len(setFlags) > 0 {
		setOps, err := buildSetFileOperations(setFlags)
		if err != nil {
			return nil, err
		}
		ops = append(ops, setOps...)
	}

	return ops, nil
}

// BuildSetOperations is a backward-compatible wrapper for BuildOperations with no deletes.
func BuildSetOperations(setFlags []string) ([]FileOperation, error) {
	return BuildOperations(setFlags, nil)
}

// buildSetFileOperations parses --set flag strings into FileOperations.
// Handles both regular sets (with type hints, coercion) and += appends (JSON parsed).
func buildSetFileOperations(setFlags []string) ([]FileOperation, error) {
	var ops []FileOperation
	for _, s := range setFlags {
		path, rawValue, typeHint, isAppend, err := ParseTypeHint(s)
		if err != nil {
			return nil, fmt.Errorf("invalid --set flag %q: %w", s, err)
		}

		if isAppend {
			jsonVal, jsonErr := unmarshalJSONOrdered([]byte(rawValue))
			if jsonErr != nil {
				// If it looks like a JSON object/array but failed to parse, error with guidance
				trimmed := strings.TrimSpace(rawValue)
				if (strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}")) ||
					(strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]")) {
					return nil, fmt.Errorf("invalid JSON in append %q: %w (hint: use double quotes for JSON keys/values, e.g. {\"name\": \"value\"})", s, jsonErr)
				}
				jsonVal = rawValue
			}
			ops = append(ops, FileOperation{Kind: OpAppend, Path: path, Value: jsonVal})
		} else {
			if valErr := ValidateSetValue(rawValue); valErr != nil {
				return nil, fmt.Errorf("invalid value in %q: %w", s, valErr)
			}
			if pathErr := ValidateSetPath(path); pathErr != nil {
				return nil, fmt.Errorf("invalid path in %q: %w", s, pathErr)
			}
			ops = append(ops, FileOperation{
				Kind:      OpSet,
				Path:      path,
				Value:     CoerceValue(rawValue),
				ForceType: typeHint,
			})
		}
	}
	return ops, nil
}

// ValidateSetPath validates a path string for security.
func ValidateSetPath(path string) error {
	if len(path) > MaxPathLength {
		return fmt.Errorf("path exceeds maximum length of %d characters", MaxPathLength)
	}
	return nil
}

// unmarshalJSONOrdered parses JSON using token-based decoding to preserve
// object key order. Returns *OrderedMap for objects, []interface{} for arrays,
// and native Go types for scalars.
func unmarshalJSONOrdered(data []byte) (interface{}, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	val, err := decodeJSONValue(dec)
	if err != nil {
		return nil, err
	}
	// Reject trailing content (match json.Unmarshal behavior)
	if dec.More() {
		return nil, errors.New("unexpected trailing content after JSON value")
	}
	return val, nil
}

func decodeJSONValue(dec *json.Decoder) (interface{}, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}

	switch v := tok.(type) {
	case json.Delim:
		switch v {
		case '{':
			return decodeJSONObject(dec)
		case '[':
			return decodeJSONArray(dec)
		default:
			return nil, fmt.Errorf("unexpected delimiter %v", v)
		}
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return int(i), nil
		}
		if f, err := v.Float64(); err == nil {
			return f, nil
		}
		return v.String(), nil
	case string:
		return v, nil
	case bool:
		return v, nil
	case nil:
		// JSON null: nil IS the parsed value here, not a missing one, so there is no
		// sentinel error to return. The caller distinguishes by the error being nil.
		return nil, nil //nolint:nilnil // null token parses to a nil value, deliberately
	default:
		return nil, fmt.Errorf("unexpected token type %T", tok)
	}
}

func decodeJSONObject(dec *json.Decoder) (*OrderedMap, error) {
	om := &OrderedMap{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := tok.(string)
		if !ok {
			return nil, fmt.Errorf("expected string key, got %T", tok)
		}
		val, err := decodeJSONValue(dec)
		if err != nil {
			return nil, fmt.Errorf("key %q: %w", key, err)
		}
		om.Pairs = append(om.Pairs, OrderedMapPair{Key: key, Value: val})
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	return om, nil
}

func decodeJSONArray(dec *json.Decoder) ([]interface{}, error) {
	var arr []interface{}
	for dec.More() {
		val, err := decodeJSONValue(dec)
		if err != nil {
			return nil, err
		}
		arr = append(arr, val)
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	return arr, nil
}
