package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/urfave/cli/v2"

	"github.com/mortendnk/touchhub/server/internal/api"
	"github.com/mortendnk/touchhub/server/internal/automation"
	"github.com/mortendnk/touchhub/server/internal/config"
	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/store"
)

// These commands talk to a running touchhubd: the one given by --api, or
// the local one (address from the config, admin key from its database) when
// run on the server itself.

func apiFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "api", Usage: "touchhubd base URL (default: the local server)", EnvVars: []string{"TOUCHHUB_API"}},
		&cli.StringFlag{Name: "api-key", Usage: "API key (default: read from the local server)", EnvVars: []string{"TOUCHHUB_API_KEY"}},
		&cli.StringFlag{Name: "config", Value: "/etc/touchhub/config.yaml", Usage: "local touchhubd configuration", EnvVars: []string{"TOUCHHUB_CONFIG"}},
		&cli.StringFlag{Name: "data-dir", Usage: "override local data directory"},
		&cli.BoolFlag{Name: "json", Usage: "JSON output"},
	}
}

type apiTarget struct {
	base, key string
}

func resolveAPI(c *cli.Context) (apiTarget, error) {
	t := apiTarget{base: strings.TrimSuffix(c.String("api"), "/"), key: c.String("api-key")}
	if t.base != "" && t.key != "" {
		return t, nil
	}

	cfg, err := config.Load(c.String("config"))
	if err != nil {
		return t, fmt.Errorf("no --api given and no local server config: %w", err)
	}

	if v := c.String("data-dir"); v != "" {
		cfg.DataDir = v
	}

	if t.base == "" {
		_, port, err := net.SplitHostPort(cfg.Listen)
		if err != nil {
			return t, err
		}

		t.base = "http://127.0.0.1:" + port
	}

	if t.key == "" {
		st, err := store.Open(cfg.DataDir + "/touchhub.db")
		if err != nil {
			return t, fmt.Errorf("read local API key (run as the touchhub user, or pass --api-key): %w", err)
		}

		t.key, err = api.EnsureAPIKey(c.Context, st)
		_ = st.Close()

		if err != nil {
			return t, err
		}
	}

	return t, nil
}

// call sends a request to /api/v1 and decodes the JSON answer into out.
func call(c *cli.Context, method, path string, body, out any) error {
	t, err := resolveAPI(c)
	if err != nil {
		return err
	}

	var rd io.Reader

	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}

		rd = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(c.Context, method, t.base+"/api/v1"+path, rd)
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", t.key)

	resp, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &e) == nil && e.Error != "" {
			return fmt.Errorf("server: %s (%d)", e.Error, resp.StatusCode)
		}

		return fmt.Errorf("server returned %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}

	if out == nil {
		return nil
	}

	return json.Unmarshal(data, out)
}

// resolveDevice accepts a device ID, a name (case-insensitive) or an address.
func resolveDevice(c *cli.Context, ref string) (devices.State, error) {
	var list []devices.State
	if err := call(c, http.MethodGet, "/devices", nil, &list); err != nil {
		return devices.State{}, err
	}

	for _, d := range list {
		if strings.EqualFold(d.DeviceID, ref) || strings.EqualFold(d.Name, ref) || d.Host == ref {
			return d, nil
		}
	}

	// "Esszimmer" for "SoundTouch Esszimmer", if it is unambiguous.
	var hits []devices.State

	for _, d := range list {
		if ref != "" && strings.Contains(strings.ToLower(d.Name), strings.ToLower(ref)) {
			hits = append(hits, d)
		}
	}

	if len(hits) == 1 {
		return hits[0], nil
	}

	return devices.State{}, fmt.Errorf("no device %q (try `touchhub-cli devices`)", ref)
}

// deviceAction resolves arg 0, posts body to /devices/{id}/<sub> and prints
// the resulting state.
func deviceAction(c *cli.Context, method, sub string, body any) error {
	if c.NArg() < 1 {
		return fmt.Errorf("device missing")
	}

	d, err := resolveDevice(c, c.Args().First())
	if err != nil {
		return err
	}

	var st devices.State
	if err := call(c, method, "/devices/"+d.DeviceID+sub, body, &st); err != nil {
		return err
	}

	return show(c, st, func(w io.Writer) { printState(w, st) })
}

func show(c *cli.Context, v any, text func(io.Writer)) error {
	if c.Bool("json") {
		return writeJSON(c.App.Writer, v)
	}

	text(c.App.Writer)

	return nil
}

func printState(w io.Writer, st devices.State) {
	status := "offline"
	if st.Online {
		status = "online"
	}

	fmt.Fprintf(w, "%s (%s, %s) %s\n", st.Name, st.DeviceID, st.Host, status)

	if np := st.NowPlaying; np != nil {
		switch {
		case np.Standby:
			fmt.Fprintln(w, "  standby")
		default:
			what := firstNonEmpty(np.Station, np.ItemName, np.Track)
			if np.StreamTitle != "" {
				what += " | " + np.StreamTitle
			}

			if what == "" {
				fmt.Fprintf(w, "  %s (%s)\n", np.Source, np.Status)
			} else {
				fmt.Fprintf(w, "  %s: %s (%s)\n", np.Source, what, np.Status)
			}
		}
	}

	if st.Volume != nil {
		mute := ""
		if st.Volume.Muted {
			mute = " (muted)"
		}

		fmt.Fprintf(w, "  volume %d%s\n", st.Volume.Level, mute)
	}

	if st.Zone != nil && st.Zone.Role != "standalone" {
		fmt.Fprintf(w, "  zone: %s of %s\n", st.Zone.Role, st.Zone.Master)
	}
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}

	return ""
}

func devicesCommand() *cli.Command {
	list := func(c *cli.Context) error {
		var all []devices.State
		if err := call(c, http.MethodGet, "/devices", nil, &all); err != nil {
			return err
		}

		return show(c, all, func(w io.Writer) {
			for _, d := range all {
				printState(w, d)
			}
		})
	}

	return &cli.Command{
		Name: "devices", Usage: "list and manage the devices known to the server", Flags: apiFlags(), Action: list,
		Subcommands: []*cli.Command{
			{Name: "list", Usage: "list devices with their state", Flags: apiFlags(), Action: list},
			{
				Name: "add", Usage: "add a device by address", ArgsUsage: "<host>", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					var st devices.State
					if err := call(c, http.MethodPost, "/devices", map[string]string{"host": c.Args().First()}, &st); err != nil {
						return err
					}

					return show(c, st, func(w io.Writer) { printState(w, st) })
				},
			},
			{
				Name: "discover", Usage: "run discovery on the server now", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					var found []devices.Found
					if err := call(c, http.MethodPost, "/devices/discover", nil, &found); err != nil {
						return err
					}

					return show(c, found, func(w io.Writer) { printFound(w, found) })
				},
			},
			{
				Name: "remove", Usage: "forget a device", ArgsUsage: "<device>", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					d, err := resolveDevice(c, c.Args().First())
					if err != nil {
						return err
					}

					return call(c, http.MethodDelete, "/devices/"+d.DeviceID, nil, nil)
				},
			},
		},
	}
}

func controlCommands() []*cli.Command {
	return []*cli.Command{
		{
			Name: "volume", Usage: "set volume: 0-100, +N, -N, mute or unmute", ArgsUsage: "<device> <value>", Flags: apiFlags(),
			Action: func(c *cli.Context) error {
				v := c.Args().Get(1)

				var req api.VolumeRequest

				switch {
				case v == "mute" || v == "unmute":
					m := v == "mute"
					req.Mute = &m
				case strings.HasPrefix(v, "+") || strings.HasPrefix(v, "-"):
					n, err := strconv.Atoi(v)
					if err != nil {
						return err
					}

					req.Delta = &n
				default:
					n, err := strconv.Atoi(v)
					if err != nil {
						return fmt.Errorf("volume must be 0-100, +N, -N, mute or unmute")
					}

					req.Level = &n
				}

				return deviceAction(c, http.MethodPost, "/volume", req)
			},
		},
		{
			Name: "bass", Usage: "set bass level", ArgsUsage: "<device> <level>", Flags: apiFlags(),
			Action: func(c *cli.Context) error {
				n, err := strconv.Atoi(c.Args().Get(1))
				if err != nil {
					return err
				}

				return deviceAction(c, http.MethodPost, "/bass", map[string]int{"level": n})
			},
		},
		{
			Name: "key", Usage: "press a remote key (PLAY_PAUSE, NEXT_TRACK, PRESET_3, ...)", ArgsUsage: "<device> <KEY>", Flags: apiFlags(),
			Action: func(c *cli.Context) error {
				return deviceAction(c, http.MethodPost, "/key", map[string]string{"key": c.Args().Get(1)})
			},
		},
		{
			Name: "power", Usage: "switch on or to standby", ArgsUsage: "<device> on|off", Flags: apiFlags(),
			Action: func(c *cli.Context) error {
				on := c.Args().Get(1)
				if on != "on" && on != "off" {
					return fmt.Errorf("use on or off")
				}

				return deviceAction(c, http.MethodPost, "/power", map[string]bool{"on": on == "on"})
			},
		},
		{
			Name: "source", Usage: "select a source (AUX, BLUETOOTH, PRODUCT, ...)", ArgsUsage: "<device> <SOURCE> [account]", Flags: apiFlags(),
			Action: func(c *cli.Context) error {
				return deviceAction(c, http.MethodPost, "/source", map[string]string{"source": c.Args().Get(1), "source_account": c.Args().Get(2)})
			},
		},
		{
			Name: "rename", Usage: "rename a device", ArgsUsage: "<device> <name>", Flags: apiFlags(),
			Action: func(c *cli.Context) error {
				return deviceAction(c, http.MethodPost, "/name", map[string]string{"name": strings.Join(c.Args().Tail(), " ")})
			},
		},
		{
			Name: "play", Usage: "play a stored station", ArgsUsage: "<device> <station-id>", Flags: apiFlags(),
			Action: func(c *cli.Context) error {
				return deviceAction(c, http.MethodPost, "/play", api.PlayRequest{StationID: c.Args().Get(1)})
			},
		},
		presetCommand(),
	}
}

func presetCommand() *cli.Command {
	slotArg := func(c *cli.Context) (string, error) {
		s := c.Args().Get(1)
		if n, err := strconv.Atoi(s); err != nil || n < 1 || n > 6 {
			return "", fmt.Errorf("slot must be 1 to 6")
		}

		return s, nil
	}

	return &cli.Command{
		Name: "preset", Usage: "hardware presets 1-6",
		Subcommands: []*cli.Command{
			presetCopyCommand(),
			{
				Name: "list", ArgsUsage: "<device>", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					d, err := resolveDevice(c, c.Args().First())
					if err != nil {
						return err
					}

					return show(c, d.Presets, func(w io.Writer) { printPresets(w, d.Presets) })
				},
			},
			{
				Name: "set", Usage: "store a station (or with --now what is playing)", ArgsUsage: "<device> <slot> [station-id]",
				Flags: append(apiFlags(), &cli.BoolFlag{Name: "now", Usage: "store what is playing now"}),
				Action: func(c *cli.Context) error {
					slot, err := slotArg(c)
					if err != nil {
						return err
					}

					return deviceAction(c, http.MethodPut, "/presets/"+slot, api.PresetRequest{StationID: c.Args().Get(2), FromNowPlaying: c.Bool("now")})
				},
			},
			{
				Name: "clear", ArgsUsage: "<device> <slot>", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					slot, err := slotArg(c)
					if err != nil {
						return err
					}

					return deviceAction(c, http.MethodDelete, "/presets/"+slot, nil)
				},
			},
			{
				Name: "play", ArgsUsage: "<device> <slot>", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					slot, err := slotArg(c)
					if err != nil {
						return err
					}

					return deviceAction(c, http.MethodPost, "/presets/"+slot+"/play", nil)
				},
			},
		},
	}
}

func printPresets(w io.Writer, list []devices.PresetSummary) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, p := range list {
		fmt.Fprintf(tw, "  %d\t%s\t%s\t%s\n", p.Slot, p.Name, p.Source, p.StationID)
	}

	_ = tw.Flush()
}

func printStations(w io.Writer, list []api.StationView) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, s := range list {
		fav := " "
		if s.Favorite {
			fav = "*"
		}

		fmt.Fprintf(tw, "%s %s\t%s\t%s\t%s\n", fav, s.ID, s.Name, s.Country, s.Codec)
	}

	_ = tw.Flush()
}

func radioCommand() *cli.Command {
	return &cli.Command{
		Name: "radio", Usage: "search radio-browser.info",
		Subcommands: []*cli.Command{{
			Name: "search", ArgsUsage: "[name]",
			Flags: append(apiFlags(),
				&cli.StringFlag{Name: "country", Usage: "ISO code, e.g. DE"},
				&cli.StringFlag{Name: "tag"}, &cli.StringFlag{Name: "codec"},
				&cli.IntFlag{Name: "limit", Value: 20},
				&cli.BoolFlag{Name: "save", Usage: "store all results as stations"},
			),
			Action: func(c *cli.Context) error {
				q := url.Values{}
				for k, v := range map[string]string{"name": strings.Join(c.Args().Slice(), " "), "country": c.String("country"), "tag": c.String("tag"), "codec": c.String("codec")} {
					if v != "" {
						q.Set(k, v)
					}
				}

				q.Set("limit", strconv.Itoa(c.Int("limit")))

				var found []store.Station
				if err := call(c, http.MethodGet, "/radio/search?"+q.Encode(), nil, &found); err != nil {
					return err
				}

				views := make([]api.StationView, 0, len(found))

				for _, st := range found {
					if c.Bool("save") {
						var v api.StationView
						if err := call(c, http.MethodPost, "/stations", st, &v); err != nil {
							return err
						}

						views = append(views, v)

						continue
					}

					views = append(views, api.StationView{Station: st})
				}

				return show(c, views, func(w io.Writer) { printStations(w, views) })
			},
		}},
	}
}

func stationCommand() *cli.Command {
	return &cli.Command{
		Name: "station", Usage: "stored stations (app presets)",
		Subcommands: []*cli.Command{
			{
				Name: "list", Flags: append(apiFlags(), &cli.BoolFlag{Name: "favorites"}),
				Action: func(c *cli.Context) error {
					var list []api.StationView
					if err := call(c, http.MethodGet, "/stations?favorites="+strconv.FormatBool(c.Bool("favorites")), nil, &list); err != nil {
						return err
					}

					return show(c, list, func(w io.Writer) { printStations(w, list) })
				},
			},
			{
				Name: "add", Usage: "store a custom stream URL", ArgsUsage: "<stream-url>",
				Flags: append(apiFlags(), &cli.StringFlag{Name: "name"}, &cli.StringFlag{Name: "image"}, &cli.BoolFlag{Name: "favorite"}),
				Action: func(c *cli.Context) error {
					var v api.StationView

					st := store.Station{StreamURL: c.Args().First(), Name: c.String("name"), ImageURL: c.String("image"), Favorite: c.Bool("favorite")}
					if err := call(c, http.MethodPost, "/stations", st, &v); err != nil {
						return err
					}

					return show(c, v, func(w io.Writer) { printStations(w, []api.StationView{v}) })
				},
			},
			{
				Name: "favorite", ArgsUsage: "<station-id>", Flags: append(apiFlags(), &cli.BoolFlag{Name: "off"}),
				Action: func(c *cli.Context) error {
					fav := !c.Bool("off")
					return call(c, http.MethodPatch, "/stations/"+c.Args().First(), map[string]bool{"favorite": fav}, nil)
				},
			},
			{
				Name: "rename", ArgsUsage: "<station-id> <name>", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					return call(c, http.MethodPatch, "/stations/"+c.Args().First(), map[string]string{"name": strings.Join(c.Args().Tail(), " ")}, nil)
				},
			},
			{
				Name: "delete", ArgsUsage: "<station-id>", Flags: append(apiFlags(), &cli.BoolFlag{Name: "force", Usage: "even if it is on a preset"}),
				Action: func(c *cli.Context) error {
					return call(c, http.MethodDelete, "/stations/"+c.Args().First()+"?force="+strconv.FormatBool(c.Bool("force")), nil, nil)
				},
			},
		},
	}
}

func groupCommand() *cli.Command {
	byID := func(sub, method string) func(*cli.Context) error {
		return func(c *cli.Context) error {
			var g api.GroupView
			if err := call(c, method, "/groups/"+c.Args().First()+sub, nil, &g); err != nil {
				return err
			}

			return show(c, g, func(w io.Writer) { printGroups(w, []api.GroupView{g}) })
		}
	}

	return &cli.Command{
		Name: "group", Usage: "multiroom groups",
		Subcommands: []*cli.Command{
			{
				Name: "list", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					var list []api.GroupView
					if err := call(c, http.MethodGet, "/groups", nil, &list); err != nil {
						return err
					}

					return show(c, list, func(w io.Writer) { printGroups(w, list) })
				},
			},
			{
				Name: "create", Usage: "create a group (devices by ID or name)",
				Flags: append(apiFlags(),
					&cli.StringFlag{Name: "name", Required: true},
					&cli.StringFlag{Name: "master", Required: true},
					&cli.StringSliceFlag{Name: "member", Required: true, Usage: "repeatable"},
					&cli.BoolFlag{Name: "persistent", Usage: "re-form after reboots"},
				),
				Action: func(c *cli.Context) error {
					master, err := resolveDevice(c, c.String("master"))
					if err != nil {
						return err
					}

					g := store.Group{Name: c.String("name"), MasterID: master.DeviceID, Persistent: c.Bool("persistent")}

					for _, ref := range c.StringSlice("member") {
						d, err := resolveDevice(c, ref)
						if err != nil {
							return err
						}

						g.Members = append(g.Members, d.DeviceID)
					}

					var v api.GroupView
					if err := call(c, http.MethodPost, "/groups", g, &v); err != nil {
						return err
					}

					return show(c, v, func(w io.Writer) { printGroups(w, []api.GroupView{v}) })
				},
			},
			{Name: "apply", ArgsUsage: "<group-id>", Flags: apiFlags(), Action: byID("/apply", http.MethodPost)},
			{Name: "dissolve", ArgsUsage: "<group-id>", Flags: apiFlags(), Action: byID("/dissolve", http.MethodPost)},
			{
				Name: "delete", ArgsUsage: "<group-id>", Flags: apiFlags(),
				Action: func(c *cli.Context) error { return call(c, http.MethodDelete, "/groups/"+c.Args().First(), nil, nil) },
			},
			{
				Name: "volume", ArgsUsage: "<group-id> <level>", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					n, err := strconv.Atoi(c.Args().Get(1))
					if err != nil {
						return err
					}

					return call(c, http.MethodPost, "/groups/"+c.Args().First()+"/volume", map[string]int{"level": n}, nil)
				},
			},
		},
	}
}

func printGroups(w io.Writer, list []api.GroupView) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, g := range list {
		state := "not formed"
		if g.Formed {
			state = "formed"
		}

		fmt.Fprintf(tw, "%d\t%s\tmaster %s\tmembers %s\t%s\n", g.ID, g.Name, g.MasterID, strings.Join(g.Members, ","), state)
	}

	_ = tw.Flush()
}

func systemCommand() *cli.Command {
	return &cli.Command{
		Name: "system", Usage: "server health, logs and API keys",
		Subcommands: []*cli.Command{
			{
				Name: "health", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					var h api.Health
					if err := call(c, http.MethodGet, "/system/health", nil, &h); err != nil {
						return err
					}

					return show(c, h, func(w io.Writer) {
						fmt.Fprintf(w, "%s %s at %s, up %ds, %d/%d devices online\n", h.Status, h.Version, h.PublicURL, h.UptimeSeconds, h.DevicesOnline, h.Devices)
					})
				},
			},
			{
				Name: "logs", Flags: append(apiFlags(), &cli.IntFlag{Name: "limit", Value: 50}),
				Action: func(c *cli.Context) error {
					var logs []api.LogEntry
					if err := call(c, http.MethodGet, "/system/logs?limit="+strconv.Itoa(c.Int("limit")), nil, &logs); err != nil {
						return err
					}

					return show(c, logs, func(w io.Writer) {
						for i := len(logs) - 1; i >= 0; i-- {
							l := logs[i]
							fmt.Fprintf(w, "%s %-5s %s %v\n", l.Time.Local().Format("15:04:05"), l.Level, l.Message, l.Attrs)
						}
					})
				},
			},
			{
				Name: "backup", Usage: "write a tar.gz backup on the server now", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					var r map[string]any
					if err := call(c, http.MethodPost, "/system/backup", nil, &r); err != nil {
						return err
					}

					fmt.Fprintln(c.App.Writer, r["file"])

					return nil
				},
			},
			{
				Name: "restore", Usage: "restore a tar.gz backup into the data directory (stop touchhubd first)", ArgsUsage: "<archive>",
				Flags: append(apiFlags(), &cli.BoolFlag{Name: "yes"}),
				Action: func(c *cli.Context) error {
					cfg, err := config.Load(c.String("config"))
					if err != nil {
						return err
					}

					if v := c.String("data-dir"); v != "" {
						cfg.DataDir = v
					}

					if conn, err := net.DialTimeout("tcp", "127.0.0.1"+cfg.Listen[strings.LastIndex(cfg.Listen, ":"):], time.Second); err == nil {
						_ = conn.Close()
						return fmt.Errorf("touchhubd is running; stop it first (systemctl stop touchhubd)")
					}

					if !confirm(c, fmt.Sprintf("This replaces the data in %s with %s.", cfg.DataDir, c.Args().First())) {
						return fmt.Errorf("aborted")
					}

					if err := automation.Restore(c.Args().First(), cfg.DataDir); err != nil {
						return err
					}

					fmt.Fprintln(c.App.Writer, "restored; start touchhubd again (systemctl start touchhubd)")

					return nil
				},
			},
			{
				Name: "key-create", Usage: "create a client API key", ArgsUsage: "<name>", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					var k api.NewAPIKey
					if err := call(c, http.MethodPost, "/apikeys", map[string]string{"name": strings.Join(c.Args().Slice(), " ")}, &k); err != nil {
						return err
					}

					return show(c, k, func(w io.Writer) { fmt.Fprintln(w, k.Key) })
				},
			},
			{
				Name: "key-list", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					var keys []store.APIKey
					if err := call(c, http.MethodGet, "/apikeys", nil, &keys); err != nil {
						return err
					}

					return show(c, keys, func(w io.Writer) {
						for _, k := range keys {
							fmt.Fprintf(w, "%d\t%s\t%s...\n", k.ID, k.Name, k.Prefix)
						}
					})
				},
			},
			{
				Name: "key-revoke", ArgsUsage: "<key-id>", Flags: apiFlags(),
				Action: func(c *cli.Context) error { return call(c, http.MethodDelete, "/apikeys/"+c.Args().First(), nil, nil) },
			},
			{
				Name: "key-rotate", Usage: "replace the admin key", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					var r map[string]string
					if err := call(c, http.MethodPost, "/system/apikey/rotate", nil, &r); err != nil {
						return err
					}

					fmt.Fprintln(c.App.Writer, r["key"])

					return nil
				},
			},
		},
	}
}
