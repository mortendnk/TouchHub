package main

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/urfave/cli/v2"

	"github.com/mortendnk/touchhub/server/internal/api"
)

// passwordCommand sets the web UI admin password on the server itself.
func passwordCommand() *cli.Command {
	return &cli.Command{
		Name:  "password",
		Usage: "set the web UI admin password (run on the server)",
		Flags: append(serverFlags(),
			&cli.BoolFlag{Name: "generate", Usage: "generate a random password and print it"},
			&cli.BoolFlag{Name: "if-unset", Usage: "only if no password exists yet (installer)"},
		),
		Action: func(c *cli.Context) error {
			a, err := openApp(c)
			if err != nil {
				return err
			}
			defer a.Close()

			if c.Bool("if-unset") && api.AdminPasswordSet(c.Context, a.Store) {
				fmt.Fprintln(c.App.Writer, "(unchanged)")
				return nil
			}

			var pw string

			if c.Bool("generate") {
				if pw, err = api.RandomPassword(); err != nil {
					return err
				}
			} else {
				fmt.Fprint(c.App.Writer, "New password: ")

				line, _ := bufio.NewReader(os.Stdin).ReadString(byte(10))
				pw = strings.TrimSpace(line)
			}

			if err := api.SetAdminPassword(c.Context, a.Store, pw); err != nil {
				return err
			}

			if c.Bool("generate") {
				fmt.Fprintln(c.App.Writer, pw)
			}

			return nil
		},
	}
}

// updateCommand replaces the binaries with a release bundle and restarts
// the service. It runs inside the container as root.
func updateCommand() *cli.Command {
	return &cli.Command{
		Name:  "update",
		Usage: "install a newer release (run as root on the server)",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "version", Value: "latest", Usage: "release tag, e.g. v0.6.0"},
			&cli.StringFlag{Name: "repo", Value: "mortendnk/touchhub"},
			&cli.StringFlag{Name: "bundle", Usage: "local touchhub-linux-<arch>.tar.gz instead of downloading"},
			&cli.StringFlag{Name: "bin-dir", Value: "/usr/local/bin"},
			&cli.BoolFlag{Name: "no-restart"},
		},
		Action: func(c *cli.Context) error {
			work, err := os.MkdirTemp("", "touchhub-update")
			if err != nil {
				return err
			}
			defer func() { _ = os.RemoveAll(work) }()

			bundle := c.String("bundle")
			if bundle == "" {
				if bundle, err = download(c, work); err != nil {
					return err
				}
			}

			if err := extract(bundle, work); err != nil {
				return err
			}

			for _, name := range []string{"touchhubd", "touchhub-cli"} {
				src := filepath.Join(work, name)
				dst := filepath.Join(c.String("bin-dir"), name)

				// Copy next to the target, then rename over it: replacing a
				// running binary this way is safe on Linux.
				tmp := dst + ".new"
				if err := copyFile(src, tmp); err != nil {
					return err
				}

				if err := os.Rename(tmp, dst); err != nil {
					return err
				}
			}

			out, _ := exec.Command(filepath.Join(c.String("bin-dir"), "touchhubd"), "-version").Output()
			fmt.Fprintf(c.App.Writer, "installed %s", out)

			if c.Bool("no-restart") {
				return nil
			}

			return exec.Command("systemctl", "restart", "touchhubd").Run()
		},
	}
}

func download(c *cli.Context, dir string) (string, error) {
	name := "touchhub-linux-" + runtime.GOARCH + ".tar.gz"
	base := "https://github.com/" + c.String("repo") + "/releases/latest/download/"

	if v := c.String("version"); v != "latest" {
		base = "https://github.com/" + c.String("repo") + "/releases/download/" + v + "/"
	}

	client := &http.Client{Timeout: 5 * time.Minute}

	get := func(url, dst string) error {
		req, err := http.NewRequestWithContext(c.Context, http.MethodGet, url, nil)
		if err != nil {
			return err
		}

		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
		}

		f, err := os.Create(dst)
		if err != nil {
			return err
		}

		_, err = io.Copy(f, resp.Body)
		if cerr := f.Close(); err == nil {
			err = cerr
		}

		return err
	}

	bundle := filepath.Join(dir, name)
	if err := get(base+name, bundle); err != nil {
		return "", err
	}

	sumFile := bundle + ".sha256"
	if err := get(base+name+".sha256", sumFile); err != nil {
		return "", err
	}

	want, _ := os.ReadFile(sumFile)

	fields := strings.Fields(string(want))
	if len(fields) == 0 {
		return "", errors.New("empty checksum file")
	}

	got, err := fileSHA256(bundle)
	if err != nil {
		return "", err
	}

	if !strings.EqualFold(got, fields[0]) {
		return "", fmt.Errorf("checksum mismatch: got %s, want %s", got, fields[0])
	}

	fmt.Fprintf(c.App.Writer, "downloaded %s, checksum ok\n", name)

	return bundle, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

func extract(bundle, dir string) error {
	f, err := os.Open(bundle)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}

	tr := tar.NewReader(gz)

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil {
			return err
		}

		name := filepath.Base(hdr.Name)
		if name != "touchhubd" && name != "touchhub-cli" {
			continue
		}

		out, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			return err
		}

		_, err = io.Copy(out, io.LimitReader(tr, 200<<20))
		if cerr := out.Close(); err == nil {
			err = cerr
		}

		if err != nil {
			return err
		}
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}

	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}

	return err
}
