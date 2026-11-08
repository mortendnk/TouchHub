package fakedevice

import (
	"fmt"
	"regexp"
	"strings"
)

// PrivateCfgPath is where the firmware reads its cloud URLs at boot.
const PrivateCfgPath = "/opt/Bose/etc/SoundTouchSdkPrivateCfg.xml"

// RemoteServicesPath makes SSH persistent across reboots when present.
const RemoteServicesPath = "/mnt/nv/remote_services"

// RenderPrivateCfg produces a SoundTouchSdkPrivateCfg.xml like the one
// shipped on stock devices.
func RenderPrivateCfg(u CloudURLs) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<SoundTouchSdkPrivateCfg>
  <margeServerUrl>%s</margeServerUrl>
  <statsServerUrl>%s</statsServerUrl>
  <swUpdateUrl>%s</swUpdateUrl>
  <usePandoraProductionServer>true</usePandoraProductionServer>
  <isZeroconfEnabled>true</isZeroconfEnabled>
  <saveMargeCustomerReport>false</saveMargeCustomerReport>
  <bmxRegistryUrl>%s</bmxRegistryUrl>
</SoundTouchSdkPrivateCfg>
`, esc(u.Marge), esc(u.Stats), esc(u.SwUpdate), esc(u.BMX))
}

var cfgField = regexp.MustCompile(`<(margeServerUrl|statsServerUrl|swUpdateUrl|bmxRegistryUrl)>\s*([^<]*?)\s*</`)

// ParsePrivateCfg extracts the four URLs. ok is false when the file does not
// contain all of them, which a real device would treat as a broken config.
func ParsePrivateCfg(s string) (CloudURLs, bool) {
	var u CloudURLs

	n := 0

	for _, m := range cfgField.FindAllStringSubmatch(s, -1) {
		v := strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">").Replace(m[2])

		switch m[1] {
		case "margeServerUrl":
			u.Marge = v
		case "statsServerUrl":
			u.Stats = v
		case "swUpdateUrl":
			u.SwUpdate = v
		case "bmxRegistryUrl":
			u.BMX = v
		}

		n++
	}

	return u, n == 4
}
