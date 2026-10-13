// Package config reads the project configuration stored in lampa.kdl.
// Loading is explicit; it does not search directories or affect CLI commands.
package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/dector/kdly"
)

const FileName = "lampa.kdl"

// Config contains the project configuration.
type Config struct {
	App App
}

// App contains application metadata.
type App struct {
	PackageID string
}

// Load reads and parses a configuration file at the given path.
func Load(path string) (Config, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}
	cfg, err := Parse(string(content))
	if err != nil {
		return Config{}, fmt.Errorf("load config %q: %w", path, err)
	}
	return cfg, nil
}

// Parse parses KDL v2 configuration. Exactly one app node with a non-empty
// string packageId is required. Unsupported nodes, properties, arguments,
// children, and type annotations are rejected. Duplicate properties follow
// KDL semantics: the rightmost value wins.
// Package IDs are stored as supplied; Android identifier validation is not performed.
func Parse(input string) (Config, error) {
	doc, err := kdly.NewParser().WithNoTypeAnnotations().Parse(input)
	if err != nil {
		return Config{}, fmt.Errorf("parse KDL config: %w", err)
	}

	var cfg Config
	foundApp := false
	for _, node := range doc.Nodes {
		if node.Name != "app" {
			return Config{}, fmt.Errorf("unknown config node %q", node.Name)
		}
		if foundApp {
			return Config{}, fmt.Errorf("config must contain exactly one app node")
		}
		foundApp = true
		if len(node.Arguments) != 0 || len(node.Children) != 0 {
			return Config{}, fmt.Errorf("app node does not accept arguments or children")
		}
		for _, prop := range node.Properties {
			if prop.Key != "packageId" {
				return Config{}, fmt.Errorf("unknown app property %q", prop.Key)
			}
			if prop.Value.Type != kdly.ValueTypeString || strings.TrimSpace(prop.Value.Value) == "" {
				return Config{}, fmt.Errorf("app packageId must be a non-empty string")
			}
			cfg.App.PackageID = prop.Value.Value
		}
		if cfg.App.PackageID == "" {
			return Config{}, fmt.Errorf("app packageId is required")
		}
	}
	if !foundApp {
		return Config{}, fmt.Errorf("config requires an app node")
	}
	return cfg, nil
}
