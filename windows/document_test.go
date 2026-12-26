package main

import (
	"os"
	"strings"
	"testing"
)

func TestDocument(t *testing.T) {
	html := document()
	if !strings.Contains(html, productName) || !strings.Contains(html, displayName) || strings.Contains(html, legacyName) {
		t.Fatal("incorrect Windows application name")
	}
	if !strings.Contains(html, "Windows 本地版 · "+strings.TrimSpace(appVersion)) {
		t.Fatal("the About dialog must show the packaged version")
	}
	if len(html) > 2<<20 || strings.Contains(html, "{{") || !strings.Contains(html, "default-src 'none'") || strings.Contains(html, "src=\"http") {
		t.Fatal("expected a self-contained, offline WebView2 document under 2 MiB")
	}
	if file := os.Getenv("MOCHICLIP_UI_TEST_FILE"); file != "" {
		if err := os.WriteFile(file, []byte(html), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
