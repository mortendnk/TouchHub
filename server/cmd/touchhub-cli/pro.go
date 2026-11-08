package main

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/urfave/cli/v2"

	"github.com/mortendnk/touchhub/server/internal/api"
	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/store"
)

func optInt(c *cli.Context, name string) *int {
	if !c.IsSet(name) {
		return nil
	}

	v := c.Int(name)

	return &v
}

func printPro(w io.Writer, st devices.State) {
	p := st.Pro
	if p == nil {
		fmt.Fprintf(w, "%s has no soundbar settings\n", st.Name)
		return
	}

	fmt.Fprintf(w, "%s\n", st.Name)
	fmt.Fprintf(w, "  audio mode  %s (%s)\n", p.AudioMode, strings.Join(p.AudioModes, ", "))

	if p.AVSyncDelay != nil {
		fmt.Fprintf(w, "  av sync     %d\n", *p.AVSyncDelay)
	}

	for _, r := range []struct {
		name string
		v    *devices.Range
	}{{"bass", p.Bass}, {"treble", p.Treble}, {"center", p.CenterLevel}, {"rear", p.RearLevel}} {
		if r.v != nil {
			fmt.Fprintf(w, "  %-11s %d (%d..%d, step %d)\n", r.name, r.v.Value, r.v.Min, r.v.Max, r.v.Step)
		}
	}

	fmt.Fprintf(w, "  cec         %s\n  hdmi        %s\n", p.CECMode, p.HDMIAssignment)
}

func proAction(c *cli.Context, sub string, body any) error {
	if c.NArg() < 1 {
		return fmt.Errorf("device missing")
	}

	d, err := resolveDevice(c, c.Args().First())
	if err != nil {
		return err
	}

	var st devices.State
	if body == nil {
		st = d
	} else if err := call(c, http.MethodPost, "/devices/"+d.DeviceID+sub, body, &st); err != nil {
		return err
	}

	return show(c, st, func(w io.Writer) { printPro(w, st) })
}

func proCommands() []*cli.Command {
	return []*cli.Command{
		{
			Name: "soundbar", Usage: "show soundbar settings (ST300 and similar)", ArgsUsage: "<device>", Flags: apiFlags(),
			Action: func(c *cli.Context) error { return proAction(c, "", nil) },
		},
		{
			Name: "audio", Usage: "audio mode (normal, dialog) and AV sync delay", ArgsUsage: "<device>",
			Flags: append(apiFlags(),
				&cli.StringFlag{Name: "mode", Usage: "normal, dialog or a full AUDIO_MODE_* value"},
				&cli.IntFlag{Name: "sync", Usage: "video sync audio delay"},
			),
			Action: func(c *cli.Context) error {
				req := api.AudioRequest{AVSyncDelay: optInt(c, "sync")}
				if m := c.String("mode"); m != "" {
					req.AudioMode = m
					if !strings.HasPrefix(m, "AUDIO_MODE_") {
						req.AudioMode = "AUDIO_MODE_" + strings.ToUpper(m)
					}
				}

				return proAction(c, "/audio", req)
			},
		},
		{
			Name: "tone", Usage: "bass and treble of products with tone controls", ArgsUsage: "<device>",
			Flags: append(apiFlags(), &cli.IntFlag{Name: "bass"}, &cli.IntFlag{Name: "treble"}),
			Action: func(c *cli.Context) error {
				return proAction(c, "/tone", api.ToneRequest{Bass: optInt(c, "bass"), Treble: optInt(c, "treble")})
			},
		},
		{
			Name: "levels", Usage: "center and rear speaker levels", ArgsUsage: "<device>",
			Flags: append(apiFlags(), &cli.IntFlag{Name: "center"}, &cli.IntFlag{Name: "rear"}),
			Action: func(c *cli.Context) error {
				return proAction(c, "/levels", api.LevelsRequest{Center: optInt(c, "center"), Rear: optInt(c, "rear")})
			},
		},
		{
			Name: "cec", Usage: "HDMI-CEC mode (CEC_MODE_ON, CEC_MODE_OFF, CEC_MODE_ALTERNATE)", ArgsUsage: "<device> <mode>", Flags: apiFlags(),
			Action: func(c *cli.Context) error {
				return proAction(c, "/cec", map[string]string{"mode": strings.ToUpper(c.Args().Get(1))})
			},
		},
		{
			Name: "hdmi", Usage: "HDMI input assignment (e.g. HDMI_IN_BUTTON_NONE)", ArgsUsage: "<device> <assignment>", Flags: apiFlags(),
			Action: func(c *cli.Context) error {
				return proAction(c, "/hdmi", map[string]string{"assignment": strings.ToUpper(c.Args().Get(1))})
			},
		},
		sceneCommand(),
		timerCommand(),
	}
}

func sceneCommand() *cli.Command {
	list := func(c *cli.Context) error {
		var scenes []store.Scene
		if err := call(c, http.MethodGet, "/scenes", nil, &scenes); err != nil {
			return err
		}

		return show(c, scenes, func(w io.Writer) {
			for _, s := range scenes {
				fmt.Fprintf(w, "%d\t%s\t%d action(s)\n", s.ID, s.Name, len(s.Actions))
			}
		})
	}

	return &cli.Command{
		Name: "scene", Usage: "scenes such as TV-Modus",
		Subcommands: []*cli.Command{
			{Name: "list", Flags: apiFlags(), Action: list},
			{
				Name: "run", Usage: "run a scene by ID or name", ArgsUsage: "<scene>", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					id, err := resolveScene(c, strings.Join(c.Args().Slice(), " "))
					if err != nil {
						return err
					}

					var res api.SceneResult
					if err := call(c, http.MethodPost, "/scenes/"+strconv.FormatInt(id, 10)+"/run", nil, &res); err != nil {
						return err
					}

					return show(c, res, func(w io.Writer) {
						for _, s := range res.Steps {
							mark := "OK  "
							if !s.OK {
								mark = "FAIL"
							}

							fmt.Fprintf(w, "  %s %s %s\n", mark, s.Name, s.Detail)
						}
					})
				},
			},
			{
				Name: "tv-mode", Usage: "create the TV-Modus scene for the current devices", Flags: append(apiFlags(), &cli.StringFlag{Name: "name", Value: "TV-Modus"}),
				Action: func(c *cli.Context) error {
					var sc store.Scene
					if err := call(c, http.MethodPost, "/scenes/tv-mode", map[string]string{"name": c.String("name")}, &sc); err != nil {
						return err
					}

					return show(c, sc, func(w io.Writer) { fmt.Fprintf(w, "created scene %d %q\n", sc.ID, sc.Name) })
				},
			},
			{
				Name: "delete", ArgsUsage: "<scene>", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					id, err := resolveScene(c, strings.Join(c.Args().Slice(), " "))
					if err != nil {
						return err
					}

					return call(c, http.MethodDelete, "/scenes/"+strconv.FormatInt(id, 10), nil, nil)
				},
			},
		},
	}
}

func resolveScene(c *cli.Context, ref string) (int64, error) {
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		return id, nil
	}

	var scenes []store.Scene
	if err := call(c, http.MethodGet, "/scenes", nil, &scenes); err != nil {
		return 0, err
	}

	for _, s := range scenes {
		if strings.EqualFold(s.Name, ref) {
			return s.ID, nil
		}
	}

	return 0, fmt.Errorf("no scene %q", ref)
}

func timerCommand() *cli.Command {
	return &cli.Command{
		Name: "timer", Usage: "sleep timers and alarms",
		Subcommands: []*cli.Command{
			{
				Name: "list", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					var list []store.Timer
					if err := call(c, http.MethodGet, "/timers", nil, &list); err != nil {
						return err
					}

					return show(c, list, func(w io.Writer) {
						for _, t := range list {
							if t.Kind == "sleep" && t.At != nil {
								fmt.Fprintf(w, "%d\tsleep\t%s\toff at %s\n", t.ID, t.DeviceID, t.At.Local().Format("15:04"))
								continue
							}

							fmt.Fprintf(w, "%d\talarm\t%s\t%s days %v preset %d\n", t.ID, t.DeviceID, t.Time, t.Days, t.Preset)
						}
					})
				},
			},
			{
				Name: "sleep", Usage: "switch a device off in N minutes", ArgsUsage: "<device> <minutes>", Flags: apiFlags(),
				Action: func(c *cli.Context) error {
					d, err := resolveDevice(c, c.Args().First())
					if err != nil {
						return err
					}

					m, err := strconv.Atoi(c.Args().Get(1))
					if err != nil || m < 1 {
						return fmt.Errorf("minutes must be a positive number")
					}

					at := time.Now().Add(time.Duration(m) * time.Minute)

					return call(c, http.MethodPost, "/timers", store.Timer{Kind: "sleep", DeviceID: d.DeviceID, At: &at}, nil)
				},
			},
			{
				Name: "alarm", Usage: "play a preset at a time of day", ArgsUsage: "<device> <HH:MM>",
				Flags: append(apiFlags(),
					&cli.IntFlag{Name: "preset", Value: 1},
					&cli.IntFlag{Name: "volume", Value: 20},
					&cli.StringFlag{Name: "days", Value: "1,2,3,4,5", Usage: "1=Monday .. 7=Sunday"},
				),
				Action: func(c *cli.Context) error {
					d, err := resolveDevice(c, c.Args().First())
					if err != nil {
						return err
					}

					var days []int

					for _, p := range strings.Split(c.String("days"), ",") {
						if n, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
							days = append(days, n)
						}
					}

					vol := c.Int("volume")
					t := store.Timer{Kind: "alarm", DeviceID: d.DeviceID, Time: c.Args().Get(1), Days: days, Preset: c.Int("preset"), Volume: &vol}

					return call(c, http.MethodPost, "/timers", t, nil)
				},
			},
			{
				Name: "delete", ArgsUsage: "<timer-id>", Flags: apiFlags(),
				Action: func(c *cli.Context) error { return call(c, http.MethodDelete, "/timers/"+c.Args().First(), nil, nil) },
			},
		},
	}
}
