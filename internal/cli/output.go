package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
)

// Column widths before a value is truncated in table output.
const (
	shortValueWidth = 80
	wideValueWidth  = 120
)

// SilentError is returned when the error has already been printed to stderr.
// The caller checks for this to avoid double-printing.
type SilentError struct{ Code int }

func (e *SilentError) Error() string { return fmt.Sprintf("HTTP %d", e.Code) }

// IsSilentError returns true if the error is a SilentError.
func IsSilentError(err error) bool {
	silentError := &SilentError{}
	ok := errors.As(err, &silentError)
	return ok
}

func newTable(out *os.File) table.Writer {
	t := table.NewWriter()
	t.SetOutputMirror(out)
	t.SetStyle(table.StyleRounded)
	t.Style().Options.SeparateRows = false
	t.Style().Format.Header = text.FormatUpper
	return t
}

// FormatErrorResponse parses an API error and renders it as a table to stderr.
func FormatErrorResponse(status int, body []byte) error {
	var apiErr struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &apiErr); err == nil && apiErr.Error != "" {
		t := newTable(os.Stderr)
		t.AppendRow(table.Row{"Status", status})
		t.AppendRow(table.Row{"Error", apiErr.Error})
		if apiErr.Message != "" {
			t.AppendRow(table.Row{"Message", apiErr.Message})
		}
		t.SetColumnConfigs([]table.ColumnConfig{
			{Number: 1, Colors: text.Colors{text.FgRed, text.Bold}},
		})
		t.Render()
		return &SilentError{status}
	}
	fmt.Fprintln(os.Stderr, string(body))
	return &SilentError{status}
}

func columnHeader(name string) string {
	return strings.ReplaceAll(name, "_", " ")
}

func rawValue(v interface{}) string {
	if v == nil {
		return "-"
	}
	switch val := v.(type) {
	case float64:
		if val == float64(int64(val)) {
			return strconv.FormatInt(int64(val), 10)
		}
		return fmt.Sprintf("%g", val)
	case json.Number:
		return val.String()
	case bool:
		if val {
			return "true"
		}
		return "false"
	case string:
		if val == "" {
			return "-"
		}
		return val
	default:
		return fmt.Sprintf("%v", v)
	}
}

// PrintTable formats a JSON API response as a human-readable table.
func PrintTable(respBody []byte) {
	var raw map[string]interface{}
	if err := json.Unmarshal(respBody, &raw); err != nil {
		fmt.Println(string(respBody))
		return
	}

	data, ok := raw["data"]
	if !ok {
		data = raw
	}

	switch v := data.(type) {
	case map[string]interface{}:
		printObjectTable(v)
	case []interface{}:
		printArrayTable(v)
	default:
		fmt.Println(string(respBody))
	}
}

func printObjectTable(obj map[string]interface{}) {
	var scalars []string
	var arrays []struct {
		key  string
		data []interface{}
	}
	hasComplexNesting := false

	for key, val := range obj {
		switch v := val.(type) {
		case []interface{}:
			arrays = append(arrays, struct {
				key  string
				data []interface{}
			}{key, v})
		case map[string]interface{}:
			hasComplexNesting = true
		default:
			scalars = append(scalars, key)
		}
	}

	if hasComplexNesting {
		var entries []flatEntry
		flattenForTable(obj, "", &entries)

		t := newTable(os.Stdout)
		t.AppendHeader(table.Row{"Key", "Value"})
		for _, e := range entries {
			val := e.value
			if len(val) > shortValueWidth {
				val = val[:77] + "..."
			}
			t.AppendRow(table.Row{e.path, val})
		}
		t.Render()
		return
	}

	// Filter out count-like scalars when arrays are present
	hasArrays := len(arrays) > 0
	countKeys := map[string]bool{"total": true, "count": true}

	var visibleScalars []string
	for _, key := range scalars {
		if hasArrays && countKeys[key] {
			continue
		}
		visibleScalars = append(visibleScalars, key)
	}

	if len(visibleScalars) > 0 {
		sort.Strings(visibleScalars)
		t := newTable(os.Stdout)
		for _, key := range visibleScalars {
			t.AppendRow(table.Row{strings.ToUpper(columnHeader(key)), rawValue(obj[key])})
		}
		t.SetColumnConfigs([]table.ColumnConfig{
			{Number: 1, Colors: text.Colors{text.Bold, text.FgCyan}},
		})
		t.Render()
	}

	for _, arr := range arrays {
		if len(arr.data) == 0 {
			continue
		}
		if len(visibleScalars) > 0 {
			fmt.Println()
		}
		fmt.Printf("%s (%d)\n", strings.ToUpper(columnHeader(arr.key)), len(arr.data))
		printArrayTable(arr.data)

		// If array items have nested "values" arrays (e.g., inspect manifests),
		// render each item's values as a sub-table below the summary.
		if hasNestedValues(arr.data) {
			printNestedValuesTables(arr.data)
		}
	}
}

// hasNestedValues checks if any array item contains a "values" field that is itself an array.
func hasNestedValues(items []interface{}) bool {
	for _, item := range items {
		obj, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if vals, exists := obj["values"]; exists {
			if _, isArray := vals.([]interface{}); isArray {
				return true
			}
		}
	}
	return false
}

// printNestedValuesTables renders each item's "values" array as a labeled sub-table.
// Uses "kind" and "name" fields as the section header.
func printNestedValuesTables(items []interface{}) {
	for _, item := range items {
		obj, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		vals, ok := obj["values"].([]interface{})
		if !ok || len(vals) == 0 {
			continue
		}

		// Build header: use "path" field if available, else "KIND/NAME"
		filePath := rawValue(obj["path"])
		header := filePath
		if header == "" || header == "-" {
			kind := rawValue(obj["kind"])
			name := rawValue(obj["name"])
			ns := rawValue(obj["namespace"])
			header = kind + "/" + name
			if ns != "-" && ns != "" {
				header += " (" + ns + ")"
			}
		}

		fmt.Printf("\n── %s ──\n", header)
		t := newTable(os.Stdout)

		// Check if any value has a "source" field (release files with override/default tagging)
		hasSource := false
		for _, v := range vals {
			entry, ok := v.(map[string]interface{})
			if ok {
				if _, exists := entry["source"]; exists {
					hasSource = true
					break
				}
			}
		}

		if hasSource {
			t.AppendHeader(table.Row{"Path", "Value", "Source"})
		} else {
			t.AppendHeader(table.Row{"Path", "Value"})
		}

		for _, v := range vals {
			entry, ok := v.(map[string]interface{})
			if !ok {
				continue
			}
			path := rawValue(entry["path"])
			val := rawValue(entry["value"])
			if len(val) > wideValueWidth {
				val = val[:117] + "..."
			}
			if hasSource {
				source := rawValue(entry["source"])
				t.AppendRow(table.Row{path, val, source})
			} else {
				t.AppendRow(table.Row{path, val})
			}
		}
		t.Render()
	}
}

type flatEntry struct {
	path  string
	value string
}

func flattenForTable(data interface{}, prefix string, entries *[]flatEntry) {
	switch v := data.(type) {
	case map[string]interface{}:
		for key, val := range v {
			path := key
			if prefix != "" {
				path = prefix + "." + key
			}
			flattenForTable(val, path, entries)
		}
	case []interface{}:
		for i, item := range v {
			elemPrefix := fmt.Sprintf("%s[%d]", prefix, i)
			flattenForTable(item, elemPrefix, entries)
		}
	default:
		*entries = append(*entries, flatEntry{path: prefix, value: rawValue(v)})
	}
}

func printArrayTable(items []interface{}) {
	if len(items) == 0 {
		fmt.Println("  (none)")
		return
	}

	firstObj, ok := items[0].(map[string]interface{})
	if !ok {
		for _, item := range items {
			fmt.Printf("  %v\n", item)
		}
		return
	}

	preferredOrder := []string{
		"name", "path", "release",
		"cluster", "provider", "project_id",
		"chart_name", "chart_repo", "chart_version", "values_file",
		"type", "source",
		"value", "previous", "new",
		"kind", "namespace",
		"sync_status", "health_status", "revision",
		"pr_number", "pr_url",
	}

	hideWhen := map[string]string{
		"group": "project_id",
	}

	seen := make(map[string]bool)
	var columns []string
	for _, col := range preferredOrder {
		if _, exists := firstObj[col]; exists {
			columns = append(columns, col)
			seen[col] = true
		}
	}
	for key := range firstObj {
		if !seen[key] {
			switch firstObj[key].(type) {
			case map[string]interface{}, []interface{}:
				continue
			}
			if rel, ok := hideWhen[key]; ok {
				if _, exists := firstObj[rel]; exists {
					continue
				}
			}
			columns = append(columns, key)
		}
	}

	if len(columns) == 0 {
		return
	}

	t := newTable(os.Stdout)

	header := make(table.Row, len(columns))
	for i, col := range columns {
		header[i] = columnHeader(col)
	}
	t.AppendHeader(header)

	for _, item := range items {
		obj, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		row := make(table.Row, len(columns))
		for i, col := range columns {
			row[i] = rawValue(obj[col])
		}
		t.AppendRow(row)
	}

	t.Render()
}
