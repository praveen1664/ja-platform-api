package authctx

import (
	"context"
	"testing"
)

func TestFromContext_NoUser(t *testing.T) {
	ctx := context.Background()
	user := FromContext(ctx)
	if user != nil {
		t.Errorf("FromContext() with empty context = %v, want nil", user)
	}
}

func TestWithUser_RoundTrip(t *testing.T) {
	want := &User{
		Subject: "sub123",
		Email:   "advancetechie@justadvancetechnology.io",
		Name:    "Advancetechie",
		Groups:  []string{"ja-admin"},
	}

	ctx := WithUser(context.Background(), want)
	got := FromContext(ctx)

	if got == nil {
		t.Fatal("FromContext() returned nil after WithUser()")
	}
	if got.Subject != want.Subject {
		t.Errorf("Subject = %q, want %q", got.Subject, want.Subject)
	}
	if got.Email != want.Email {
		t.Errorf("Email = %q, want %q", got.Email, want.Email)
	}
	if got.Name != want.Name {
		t.Errorf("Name = %q, want %q", got.Name, want.Name)
	}
	if len(got.Groups) != len(want.Groups) || got.Groups[0] != want.Groups[0] {
		t.Errorf("Groups = %v, want %v", got.Groups, want.Groups)
	}
}

func TestFromContext_WrongType(t *testing.T) {
	// Ensure type safety — a raw string at the same key doesn't panic
	ctx := context.WithValue(context.Background(), userKey, "not-a-user")
	user := FromContext(ctx)
	if user != nil {
		t.Errorf("FromContext() with wrong type = %v, want nil", user)
	}
}
