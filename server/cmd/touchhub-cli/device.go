package main

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/urfave/cli/v2"

	"github.com/mortendnk/touchhub/server/internal/devices"
)

func deviceCommand() *cli.Command {
	return &cli.Command{
		Name:  "device",
		Usage: "inspect and control a single device",
		Subcommands: []*cli.Command{
			{
				Name:      "info",
				Usage:     "show everything a device exposes (read-only)",
				ArgsUsage: "<host[:port]>",
				Flags: []cli.Flag{
					&cli.BoolFlag{Name: "json", Usage: "JSON output"},
					&cli.StringSliceFlag{Name: "server", Usage: "TouchHub base URL, to recognise migrated devices (repeatable)"},
					&cli.BoolFlag{Name: "no-port-probe", Usage: "do not probe telnet (17000) and SSH (22)"},
					&cli.IntFlag{Name: "telnet-port", Value: devices.PortTelnet, Hidden: true},
					&cli.IntFlag{Name: "ssh-port", Value: devices.PortSSH, Hidden: true},
				},
				Action: func(c *cli.Context) error {
					if c.NArg() != 1 {
						return fmt.Errorf("usage: touchhub-cli device info <host[:port]>")
					}

					ep, err := devices.ParseEndpoint(c.Args().First())
					if err != nil {
						return err
					}

					ep.TelnetPort, ep.SSHPort = c.Int("telnet-port"), c.Int("ssh-port")

					r, err := devices.Inspect(c.Context, ep, devices.InspectOptions{
						OwnBases:  c.StringSlice("server"),
						SkipPorts: c.Bool("no-port-probe"),
					})
					if err != nil {
						return err
					}

					if c.Bool("json") {
						return writeJSON(c.App.Writer, r)
					}

					printReport(c.App.Writer, r, !c.Bool("no-port-probe"))

					return nil
				},
			},
		},
	}
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}

	return "no"
}

func printReport(w io.Writer, r *devices.Report, ports bool) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	row := func(k, v string) { fmt.Fprintf(tw, "%s\t%s\n", k, v) }

	row("Name", r.Name)
	row("Type", fmt.Sprintf("%s (profile %s, module %s, variant %s)", r.Type, r.Profile.Key, r.ModuleType, r.Variant))
	row("Device ID", r.DeviceID)
	row("Address", r.Endpoint.HTTPAddr())

	fw := r.Firmware
	if !r.FirmwareOK {
		fw += "  [older than 27.0.6, update recommended]"
	}

	row("Firmware", fw)
	row("Serial", r.Serial)
	row("MACs", strings.Join(r.MACs, ", "))
	row("Cloud (marge)", fmt.Sprintf("%s  [%s]", r.MargeURL, r.MargeState))

	if r.AccountUUID != "" {
		row("Account UUID", r.AccountUUID)
	}

	row("Now playing", r.NowPlaying)

	if r.Volume != nil {
		vol := fmt.Sprintf("%d", *r.Volume)
		if r.Muted {
			vol += " (muted)"
		}

		row("Volume", vol)
	}

	if r.Bass != nil {
		row("Bass", fmt.Sprintf("%d", *r.Bass))
	}

	if r.Zone != "" {
		row("Zone", r.Zone)
	}

	feats := make([]string, 0, len(r.Profile.Features))
	for _, f := range r.Profile.Features {
		feats = append(feats, string(f))
	}

	row("Features", strings.Join(feats, ", "))

	if ports {
		row("Telnet 17000", yesNo(r.Telnet))
		row("SSH 22", yesNo(r.SSH))
	}

	_ = tw.Flush()

	fmt.Fprintln(w, "\nSources:")

	tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, s := range r.Sources {
		fmt.Fprintf(tw, "  %s\t%s\t%s\n", s.Source, s.Account, s.Status)
	}

	_ = tw.Flush()

	fmt.Fprintln(w, "\nPresets:")

	if len(r.Presets) == 0 {
		fmt.Fprintln(w, "  (none)")
	}

	tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, p := range r.Presets {
		target := p.Location
		if p.Station != nil {
			target = p.Station.StreamURL + "  (via " + p.Station.Via + ")"
		}

		fmt.Fprintf(tw, "  %d\t%s\t%s\t%s\n", p.Slot, p.Name, p.Source, target)
	}

	_ = tw.Flush()

	for _, e := range r.Errors {
		fmt.Fprintln(w, "warning:", e)
	}
}
