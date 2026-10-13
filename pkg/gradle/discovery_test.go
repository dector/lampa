package gradle

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeWrapper(t *testing.T, dir string) {
	t.Helper()
	// No executable bit or valid script: discovery must not execute the file.
	if err := os.WriteFile(filepath.Join(dir, "gradlew"), []byte("not executable"), 0600); err != nil {
		t.Fatal(err)
	}
}

func assertProjectRoot(t *testing.T, start, want string) {
	t.Helper()
	got, err := FindProjectRoot(start)
	if err != nil {
		t.Fatal(err)
	}
	if got != want || !filepath.IsAbs(got) || got != filepath.Clean(got) {
		t.Fatalf("FindProjectRoot(%q) = %q, want absolute clean %q", start, got, want)
	}
}

func TestFindProjectRoot(t *testing.T) {
	root := t.TempDir()
	makeWrapper(t, root)
	nested := filepath.Join(root, "app", "src", "main")
	if err := os.MkdirAll(nested, 0700); err != nil {
		t.Fatal(err)
	}
	t.Run("starting root", func(t *testing.T) { assertProjectRoot(t, root, root) })
	t.Run("ancestor from nested directory", func(t *testing.T) { assertProjectRoot(t, nested, root) })
	t.Run("cleaned path", func(t *testing.T) { assertProjectRoot(t, nested+string(os.PathSeparator)+"..", root) })
	t.Run("cwd and relative directory", func(t *testing.T) {
		t.Chdir(nested)
		cwd, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		assertProjectRoot(t, cwd, root)
		assertProjectRoot(t, ".", root)
	})
	t.Run("closest wrapper wins", func(t *testing.T) {
		inner := filepath.Join(root, "app")
		makeWrapper(t, inner)
		assertProjectRoot(t, nested, inner)
		assertProjectRoot(t, inner, inner)
	})
}

func TestFindProjectRootWrapperDirectory(t *testing.T) {
	root := t.TempDir()
	makeWrapper(t, root)
	child := filepath.Join(root, "child")
	if err := os.MkdirAll(filepath.Join(child, "gradlew"), 0700); err != nil {
		t.Fatal(err)
	}
	assertProjectRoot(t, child, root)
}

func TestFindProjectRootMissing(t *testing.T) {
	start := t.TempDir()
	// Do not assume the host's temp directory ancestors have no wrapper.
	for dir := start; ; dir = filepath.Dir(dir) {
		if info, err := os.Stat(filepath.Join(dir, "gradlew")); err == nil && info.Mode().IsRegular() {
			t.Skipf("host ancestor %q has a wrapper", dir)
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	root := start
	for filepath.Dir(root) != root {
		root = filepath.Dir(root)
	}
	for _, dir := range []string{start, root} {
		got, err := FindProjectRoot(dir)
		if got != "" || err == nil || !strings.Contains(err.Error(), "no Gradle project found") || !strings.Contains(err.Error(), "filesystem root") || !strings.Contains(err.Error(), dir) {
			t.Fatalf("FindProjectRoot(%q) = %q, %v; want missing-project error", dir, got, err)
		}
	}
}

func TestFindProjectRootInvalidStart(t *testing.T) {
	root := t.TempDir()
	makeWrapper(t, root)
	file := filepath.Join(root, "gradlew")
	for _, tt := range []struct {
		name, start, message string
		cause                error
	}{
		{"empty", "", "starting directory", nil},
		{"missing", filepath.Join(root, "missing"), "stat Gradle search starting directory", os.ErrNotExist},
		{"file", file, "not a directory", nil},
		{"invalid path", root + "\x00", "stat Gradle search starting directory", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FindProjectRoot(tt.start)
			if got != "" || err == nil || !strings.Contains(err.Error(), tt.message) {
				t.Fatalf("got %q, %v; want error containing %q", got, err, tt.message)
			}
			if tt.cause != nil && !errors.Is(err, tt.cause) {
				t.Fatalf("error %v does not wrap %v", err, tt.cause)
			}
		})
	}
}

func TestFindProjectRootUnreadableStart(t *testing.T) {
	root := t.TempDir()
	makeWrapper(t, root)
	if err := os.Chmod(root, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0700) })
	if _, err := os.ReadDir(root); err == nil {
		t.Skip("current user can read directories despite permission bits")
	}
	got, err := FindProjectRoot(root)
	if got != "" || !errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), "starting directory") {
		t.Fatalf("got %q, %v; want contextual permission error", got, err)
	}
}

func TestFindProjectRootWrapperStatError(t *testing.T) {
	root := t.TempDir()
	makeWrapper(t, root)
	child := filepath.Join(root, "child")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	wrapper := filepath.Join(child, "gradlew")
	if err := os.Symlink("gradlew", wrapper); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, statErr := os.Stat(wrapper)
	if statErr == nil || os.IsNotExist(statErr) {
		t.Skipf("host does not report symlink loops as stat failures: %v", statErr)
	}
	got, err := FindProjectRoot(child)
	var pathErr *os.PathError
	if got != "" || err == nil || !strings.Contains(err.Error(), "stat Gradle wrapper") || !strings.Contains(err.Error(), wrapper) || !errors.As(err, &pathErr) || !errors.Is(err, statErr.(*os.PathError).Err) {
		t.Fatalf("got %q, %v; want wrapped stat failure for %q", got, err, wrapper)
	}
}

func TestFindProjectRootWrapperSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "wrapper-script")
	if err := os.WriteFile(target, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("wrapper-script", filepath.Join(root, "gradlew")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	assertProjectRoot(t, root, root)
}
