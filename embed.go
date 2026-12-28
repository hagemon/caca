package main

import (
	_ "embed"
	"encoding/json"
	"strings"

	"caca/internal/uiapp"
)

//go:embed mygo.json
var mygoManifestJSON []byte

//go:embed assets/icon-ui.png
var logoPNG []byte

//go:embed assets/tray-template.png
var trayTemplatePNG []byte

func embeddedAssets() uiapp.Assets {
	version := "0.1.0"
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(mygoManifestJSON, &manifest); err == nil {
		if v := strings.TrimPrefix(strings.TrimSpace(manifest.Version), "v"); v != "" {
			version = v
		}
	}
	return uiapp.Assets{
		Version:         version,
		LogoPNG:         logoPNG,
		TrayTemplatePNG: trayTemplatePNG,
	}
}
