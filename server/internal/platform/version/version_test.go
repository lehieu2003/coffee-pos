package version_test

import (
	"testing"

	"github.com/lehieu2003/coffee-pos/server/internal/platform/version"
)

func TestDefaultVersion(t *testing.T) {
	if version.Version != "dev" {
		t.Errorf("Version = %q, want %q", version.Version, "dev")
	}
}
