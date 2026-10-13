package gradle

import (
	"fmt"
	"os"
	"path/filepath"
)

// FindProjectRoot searches startDir, then its parents, for the nearest regular
// gradlew file. It returns an absolute, cleaned directory path. Callers may pass
// their current working directory; an empty or inaccessible startDir is invalid.
// Symlinks to regular files are accepted, as with os.Stat. Non-regular wrappers
// are skipped. Paths are not resolved through symlinks before walking parents.
// Discovery does not execute Gradle, detect package IDs, or locate configuration.
func FindProjectRoot(startDir string) (string, error) {
	if startDir == "" {
		return "", fmt.Errorf("Gradle project search requires a starting directory")
	}
	start, err := filepath.Abs(startDir)
	if err != nil {
		return "", fmt.Errorf("resolve Gradle search starting directory %q: %w", startDir, err)
	}
	info, err := os.Stat(start)
	if err != nil {
		return "", fmt.Errorf("stat Gradle search starting directory %q: %w", start, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("Gradle search starting path %q is not a directory", start)
	}
	if _, err := os.ReadDir(start); err != nil {
		return "", fmt.Errorf("read Gradle search starting directory %q: %w", start, err)
	}

	for dir := start; ; dir = filepath.Dir(dir) {
		wrapper := filepath.Join(dir, gradlew)
		info, err := os.Stat(wrapper)
		if err == nil {
			if info.Mode().IsRegular() {
				return dir, nil
			}
		} else if !os.IsNotExist(err) {
			return "", fmt.Errorf("stat Gradle wrapper %q: %w", wrapper, err)
		}
		if filepath.Dir(dir) == dir {
			return "", fmt.Errorf("no Gradle project found from %q to filesystem root: no regular gradlew file", start)
		}
	}
}
