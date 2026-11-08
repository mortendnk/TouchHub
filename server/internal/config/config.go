// Package config loads /etc/touchhub/config.yaml.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the server configuration.
type Config struct {
	// Listen is the HTTP listen address for API, web UI and cloud emulation.
	Listen string `yaml:"listen"`
	// PublicURL is the base URL speakers and clients use to reach this
	// server, e.g. http://192.168.178.10:8000. Detected when empty.
	PublicURL string `yaml:"public_url"`
	// DataDir holds the SQLite database, backups and the cloud mirror.
	DataDir string `yaml:"data_dir"`

	Log struct {
		Level string `yaml:"level"` // debug, info, warn, error
		JSON  bool   `yaml:"json"`
	} `yaml:"log"`

	SWUpdate struct {
		// FirmwareDir holds .stu files that may be offered to devices
		// after explicit per-device approval.
		FirmwareDir string `yaml:"firmware_dir"`
	} `yaml:"swupdate"`

	Media struct {
		FFmpeg string `yaml:"ffmpeg"` // path to ffmpeg, default "ffmpeg"
		// TuneInDisabled stops resolving old TuneIn stations through TuneIn.
		TuneInDisabled bool `yaml:"tunein_disabled"`
	} `yaml:"media"`

	Library struct {
		// Dir is the music folder, default <data_dir>/music.
		Dir string `yaml:"dir"`
		// DLNADisabled stops searching the network for media servers.
		DLNADisabled bool `yaml:"dlna_disabled"`
		// MaxUploadMB limits one uploaded file (default 500).
		MaxUploadMB int `yaml:"max_upload_mb"`
	} `yaml:"library"`

	Safety struct {
		// MaxVolume caps every volume set through TouchHub (1-100).
		MaxVolume int `yaml:"max_volume"`
		// MaxVolumeStep is how far one command may raise the volume; larger
		// jumps are cut to this step. 0 disables the limit.
		MaxVolumeStep int `yaml:"max_volume_step"`
	} `yaml:"safety"`

	Metrics struct {
		Enabled bool `yaml:"enabled"` // serve /metrics (Prometheus)
		Public  bool `yaml:"public"`  // without API key (only on trusted networks)
	} `yaml:"metrics"`

	// TimeZone for alarms and the nightly backup, e.g. Europe/Berlin.
	// Empty means the system time zone.
	TimeZone string `yaml:"time_zone"`

	Discovery struct {
		// Disabled stops the periodic SSDP/mDNS search; devices can still
		// be added by address.
		Disabled bool `yaml:"disabled"`
		// IntervalSeconds between searches, default 60.
		IntervalSeconds int `yaml:"interval_seconds"`
		// Hosts are always probed in addition (static addresses).
		Hosts []string `yaml:"hosts"`
	} `yaml:"discovery"`
}

// Default returns the built-in defaults.
func Default() Config {
	var c Config

	c.Listen = ":8000"
	c.DataDir = "/var/lib/touchhub"
	c.Log.Level = "info"
	c.Media.FFmpeg = "ffmpeg"
	c.Safety.MaxVolume = 100
	c.Safety.MaxVolumeStep = 20

	return c
}

// Load reads path (missing file means defaults) and applies TOUCHHUB_*
// environment overrides.
func Load(path string) (Config, error) {
	c := Default()

	if path != "" {
		raw, err := os.ReadFile(path)

		switch {
		case errors.Is(err, os.ErrNotExist):
		case err != nil:
			return c, fmt.Errorf("read config: %w", err)
		default:
			if err := yaml.Unmarshal(raw, &c); err != nil {
				return c, fmt.Errorf("parse %s: %w", path, err)
			}
		}
	}

	for env, dst := range map[string]*string{
		"TOUCHHUB_LISTEN":     &c.Listen,
		"TOUCHHUB_PUBLIC_URL": &c.PublicURL,
		"TOUCHHUB_DATA_DIR":   &c.DataDir,
		"TOUCHHUB_LOG_LEVEL":  &c.Log.Level,
		"TOUCHHUB_FFMPEG":     &c.Media.FFmpeg,
		"TOUCHHUB_TIME_ZONE":  &c.TimeZone,
	} {
		if v := os.Getenv(env); v != "" {
			*dst = v
		}
	}

	if c.SWUpdate.FirmwareDir == "" {
		c.SWUpdate.FirmwareDir = filepath.Join(c.DataDir, "firmware")
	}

	if c.Library.Dir == "" {
		c.Library.Dir = filepath.Join(c.DataDir, "music")
	}

	if c.Library.MaxUploadMB <= 0 {
		c.Library.MaxUploadMB = 500
	}

	return c, c.Validate()
}

// Validate checks the configuration for obvious mistakes.
func (c Config) Validate() error {
	if _, _, err := net.SplitHostPort(c.Listen); err != nil {
		return fmt.Errorf("listen %q: %w", c.Listen, err)
	}

	if c.TimeZone != "" {
		if _, err := time.LoadLocation(c.TimeZone); err != nil {
			return fmt.Errorf("time_zone %q: %w", c.TimeZone, err)
		}
	}

	if c.PublicURL != "" {
		u, err := url.Parse(c.PublicURL)
		if err != nil || u.Scheme != "http" || u.Host == "" {
			// Speakers cannot validate certificates against our CA, so the
			// URL handed to them must be plain http.
			return fmt.Errorf("public_url %q must be an absolute http:// URL", c.PublicURL)
		}
	}

	return nil
}

// ResolvePublicURL returns PublicURL or derives http://<first private IPv4>:<port>.
func (c Config) ResolvePublicURL() (string, error) {
	if c.PublicURL != "" {
		return strings.TrimSuffix(c.PublicURL, "/"), nil
	}

	_, portStr, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return "", err
	}

	port, _ := strconv.Atoi(portStr)

	ip := FirstPrivateIPv4()
	if ip == "" {
		return "", errors.New("cannot detect a LAN IPv4 address; set public_url")
	}

	return fmt.Sprintf("http://%s:%d", ip, port), nil
}

// FirstPrivateIPv4 returns the first RFC1918 address of an up interface.
func FirstPrivateIPv4() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}

	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}

		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok {
				if ip4 := ipn.IP.To4(); ip4 != nil && ip4.IsPrivate() {
					return ip4.String()
				}
			}
		}
	}

	return ""
}

// Location returns the configured time zone (system zone if unset).
func (c Config) Location() *time.Location {
	if c.TimeZone == "" {
		return time.Local
	}

	if l, err := time.LoadLocation(c.TimeZone); err == nil {
		return l
	}

	return time.Local
}
