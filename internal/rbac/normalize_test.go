package rbac

import "testing"

func TestNormalizeProjectID(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"ja-platform", "ja_platform"},
		{"alpha-lima", "alpha_lima"},
		{"ja_platform", "ja_platform"},
		{"standalone", "standalone"},
		{"advancetechie2-surge-v2", "advancetechie2_surge_v2"},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			if got := NormalizeProjectID(tt.input); got != tt.want {
				t.Errorf("NormalizeProjectID(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
