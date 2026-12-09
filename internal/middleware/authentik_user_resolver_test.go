package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAuthentikUserResolver_Resolve(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify auth header
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("unexpected auth header: %s", r.Header.Get("Authorization"))
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		// Verify request path and query
		if r.URL.Path != "/api/v3/core/users/" {
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}

		email := r.URL.Query().Get("email")
		if email == "unknown@test.com" {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"results": []interface{}{}})
			return
		}

		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"results": []interface{}{
				map[string]interface{}{
					"pk":       1,
					"username": "testuser",
					"name":     "Test User",
					"email":    email,
					"groups_obj": []interface{}{
						map[string]interface{}{"pk": "g1", "name": "role_ja_devops"},
						map[string]interface{}{"pk": "g2", "name": "role_ja_developer"},
						map[string]interface{}{"pk": "g3", "name": "everyone"},
					},
				},
			},
		})
	}))
	defer server.Close()

	resolver := NewAuthentikUserResolver(server.URL, "test-token", 5*time.Minute)

	t.Run("resolves user with role_ groups only", func(t *testing.T) {
		info, err := resolver.Resolve("user@test.com")
		if err != nil {
			t.Fatalf("Resolve() error = %v", err)
		}
		if info.Email != "user@test.com" {
			t.Errorf("Email = %q, want %q", info.Email, "user@test.com")
		}
		if info.Name != "Test User" {
			t.Errorf("Name = %q, want %q", info.Name, "Test User")
		}
		if len(info.Groups) != 2 {
			t.Fatalf("Groups = %v, want 2 role_ groups", info.Groups)
		}
		// "everyone" should be excluded (no role_ prefix)
		for _, g := range info.Groups {
			if g == "everyone" {
				t.Errorf("non-role group %q should be excluded", g)
			}
		}
	})

	t.Run("user not found", func(t *testing.T) {
		_, err := resolver.Resolve("unknown@test.com")
		if err == nil {
			t.Fatal("expected error for unknown user")
		}
	})

	t.Run("caches results", func(t *testing.T) {
		callCount := 0
		cacheServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			callCount++
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"results": []interface{}{
					map[string]interface{}{
						"pk": 1, "username": "cached", "name": "Cached User",
						"email": "cached@test.com", "groups_obj": []interface{}{},
					},
				},
			})
		}))
		defer cacheServer.Close()

		cacheResolver := NewAuthentikUserResolver(cacheServer.URL, "test-token", 5*time.Minute)

		_, err := cacheResolver.Resolve("cached@test.com")
		if err != nil {
			t.Fatalf("first Resolve() error = %v", err)
		}
		_, err = cacheResolver.Resolve("cached@test.com")
		if err != nil {
			t.Fatalf("second Resolve() error = %v", err)
		}

		if callCount != 1 {
			t.Errorf("API called %d times, want 1 (cached)", callCount)
		}
	})
}
