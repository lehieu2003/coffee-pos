package main

import (
	"testing"

	"github.com/lehieu2003/coffee-pos/desktop/internal/bridge"
)

func TestBuiltInServerAccepted(t *testing.T) {
	if _, err := bridge.New(bridge.Options{DefaultURL: defaultServerURL, Dir: t.TempDir(), Secrets: systemSecrets{}}); err != nil {
		t.Fatal(err)
	}
}
