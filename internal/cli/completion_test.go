package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestNavigateJSON(t *testing.T) {
	tests := []struct {
		name string
		json string
		path string
		want interface{}
	}{
		{
			name: "empty path returns root",
			json: `{"a": 1}`,
			path: "",
			want: map[string]interface{}{"a": float64(1)},
		},
		{
			name: "single level",
			json: `{"data": [1,2,3]}`,
			path: "data",
			want: []interface{}{float64(1), float64(2), float64(3)},
		},
		{
			name: "nested path",
			json: `{"data": {"projects": [{"id": "a"}]}}`,
			path: "data.projects",
			want: []interface{}{map[string]interface{}{"id": "a"}},
		},
		{
			name: "missing key returns nil",
			json: `{"data": {"other": 1}}`,
			path: "data.projects",
			want: nil,
		},
		{
			name: "non-map intermediate returns nil",
			json: `{"data": "string"}`,
			path: "data.nested",
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var data interface{}
			if err := json.Unmarshal([]byte(tt.json), &data); err != nil {
				t.Fatalf("bad test JSON: %v", err)
			}
			got := navigateJSON(data, tt.path)
			gotJSON, _ := json.Marshal(got)
			wantJSON, _ := json.Marshal(tt.want)
			if !bytes.Equal(gotJSON, wantJSON) {
				t.Errorf("navigateJSON(_, %q) = %s, want %s", tt.path, gotJSON, wantJSON)
			}
		})
	}
}

func TestExtractArrayField(t *testing.T) {
	input := []interface{}{
		map[string]interface{}{"id": "a", "name": "A"},
		map[string]interface{}{"id": "b", "name": "B"},
		map[string]interface{}{"id": "a", "name": "A2"}, // duplicate id
	}

	got, err := extractArrayField(input, "id")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"a", "b"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestExtractArrayField_NotArray(t *testing.T) {
	_, err := extractArrayField("not an array", "id")
	if err == nil {
		t.Fatal("expected error for non-array input")
	}
}

func TestExtractMapValues(t *testing.T) {
	node := map[string]interface{}{
		"aws": []interface{}{"apps-dev-1", "apps-prod-1"},
		"ovh": []interface{}{"apps-dev-1", "apps-staging-1"},
	}

	t.Run("with selected key", func(t *testing.T) {
		cmd := &cobra.Command{}
		cmd.Flags().String("provider", "aws", "")

		got, err := extractMapValues(node, "provider", cmd)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := []string{"apps-dev-1", "apps-prod-1"}
		if len(got) != len(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("got[%d] = %q, want %q", i, got[i], want[i])
			}
		}
	})

	t.Run("without selected key merges all", func(t *testing.T) {
		cmd := &cobra.Command{}
		cmd.Flags().String("provider", "", "")

		got, err := extractMapValues(node, "provider", cmd)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		// Should have 3 unique values (apps-dev-1 deduplicated)
		sort.Strings(got)
		want := []string{"apps-dev-1", "apps-prod-1", "apps-staging-1"}
		sort.Strings(want)
		if len(got) != len(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("got[%d] = %q, want %q", i, got[i], want[i])
			}
		}
	})

	t.Run("not a map", func(t *testing.T) {
		cmd := &cobra.Command{}
		cmd.Flags().String("provider", "", "")
		_, err := extractMapValues("not a map", "provider", cmd)
		if err == nil {
			t.Fatal("expected error for non-map input")
		}
	})
}

func TestExecuteCompletion_ArrayMode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]interface{}{
			"data": map[string]interface{}{
				"projects": []interface{}{
					map[string]interface{}{"id": "proj-a", "name": "Project A"},
					map[string]interface{}{"id": "proj-b", "name": "Project B"},
					map[string]interface{}{"id": "proj-a", "name": "Project A dup"},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	directive := &CompletionDirective{
		Endpoint: "/api/v1/projects",
		Path:     "data.projects",
		Field:    "id",
		Params:   map[string]string{},
	}

	cmd := &cobra.Command{}
	got, err := ExecuteCompletion(directive, cmd, server.Listener.Addr().String(), "http", "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"proj-a", "proj-b"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestExecuteCompletion_MapMode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]interface{}{
			"data": map[string]interface{}{
				"aws": []string{"apps-dev-1", "apps-prod-1"},
				"ovh": []string{"apps-dev-1", "apps-staging-1"},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	directive := &CompletionDirective{
		Endpoint: "/api/v1/argocd/provider-clusters",
		Path:     "data",
		MapKey:   "provider",
		Params:   map[string]string{},
	}

	t.Run("filtered by provider", func(t *testing.T) {
		cmd := &cobra.Command{}
		cmd.Flags().String("provider", "aws", "")

		got, err := ExecuteCompletion(directive, cmd, server.Listener.Addr().String(), "http", "", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := []string{"apps-dev-1", "apps-prod-1"}
		if len(got) != len(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("got[%d] = %q, want %q", i, got[i], want[i])
			}
		}
	})

	t.Run("all providers", func(t *testing.T) {
		cmd := &cobra.Command{}
		cmd.Flags().String("provider", "", "")

		got, err := ExecuteCompletion(directive, cmd, server.Listener.Addr().String(), "http", "", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		sort.Strings(got)
		want := []string{"apps-dev-1", "apps-prod-1", "apps-staging-1"}
		sort.Strings(want)
		if len(got) != len(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("got[%d] = %q, want %q", i, got[i], want[i])
			}
		}
	})
}

func TestExecuteCompletion_WithParams(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify query params were forwarded
		if r.URL.Query().Get("provider") != "aws" {
			t.Errorf("expected provider=aws, got %q", r.URL.Query().Get("provider"))
		}
		if r.URL.Query().Get("cluster") != "apps-dev-1" {
			t.Errorf("expected cluster=apps-dev-1, got %q", r.URL.Query().Get("cluster"))
		}
		if r.URL.Query().Get("project_id") != "ja-testing" {
			t.Errorf("expected project_id=ja-testing, got %q", r.URL.Query().Get("project_id"))
		}
		resp := map[string]interface{}{
			"data": map[string]interface{}{
				"apps": []interface{}{
					map[string]interface{}{"name": "echo"},
					map[string]interface{}{"name": "web"},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	directive := &CompletionDirective{
		Endpoint: "/api/v1/deploy/apps",
		Path:     "data.apps",
		Field:    "name",
		Params: map[string]string{
			"provider":   "provider",
			"cluster":    "cluster",
			"project_id": "project-id",
		},
	}

	cmd := &cobra.Command{}
	cmd.Flags().String("provider", "aws", "")
	cmd.Flags().String("cluster", "apps-dev-1", "")
	cmd.Flags().String("project-id", "ja-testing", "")

	got, err := ExecuteCompletion(directive, cmd, server.Listener.Addr().String(), "http", "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"echo", "web"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestExecuteCompletion_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	directive := &CompletionDirective{
		Endpoint: "/api/v1/projects",
		Path:     "data.projects",
		Field:    "id",
	}

	cmd := &cobra.Command{}
	_, err := ExecuteCompletion(directive, cmd, server.Listener.Addr().String(), "http", "", "")
	if err == nil {
		t.Fatal("expected error for HTTP 500")
	}
}

func TestExecuteCompletion_BadPath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data": {}}`))
	}))
	defer server.Close()

	directive := &CompletionDirective{
		Endpoint: "/api/v1/projects",
		Path:     "data.nonexistent",
		Field:    "id",
	}

	cmd := &cobra.Command{}
	_, err := ExecuteCompletion(directive, cmd, server.Listener.Addr().String(), "http", "", "")
	if err == nil {
		t.Fatal("expected error for missing path")
	}
}

func TestCompletionDirectiveJSON(t *testing.T) {
	input := `{
		"type": "string",
		"description": "Cluster name",
		"completion": {
			"endpoint": "/api/v1/argocd/provider-clusters",
			"path": "data",
			"map_key": "provider",
			"params": {}
		}
	}`

	var prop Property
	if err := json.Unmarshal([]byte(input), &prop); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if prop.Completion == nil {
		t.Fatal("expected non-nil Completion")
	}
	if prop.Completion.Endpoint != "/api/v1/argocd/provider-clusters" {
		t.Errorf("endpoint = %q, want /api/v1/argocd/provider-clusters", prop.Completion.Endpoint)
	}
	if prop.Completion.Path != "data" {
		t.Errorf("path = %q, want data", prop.Completion.Path)
	}
	if prop.Completion.MapKey != "provider" {
		t.Errorf("map_key = %q, want provider", prop.Completion.MapKey)
	}
}

func TestCompletionDirectiveJSON_Nil(t *testing.T) {
	input := `{"type": "string", "description": "Test"}`

	var prop Property
	if err := json.Unmarshal([]byte(input), &prop); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if prop.Completion != nil {
		t.Error("expected nil Completion for property without completion directive")
	}
}

func TestRegisterFlag_EnvelopeCompletion(t *testing.T) {
	// Verify that envelope-level completions are used when no inline completion exists.
	// We test by building a command with envelope completions and executing __complete.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]interface{}{
			"data": map[string]interface{}{
				"aws": []string{"apps-dev-1", "apps-prod-1"},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	hostname := server.Listener.Addr().String()
	scheme := "http"

	envelopeCompletions := map[string]*CompletionDirective{
		"cluster": {
			Endpoint: "/api/v1/argocd/provider-clusters",
			Path:     "data",
			MapKey:   "provider",
			Params:   map[string]string{},
		},
	}

	// Property WITHOUT inline completion — should fall back to envelope
	prop := Property{Type: "string", Description: "Cluster name"}

	schema := APISchema{
		Title:  "test",
		Method: "GET",
		Path:   "/test",
		Parameters: &SchemaParams{
			Query: &ParamGroup{
				Properties: map[string]Property{
					"provider": {Type: "string", Enum: []string{"aws", "ovh"}, Description: "Provider"},
					"cluster":  prop,
				},
			},
		},
	}
	token := ""
	idToken := ""
	admin := false
	assumeRole := ""

	cmd := BuildCommand("test", schema, &hostname, &scheme, &token, &idToken, &admin, &assumeRole, envelopeCompletions)

	// Use cobra's completion infrastructure via a root command
	root := &cobra.Command{Use: "root"}
	root.AddCommand(cmd)

	// Simulate __complete: root test --provider aws --cluster ""
	// This triggers the completion function for --cluster
	root.SetArgs([]string{"__complete", "test", "--provider", "aws", "--cluster", ""})
	out := &bytes.Buffer{}
	root.SetOut(out)
	_ = root.Execute()

	output := out.String()
	if !strings.Contains(output, "apps-dev-1") {
		t.Errorf("expected envelope completion to return apps-dev-1, got: %s", output)
	}
}

func TestRegisterFlag_InlineOverridesEnvelope(t *testing.T) {
	// Verify that inline completion takes priority over envelope.
	inlineServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]interface{}{
			"data": map[string]interface{}{
				"items": []interface{}{
					map[string]interface{}{"id": "inline-a"},
					map[string]interface{}{"id": "inline-b"},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer inlineServer.Close()

	hostname := inlineServer.Listener.Addr().String()
	scheme := "http"

	envelopeCompletions := map[string]*CompletionDirective{
		"cluster": {
			Endpoint: "/api/v1/argocd/provider-clusters",
			Path:     "data",
			MapKey:   "provider",
			Params:   map[string]string{},
		},
	}

	// Property WITH inline completion — should use inline, not envelope
	inlineProp := Property{
		Type:        "string",
		Description: "Cluster name",
		Completion: &CompletionDirective{
			Endpoint: "/api/v1/custom-endpoint",
			Path:     "data.items",
			Field:    "id",
			Params:   map[string]string{},
		},
	}

	schema := APISchema{
		Title:  "test",
		Method: "GET",
		Path:   "/test",
		Parameters: &SchemaParams{
			Query: &ParamGroup{
				Properties: map[string]Property{
					"cluster": inlineProp,
				},
			},
		},
	}
	token := ""
	idToken := ""
	admin := false
	assumeRole := ""

	cmd := BuildCommand("test", schema, &hostname, &scheme, &token, &idToken, &admin, &assumeRole, envelopeCompletions)

	root := &cobra.Command{Use: "root"}
	root.AddCommand(cmd)
	root.SetArgs([]string{"__complete", "test", "--cluster", ""})
	out := &bytes.Buffer{}
	root.SetOut(out)
	_ = root.Execute()

	output := out.String()
	// Should get inline results (inline-a, inline-b), not envelope results
	if !strings.Contains(output, "inline-a") {
		t.Errorf("expected inline completion to return inline-a, got: %s", output)
	}
	if strings.Contains(output, "apps-dev-1") {
		t.Errorf("expected envelope completion NOT to be used when inline exists, but got apps-dev-1 in output")
	}
}

func TestRegisterFlag_NilEnvelopeCompletions(t *testing.T) {
	// Verify that nil envelope completions map doesn't panic.
	hostname := "localhost:9999"
	scheme := "http"
	prop := Property{Type: "string", Description: "Test field"}
	cmd := &cobra.Command{Use: "test"}
	paramTypes := map[string]string{}

	// Should not panic with nil envelopeCompletions
	RegisterFlag(cmd, "test_field", prop, paramTypes, &hostname, &scheme, nil)

	// Flag should be registered
	if cmd.Flags().Lookup("test-field") == nil {
		t.Fatal("expected test-field flag to be registered")
	}
}

func TestSchemaEnvelope_CompletionsDeserialization(t *testing.T) {
	input := `{
		"schema_version": "1.0.0",
		"groups": {},
		"schemas": {},
		"completions": {
			"cluster": {
				"endpoint": "/api/v1/argocd/provider-clusters",
				"path": "data",
				"map_key": "provider",
				"params": {}
			},
			"project_id": {
				"endpoint": "/api/v1/deploy/apps",
				"path": "data.apps",
				"field": "project_id",
				"params": {
					"provider": "provider",
					"cluster": "cluster"
				}
			}
		}
	}`

	var env SchemaEnvelope
	if err := json.Unmarshal([]byte(input), &env); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if len(env.Completions) != 2 {
		t.Fatalf("expected 2 completions, got %d", len(env.Completions))
	}

	cluster := env.Completions["cluster"]
	if cluster == nil {
		t.Fatal("expected cluster completion")
	}
	if cluster.Endpoint != "/api/v1/argocd/provider-clusters" {
		t.Errorf("cluster endpoint = %q, want /api/v1/argocd/provider-clusters", cluster.Endpoint)
	}
	if cluster.MapKey != "provider" {
		t.Errorf("cluster map_key = %q, want provider", cluster.MapKey)
	}

	projectID := env.Completions["project_id"]
	if projectID == nil {
		t.Fatal("expected project_id completion")
	}
	if projectID.Field != "project_id" {
		t.Errorf("project_id field = %q, want project_id", projectID.Field)
	}
	if projectID.Params["provider"] != "provider" {
		t.Errorf("project_id params[provider] = %q, want provider", projectID.Params["provider"])
	}
}
