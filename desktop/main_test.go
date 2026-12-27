package main

import (
	"path/filepath"
	"testing"

	"github.com/lehieu2003/coffee-pos/desktop/internal/app"
)

func TestBuiltInServerAccepted(t *testing.T) {
	if _, err := app.New(defaultServerURL, filepath.Join(t.TempDir(), "config.json"), systemSecrets{}, "0.1.0"); err != nil {
		t.Fatal(err)
	}
}
