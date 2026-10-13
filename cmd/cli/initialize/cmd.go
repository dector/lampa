package initialize

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/dector/lampa/internal/config"
	"github.com/dector/lampa/pkg/gradle"
	"github.com/urfave/cli/v3"
)

func CreateCliCommand() *cli.Command {
	return &cli.Command{
		Name:  "+init",
		Usage: "create lampa.kdl in the current directory (detect base Android application ID)",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  "package-id",
				Usage: "explicit application package ID (bypass Gradle detection)",
			},
			&cli.StringFlag{
				Name:  "module",
				Usage: "Android application module to detect, e.g. :app (ignored with --package-id)",
			},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.Args().Len() != 0 {
				return fmt.Errorf("+init does not accept positional arguments; use --package-id")
			}
			// Refuse any existing path before running project code. O_EXCL below
			// remains necessary to protect against creation after this preflight.
			if _, err := os.Lstat(config.FileName); err == nil {
				return fmt.Errorf("create config %q (existing paths are never overwritten): %w", config.FileName, os.ErrExist)
			} else if !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("check config %q: %w", config.FileName, err)
			}
			packageID := c.String("package-id")
			if !c.IsSet("package-id") {
				cwd, err := os.Getwd()
				if err != nil {
					return fmt.Errorf("get current directory: %w", err)
				}
				packageID, err = gradle.DetectApplicationID(ctx, cwd, c.String("module"))
				if err != nil {
					return err
				}
			}
			content := "app packageId=" + quoteKDL(packageID) + "\n"
			cfg, err := config.Parse(content)
			if err != nil {
				return fmt.Errorf("invalid package ID: %w", err)
			}
			if cfg.App.PackageID != packageID {
				return fmt.Errorf("package ID cannot be represented losslessly as a KDL string")
			}

			// Exclusive creation also refuses directories and symlinks, including
			// dangling symlinks, even if created after the preflight check.
			file, err := os.OpenFile(config.FileName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
			if err != nil {
				return fmt.Errorf("create config %q (existing paths are never overwritten): %w", config.FileName, err)
			}
			return writeConfig(file, content)
		},
	}
}

// quoteKDL always emits a quoted KDL v2 string. Go's strconv.Quote uses
// escapes such as \xNN that KDL does not support.
func quoteKDL(value string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range value {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r >= 0x7f:
			fmt.Fprintf(&b, "\\u{%x}", r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// Always close, even after a failed write. Retain a partial file rather than
// removing a path that another process could have replaced in the meantime.
func writeConfig(file io.WriteCloser, content string) error {
	n, writeErr := io.WriteString(file, content)
	if writeErr == nil && n != len(content) {
		writeErr = io.ErrShortWrite
	}
	if writeErr != nil {
		writeErr = fmt.Errorf("write config %q (file may be incomplete): %w", config.FileName, writeErr)
	}
	closeErr := file.Close()
	if closeErr != nil {
		closeErr = fmt.Errorf("close config %q (file may be incomplete): %w", config.FileName, closeErr)
	}
	return errors.Join(writeErr, closeErr)
}
