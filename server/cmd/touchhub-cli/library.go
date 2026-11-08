package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/urfave/cli/v2"

	"github.com/mortendnk/touchhub/server/internal/api"
	"github.com/mortendnk/touchhub/server/internal/library"
)

// Music library, queue, announcements and the device functions that need a
// confirmation (stereo pair, Wi-Fi, factory reset).

func libraryCommands() []*cli.Command {
	return []*cli.Command{
		{
			Name: "library", Usage: "music library: TouchHub folder and DLNA servers",
			Subcommands: []*cli.Command{
				{
					Name: "sources", Flags: append(apiFlags(), &cli.BoolFlag{Name: "refresh", Usage: "search the network again"}),
					Action: func(c *cli.Context) error {
						var src []library.Source

						path := "/library/sources"
						if c.Bool("refresh") {
							path += "?refresh=1"
						}

						if err := call(c, http.MethodGet, path, nil, &src); err != nil {
							return err
						}

						return show(c, src, func(w io.Writer) {
							for _, s := range src {
								fmt.Fprintf(w, "%-44s %-6s %s\n", s.ID, s.Kind, s.Name)
							}
						})
					},
				},
				{
					Name: "ls", Usage: "list a folder", ArgsUsage: "[folder-id]",
					Flags: append(apiFlags(), &cli.StringFlag{Name: "source", Value: "local"}),
					Action: func(c *cli.Context) error {
						var items []library.Item

						q := "/library/browse?source=" + urlq(c.String("source")) + "&id=" + urlq(c.Args().First())
						if err := call(c, http.MethodGet, q, nil, &items); err != nil {
							return err
						}

						return show(c, items, func(w io.Writer) {
							for _, it := range items {
								kind := "   "
								if it.Container {
									kind = "dir"
								}

								fmt.Fprintf(w, "%s %-40s %s\n", kind, it.ID, strings.TrimSpace(it.Artist+" "+it.Title))
							}
						})
					},
				},
				{
					Name: "upload", Usage: "upload audio files into a folder", ArgsUsage: "<file>...",
					Flags:  append(apiFlags(), &cli.StringFlag{Name: "dir", Usage: "target folder"}),
					Action: uploadFiles,
				},
				{
					Name: "play", Usage: "play a folder (optionally from one track) on a speaker", ArgsUsage: "<device> <folder-id> [track-id]",
					Flags: append(apiFlags(), &cli.StringFlag{Name: "source", Value: "local"}),
					Action: func(c *cli.Context) error {
						return deviceAction(c, http.MethodPost, "/library/play", api.LibraryPlayRequest{
							Source: c.String("source"), Container: c.Args().Get(1), Item: c.Args().Get(2),
						})
					},
				},
			},
		},
		{
			Name: "queue", Usage: "play queue: next, prev or stop", ArgsUsage: "<device> next|prev|stop", Flags: apiFlags(),
			Action: func(c *cli.Context) error {
				return deviceAction(c, http.MethodPost, "/queue", map[string]string{"action": c.Args().Get(1)})
			},
		},
		{
			Name: "handoff", Usage: "move what a speaker plays to another one (the first switches off)", ArgsUsage: "<from> <to>", Flags: apiFlags(),
			Action: func(c *cli.Context) error {
				to, err := resolveDevice(c, c.Args().Get(1))
				if err != nil {
					return err
				}

				return deviceAction(c, http.MethodPost, "/handoff", api.HandoffRequest{To: to.DeviceID})
			},
		},
		{
			Name: "announce", Usage: "gong (or --url) on several or all speakers; each returns to what it played",
			ArgsUsage: "[device]...",
			Flags:     append(apiFlags(), &cli.StringFlag{Name: "url"}, &cli.IntFlag{Name: "volume"}, &cli.StringFlag{Name: "message"}),
			Action: func(c *cli.Context) error {
				req := api.AnnounceRequest{URL: c.String("url"), Message: c.String("message")}
				if c.IsSet("volume") {
					v := c.Int("volume")
					req.Volume = &v
				}

				for _, ref := range c.Args().Slice() {
					d, err := resolveDevice(c, ref)
					if err != nil {
						return err
					}

					req.DeviceIDs = append(req.DeviceIDs, d.DeviceID)
				}

				var res map[string][]string
				if err := call(c, http.MethodPost, "/announce", req, &res); err != nil {
					return err
				}

				fmt.Fprintf(c.App.Writer, "announcement on %d speaker(s)\n", len(res["devices"]))

				return nil
			},
		},
		{
			Name: "stereo", Usage: "stereo pair of two SoundTouch 10: pair <left> <right> | unpair <left> | show <left>",
			ArgsUsage: "pair|unpair|show <device> [right]", Flags: apiFlags(),
			Action: func(c *cli.Context) error {
				sub, args := c.Args().First(), c.Args().Tail()
				if len(args) == 0 {
					return fmt.Errorf("device missing")
				}

				left, err := resolveDevice(c, args[0])
				if err != nil {
					return err
				}

				switch sub {
				case "pair":
					if len(args) < 2 {
						return fmt.Errorf("right speaker missing")
					}

					right, err := resolveDevice(c, args[1])
					if err != nil {
						return err
					}

					return call(c, http.MethodPost, "/devices/"+left.DeviceID+"/stereo", api.StereoRequest{Right: right.DeviceID}, nil)
				case "unpair":
					return call(c, http.MethodDelete, "/devices/"+left.DeviceID+"/stereo", nil, nil)
				default:
					var st api.StereoState
					if err := call(c, http.MethodGet, "/devices/"+left.DeviceID+"/stereo", nil, &st); err != nil {
						return err
					}

					return show(c, st, func(w io.Writer) {
						fmt.Fprintf(w, "paired %t %s left=%s right=%s\n", st.Paired, st.Name, st.Left, st.Right)
					})
				}
			},
		},
		{
			Name: "wifi", Usage: "add a Wi-Fi network to a configured speaker (it may leave the current network)",
			ArgsUsage: "<device> <ssid>",
			Flags: append(apiFlags(), &cli.StringFlag{Name: "password", EnvVars: []string{"TOUCHHUB_WIFI_PASSWORD"}},
				&cli.StringFlag{Name: "security", Value: "wpa_or_wpa2"}, &cli.BoolFlag{Name: "yes"}),
			Action: func(c *cli.Context) error {
				if !confirm(c, "The speaker may leave its current network and join "+c.Args().Get(1)+".") {
					return fmt.Errorf("aborted")
				}

				return deviceAction(c, http.MethodPost, "/wifi", api.WiFiRequest{
					SSID: c.Args().Get(1), Password: c.String("password"), Security: c.String("security"), Confirm: true,
				})
			},
		},
		{
			Name: "factory-reset", Usage: "back up, then reset a speaker to factory settings", ArgsUsage: "<device>",
			Flags: apiFlags(),
			Action: func(c *cli.Context) error {
				d, err := resolveDevice(c, c.Args().First())
				if err != nil {
					return err
				}

				fmt.Fprintf(c.App.Writer, "Type the speaker name %q to reset it: ", d.Name)

				var typed string
				if _, err := fmt.Fscanln(c.App.Reader, &typed); err != nil && typed == "" {
					return fmt.Errorf("aborted")
				}

				var res map[string]any
				if err := call(c, http.MethodPost, "/devices/"+d.DeviceID+"/factory-reset", api.FactoryResetRequest{ConfirmName: typed}, &res); err != nil {
					return err
				}

				fmt.Fprintln(c.App.Writer, res["next"])

				return nil
			},
		},
	}
}

func urlq(s string) string {
	return strings.NewReplacer("%", "%25", "&", "%26", "#", "%23", " ", "%20", "+", "%2B", "?", "%3F").Replace(s)
}

func uploadFiles(c *cli.Context) error {
	t, err := resolveAPI(c)
	if err != nil {
		return err
	}

	for _, p := range c.Args().Slice() {
		f, err := os.Open(p) //nolint:gosec // file chosen by the user
		if err != nil {
			return err
		}

		var buf bytes.Buffer

		mw := multipart.NewWriter(&buf)

		fw, _ := mw.CreateFormFile("file", filepath.Base(p))
		_, err = io.Copy(fw, f)
		_ = f.Close()

		if err != nil {
			return err
		}

		_ = mw.Close()

		req, _ := http.NewRequestWithContext(c.Context, http.MethodPost, t.base+"/api/v1/library/upload?dir="+urlq(c.String("dir")), &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("X-API-Key", t.key)

		resp, err := (&http.Client{Timeout: 30 * time.Minute}).Do(req)
		if err != nil {
			return err
		}

		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()

		if resp.StatusCode >= 300 {
			var e struct {
				Error string `json:"error"`
			}

			_ = json.Unmarshal(body, &e)

			return fmt.Errorf("%s: %s (%d)", p, e.Error, resp.StatusCode)
		}

		fmt.Fprintf(c.App.Writer, "  OK   %s\n", filepath.Base(p))
	}

	return nil
}
