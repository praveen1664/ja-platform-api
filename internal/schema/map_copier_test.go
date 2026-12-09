package schema

import (
	"testing"
)

func TestDeepCopyMap_Nil(t *testing.T) {
	result := DeepCopyMap(nil)
	if result != nil {
		t.Errorf("DeepCopyMap(nil) = %v, want nil", result)
	}
}

func TestDeepCopyMap_Empty(t *testing.T) {
	src := make(map[string]interface{})
	dst := DeepCopyMap(src)

	if dst == nil {
		t.Fatal("DeepCopyMap returned nil for empty map")
	}

	if len(dst) != 0 {
		t.Errorf("DeepCopyMap length = %d, want 0", len(dst))
	}
}

func TestDeepCopyMap_Primitives(t *testing.T) {
	src := map[string]interface{}{
		"string": "hello",
		"int":    42,
		"float":  3.14,
		"bool":   true,
		"nil":    nil,
	}

	dst := DeepCopyMap(src)

	// Verify all values match
	for key, expectedVal := range src {
		if dst[key] != expectedVal {
			t.Errorf("dst[%s] = %v, want %v", key, dst[key], expectedVal)
		}
	}

	// Verify modification doesn't affect original
	dst["string"] = "modified"
	if src["string"] == "modified" {
		t.Error("Modifying copy affected original")
	}
}

func TestDeepCopyMap_NestedMap(t *testing.T) {
	src := map[string]interface{}{
		"outer": map[string]interface{}{
			"inner": map[string]interface{}{
				"value": "deep",
			},
		},
	}

	dst := DeepCopyMap(src)

	// Verify structure is copied
	outer, ok := dst["outer"].(map[string]interface{})
	if !ok {
		t.Fatal("outer is not a map")
	}

	inner, ok := outer["inner"].(map[string]interface{})
	if !ok {
		t.Fatal("inner is not a map")
	}

	if inner["value"] != "deep" {
		t.Errorf("inner value = %v, want 'deep'", inner["value"])
	}

	// Verify independence
	inner["value"] = "modified"
	originalInner := src["outer"].(map[string]interface{})["inner"].(map[string]interface{})
	if originalInner["value"] == "modified" {
		t.Error("Modifying copy affected original")
	}
}

func TestDeepCopyMap_Slices(t *testing.T) {
	src := map[string]interface{}{
		"strings": []interface{}{"a", "b", "c"},
		"numbers": []interface{}{1, 2, 3},
		"mixed":   []interface{}{"str", 42, true},
	}

	dst := DeepCopyMap(src)

	// Verify slices are copied
	strings := dst["strings"].([]interface{})
	if len(strings) != 3 {
		t.Errorf("strings length = %d, want 3", len(strings))
	}

	if strings[0] != "a" {
		t.Errorf("strings[0] = %v, want 'a'", strings[0])
	}

	// Verify independence
	strings[0] = "modified"
	originalStrings := src["strings"].([]interface{})
	if originalStrings[0] == "modified" {
		t.Error("Modifying copy affected original")
	}
}

func TestDeepCopyMap_ComplexStructure(t *testing.T) {
	src := map[string]interface{}{
		"roles": map[string]interface{}{
			"admin": map[string]interface{}{
				"aws": map[string]interface{}{
					"organization_units": []interface{}{
						map[string]interface{}{
							"name":           "prod-ou",
							"permission_set": "AdministratorAccess",
						},
					},
				},
			},
			"developer": map[string]interface{}{
				"aws": map[string]interface{}{
					"organization_units": []interface{}{
						map[string]interface{}{
							"name":           "dev-ou",
							"permission_set": "PowerUserAccess",
						},
					},
				},
			},
		},
		"infisical": map[string]interface{}{
			"name": "My Project",
			"slug": "my-project",
		},
	}

	dst := DeepCopyMap(src)

	// Verify deep structure
	roles := dst["roles"].(map[string]interface{})
	admin := roles["admin"].(map[string]interface{})
	aws := admin["aws"].(map[string]interface{})
	units := aws["organization_units"].([]interface{})
	unit := units[0].(map[string]interface{})

	if unit["name"] != "prod-ou" {
		t.Errorf("admin ou name = %v, want 'prod-ou'", unit["name"])
	}

	// Verify independence at multiple levels
	unit["name"] = "modified"

	originalUnit := src["roles"].(map[string]interface{})["admin"].(map[string]interface{})["aws"].(map[string]interface{})["organization_units"].([]interface{})[0].(map[string]interface{})
	if originalUnit["name"] == "modified" {
		t.Error("Modifying nested copy affected original")
	}

	// Verify infisical section
	infisical := dst["infisical"].(map[string]interface{})
	if infisical["name"] != "My Project" {
		t.Errorf("infisical name = %v, want 'My Project'", infisical["name"])
	}
}

func TestDeepCopyMap_TypedSlices(t *testing.T) {
	src := map[string]interface{}{
		"strings": []string{"a", "b", "c"},
		"ints":    []int{1, 2, 3},
		"floats":  []float64{1.1, 2.2, 3.3},
		"bools":   []bool{true, false, true},
	}

	dst := DeepCopyMap(src)

	// Verify string slice
	strings := dst["strings"].([]string)
	if len(strings) != 3 || strings[0] != "a" {
		t.Errorf("strings copy failed")
	}
	strings[0] = "modified"
	if src["strings"].([]string)[0] == "modified" {
		t.Error("Modifying string slice affected original")
	}

	// Verify int slice
	ints := dst["ints"].([]int)
	if len(ints) != 3 || ints[0] != 1 {
		t.Errorf("ints copy failed")
	}
	ints[0] = 999
	if src["ints"].([]int)[0] == 999 {
		t.Error("Modifying int slice affected original")
	}

	// Verify float slice
	floats := dst["floats"].([]float64)
	if len(floats) != 3 || floats[0] != 1.1 {
		t.Errorf("floats copy failed")
	}

	// Verify bool slice
	bools := dst["bools"].([]bool)
	if len(bools) != 3 || bools[0] != true {
		t.Errorf("bools copy failed")
	}
}

// Benchmark tests.
func BenchmarkDeepCopyMap_Simple(b *testing.B) {
	src := map[string]interface{}{
		"string": "hello",
		"int":    42,
		"float":  3.14,
		"bool":   true,
	}

	b.ResetTimer()
	for range b.N {
		_ = DeepCopyMap(src)
	}
}

func BenchmarkDeepCopyMap_Nested(b *testing.B) {
	src := map[string]interface{}{
		"level1": map[string]interface{}{
			"level2": map[string]interface{}{
				"level3": map[string]interface{}{
					"value": "deep",
				},
			},
		},
	}

	b.ResetTimer()
	for range b.N {
		_ = DeepCopyMap(src)
	}
}

func BenchmarkDeepCopyMap_Complex(b *testing.B) {
	src := map[string]interface{}{
		"roles": map[string]interface{}{
			"admin": map[string]interface{}{
				"aws": map[string]interface{}{
					"organization_units": []interface{}{
						map[string]interface{}{
							"name":           "prod-ou",
							"permission_set": "AdministratorAccess",
						},
					},
				},
			},
		},
	}

	b.ResetTimer()
	for range b.N {
		_ = DeepCopyMap(src)
	}
}
