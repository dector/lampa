package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for _, input := range []string{
		"app packageId=foo.bar",
		"app packageId=foo.bar\n",
		`app packageId="foo.bar"`,
		"// Application metadata\napp packageId=foo.bar;\n",
		`app packageId=old.id packageId=foo.bar`,
	} {
		t.Run(input, func(t *testing.T) {
			cfg, err := Parse(input)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.App.PackageID != "foo.bar" {
				t.Fatalf("package ID = %q, want foo.bar", cfg.App.PackageID)
			}
		})
	}
}

func TestParseInvalid(t *testing.T) {
	tests := []struct {
		name, input, want string
	}{
		{"empty", "", "requires an app node"},
		{"comments only", "// Nothing here\n", "requires an app node"},
		{"missing property", "app", "packageId is required"},
		{"empty ID", `app packageId=""`, "non-empty string"},
		{"blank ID", `app packageId="  "`, "non-empty string"},
		{"number", "app packageId=123", "non-empty string"},
		{"boolean", "app packageId=#true", "non-empty string"},
		{"null", "app packageId=#null", "non-empty string"},
		{"duplicate app", "app packageId=foo.bar\napp packageId=other.app", "exactly one app"},
		{"unknown node", "other", "unknown config node"},
		{"unknown property", "app packageID=foo.bar", "unknown app property"},
		{"argument", "app foo.bar", "arguments or children"},
		{"children", "app packageId=foo.bar { child; }", "arguments or children"},
		{"malformed", "app packageId=", "parse KDL config"},
		{"node annotation", "(custom)app packageId=foo.bar", "parse KDL config"},
		{"value annotation", "app packageId=(custom)foo.bar", "parse KDL config"},
		{"last duplicate invalid", `app packageId=foo.bar packageId=""`, "non-empty string"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse(tt.input)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want containing %q", err, tt.want)
			}
			if cfg != (Config{}) {
				t.Fatalf("invalid input returned partial config: %+v", cfg)
			}
		})
	}
}

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte("app packageId=foo.bar\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.App.PackageID != "foo.bar" {
		t.Fatalf("package ID = %q, want foo.bar", cfg.App.PackageID)
	}
}

func TestLoadMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	_, err := Load(path)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("error = %v, want os.ErrNotExist", err)
	}
	if !strings.Contains(err.Error(), path) {
		t.Fatalf("error does not include path: %v", err)
	}
}

func TestLoadInvalid(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte("app"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "packageId is required") {
		t.Fatalf("error = %v, want path and validation error", err)
	}
}
