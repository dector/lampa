package initialize

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dector/lampa/internal/config"
)

func run(args ...string) error {
	return CreateCliCommand().Run(context.Background(), append([]string{"+init"}, args...))
}

func TestInitRoundTrip(t *testing.T) {
	for _, id := range []string{
		"foo.bar", "123", "#true", "not an Android identifier", "  foo.bar  ",
		"foo\";\napp packageId=evil //", "path\\with\nnewline", "日本語.λ",
		"control\x00\x01\x07\b\f\r\t\v\x7f", "unicode\u0085\u2028\u2029",
	} {
		t.Run(id, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := run("--package-id", id); err != nil {
				t.Fatal(err)
			}
			cfg, err := config.Load(config.FileName)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.App.PackageID != id {
				t.Fatalf("package ID = %q, want %q", cfg.App.PackageID, id)
			}
			content, err := os.ReadFile(config.FileName)
			if err != nil {
				t.Fatal(err)
			}
			if id == "foo.bar" && string(content) != "app packageId=\"foo.bar\"\n" {
				t.Fatalf("unexpected content: %q", content)
			}
		})
	}
}

func TestInitInvalid(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{"missing project", nil, "no Gradle project found"},
		{"empty", []string{"--package-id="}, "non-empty string"},
		{"blank", []string{"--package-id", " \t\n"}, "non-empty string"},
		{"invalid UTF-8", []string{"--package-id", "foo\xff"}, "losslessly"},
		{"positional", []string{"--package-id", "foo.bar", "extra"}, "positional arguments"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			err := run(tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want containing %q", err, tt.want)
			}
			if _, err := os.Lstat(config.FileName); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("invalid input created config: %v", err)
			}
		})
	}
}

func TestInitExistingPath(t *testing.T) {
	for _, kind := range []string{"file", "directory", "symlink", "dangling symlink"} {
		t.Run(kind, func(t *testing.T) {
			t.Chdir(t.TempDir())
			const original = "original config\n"
			var err error
			switch kind {
			case "file":
				err = os.WriteFile(config.FileName, []byte(original), 0600)
			case "directory":
				err = os.Mkdir(config.FileName, 0700)
			default:
				if kind == "symlink" {
					if err := os.WriteFile("target", []byte(original), 0600); err != nil {
						t.Fatal(err)
					}
				}
				err = os.Symlink("target", config.FileName)
				if err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.Lstat(config.FileName)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile("gradlew", []byte("#!/bin/sh\ntouch executed\nexit 1\n"), 0700); err != nil {
				t.Fatal(err)
			}
			// Plain +init must fail before executing even a discoverable wrapper.
			err = run()
			if _, statErr := os.Stat("executed"); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("wrapper executed: %v", statErr)
			}
			if !errors.Is(err, os.ErrExist) {
				t.Fatalf("error = %v, want os.ErrExist", err)
			}
			after, err := os.Lstat(config.FileName)
			if err != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() {
				t.Fatalf("existing path changed: %v", err)
			}
			switch kind {
			case "file", "symlink":
				content, err := os.ReadFile(config.FileName)
				if err != nil || string(content) != original {
					t.Fatalf("existing content changed: %q, %v", content, err)
				}
			case "directory":
				entries, err := os.ReadDir(config.FileName)
				if err != nil || len(entries) != 0 {
					t.Fatalf("existing directory changed: %v", err)
				}
			case "dangling symlink":
				if _, err := os.Stat(filepath.Join(".", "target")); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("symlink target created: %v", err)
				}
			}
			if strings.Contains(kind, "symlink") {
				target, err := os.Readlink(config.FileName)
				if err != nil || target != "target" {
					t.Fatalf("symlink changed: %q, %v", target, err)
				}
			}
		})
	}
}

type failingFile struct {
	writeErr, closeErr error
	short, closed      bool
}

func (f *failingFile) Write(p []byte) (int, error) {
	if f.short || f.writeErr != nil {
		return 0, f.writeErr
	}
	return len(p), nil
}

func (f *failingFile) Close() error {
	f.closed = true
	return f.closeErr
}

func TestWriteConfigErrors(t *testing.T) {
	writeErr := errors.New("write failure")
	closeErr := errors.New("close failure")
	for _, tt := range []struct {
		name string
		file failingFile
		want []error
	}{
		{"write", failingFile{writeErr: writeErr}, []error{writeErr}},
		{"short write", failingFile{short: true}, []error{io.ErrShortWrite}},
		{"close", failingFile{closeErr: closeErr}, []error{closeErr}},
		{"both", failingFile{writeErr: writeErr, closeErr: closeErr}, []error{writeErr, closeErr}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := writeConfig(&tt.file, "app packageId=foo.bar\n")
			for _, want := range tt.want {
				if !errors.Is(err, want) {
					t.Fatalf("error = %v, want %v", err, want)
				}
			}
			if !tt.file.closed {
				t.Fatal("file was not closed")
			}
			if !strings.Contains(err.Error(), config.FileName) || !strings.Contains(err.Error(), "incomplete") {
				t.Fatalf("error missing file context: %v", err)
			}
		})
	}
}
