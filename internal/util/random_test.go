package util

import (
	"regexp"
	"testing"
)

func TestGenerateRandomID(t *testing.T) {
	t.Run("returns 5 character string", func(t *testing.T) {
		id := GenerateRandomID()
		if len(id) != 5 {
			t.Errorf("expected length 5, got %d", len(id))
		}
	})

	t.Run("contains only lowercase alphanumeric characters", func(t *testing.T) {
		id := GenerateRandomID()
		matched, _ := regexp.MatchString("^[a-z0-9]+$", id)
		if !matched {
			t.Errorf("expected lowercase alphanumeric, got %s", id)
		}
	})

	t.Run("generates different IDs on subsequent calls", func(t *testing.T) {
		ids := make(map[string]bool)
		for range 100 {
			id := GenerateRandomID()
			if ids[id] {
				// Note: This could theoretically fail due to collision, but is extremely unlikely
				t.Logf("Warning: duplicate ID generated: %s (may be coincidence)", id)
			}
			ids[id] = true
		}
		// Should have at least 90 unique IDs out of 100
		if len(ids) < 90 {
			t.Errorf("expected mostly unique IDs, got only %d unique out of 100", len(ids))
		}
	})
}
