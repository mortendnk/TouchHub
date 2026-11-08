package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/netip"
	"strings"
	"text/tabwriter"

	"github.com/urfave/cli/v2"

	"github.com/mortendnk/touchhub/server/internal/devices"
)

func discoverCommand() *cli.Command {
	return &cli.Command{
		Name:  "discover",
		Usage: "find SoundTouch devices (SSDP, mDNS, optional subnet scan, manual hosts)",
		Flags: []cli.Flag{
			&cli.DurationFlag{Name: "timeout", Value: 5e9, Usage: "multicast listen window"},
			&cli.BoolFlag{Name: "no-ssdp", Usage: "disable UPnP/SSDP"},
			&cli.BoolFlag{Name: "no-mdns", Usage: "disable mDNS"},
			&cli.BoolFlag{Name: "scan", Usage: "probe every host of the local /24 networks"},
			&cli.StringSliceFlag{Name: "subnet", Usage: "scan this CIDR (repeatable, implies --scan)"},
			&cli.StringSliceFlag{Name: "host", Usage: "check this address (repeatable)"},
			&cli.StringFlag{Name: "interface", Usage: "network interface for multicast"},
			&cli.BoolFlag{Name: "json", Usage: "JSON output"},
		},
		Action: func(c *cli.Context) error {
			var subnets []netip.Prefix

			for _, s := range c.StringSlice("subnet") {
				p, err := netip.ParsePrefix(s)
				if err != nil {
					return fmt.Errorf("invalid --subnet %q: %w", s, err)
				}

				subnets = append(subnets, p)
			}

			found, errs := devices.Discover(c.Context, devices.DiscoverOptions{
				Timeout:   c.Duration("timeout"),
				SSDP:      !c.Bool("no-ssdp"),
				MDNS:      !c.Bool("no-mdns"),
				Scan:      c.Bool("scan"),
				Subnets:   subnets,
				Hosts:     c.StringSlice("host"),
				Interface: c.String("interface"),
			})

			for _, err := range errs {
				fmt.Fprintln(c.App.ErrWriter, "warning:", err)
			}

			if c.Bool("json") {
				return writeJSON(c.App.Writer, found)
			}

			printFound(c.App.Writer, found)

			return nil
		},
	}
}

func printFound(w io.Writer, found []devices.Found) {
	if len(found) == 0 {
		fmt.Fprintln(w, "No devices found. Try --scan or --host <ip>.")
		return
	}

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tTYPE\tDEVICE ID\tADDRESS\tCLOUD\tFOUND VIA")

	for _, f := range found {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", f.Name, f.Type, f.DeviceID, f.Endpoint.HTTPAddr(),
			devices.ClassifyMarge(f.MargeURL), strings.Join(f.Methods, ","))
	}

	_ = tw.Flush()
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")

	return enc.Encode(v)
}
