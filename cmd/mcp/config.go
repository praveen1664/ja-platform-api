package main

import "github.com/justadvancetechnology/ja-platform-api/internal/auth"

type tokenConfig = auth.TokenConfig

func loadTokenConfig() (*tokenConfig, error) { return auth.LoadTokenConfig() }
