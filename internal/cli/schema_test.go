package cli

import "testing"

func TestParseVersion(t *testing.T) {
	tests := []struct {
		input   string
		major   int
		minor   int
		patch   int
		wantErr bool
	}{
		{"1.0.0", 1, 0, 0, false},
		{"2.3.1", 2, 3, 1, false},
		{"0.0.0", 0, 0, 0, false},
		{"", 0, 0, 0, true},
		{"1.0", 0, 0, 0, true},
		{"abc", 0, 0, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			major, minor, patch, err := ParseVersion(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseVersion(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if major != tt.major || minor != tt.minor || patch != tt.patch {
				t.Errorf("ParseVersion(%q) = (%d,%d,%d), want (%d,%d,%d)",
					tt.input, major, minor, patch, tt.major, tt.minor, tt.patch)
			}
		})
	}
}

func TestCheckSchemaVersion(t *testing.T) {
	tests := []struct {
		name     string
		remote   string
		local    string
		wantErr  bool
		wantWarn bool
	}{
		{"equal", "1.0.0", "1.0.0", false, false},
		{"remote older", "0.9.0", "1.0.0", false, false},
		{"remote minor newer", "1.1.0", "1.0.0", false, true},
		{"remote patch newer", "1.0.1", "1.0.0", false, false},
		{"remote major newer", "2.0.0", "1.0.0", true, false},
		{"empty remote", "", "1.0.0", true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err, warned := CheckSchemaVersion(tt.remote, tt.local)
			if (err != nil) != tt.wantErr {
				t.Errorf("CheckSchemaVersion(%q, %q) error = %v, wantErr %v",
					tt.remote, tt.local, err, tt.wantErr)
			}
			if warned != tt.wantWarn {
				t.Errorf("CheckSchemaVersion(%q, %q) warned = %v, wantWarn %v",
					tt.remote, tt.local, warned, tt.wantWarn)
			}
		})
	}
}
