package rbac

import "testing"

func TestAdminCap_Apply(t *testing.T) {
	tests := []struct {
		name string
		cap  AdminCap
		tier AdminTier
		want AdminTier
	}{
		// The zero value must be uncapped so ordinary interactive user
		// credentials (JWT) are completely unaffected by this feature.
		{"zero value is uncapped, full stays full", AdminCap{}, AdminTierFull, AdminTierFull},
		{"zero value is uncapped, read stays read", AdminCap{}, AdminTierRead, AdminTierRead},
		{"explicit uncapped, full stays full", Uncapped(), AdminTierFull, AdminTierFull},

		// A cap only ever lowers the tier — never raises it.
		{"cap read clamps full to read", CapAt(AdminTierRead), AdminTierFull, AdminTierRead},
		{"cap read leaves read", CapAt(AdminTierRead), AdminTierRead, AdminTierRead},
		{"cap read does not raise none", CapAt(AdminTierRead), AdminTierNone, AdminTierNone},
		{"cap none clamps full to none", CapAt(AdminTierNone), AdminTierFull, AdminTierNone},
		{"cap none clamps read to none", CapAt(AdminTierNone), AdminTierRead, AdminTierNone},
		{"cap full leaves full", CapAt(AdminTierFull), AdminTierFull, AdminTierFull},
		{"cap full does not raise read", CapAt(AdminTierFull), AdminTierRead, AdminTierRead},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cap.Apply(tt.tier); got != tt.want {
				t.Errorf("Apply(%v) = %v, want %v", tt.tier, got, tt.want)
			}
		})
	}
}

func TestAdminCap_Stricter(t *testing.T) {
	tests := []struct {
		name string
		a    AdminCap
		b    AdminCap
		want AdminCap
	}{
		{"uncapped loses to any cap", Uncapped(), CapAt(AdminTierFull), CapAt(AdminTierFull)},
		{"any cap beats uncapped", CapAt(AdminTierRead), Uncapped(), CapAt(AdminTierRead)},
		{"both uncapped stays uncapped", Uncapped(), Uncapped(), Uncapped()},
		{"lower tier wins", CapAt(AdminTierFull), CapAt(AdminTierRead), CapAt(AdminTierRead)},
		{"none beats read", CapAt(AdminTierRead), CapAt(AdminTierNone), CapAt(AdminTierNone)},
		{"equal caps unchanged", CapAt(AdminTierRead), CapAt(AdminTierRead), CapAt(AdminTierRead)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.a.Stricter(tt.b); got != tt.want {
				t.Errorf("Stricter() = %+v, want %+v", got, tt.want)
			}
			// Must be commutative: resolving duplicate policies cannot depend on
			// which one is visited first.
			if got := tt.b.Stricter(tt.a); got != tt.want {
				t.Errorf("Stricter() reversed = %+v, want %+v (not commutative)", got, tt.want)
			}
		})
	}
}

func TestParseAdminTier(t *testing.T) {
	tests := []struct {
		in      string
		want    AdminTier
		wantErr bool
	}{
		{"none", AdminTierNone, false},
		{"read", AdminTierRead, false},
		{"full", AdminTierFull, false},
		{"", AdminTierNone, true},
		{"admin", AdminTierNone, true},
		{"READ", AdminTierNone, true}, // case-sensitive: match AdminTier.String() exactly
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ParseAdminTier(tt.in)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseAdminTier(%q) expected error, got nil", tt.in)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseAdminTier(%q) unexpected error: %v", tt.in, err)
			}
			if got != tt.want {
				t.Errorf("ParseAdminTier(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

// ParseAdminTier must round-trip AdminTier.String() so the secret-store
// representation and the API surface never drift apart.
func TestParseAdminTier_RoundTripsString(t *testing.T) {
	for _, tier := range []AdminTier{AdminTierNone, AdminTierRead, AdminTierFull} {
		got, err := ParseAdminTier(tier.String())
		if err != nil {
			t.Fatalf("ParseAdminTier(%q) error: %v", tier.String(), err)
		}
		if got != tier {
			t.Errorf("round trip of %v = %v", tier, got)
		}
	}
}
