package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/urfave/cli/v2"

	"github.com/mortendnk/touchhub/server/internal/api"
)

// remoteMode reports whether --api points at a running touchhubd.
func remoteMode(c *cli.Context) bool { return c.String("api") != "" }

// callAPI POSTs body to the server and decodes the JSON reply into out.
func callAPI(c *cli.Context, path string, body, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(c.Context, http.MethodPost, strings.TrimSuffix(c.String("api"), "/")+"/api/v1"+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", c.String("api-key"))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server returned %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}

	return json.Unmarshal(data, out)
}

func remoteRequest(c *cli.Context) api.MigrationRequest {
	return api.MigrationRequest{Host: c.Args().First(), TelnetPort: c.Int("telnet-port"), SSHPort: c.Int("ssh-port")}
}
