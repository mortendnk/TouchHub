package main

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/urfave/cli/v2"

	"github.com/mortendnk/touchhub/server/internal/api"
	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/safety"
)

// Speaker settings, Bluetooth, recently played, announcements, play
// everywhere, copying presets and quiet hours.

func extraCommands() []*cli.Command {
	return []*cli.Command{
		{
			Name: "bluetooth", Usage: "Bluetooth: pair (make visible for a new phone), select, clear (forget all phones)",
			ArgsUsage: "<device> pair|select|clear", Flags: apiFlags(),
			Action: func(c *cli.Context) error {
				return deviceAction(c, http.MethodPost, "/bluetooth", api.BluetoothRequest{Action: c.Args().Get(1)})
			},
		},
		settingsCommand(),
		recentsCommand(),
		{
			Name: "notify", Usage: "play the gong (or --url) as announcement; the speaker resumes afterwards",
			ArgsUsage: "<device>",
			Flags: append(apiFlags(),
				&cli.StringFlag{Name: "url", Usage: "plain http:// audio URL instead of the gong"},
				&cli.IntFlag{Name: "volume", Usage: "announcement volume (limited like every volume)"},
				&cli.StringFlag{Name: "message", Usage: "text shown on the speaker"}),
			Action: func(c *cli.Context) error {
				req := api.NotifyRequest{URL: c.String("url"), Message: c.String("message")}
				if c.IsSet("volume") {
					v := c.Int("volume")
					req.Volume = &v
				}

				return deviceAction(c, http.MethodPost, "/notify", req)
			},
		},
		{
			Name: "party", Usage: "play everywhere: all online speakers join this one", ArgsUsage: "<device>", Flags: apiFlags(),
			Action: func(c *cli.Context) error { return deviceAction(c, http.MethodPost, "/party", nil) },
		},
		quietHoursCommand(),
	}
}

func onOff(v string) (*bool, error) {
	switch strings.ToLower(v) {
	case "":
		return nil, nil //nolint:nilnil // not given
	case "on", "true", "1", "an":
		b := true
		return &b, nil
	case "off", "false", "0", "aus":
		b := false
		return &b, nil
	}

	return nil, fmt.Errorf("%q: use on or off", v)
}

func settingsCommand() *cli.Command {
	return &cli.Command{
		Name: "settings", Usage: "show or change speaker settings (options go before the device)", ArgsUsage: "<device>",
		Flags: append(apiFlags(),
			&cli.StringFlag{Name: "clock", Usage: "display clock on|off"},
			&cli.StringFlag{Name: "clock-format", Usage: "12, 24 or auto"},
			&cli.IntFlag{Name: "brightness", Usage: "display brightness 0-100"},
			&cli.BoolFlag{Name: "sync-clock", Usage: "set the speaker clock to the server time"},
			&cli.StringFlag{Name: "auto-off", Usage: "standby after inactivity on|off"},
			&cli.StringFlag{Name: "aux-name", Usage: "name of the AUX input"}),
		Action: func(c *cli.Context) error {
			d, err := resolveDevice(c, c.Args().First())
			if err != nil {
				return err
			}

			var req api.SettingsRequest

			if req.ClockEnabled, err = onOff(c.String("clock")); err != nil {
				return err
			}

			if req.AutoOff, err = onOff(c.String("auto-off")); err != nil {
				return err
			}

			req.ClockFormat, req.SyncClock = c.String("clock-format"), c.Bool("sync-clock")

			if c.IsSet("brightness") {
				b := c.Int("brightness")
				req.ClockBrightness = &b
			}

			if c.IsSet("aux-name") {
				n := c.String("aux-name")
				req.AuxName = &n
			}

			var s devices.Settings

			method := http.MethodGet

			var body any
			if req.ClockEnabled != nil || req.AutoOff != nil || req.ClockFormat != "" || req.SyncClock || req.ClockBrightness != nil || req.AuxName != nil {
				method, body = http.MethodPatch, req
			}

			if err := call(c, method, "/devices/"+d.DeviceID+"/settings", body, &s); err != nil {
				return err
			}

			return show(c, s, func(w io.Writer) { printSettings(w, d, s) })
		},
	}
}

func printSettings(w io.Writer, d devices.State, s devices.Settings) {
	fmt.Fprintf(w, "%s (%s)\n", d.Name, d.Type)

	if s.Clock != nil {
		state := "off"
		if s.Clock.Enabled {
			state = "on"
		}

		fmt.Fprintf(w, "  clock display  %s, %sh, brightness %d, speaker time %s\n", state, s.Clock.Format, s.Clock.Brightness, s.Clock.DeviceTime)
	}

	if s.AutoOff != nil {
		fmt.Fprintf(w, "  auto-off       %t\n", *s.AutoOff)
	}

	if s.AuxName != nil {
		fmt.Fprintf(w, "  AUX name       %s\n", *s.AuxName)
	}

	if b := s.Bluetooth; b != nil {
		fmt.Fprintf(w, "  Bluetooth      %s, paired phone: %t, active: %t\n", b.MAC, b.Ready, b.Active)
	} else {
		fmt.Fprintln(w, "  Bluetooth      not available on this model")
	}

	if n := s.Network; n != nil {
		fmt.Fprintf(w, "  Wi-Fi          %s, signal %s, %d MHz, %s\n", n.SSID, n.Signal, n.FrequencyMHz, n.IP)
	}

	for _, c := range s.Components {
		fmt.Fprintf(w, "  %-14s %s %s\n", c.Category, c.Version, c.Serial)
	}
}

func recentsCommand() *cli.Command {
	list := func(c *cli.Context) error {
		d, err := resolveDevice(c, c.Args().First())
		if err != nil {
			return err
		}

		var items []api.RecentItem
		if err := call(c, http.MethodGet, "/devices/"+d.DeviceID+"/recents", nil, &items); err != nil {
			return err
		}

		return show(c, items, func(w io.Writer) {
			for _, it := range items {
				mark := " "
				if !it.Playable {
					mark = "x"
				}

				fmt.Fprintf(w, "%3d %s %-28s %-22s %s\n", it.Index, mark, it.Name, it.Source, it.PlayedAt.Local().Format("02.01. 15:04"))
			}
		})
	}

	return &cli.Command{
		Name: "recents", Usage: "recently played (x = needs the Bose cloud)", ArgsUsage: "<device>", Flags: apiFlags(), Action: list,
		Subcommands: []*cli.Command{
			{Name: "list", ArgsUsage: "<device>", Flags: apiFlags(), Action: list},
			{
				Name: "play", ArgsUsage: "<device> <index>", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					n, err := strconv.Atoi(c.Args().Get(1))
					if err != nil {
						return fmt.Errorf("index missing")
					}

					return deviceAction(c, http.MethodPost, "/recents/play", map[string]int{"index": n})
				},
			},
		},
	}
}

// presetCopyCommand is a subcommand of "preset".
func presetCopyCommand() *cli.Command {
	return &cli.Command{
		Name: "copy", Usage: "copy all six presets to other speakers", ArgsUsage: "<from-device> <to-device>...", Flags: apiFlags(),
		Action: func(c *cli.Context) error {
			from, err := resolveDevice(c, c.Args().First())
			if err != nil {
				return err
			}

			var req api.CopyPresetsRequest

			for _, ref := range c.Args().Tail() {
				d, err := resolveDevice(c, ref)
				if err != nil {
					return err
				}

				req.Targets = append(req.Targets, d.DeviceID)
			}

			var res []api.CopyPresetsResult
			if err := call(c, http.MethodPost, "/devices/"+from.DeviceID+"/presets/copy", req, &res); err != nil {
				return err
			}

			return show(c, res, func(w io.Writer) {
				for _, r := range res {
					if r.Error != "" {
						fmt.Fprintf(w, "  FAIL %s: %s (%d copied)\n", r.DeviceID, r.Error, r.Copied)
						continue
					}

					fmt.Fprintf(w, "  OK   %s: %d presets\n", r.DeviceID, r.Copied)
				}
			})
		},
	}
}

func quietHoursCommand() *cli.Command {
	type answer struct {
		QuietHours safety.QuietHours `json:"quiet_hours"`
		Active     bool              `json:"active"`
		MaxNow     int               `json:"max_volume_now"`
	}

	print := func(c *cli.Context, a answer) error {
		return show(c, a, func(w io.Writer) {
			q := a.QuietHours
			fmt.Fprintf(w, "quiet hours %t, %s-%s, max volume %d, enforce on the speaker %t\n", q.Enabled, q.Start, q.End, q.MaxVolume, q.Enforce)
			fmt.Fprintf(w, "now: active %t, max volume %d\n", a.Active, a.MaxNow)
		})
	}

	return &cli.Command{
		Name: "quiet-hours", Usage: "show or change quiet hours (lower maximum volume at night)",
		Flags: append(apiFlags(),
			&cli.StringFlag{Name: "enabled", Usage: "on|off"},
			&cli.StringFlag{Name: "start", Usage: "HH:MM"},
			&cli.StringFlag{Name: "end", Usage: "HH:MM"},
			&cli.IntFlag{Name: "max", Usage: "maximum volume during quiet hours"},
			&cli.StringFlag{Name: "enforce", Usage: "also turn down the buttons on the speaker: on|off"}),
		Action: func(c *cli.Context) error {
			var a answer
			if err := call(c, http.MethodGet, "/system/quiet-hours", nil, &a); err != nil {
				return err
			}

			changed := false
			q := a.QuietHours

			if v, err := onOff(c.String("enabled")); err != nil {
				return err
			} else if v != nil {
				q.Enabled, changed = *v, true
			}

			if v, err := onOff(c.String("enforce")); err != nil {
				return err
			} else if v != nil {
				q.Enforce, changed = *v, true
			}

			if c.IsSet("start") {
				q.Start, changed = c.String("start"), true
			}

			if c.IsSet("end") {
				q.End, changed = c.String("end"), true
			}

			if c.IsSet("max") {
				q.MaxVolume, changed = c.Int("max"), true
			}

			if changed {
				if err := call(c, http.MethodPut, "/system/quiet-hours", q, &a); err != nil {
					return err
				}
			}

			return print(c, a)
		},
	}
}
