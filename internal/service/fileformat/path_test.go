package fileformat

import (
	"strings"
	"testing"
)

func TestParseSetFlag(t *testing.T) {
	tests := []struct {
		input      string
		wantPath   string
		wantValue  string
		wantAppend bool
		wantErr    bool
	}{
		{"image.tag=v1.2.3", "image.tag", "v1.2.3", false, false},
		{"replicaCount=3", "replicaCount", "3", false, false},
		{"key=", "key", "", false, false},
		{"env.OPTS=-Xmx512m,-Xms256m", "env.OPTS", "-Xmx512m,-Xms256m", false, false},
		{"key=val=ue", "key", "val=ue", false, false},
		{"noequals", "", "", false, true},
		{"key = value", "key", " value", false, false}, // trims path, preserves value
		// += append operations
		{`items += {"name": "new"}`, "items", `{"name": "new"}`, true, false},
		{"items+=value", "items", "value", true, false},
		{"tags += new-tag", "tags", "new-tag", true, false},
		{"+= orphan", "", "", false, true}, // empty path
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := ParseSetFlag(tt.input)
			if (result.Err != nil) != tt.wantErr {
				t.Errorf("ParseSetFlag(%q) error = %v, wantErr %v", tt.input, result.Err, tt.wantErr)
				return
			}
			if result.Path != tt.wantPath {
				t.Errorf("path = %q, want %q", result.Path, tt.wantPath)
			}
			if result.Value != tt.wantValue {
				t.Errorf("value = %q, want %q", result.Value, tt.wantValue)
			}
			if result.Append != tt.wantAppend {
				t.Errorf("append = %v, want %v", result.Append, tt.wantAppend)
			}
		})
	}
}

func TestParseSetPath(t *testing.T) {
	tests := []struct {
		path     string
		wantLen  int
		wantErr  bool
		checkSeg func([]PathSegment) string
	}{
		{
			path: "image.tag", wantLen: 2,
			checkSeg: func(s []PathSegment) string {
				if s[0].Key != "image" || s[1].Key != "tag" {
					return "expected image.tag"
				}
				return ""
			},
		},
		{
			path: "extraFlags[0]", wantLen: 2,
			checkSeg: func(s []PathSegment) string {
				if s[0].Key != "extraFlags" || !s[1].IsIndex || s[1].Index != 0 {
					return "expected extraFlags[0]"
				}
				return ""
			},
		},
		{
			path: `annotations.nginx\.ingress\.io/size`, wantLen: 2,
			checkSeg: func(s []PathSegment) string {
				if s[0].Key != "annotations" || s[1].Key != "nginx.ingress.io/size" {
					return "expected escaped dots to be literal"
				}
				return ""
			},
		},
		{path: "", wantErr: true},
		{path: "a..b", wantErr: true},
		{path: "a[99999]", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			segs, err := ParseSetPath(tt.path)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseSetPath(%q) error = %v, wantErr %v", tt.path, err, tt.wantErr)
				return
			}
			if tt.wantErr {
				return
			}
			if len(segs) != tt.wantLen {
				t.Errorf("got %d segments, want %d", len(segs), tt.wantLen)
				return
			}
			if tt.checkSeg != nil {
				if msg := tt.checkSeg(segs); msg != "" {
					t.Error(msg)
				}
			}
		})
	}
}

func TestParseSetPath_DocSelector(t *testing.T) {
	segs, err := ParseSetPath("doc(0).metadata.name")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(segs) != 3 {
		t.Fatalf("got %d segments, want 3", len(segs))
	}
	if !segs[0].IsDocSelector || segs[0].DocIndex != 0 {
		t.Errorf("seg[0] = %+v, want IsDocSelector=true, DocIndex=0", segs[0])
	}
	if segs[1].Key != "metadata" {
		t.Errorf("seg[1].Key = %q, want metadata", segs[1].Key)
	}
	if segs[2].Key != "name" {
		t.Errorf("seg[2].Key = %q, want name", segs[2].Key)
	}

	segs2, err := ParseSetPath("doc(1).spec.replicas")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(segs2) == 0 {
		t.Fatal("expected segments, got none")
	}
	if !segs2[0].IsDocSelector || segs2[0].DocIndex != 1 {
		t.Errorf("seg[0] = %+v, want IsDocSelector=true, DocIndex=1", segs2[0])
	}
}

func TestCoerceValue(t *testing.T) {
	tests := []struct {
		input string
		want  interface{}
	}{
		{"3", int(3)},
		{"-1", int(-1)},
		{"0", int(0)},
		{"0.5", float64(0.5)},
		{"3.14", float64(3.14)},
		{"true", true},
		{"false", false},
		{"null", nil},
		{`"3"`, "3"},
		{"v1.2.3", "v1.2.3"},
		{"hello", "hello"},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := CoerceValue(tt.input)
			if got != tt.want {
				t.Errorf("CoerceValue(%q) = %v (%T), want %v (%T)", tt.input, got, got, tt.want, tt.want)
			}
		})
	}
}

func TestCoerceValue_JSON(t *testing.T) {
	tests := []struct {
		name  string
		input string
		check func(interface{}) bool
	}{
		{
			name:  "empty object",
			input: "{}",
			check: func(v interface{}) bool {
				om, ok := v.(*OrderedMap)
				return ok && len(om.Pairs) == 0
			},
		},
		{
			name:  "empty array",
			input: "[]",
			check: func(v interface{}) bool {
				a, ok := v.([]interface{})
				return ok && len(a) == 0
			},
		},
		{
			name:  "object with fields",
			input: `{"name":"test"}`,
			check: func(v interface{}) bool {
				om, ok := v.(*OrderedMap)
				return ok && len(om.Pairs) == 1 && om.Pairs[0].Key == "name" && om.Pairs[0].Value == "test"
			},
		},
		{
			name:  "invalid JSON braces treated as string",
			input: "{not json}",
			check: func(v interface{}) bool {
				return v == "{not json}"
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CoerceValue(tt.input)
			if !tt.check(got) {
				t.Errorf("CoerceValue(%q) = %v (%T), unexpected", tt.input, got, got)
			}
		})
	}
}

func TestValidateSetValue(t *testing.T) {
	tests := []struct {
		input   string
		wantErr bool
	}{
		{"normal value", false},
		{"{{ .Values.secret }}", true},
		{"has\x00null", true},
		{strings.Repeat("x", MaxValueLength+1), true},
		{"", false},
		{"v1.2.3", false},
		{"some {{ partial", false}, // only {{ without }} is fine
		{"some }} partial", false}, // only }} without {{ is fine
	}

	for _, tt := range tests {
		name := tt.input
		if len(name) > 30 {
			name = name[:30] + "..."
		}
		t.Run(name, func(t *testing.T) {
			err := ValidateSetValue(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateSetValue(%q) error = %v, wantErr %v", name, err, tt.wantErr)
			}
		})
	}
}

func TestValidateSetPath(t *testing.T) {
	tests := []struct {
		input   string
		wantErr bool
	}{
		{"image.tag", false},
		{strings.Repeat("a.", 300) + "b", true},
		{"short", false},
	}

	for _, tt := range tests {
		name := tt.input
		if len(name) > 30 {
			name = name[:30] + "..."
		}
		t.Run(name, func(t *testing.T) {
			err := ValidateSetPath(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateSetPath() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestParseTypeHint(t *testing.T) {
	tests := []struct {
		input      string
		wantPath   string
		wantVal    string
		wantHint   string
		wantAppend bool
		wantErr    bool
	}{
		{"image.tag:string=3", "image.tag", "3", "string", false, false},
		{"count:int=42", "count", "42", "int", false, false},
		{"updated_at:datetime=2024-01-15T10:30:00Z", "updated_at", "2024-01-15T10:30:00Z", "datetime", false, false},
		{"enabled:bool=true", "enabled", "true", "bool", false, false},
		{"ratio:float=3.14", "ratio", "3.14", "float", false, false},
		{"key=value", "key", "value", "", false, false},
		{"nested.key=value", "nested.key", "value", "", false, false},
		{"noequals", "", "", "", false, true},
		{"url=http://example.com", "url", "http://example.com", "", false, false},
		{"key:unknown=val", "key:unknown", "val", "", false, false},
		// += append (no type hint)
		{`items += {"name": "new"}`, "items", `{"name": "new"}`, "", true, false},
		{"tags+=value", "tags", "value", "", true, false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			path, val, hint, isAppend, err := ParseTypeHint(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseTypeHint(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
				return
			}
			if tt.wantErr {
				return
			}
			if path != tt.wantPath {
				t.Errorf("path = %q, want %q", path, tt.wantPath)
			}
			if val != tt.wantVal {
				t.Errorf("value = %q, want %q", val, tt.wantVal)
			}
			if hint != tt.wantHint {
				t.Errorf("hint = %q, want %q", hint, tt.wantHint)
			}
			if isAppend != tt.wantAppend {
				t.Errorf("append = %v, want %v", isAppend, tt.wantAppend)
			}
		})
	}
}

func TestBuildSetOperations_Append(t *testing.T) {
	ops, err := BuildSetOperations([]string{
		`items += {"name": "new-repo"}`,
		"key=value",
		"tags += simple-string",
	})
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(ops) != 3 {
		t.Fatalf("got %d ops, want 3", len(ops))
	}

	// First: append with JSON object
	if ops[0].Kind != OpAppend {
		t.Error("ops[0] should be append")
	}
	obj, ok := ops[0].Value.(*OrderedMap)
	if !ok {
		t.Fatalf("ops[0].Value = %T, want *OrderedMap", ops[0].Value)
	}
	if len(obj.Pairs) != 1 || obj.Pairs[0].Key != "name" || obj.Pairs[0].Value != "new-repo" {
		t.Errorf("ops[0].Value = %+v, want name=new-repo", obj.Pairs)
	}

	// Second: regular set
	if ops[1].Kind != OpSet {
		t.Error("ops[1] should be set")
	}

	// Third: append with bare string (JSON fallback)
	if ops[2].Kind != OpAppend {
		t.Error("ops[2] should be append")
	}
	if ops[2].Value != "simple-string" {
		t.Errorf("ops[2].Value = %v, want simple-string", ops[2].Value)
	}
}

func TestBuildSetOperations_AppendInvalidJSON(t *testing.T) {
	// Single-quoted Python-style dict should error, not silently become a string
	_, err := BuildSetOperations([]string{
		`items += {'name': 'value'}`,
	})
	if err == nil {
		t.Fatal("expected error for invalid JSON object in append")
	}
	if !strings.Contains(err.Error(), "invalid JSON") {
		t.Errorf("error = %v, want containing 'invalid JSON'", err)
	}
}

func TestUnmarshalJSONOrdered_PreservesKeyOrder(t *testing.T) {
	input := []byte(`{"name": "test", "custom_teams": [{"access": "admin", "name": "team1"}], "description": "desc"}`)
	result, err := unmarshalJSONOrdered(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	om, ok := result.(*OrderedMap)
	if !ok {
		t.Fatalf("expected *OrderedMap, got %T", result)
	}
	if len(om.Pairs) != 3 {
		t.Fatalf("expected 3 pairs, got %d", len(om.Pairs))
	}
	wantKeys := []string{"name", "custom_teams", "description"}
	for i, want := range wantKeys {
		if om.Pairs[i].Key != want {
			t.Errorf("key[%d] = %q, want %q", i, om.Pairs[i].Key, want)
		}
	}
	// Nested object should also be OrderedMap
	arr, ok := om.Pairs[1].Value.([]interface{})
	if !ok || len(arr) != 1 {
		t.Fatalf("expected array with 1 element for custom_teams")
	}
	nested, ok := arr[0].(*OrderedMap)
	if !ok {
		t.Fatalf("expected nested *OrderedMap, got %T", arr[0])
	}
	if nested.Pairs[0].Key != "access" || nested.Pairs[1].Key != "name" {
		t.Errorf("nested keys = [%q, %q], want [access, name]", nested.Pairs[0].Key, nested.Pairs[1].Key)
	}
}

func TestUnmarshalJSONOrdered_RejectsTrailingContent(t *testing.T) {
	_, err := unmarshalJSONOrdered([]byte(`{"a":1}garbage`))
	if err == nil {
		t.Error("expected error for trailing content, got nil")
	}
}
