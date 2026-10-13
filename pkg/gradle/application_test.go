package gradle

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// These wrappers exercise the real subprocess/argument/result boundary without
// requiring Gradle, Java, or an Android SDK.
func fakeDetector(t *testing.T, result, action string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fake wrapper")
	}
	root := filepath.Join(t.TempDir(), "project with spaces")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "fixture.json"), []byte(result), 0600); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
printf '%s\n' "$@" > arguments
printf '%s\n' "$PWD" > working-directory
while [ "$#" -gt 0 ]; do
 case "$1" in
 --init-script) shift; script="$1"; printf '%s' "$script" > script-path; cp "$script" captured-script ;;
 -Dlampa.applicationDetection.output=*) result="${1#*=}" ;;
 esac
 shift
done
echo 'ordinary logs {not JSON}'
echo 'stderr logs' >&2
` + action + "\n"
	if err := os.WriteFile(filepath.Join(root, "gradlew"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	return root
}

func assertTempCleanup(t *testing.T, root string) {
	t.Helper()
	path, err := os.ReadFile(filepath.Join(root, "script-path"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(string(path))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temp directory not cleaned up: %v", err)
	}
}

func TestDetectApplicationID(t *testing.T) {
	for _, tt := range []struct{ name, json, module, want, wantErr string }{
		{"one", `{"version":1,"applications":[{"module":":app","applicationId":"foo.bar"}]}`, "", "foo.bar", ""},
		{"many", `{"version":1,"applications":[{"module":":z","applicationId":"z"},{"module":":app","applicationId":"a"}]}`, "", "", ":app, :z"},
		{"select", `{"version":1,"applications":[{"module":":z","applicationId":"z"},{"module":":app","applicationId":"a"}]}`, ":z", "z", ""},
		{"invalid module", `{"version":1,"applications":[{"module":":app","applicationId":"a"}]}`, ":lib';evil", "", "not an Android application module"},
		{"none", `{"version":1,"applications":[]}`, "", "", "no com.android.application"},
		{"empty ID", `{"version":1,"applications":[{"module":":app","applicationId":""}]}`, "", "", "no defaultConfig.applicationId"},
		{"blank ID", `{"version":1,"applications":[{"module":":app","applicationId":"  "}]}`, "", "", "no defaultConfig.applicationId"},
		{"malformed", `garbage`, "", "", "invalid Gradle"},
		{"no envelope", `{}`, "", "", "invalid Gradle"},
		{"duplicate", `{"version":1,"applications":[{"module":":app"},{"module":":app"}]}`, "", "", "invalid Gradle"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := fakeDetector(t, tt.json, `cat fixture.json > "$result"`)
			child := filepath.Join(root, "nested", "source")
			if err := os.MkdirAll(child, 0700); err != nil {
				t.Fatal(err)
			}
			got, err := DetectApplicationID(context.Background(), child, tt.module)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("got %q, %v", got, err)
				}
			} else if err != nil || got != tt.want {
				t.Fatalf("got %q, %v", got, err)
			}
			assertTempCleanup(t, root)
			args, _ := os.ReadFile(filepath.Join(root, "arguments"))
			lines := strings.Split(string(args), "\n")
			if !strings.HasPrefix(lines[0], ":lampaDetectApplications") {
				t.Fatalf("task is not root-qualified: %s", args)
			}
			for _, flag := range []string{"--no-configure-on-demand", "--no-configuration-cache", "--no-daemon"} {
				if !strings.Contains(string(args), flag) {
					t.Fatalf("missing %s", flag)
				}
			}
			if tt.module != "" && strings.Contains(string(args), tt.module) {
				t.Fatal("module passed to Gradle")
			}
			cwd, _ := os.ReadFile(filepath.Join(root, "working-directory"))
			if strings.TrimSpace(string(cwd)) != root {
				t.Fatalf("cwd = %s", cwd)
			}
			script, _ := os.ReadFile(filepath.Join(root, "captured-script"))
			for _, fragment := range []string{"gradle.projectsEvaluated", "rootProject.allprojects", "com.android.application", "defaultConfig.applicationId", "JsonOutput.toJson", "tasks.register('" + strings.TrimPrefix(lines[0], ":") + "')"} {
				if !strings.Contains(string(script), fragment) {
					t.Fatalf("script missing %q", fragment)
				}
			}
			if strings.Contains(string(script), "TASK_NAME") || strings.Contains(string(script), "applicationVariants") {
				t.Fatal("invalid script")
			}
		})
	}
}

func TestDetectFailureAndCancellation(t *testing.T) {
	for _, mode := range []string{"failure", "cancellation", "missing result"} {
		t.Run(mode, func(t *testing.T) {
			action := "exit 7"
			ctx := context.Background()
			if mode == "cancellation" {
				action = "exec sleep 30"
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 200*time.Millisecond)
				defer cancel()
			}
			if mode == "missing result" {
				action = "exit 0"
			}
			root := fakeDetector(t, "", action)
			_, err := DetectApplications(ctx, root)
			if err == nil {
				t.Fatal("expected error")
			}
			switch mode {
			case "failure":
				if !strings.Contains(err.Error(), "stderr logs") || !strings.Contains(err.Error(), "exit status 7") {
					t.Fatal(err)
				}
			case "cancellation":
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Fatal(err)
				}
			case "missing result":
				if !strings.Contains(err.Error(), "read Gradle") {
					t.Fatal(err)
				}
			}
			assertTempCleanup(t, root)
		})
	}
}

func TestApplicationResultValidation(t *testing.T) {
	for _, data := range []string{`{"version":2,"applications":[]}`, `{"version":1,"applications":null}`, `{"version":1,"applications":[{"module":"app"}]}`} {
		if _, err := parseApplications([]byte(data)); err == nil {
			t.Fatalf("accepted %s", data)
		}
	}
}
