package commit

import "testing"

func TestMessage(t *testing.T) {
	tests := []struct {
		name        string
		typ         string
		scope       string
		description string
		want        string
	}{
		{
			name:        "feat with scope",
			typ:         "feat",
			scope:       "myapp",
			description: "create app deployment",
			want:        "feat(myapp): create app deployment",
		},
		{
			name:        "chore with scope",
			typ:         "chore",
			scope:       "platform",
			description: "update configuration",
			want:        "chore(platform): update configuration",
		},
		{
			name:        "chore without scope",
			typ:         "chore",
			scope:       "",
			description: "update config",
			want:        "chore: update config",
		},
		{
			name:        "fix with scope",
			typ:         "fix",
			scope:       "auth",
			description: "resolve token expiry",
			want:        "fix(auth): resolve token expiry",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Message(tt.typ, tt.scope, tt.description)
			if got != tt.want {
				t.Errorf("Message(%q, %q, %q) = %q, want %q",
					tt.typ, tt.scope, tt.description, got, tt.want)
			}
		})
	}
}
