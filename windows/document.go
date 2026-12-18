package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"strings"
)

//go:generate go run ./tools/package -resources-only

//go:embed VERSION
var appVersion string

//go:embed ui/index.html
var template string

//go:embed ui/app.css
var styles string

//go:embed ui/app.js
var script string

//go:embed ui/actions.js
var actions string

//go:embed ui/settings.js
var preferences string

//go:embed ui/icon.png
var iconPNG []byte

// NavigateToString loads this single document without a web server or local files.
func document() string {
	js := strings.ReplaceAll(script+"\n"+actions+"\n"+preferences, "\r\n", "\n")
	js = strings.ReplaceAll(js, "{{VERSION}}", strings.TrimSpace(appVersion))
	hash := sha256.Sum256([]byte(js))
	return strings.NewReplacer(
		"{{CSS}}", styles, "{{JS}}", js, "{{ICON}}", base64.StdEncoding.EncodeToString(iconPNG),
		"{{FLOATING}}", base64.StdEncoding.EncodeToString(floatingPreviewPNG()),
		"{{HASH}}", base64.StdEncoding.EncodeToString(hash[:]),
	).Replace(template)
}
