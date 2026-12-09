package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"syscall"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/justadvancetechnology/ja-platform-api/internal/auth"
)

const minimalSpecJSON = `{"openapi":"3.0.3","info":{"title":"T","version":"1"},"paths":{}}`

func noopSleep(time.Duration) {}

func TestIsRetryableConnError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"econnrefused", syscall.ECONNREFUSED, true},
		{"wrapped econnrefused", fmt.Errorf("dial: %w", syscall.ECONNREFUSED), true},
		{"econnreset", syscall.ECONNRESET, true},
		{"conn refused string", errors.New("connect: connection refused"), true},
		{"dial tcp string", errors.New("dial tcp 172.18.0.6:8080: connect: connection refused"), true},
		{"no such host", errors.New("dial tcp: lookup api: no such host"), true},
		{"i/o timeout", errors.New("read tcp: i/o timeout"), true},
		{"http 401", errors.New("HTTP 401 fetching http://api:8080/openapi.yaml"), false},
		{"http 500", errors.New("HTTP 500 fetching http://api:8080/openapi.yaml"), false},
		{"parse error", errors.New("invalid components: bad schema"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isRetryableConnError(tc.err); got != tc.want {
				t.Errorf("isRetryableConnError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestLoadSpecWithRetrySucceedsAfterTransientErrors(t *testing.T) {
	calls := 0
	load := func() (*openapi3.T, error) {
		calls++
		if calls < 3 {
			return nil, syscall.ECONNREFUSED
		}
		return &openapi3.T{}, nil
	}

	doc, err := loadSpecWithRetry(load, 5, time.Millisecond, time.Millisecond, noopSleep)
	if err != nil {
		t.Fatalf("loadSpecWithRetry() error = %v, want nil", err)
	}
	if doc == nil {
		t.Fatal("loadSpecWithRetry() doc = nil, want non-nil")
	}
	if calls != 3 {
		t.Errorf("load called %d times, want 3", calls)
	}
}

func TestLoadSpecWithRetryFailsFastOnNonConnError(t *testing.T) {
	calls := 0
	load := func() (*openapi3.T, error) {
		calls++
		return nil, errors.New("HTTP 401 fetching spec")
	}

	_, err := loadSpecWithRetry(load, 5, time.Millisecond, time.Millisecond, noopSleep)
	if err == nil {
		t.Fatal("loadSpecWithRetry() error = nil, want error")
	}
	if calls != 1 {
		t.Errorf("load called %d times, want 1 (no retry on non-conn error)", calls)
	}
}

func TestLoadSpecWithRetryGivesUpAfterAttempts(t *testing.T) {
	calls := 0
	load := func() (*openapi3.T, error) {
		calls++
		return nil, syscall.ECONNREFUSED
	}

	_, err := loadSpecWithRetry(load, 3, time.Millisecond, time.Millisecond, noopSleep)
	if err == nil {
		t.Fatal("loadSpecWithRetry() error = nil, want error after exhausting attempts")
	}
	if !errors.Is(err, syscall.ECONNREFUSED) {
		t.Errorf("loadSpecWithRetry() error = %v, want it to wrap ECONNREFUSED", err)
	}
	if calls != 3 {
		t.Errorf("load called %d times, want 3", calls)
	}
}

func TestLoadSpecWithBrowserLogin_NoCachedTokens_UsesLogin(t *testing.T) {
	useTemporaryHome(t)

	origLogin := loginFunc
	var loginCalled bool
	loginFunc = func(string) (*tokenConfig, error) {
		loginCalled = true
		return &tokenConfig{AccessToken: "login-at", IDToken: "login-it"}, nil
	}
	t.Cleanup(func() { loginFunc = origLogin })

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer login-at" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(minimalSpecJSON))
	}))
	defer ts.Close()

	doc, err := loadSpecWithBrowserLogin(ts.URL+"/openapi.yaml", "http://unused")
	if err != nil {
		t.Fatalf("loadSpecWithBrowserLogin: %v", err)
	}
	if doc == nil {
		t.Fatal("expected a doc, got nil")
	}
	if !loginCalled {
		t.Error("expected loginFunc to be called when no tokens are cached")
	}
}

func TestLoadSpecWithBrowserLogin_RefreshSucceeds_SkipsLogin(t *testing.T) {
	useTemporaryHome(t)

	if err := auth.SaveTokenConfig(&auth.TokenConfig{
		AccessToken:  "expired-at",
		IDToken:      "expired-it",
		RefreshToken: "valid-rt",
	}); err != nil {
		t.Fatalf("seed token config: %v", err)
	}

	origRefresh := refreshFunc
	var refreshCalled bool
	refreshFunc = func(_, refreshToken string) (*tokenConfig, error) {
		refreshCalled = true
		if refreshToken != "valid-rt" {
			t.Errorf("refreshToken = %q, want valid-rt", refreshToken)
		}
		return &tokenConfig{AccessToken: "refreshed-at", IDToken: "refreshed-it", RefreshToken: "refreshed-rt"}, nil
	}
	t.Cleanup(func() { refreshFunc = origRefresh })

	origLogin := loginFunc
	loginFunc = func(string) (*tokenConfig, error) {
		t.Error("loginFunc should not be called when refresh succeeds")
		return nil, errors.New("unexpected login call")
	}
	t.Cleanup(func() { loginFunc = origLogin })

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer refreshed-at" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(minimalSpecJSON))
	}))
	defer ts.Close()

	doc, err := loadSpecWithBrowserLogin(ts.URL+"/openapi.yaml", "http://unused")
	if err != nil {
		t.Fatalf("loadSpecWithBrowserLogin: %v", err)
	}
	if doc == nil {
		t.Fatal("expected a doc, got nil")
	}
	if !refreshCalled {
		t.Error("expected refreshFunc to be called")
	}
}

func TestLoadSpecWithBrowserLogin_RefreshFails_FallsBackToLogin(t *testing.T) {
	useTemporaryHome(t)

	if err := auth.SaveTokenConfig(&auth.TokenConfig{
		AccessToken:  "expired-at",
		IDToken:      "expired-it",
		RefreshToken: "dead-rt",
	}); err != nil {
		t.Fatalf("seed token config: %v", err)
	}

	origRefresh := refreshFunc
	refreshFunc = func(string, string) (*tokenConfig, error) {
		return nil, errors.New("refresh token rejected by provider")
	}
	t.Cleanup(func() { refreshFunc = origRefresh })

	origLogin := loginFunc
	var loginCalled bool
	loginFunc = func(string) (*tokenConfig, error) {
		loginCalled = true
		return &tokenConfig{AccessToken: "full-login-at", IDToken: "full-login-it"}, nil
	}
	t.Cleanup(func() { loginFunc = origLogin })

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer full-login-at" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(minimalSpecJSON))
	}))
	defer ts.Close()

	doc, err := loadSpecWithBrowserLogin(ts.URL+"/openapi.yaml", "http://unused")
	if err != nil {
		t.Fatalf("loadSpecWithBrowserLogin: %v", err)
	}
	if doc == nil {
		t.Fatal("expected a doc, got nil")
	}
	if !loginCalled {
		t.Error("expected loginFunc to be called as fallback")
	}
}

func TestLoadSpecWithRetryCapsBackoff(t *testing.T) {
	var slept []time.Duration
	sleep := func(d time.Duration) { slept = append(slept, d) }
	load := func() (*openapi3.T, error) { return nil, syscall.ECONNREFUSED }

	_, _ = loadSpecWithRetry(load, 5, 1*time.Second, 4*time.Second, sleep)

	want := []time.Duration{1 * time.Second, 2 * time.Second, 4 * time.Second, 4 * time.Second}
	if len(slept) != len(want) {
		t.Fatalf("slept %d times, want %d (%v)", len(slept), len(want), slept)
	}
	for i := range want {
		if slept[i] != want[i] {
			t.Errorf("backoff[%d] = %s, want %s", i, slept[i], want[i])
		}
	}
}
