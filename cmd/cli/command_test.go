package main

import (
	"context"
	"testing"

	"github.com/dector/lampa/internal/config"
)

func TestCreateCliCommand_InitRouting(t *testing.T) {
	t.Chdir(t.TempDir())
	cmd := CreateCliCommand()
	if err := cmd.Run(context.Background(), []string{"lampa", "+init", "--package-id", "foo.bar"}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(config.FileName)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.App.PackageID != "foo.bar" {
		t.Fatalf("package ID = %q, want foo.bar", cfg.App.PackageID)
	}
}

func TestCreateCliCommand_StatsReplacesRootCollectAndCompare(t *testing.T) {
	cmd := CreateCliCommand()

	foundStats := false
	for _, sub := range cmd.Commands {
		switch sub.Name {
		case "stats":
			foundStats = true
		case "collect", "compare":
			t.Fatalf("unexpected root command %q", sub.Name)
		}
	}

	if !foundStats {
		t.Fatal("expected root stats command")
	}
}
