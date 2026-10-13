package initialize

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/dector/lampa/internal/config"
)

func initWrapper(t *testing.T, root, result, action string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fake wrapper")
	}
	script := `#!/bin/sh
touch executed
for arg do
 case "$arg" in
 -Dlampa.applicationDetection.output=*) result="${arg#*=}" ;;
 esac
done
` + action + "\n"
	if err := os.WriteFile(filepath.Join(root, "fixture.json"), []byte(result), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "gradlew"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
}

func TestInitDetectionInCwd(t *testing.T) {
	for _, module := range []string{"", ":app"} {
		t.Run("module="+module, func(t *testing.T) {
			root := t.TempDir()
			// Verify detected IDs use the same safe KDL quoting as explicit IDs.
			initWrapper(t, root, `{"version":1,"applications":[{"module":":app","applicationId":"foo\";\napp packageId=evil"}]}`, `cat fixture.json > "$result"`)
			cwd := filepath.Join(root, "app", "src")
			if err := os.MkdirAll(cwd, 0700); err != nil {
				t.Fatal(err)
			}
			t.Chdir(cwd)
			args := []string{}
			if module != "" {
				args = append(args, "--module", module)
			}
			if err := run(args...); err != nil {
				t.Fatal(err)
			}
			cfg, err := config.Load(config.FileName)
			if err != nil || cfg.App.PackageID != "foo\";\napp packageId=evil" {
				t.Fatalf("%+v, %v", cfg, err)
			}
			if _, err := os.Stat(filepath.Join(root, config.FileName)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("config in root: %v", err)
			}
			if _, err := os.Stat(filepath.Join(root, "executed")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestInitExplicitBypass(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	initWrapper(t, root, "", `exit 99`)
	if err := run("--package-id", "explicit.id", "--module", ":nonexistent"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("executed"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("wrapper executed: %v", err)
	}
}

func TestInitDetectionErrors(t *testing.T) {
	for _, tt := range []struct{ name, result, module, want string }{
		{"none", `{"version":1,"applications":[]}`, "", "no com.android.application"},
		{"many", `{"version":1,"applications":[{"module":":app","applicationId":"a"},{"module":":other","applicationId":"b"}]}`, "", ":app, :other"},
		{"unknown", `{"version":1,"applications":[{"module":":app","applicationId":"a"}]}`, ":lib", "not an Android application module"},
		{"empty ID", `{"version":1,"applications":[{"module":":app","applicationId":""}]}`, "", "no defaultConfig.applicationId"},
		{"failure", "", "", "Gradle application detection failed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			t.Chdir(root)
			action := `cat fixture.json > "$result"`
			if tt.name == "failure" {
				action = "exit 7"
			}
			initWrapper(t, root, tt.result, action)
			args := []string{}
			if tt.module != "" {
				args = append(args, "--module", tt.module)
			}
			err := run(args...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v", err)
			}
			if _, err := os.Lstat(config.FileName); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("created config: %v", err)
			}
		})
	}
}

func TestInitExclusiveCreationAfterDetection(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	initWrapper(t, root, `{"version":1,"applications":[{"module":":app","applicationId":"a"}]}`, `printf 'concurrent writer' > lampa.kdl
cat fixture.json > "$result"`)
	if err := run(); !errors.Is(err, os.ErrExist) {
		t.Fatalf("error = %v", err)
	}
	data, err := os.ReadFile(config.FileName)
	if err != nil || string(data) != "concurrent writer" {
		t.Fatalf("file overwritten: %q, %v", data, err)
	}
}

func TestInitCanceledContext(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	initWrapper(t, root, "", `exit 0`)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := CreateCliCommand().Run(ctx, []string{"+init"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
	if _, err := os.Lstat(config.FileName); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("created config: %v", err)
	}
}
