package skills

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// TestPackageInfo_JSON verifies the package info payload stays stable.
func TestPackageInfo_JSON(t *testing.T) {
	pkg := PackageInfo{
		Name:    "curl",
		Version: "8.5.0-r1",
	}

	data, err := json.Marshal(pkg)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}

	var decoded PackageInfo
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}

	if decoded != pkg {
		t.Errorf("decoded = %+v, want %+v", decoded, pkg)
	}
}

// TestInstalledPackages_JSON verifies the grouped payload shape for the UI.
func TestInstalledPackages_JSON(t *testing.T) {
	pkgs := &InstalledPackages{
		GitHub: []GitHubPackageListEntry{{
			Name:        "gh",
			Repo:        "cli/cli",
			Tag:         "v2.72.0",
			Binaries:    []string{"gh"},
			InstalledAt: time.Unix(1700000000, 0).UTC(),
		}},
	}

	data, err := json.Marshal(pkgs)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}

	var decoded InstalledPackages
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}

	if len(decoded.System) != 0 {
		t.Errorf("System packages should remain empty, got %v", decoded.System)
	}
	if len(decoded.GitHub) != 1 || decoded.GitHub[0].Repo != "cli/cli" {
		t.Errorf("GitHub packages not decoded correctly: %+v", decoded.GitHub)
	}
}

// TestListInstalledPackages_ReturnsNonNil ensures the runtime query never returns nil.
func TestListInstalledPackages_ReturnsNonNil(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	result := ListInstalledPackages(ctx, nil)
	if result == nil {
		t.Fatal("ListInstalledPackages returned nil")
	}
}
