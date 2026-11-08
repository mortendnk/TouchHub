package main

import (
	"fmt"
	"strings"

	"github.com/urfave/cli/v2"

	"github.com/mortendnk/touchhub/server/internal/cloudemu"
	"github.com/mortendnk/touchhub/server/internal/migrate"
)

func usbCommand() *cli.Command {
	return &cli.Command{
		Name:  "usb",
		Usage: "USB stick assistant (fallback when telnet and SSH are closed)",
		Subcommands: []*cli.Command{{
			Name:      "prepare",
			Usage:     "ERASES the stick: MBR, boot flag, FAT32 (or EXT2), empty remote_services file",
			ArgsUsage: "<drive letter on Windows | /dev/sdX on Linux>",
			Flags: []cli.Flag{
				&cli.BoolFlag{Name: "ext2", Usage: "EXT2 instead of FAT32, for devices that reject FAT (Linux only)"},
				&cli.BoolFlag{Name: "dry-run", Usage: "only show what would happen"},
				&cli.BoolFlag{Name: "yes", Usage: "do not ask for confirmation"},
			},
			Action: func(c *cli.Context) error {
				if c.NArg() != 1 {
					return fmt.Errorf("give exactly one drive")
				}

				plan, err := migrate.PlanUSB(c.Context, c.Args().First(), c.Bool("ext2"))
				if err != nil {
					return err
				}

				w := c.App.Writer
				fmt.Fprintf(w, "Target: %s\nDisk:   %s\nFormat: %s, MBR, boot flag, file remote_services\n", plan.Target, plan.DiskDesc, plan.FS)

				for _, s := range plan.Steps {
					fmt.Fprintf(w, "  $ %s\n", strings.Join(s, " "))
				}

				if plan.Script != "" && plan.OS == "windows" {
					fmt.Fprintf(w, "diskpart script:\n%s", plan.Script)
				}

				if c.Bool("dry-run") {
					return nil
				}

				if !confirm(c, "ALL DATA ON "+plan.DiskDesc+" WILL BE ERASED.") {
					return fmt.Errorf("aborted")
				}

				if err := plan.Execute(c.Context); err != nil {
					return err
				}

				fmt.Fprintln(w, "Stick ready. Next:")

				for i, s := range migrate.USBSteps[1:] {
					fmt.Fprintf(w, "  %d. %s\n", i+1, s)
				}

				return nil
			},
		}},
	}
}

func firmwareCommand() *cli.Command {
	return &cli.Command{
		Name:  "firmware",
		Usage: "approve or revoke a local firmware file for one device (never automatic)",
		Subcommands: []*cli.Command{
			{
				Name: "approve", ArgsUsage: "<device-id> <file.stu>", Flags: append(serverFlags(), &cli.BoolFlag{Name: "yes"}),
				Usage: "offer <file.stu> from the firmware directory to this device on its next update check",
				Action: func(c *cli.Context) error {
					if c.NArg() != 2 {
						return fmt.Errorf("usage: firmware approve <device-id> <file.stu>")
					}

					a, err := openApp(c)
					if err != nil {
						return err
					}
					defer a.Close()

					id, file := strings.ToUpper(c.Args().Get(0)), c.Args().Get(1)
					if !confirm(c, fmt.Sprintf("Device %s will be offered %s on its next update check. A firmware update cannot be undone from TouchHub.", id, file)) {
						return fmt.Errorf("aborted")
					}

					return cloudemu.ApproveFirmware(c.Context, a.Store, a.Config.SWUpdate.FirmwareDir, id, file, "cli")
				},
			},
			{
				Name: "revoke", ArgsUsage: "<device-id>", Flags: serverFlags(),
				Action: func(c *cli.Context) error {
					a, err := openApp(c)
					if err != nil {
						return err
					}
					defer a.Close()

					return cloudemu.RevokeFirmware(c.Context, a.Store, strings.ToUpper(c.Args().First()))
				},
			},
		},
	}
}

func backupCommand() *cli.Command {
	return &cli.Command{
		Name:  "backup",
		Usage: "device backups",
		Subcommands: []*cli.Command{{
			Name: "list", ArgsUsage: "<device-id>", Flags: serverFlags(),
			Action: func(c *cli.Context) error {
				a, err := openApp(c)
				if err != nil {
					return err
				}
				defer a.Close()

				list, err := a.Store.ListBackups(c.Context, strings.ToUpper(c.Args().First()))
				if err != nil {
					return err
				}

				for _, b := range list {
					fmt.Fprintf(c.App.Writer, "#%d  %s  %-13s %s\n", b.ID, b.CreatedAt.Format("2006-01-02 15:04"), b.Reason, b.Path)
				}

				return nil
			},
		}},
	}
}
