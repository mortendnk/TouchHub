package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/urfave/cli/v2"

	"github.com/mortendnk/touchhub/server/internal/api"
	"github.com/mortendnk/touchhub/server/internal/app"
	"github.com/mortendnk/touchhub/server/internal/config"
	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/migrate"
)

// serverFlags select either the local TouchHub data (config/data-dir) or a
// remote touchhubd (--api/--api-key).
func serverFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "config", Value: "/etc/touchhub/config.yaml", Usage: "touchhubd configuration file", EnvVars: []string{"TOUCHHUB_CONFIG"}},
		&cli.StringFlag{Name: "data-dir", Usage: "override data directory"},
		&cli.StringFlag{Name: "server", Usage: "TouchHub base URL speakers should use, e.g. http://192.168.178.10:8000"},
		&cli.StringFlag{Name: "api", Usage: "run on a remote touchhubd, e.g. http://192.168.178.10:8000", EnvVars: []string{"TOUCHHUB_API"}},
		&cli.StringFlag{Name: "api-key", Usage: "API key of the remote touchhubd", EnvVars: []string{"TOUCHHUB_API_KEY"}},
		&cli.BoolFlag{Name: "json", Usage: "JSON output"},
		&cli.IntFlag{Name: "telnet-port", Value: devices.PortTelnet, Hidden: true},
		&cli.IntFlag{Name: "ssh-port", Value: devices.PortSSH, Hidden: true},
	}
}

func openApp(c *cli.Context) (*app.App, error) {
	cfg, err := config.Load(c.String("config"))
	if err != nil {
		return nil, err
	}

	if v := c.String("data-dir"); v != "" {
		cfg.DataDir = v
	}

	if v := c.String("server"); v != "" {
		cfg.PublicURL = v
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return app.New(cfg, nil)
}

func endpointArg(c *cli.Context) (devices.Endpoint, error) {
	if c.NArg() != 1 {
		return devices.Endpoint{}, fmt.Errorf("expected exactly one device address")
	}

	ep, err := devices.ParseEndpoint(c.Args().First())
	if err != nil {
		return ep, err
	}

	ep.TelnetPort, ep.SSHPort = c.Int("telnet-port"), c.Int("ssh-port")

	return ep, nil
}

// confirm asks for an explicit "yes" unless --yes was given.
func confirm(c *cli.Context, what string) bool {
	if c.Bool("yes") {
		return true
	}

	fmt.Fprintf(c.App.Writer, "%s\nType yes to continue: ", what)

	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')

	return strings.TrimSpace(line) == "yes"
}

// withEngine runs local against the local data, or calls the remote API in
// --api mode and decodes into out.
func withEngine(c *cli.Context, remotePath string, req api.MigrationRequest, out any,
	local func(*app.App, devices.Endpoint) (any, error),
) (any, error) {
	if remoteMode(c) {
		if c.NArg() != 1 {
			return nil, fmt.Errorf("expected exactly one device address")
		}

		return out, callAPI(c, remotePath, req, out)
	}

	a, err := openApp(c)
	if err != nil {
		return nil, err
	}
	defer a.Close()

	ep, err := endpointArg(c)
	if err != nil {
		return nil, err
	}

	return local(a, ep)
}

func targetDesc(c *cli.Context) string {
	if remoteMode(c) {
		return "the TouchHub at " + c.String("api")
	}

	if v := c.String("server"); v != "" {
		return v
	}

	return "this TouchHub"
}

func migrateCommand() *cli.Command {
	yes := &cli.BoolFlag{Name: "yes", Usage: "do not ask for confirmation"}

	return &cli.Command{
		Name:  "migrate",
		Usage: "move speakers onto TouchHub (scan, start, verify, revert)",
		Subcommands: []*cli.Command{
			{
				Name: "scan", Usage: "read-only: state, URLs and the migration method", ArgsUsage: "<host>", Flags: serverFlags(),
				Action: func(c *cli.Context) error {
					v, err := withEngine(c, "/migration/scan", remoteRequest(c), &migrate.ScanResult{},
						func(a *app.App, ep devices.Endpoint) (any, error) { return a.Engine.Scan(c.Context, ep) })
					if err != nil {
						return err
					}

					if c.Bool("json") {
						return writeJSON(c.App.Writer, v)
					}

					printScan(c.App.Writer, v.(*migrate.ScanResult))

					return nil
				},
			},
			{
				Name: "start", Usage: "back up, write URLs, reboot and verify", ArgsUsage: "<host>",
				Flags: append(serverFlags(), yes,
					&cli.StringFlag{Name: "method", Usage: "telnet, ssh or usb (default: automatic)"},
					&cli.BoolFlag{Name: "allow-old-firmware", Usage: "migrate even below 27.0.6"},
					&cli.BoolFlag{Name: "no-import", Usage: "leave radio presets untouched"},
					&cli.BoolFlag{Name: "no-play", Usage: "skip playing preset 1 during verification"},
					&cli.BoolFlag{Name: "persist-ssh", Usage: "keep SSH enabled after a USB migration (insecure)"},
				),
				Action: func(c *cli.Context) error {
					if !confirm(c, fmt.Sprintf("This points %s at %s and reboots it. A backup is taken first; `touchhub-cli migrate revert` undoes it.",
						c.Args().First(), targetDesc(c))) {
						return fmt.Errorf("aborted")
					}

					opts := migrate.MigrateOptions{
						Method: migrate.Method(c.String("method")), AllowOldFirmware: c.Bool("allow-old-firmware"),
						ImportPresets: !c.Bool("no-import"), PlayTest: !c.Bool("no-play"), PersistSSH: c.Bool("persist-ssh"),
					}

					req := remoteRequest(c)
					req.Options = &opts

					v, err := withEngine(c, "/migration/start", req, &migrate.Result{},
						func(a *app.App, ep devices.Endpoint) (any, error) { return a.Engine.Migrate(c.Context, ep, opts) })
					if err != nil {
						return err
					}

					return printResult(c, v.(*migrate.Result))
				},
			},
			{
				Name: "presets", Usage: "restore presets from a backup, radio re-pointed at TouchHub", ArgsUsage: "<host>",
				Flags: append(serverFlags(),
					&cli.Int64Flag{Name: "backup-id", Usage: "backup to restore (default: latest pre-migration)"},
					&cli.BoolFlag{Name: "overwrite", Usage: "also replace presets that are set"},
				),
				Action: func(c *cli.Context) error {
					req := remoteRequest(c)
					req.BackupID, req.Overwrite = c.Int64("backup-id"), c.Bool("overwrite")

					v, err := withEngine(c, "/migration/presets", req, &migrate.PresetRestoreResult{},
						func(a *app.App, ep devices.Endpoint) (any, error) {
							return a.Engine.RestorePresets(c.Context, ep, req.BackupID, req.Overwrite)
						})
					if err != nil {
						return err
					}

					res := v.(*migrate.PresetRestoreResult)
					if c.Bool("json") {
						return writeJSON(c.App.Writer, res)
					}

					fmt.Fprintf(c.App.Writer, "Backup #%d\n", res.BackupID)
					printAxes(c.App.Writer, res.Axes)

					return nil
				},
			},
			{
				Name: "verify", Usage: "check a migrated device", ArgsUsage: "<host>", Flags: serverFlags(),
				Action: func(c *cli.Context) error {
					var axes []migrate.Axis

					v, err := withEngine(c, "/migration/verify", remoteRequest(c), &axes,
						func(a *app.App, ep devices.Endpoint) (any, error) {
							got := a.Engine.Verify(c.Context, ep)
							return &got, nil
						})
					if err != nil {
						return err
					}

					res := *v.(*[]migrate.Axis)
					if c.Bool("json") {
						return writeJSON(c.App.Writer, res)
					}

					printAxes(c.App.Writer, res)

					return nil
				},
			},
			{
				Name: "revert", Usage: "point a device back at Bose or at a backup", ArgsUsage: "<host>",
				Flags: append(serverFlags(), yes,
					&cli.StringFlag{Name: "to", Value: "backup", Usage: "bose or backup"},
					&cli.Int64Flag{Name: "backup-id", Usage: "backup to restore (default: latest pre-migration)"},
					&cli.BoolFlag{Name: "restore-presets", Usage: "also restore the presets from the backup"},
				),
				Action: func(c *cli.Context) error {
					to := c.String("to")
					if to != "bose" && to != "backup" {
						return fmt.Errorf("--to must be bose or backup")
					}

					if !confirm(c, fmt.Sprintf("This rewrites the cloud URLs of %s (%s) and reboots it.", c.Args().First(), to)) {
						return fmt.Errorf("aborted")
					}

					opts := migrate.RevertOptions{Target: to, BackupID: c.Int64("backup-id"), RestorePresets: c.Bool("restore-presets")}
					req := remoteRequest(c)
					req.Revert = &opts

					v, err := withEngine(c, "/migration/revert", req, &migrate.Result{},
						func(a *app.App, ep devices.Endpoint) (any, error) { return a.Engine.Revert(c.Context, ep, opts) })
					if err != nil {
						return err
					}

					return printResult(c, v.(*migrate.Result))
				},
			},
		},
	}
}

func printScan(w io.Writer, r *migrate.ScanResult) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "Device\t%s %q (%s)\n", r.Report.DeviceID, r.Report.Name, r.Report.Type)
	fmt.Fprintf(tw, "Firmware\t%s (ok: %v)\n", r.Report.Firmware, r.FirmwareOK)
	fmt.Fprintf(tw, "State\t%s\n", r.State)
	fmt.Fprintf(tw, "URLs (from %s)\tmarge=%s\n\tbmx=%s\n\tswupdate=%s\n\tstats=%s\n", r.URLSource, r.URLs.Marge, r.URLs.BMX, r.URLs.SwUpdate, r.URLs.Stats)

	methods := make([]string, 0, len(r.Methods))
	for _, m := range r.Methods {
		methods = append(methods, string(m))
	}

	fmt.Fprintf(tw, "Methods\t%s\n", strings.Join(methods, ", "))
	fmt.Fprintf(tw, "Recommended\t%s\n", r.Recommended)
	_ = tw.Flush()

	for _, n := range r.Notes {
		fmt.Fprintln(w, "note:", n)
	}
}

func printAxes(w io.Writer, axes []migrate.Axis) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)

	for _, a := range axes {
		mark := "OK  "
		if !a.OK {
			mark = "FAIL"
		}

		fmt.Fprintf(tw, "  %s\t%s\t%s\n", mark, a.Name, a.Detail)
	}

	_ = tw.Flush()
}

func printResult(c *cli.Context, res *migrate.Result) error {
	if c.Bool("json") {
		if err := writeJSON(c.App.Writer, res); err != nil {
			return err
		}
	} else {
		w := c.App.Writer
		fmt.Fprintf(w, "Status: %s (method %s, run #%d, backup #%d)\n", res.Status, res.Method, res.RunID, res.BackupID)

		if res.Backup != "" {
			fmt.Fprintf(w, "Backup: %s\n", res.Backup)
		}

		printAxes(w, res.Axes)

		for i, n := range res.Next {
			fmt.Fprintf(w, "Next %d: %s\n", i+1, n)
		}

		if res.Error != "" || c.Bool("verbose") {
			fmt.Fprintf(w, "\nLog:\n%s\n", res.Log)
		}
	}

	if res.Status != migrate.StatusSucceeded {
		return cli.Exit("status "+res.Status, 2)
	}

	return nil
}

func apikeyCommand() *cli.Command {
	return &cli.Command{
		Name:  "apikey",
		Usage: "show the API key of the local TouchHub (run on the server)",
		Flags: serverFlags(),
		Action: func(c *cli.Context) error {
			a, err := openApp(c)
			if err != nil {
				return err
			}
			defer a.Close()

			k, err := api.EnsureAPIKey(c.Context, a.Store)
			if err != nil {
				return err
			}

			fmt.Fprintln(c.App.Writer, k)

			return nil
		},
	}
}
