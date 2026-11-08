// Command touchhub-cli is the command line companion of touchhubd:
// discovery, device inspection, migration, USB stick preparation and
// diagnostics. Every API action of the server is also available here.
package main

import (
	"fmt"
	"io"
	"log"
	"os"

	"github.com/urfave/cli/v2"

	"github.com/mortendnk/touchhub/server/internal/version"
)

func main() {
	if err := newApp(os.Stdout).Run(os.Args); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func newApp(out io.Writer) *cli.App {
	return &cli.App{
		Name:    "touchhub-cli",
		Usage:   "manage Bose SoundTouch devices with TouchHub",
		Version: version.String(),
		Writer:  out,
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "verbose", Usage: "show library debug logs"},
		},
		Before: func(c *cli.Context) error {
			// The upstream library logs liberally; keep CLI output clean.
			if !c.Bool("verbose") {
				log.SetOutput(io.Discard)
			}

			return nil
		},
		Commands: append([]*cli.Command{
			discoverCommand(),
			deviceCommand(),
			devicesCommand(),
			radioCommand(),
			stationCommand(),
			groupCommand(),
			systemCommand(),
			migrateCommand(),
			usbCommand(),
			firmwareCommand(),
			backupCommand(),
			apikeyCommand(),
			passwordCommand(),
			updateCommand(),
		}, append(append(append(controlCommands(), proCommands()...), extraCommands()...), libraryCommands()...)...),
	}
}
