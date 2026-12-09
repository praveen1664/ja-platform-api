// Package auth handles the CLI side of OIDC login: the browser flow, the local
// callback listener and the on-disk token file.
package auth

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// The token file holds live credentials: directory 0700, file 0600, owner only.
const (
	configDirPerm  = 0o700
	configFilePerm = 0o600
)

// TokenConfig holds persisted auth tokens.
type TokenConfig struct {
	AccessToken  string `json:"access_token"`
	IDToken      string `json:"id_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
}

// ConfigPath returns the path to the token config file.
func ConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "jas", "tokens.json")
}

// LoadTokenConfig reads auth tokens from the config file.
func LoadTokenConfig() (*TokenConfig, error) {
	path := ConfigPath()
	if path == "" {
		return nil, errors.New("cannot determine home directory")
	}
	data, err := os.ReadFile(path) //nolint:gosec // G304: path is ~/.config/jas/tokens.json from ConfigPath(), not caller input
	if err != nil {
		return nil, err
	}
	var cfg TokenConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// SaveTokenConfig writes auth tokens to the config file with 0600 permissions.
func SaveTokenConfig(cfg *TokenConfig) error {
	path := ConfigPath()
	if path == "" {
		return errors.New("cannot determine home directory")
	}
	if err := os.MkdirAll(filepath.Dir(path), configDirPerm); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ") //nolint:gosec // G117: this IS the token file: it is written 0600 inside a 0700 dir and never leaves the machine
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, configFilePerm)
}

// DeleteTokenConfig removes the token config file.
func DeleteTokenConfig() error {
	path := ConfigPath()
	if path == "" {
		return errors.New("cannot determine home directory")
	}
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
