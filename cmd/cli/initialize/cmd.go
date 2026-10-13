package initialize

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/dector/lampa/internal/config"
	"github.com/urfave/cli/v3"
)

func CreateCliCommand() *cli.Command {
	return &cli.Command{
		Name:  "+init",
		Usage: "create lampa.kdl in the current directory (explicit package ID required)",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:     "package-id",
				Usage:    "application package ID (no automatic detection)",
				Required: true,
			},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.Args().Len() != 0 {
				return fmt.Errorf("+init does not accept positional arguments; use --package-id")
			}
			packageID := c.String("package-id")
			content := "app packageId=" + quoteKDL(packageID) + "\n"
			cfg, err := config.Parse(content)
			if err != nil {
				return fmt.Errorf("invalid --package-id: %w", err)
			}
			if cfg.App.PackageID != packageID {
				return fmt.Errorf("--package-id cannot be represented losslessly as a KDL string")
			}

			// Exclusive creation also refuses directories and symlinks, including
			// dangling symlinks. Do not check existence separately (a race).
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
