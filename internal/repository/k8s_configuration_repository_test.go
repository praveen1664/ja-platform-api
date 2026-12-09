package repository

import (
	"testing"

	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
)

func TestNewK8sConfigurationRepository(t *testing.T) {
	repo := NewK8sConfigurationRepository()
	if repo == nil {
		t.Fatal("NewK8sConfigurationRepository returned nil")
	}
	if repo.configurations == nil {
		t.Fatal("configurations map not initialized")
	}
	if repo.GetHeadSHA() != "" {
		t.Errorf("Expected empty headSHA, got %s", repo.GetHeadSHA())
	}
}

func TestK8sConfigurationRepository_HeadSHA(t *testing.T) {
	repo := NewK8sConfigurationRepository()

	// Test initial state
	if repo.GetHeadSHA() != "" {
		t.Errorf("Expected empty headSHA, got %s", repo.GetHeadSHA())
	}

	// Test setting HEAD SHA
	repo.SetHeadSHA("abc123")
	if repo.GetHeadSHA() != "abc123" {
		t.Errorf("Expected headSHA 'abc123', got %s", repo.GetHeadSHA())
	}

	// Test updating HEAD SHA
	repo.SetHeadSHA("def456")
	if repo.GetHeadSHA() != "def456" {
		t.Errorf("Expected headSHA 'def456', got %s", repo.GetHeadSHA())
	}
}

func TestK8sConfigurationRepository_IsEmpty(t *testing.T) {
	repo := NewK8sConfigurationRepository()

	// Test initial state - should be empty
	if !repo.IsEmpty() {
		t.Error("Expected new repository to be empty")
	}

	// Add some configurations
	configurations := []domain.K8sConfiguration{
		{ID: "test-configuration", Name: "configuration", Group: "test"},
	}
	repo.SetAll(configurations)

	// Should not be empty after adding configurations
	if repo.IsEmpty() {
		t.Error("Expected repository to not be empty after SetAll")
	}

	// Clear and verify empty again
	repo.Clear()
	if !repo.IsEmpty() {
		t.Error("Expected repository to be empty after Clear")
	}
}

func TestK8sConfigurationRepository_SetAllAndGetAll(t *testing.T) {
	repo := NewK8sConfigurationRepository()

	configurations := []domain.K8sConfiguration{
		{
			ID:    "ja-testing",
			Name:  "testing",
			Group: "ja",
			Apps: []domain.K8sApp{
				{Name: "app1", Cluster: "cluster1", Provider: "aws"},
				{Name: "app2", Cluster: "cluster1", Provider: "aws"},
			},
		},
		{
			ID:    "platform-prod",
			Name:  "prod",
			Group: "platform",
			Apps: []domain.K8sApp{
				{Name: "app3", Cluster: "cluster2", Provider: "gcp"},
			},
		},
	}

	repo.SetAll(configurations)

	// Get all configurations
	cached := repo.GetAll()
	if len(cached) != 2 {
		t.Fatalf("Expected 2 configurations, got %d", len(cached))
	}

	// Verify configurations are copied (order might differ since using map)
	configurationsByID := make(map[string]domain.K8sConfiguration)
	for _, c := range cached {
		configurationsByID[c.ID] = c
	}

	for _, expected := range configurations {
		actual, exists := configurationsByID[expected.ID]
		if !exists {
			t.Fatalf("K8sConfiguration %s not found in cache", expected.ID)
		}
		if actual.Name != expected.Name {
			t.Errorf("K8sConfiguration %s: expected Name %s, got %s",
				expected.ID, expected.Name, actual.Name)
		}
		if actual.Group != expected.Group {
			t.Errorf("K8sConfiguration %s: expected Group %s, got %s",
				expected.ID, expected.Group, actual.Group)
		}
		if len(actual.Apps) != len(expected.Apps) {
			t.Errorf("K8sConfiguration %s: expected %d apps, got %d",
				expected.ID, len(expected.Apps), len(actual.Apps))
		}
	}
}

func TestK8sConfigurationRepository_GetByID(t *testing.T) {
	repo := NewK8sConfigurationRepository()

	configurations := []domain.K8sConfiguration{
		{
			ID:    "ja-testing",
			Name:  "testing",
			Group: "ja",
			Apps: []domain.K8sApp{
				{Name: "app1", Cluster: "cluster1", Provider: "aws"},
			},
		},
	}

	repo.SetAll(configurations)

	// Test getting existing configuration by ID
	configuration, exists := repo.GetByID("ja-testing")
	if !exists {
		t.Fatal("Expected ja-testing to exist")
	}
	if configuration.ID != "ja-testing" {
		t.Errorf("Expected ID 'ja-testing', got %s", configuration.ID)
	}
	if configuration.Name != "testing" {
		t.Errorf("Expected name 'testing', got %s", configuration.Name)
	}
	if configuration.Group != "ja" {
		t.Errorf("Expected Group 'ja', got %s", configuration.Group)
	}
	if len(configuration.Apps) != 1 {
		t.Errorf("Expected 1 app, got %d", len(configuration.Apps))
	}

	// Test getting non-existent configuration
	_, exists = repo.GetByID("nonexistent-configuration")
	if exists {
		t.Error("Expected nonexistent configuration to not exist")
	}
}

func TestK8sConfigurationRepository_GetByName(t *testing.T) {
	repo := NewK8sConfigurationRepository()

	configurations := []domain.K8sConfiguration{
		{
			ID:    "ja-testing",
			Name:  "testing",
			Group: "ja",
			Apps: []domain.K8sApp{
				{Name: "app1", Cluster: "cluster1", Provider: "aws"},
			},
		},
		{
			ID:    "platform-testing",
			Name:  "testing",
			Group: "platform",
			Apps: []domain.K8sApp{
				{Name: "app2", Cluster: "cluster2", Provider: "gcp"},
			},
		},
	}

	repo.SetAll(configurations)

	// Test getting existing configuration by name (returns first match)
	// Note: GetByName is deprecated and may return any configuration with that name
	configuration, exists := repo.GetByName("testing")
	if !exists {
		t.Fatal("Expected testing to exist")
	}
	if configuration.Name != "testing" {
		t.Errorf("Expected name 'testing', got %s", configuration.Name)
	}

	// Test getting non-existent configuration
	_, exists = repo.GetByName("nonexistent")
	if exists {
		t.Error("Expected nonexistent configuration to not exist")
	}
}

func TestK8sConfigurationRepository_GetByGroup(t *testing.T) {
	repo := NewK8sConfigurationRepository()

	configurations := []domain.K8sConfiguration{
		{ID: "ja-testing", Name: "testing", Group: "ja"},
		{ID: "ja-staging", Name: "staging", Group: "ja"},
		{ID: "platform-prod", Name: "prod", Group: "platform"},
	}

	repo.SetAll(configurations)

	// Test getting configurations by group
	jaConfigurations := repo.GetByGroup("ja")
	if len(jaConfigurations) != 2 {
		t.Fatalf("Expected 2 ja configurations, got %d", len(jaConfigurations))
	}

	platformConfigurations := repo.GetByGroup("platform")
	if len(platformConfigurations) != 1 {
		t.Fatalf("Expected 1 platform configuration, got %d", len(platformConfigurations))
	}

	// Test getting configurations for non-existent group
	noConfigurations := repo.GetByGroup("nonexistent")
	if len(noConfigurations) != 0 {
		t.Errorf("Expected 0 configurations for nonexistent group, got %d", len(noConfigurations))
	}
}

func TestK8sConfigurationRepository_GetByName_ImmutabilityCopy(t *testing.T) {
	repo := NewK8sConfigurationRepository()

	configurations := []domain.K8sConfiguration{
		{
			ID:    "ja-testing",
			Name:  "testing",
			Group: "ja",
			Apps: []domain.K8sApp{
				{Name: "app1", Cluster: "cluster1", Provider: "aws"},
			},
		},
	}

	repo.SetAll(configurations)

	// Get configuration and modify it
	configuration, ok := repo.GetByName("testing")
	if !ok || configuration == nil {
		t.Fatal("GetByName(\"testing\") returned no configuration")
	}
	configuration.Group = "modified"
	configuration.Apps[0].Name = "modified-app"

	// Get configuration again - should not be modified
	configuration2, ok2 := repo.GetByName("testing")
	if !ok2 || configuration2 == nil {
		t.Fatal("second GetByName(\"testing\") returned no configuration")
	}
	if configuration2.Group != "ja" {
		t.Errorf("Expected Group 'ja', got %s (mutation detected)", configuration2.Group)
	}
	if configuration2.Apps[0].Name != "app1" {
		t.Errorf("Expected app name 'app1', got %s (mutation detected)", configuration2.Apps[0].Name)
	}
}

func TestK8sConfigurationRepository_Clear(t *testing.T) {
	repo := NewK8sConfigurationRepository()

	repo.SetHeadSHA("abc123")
	repo.SetAll([]domain.K8sConfiguration{
		{ID: "ja-testing", Name: "testing", Group: "ja"},
	})

	// Verify data exists
	if repo.GetHeadSHA() == "" {
		t.Fatal("Expected headSHA to be set")
	}
	if len(repo.GetAll()) == 0 {
		t.Fatal("Expected configurations to be set")
	}

	// Clear
	repo.Clear()

	// Verify data is cleared
	if repo.GetHeadSHA() != "" {
		t.Errorf("Expected empty headSHA after Clear, got %s", repo.GetHeadSHA())
	}
	if len(repo.GetAll()) != 0 {
		t.Errorf("Expected no configurations after Clear, got %d", len(repo.GetAll()))
	}
}

func TestK8sConfigurationRepository_ConcurrentAccess(t *testing.T) {
	repo := NewK8sConfigurationRepository()

	configurations := []domain.K8sConfiguration{
		{ID: "group1-configuration1", Name: "configuration1", Group: "group1"},
		{ID: "group2-configuration2", Name: "configuration2", Group: "group2"},
	}

	repo.SetAll(configurations)

	// Simulate concurrent reads and writes
	done := make(chan bool, 10)

	// Writers
	for range 5 {
		go func() {
			repo.SetHeadSHA("sha-concurrent")
			repo.SetAll(configurations)
			done <- true
		}()
	}

	// Readers
	for range 5 {
		go func() {
			_ = repo.GetHeadSHA()
			_ = repo.GetAll()
			_, _ = repo.GetByID("group1-configuration1")
			_, _ = repo.GetByName("configuration1")
			_ = repo.GetByGroup("group1")
			done <- true
		}()
	}

	// Wait for all goroutines
	for range 10 {
		<-done
	}

	// Verify repo is still consistent
	if len(repo.GetAll()) != 2 {
		t.Errorf("Expected 2 configurations after concurrent access, got %d", len(repo.GetAll()))
	}
}
