package server

import "embed"

//go:embed templates/*
//go:embed static/*
var embeddedFS embed.FS