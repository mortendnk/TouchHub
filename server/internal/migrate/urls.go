// Package migrate moves unmodified SoundTouch speakers onto TouchHub by
// pointing the four cloud URLs at the server, with backup, verification
// and revert. Methods, in order of preference: telnet on port 17000, SSH
// with an XML edit (remote_services), USB stick assistant.
package migrate

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/mortendnk/touchhub/server/internal/cloudemu"
)

// PrivateCfgPath is the file the firmware reads at boot.
const PrivateCfgPath = "/opt/Bose/etc/SoundTouchSdkPrivateCfg.xml"

// RemoteServicesPath keeps SSH enabled across reboots.
const RemoteServicesPath = "/mnt/nv/remote_services"

// URLs aliases the cloud URL set.
type URLs = cloudemu.URLs

// field order matches the commands gesellix and soundcork send.
type urlField struct {
	name  string
	value func(URLs) string
	set   func(*URLs, string)
}

var urlFields = []urlField{
	{"bmxRegistryUrl", func(u URLs) string { return u.BMX }, func(u *URLs, v string) { u.BMX = v }},
	{"statsServerUrl", func(u URLs) string { return u.Stats }, func(u *URLs, v string) { u.Stats = v }},
	{"margeServerUrl", func(u URLs) string { return u.Marge }, func(u *URLs, v string) { u.Marge = v }},
	{"swUpdateUrl", func(u URLs) string { return u.SwUpdate }, func(u *URLs, v string) { u.SwUpdate = v }},
}

// Validate rejects values that would break the line-oriented telnet shell
// or the XML file.
func Validate(u URLs) error {
	for _, f := range urlFields {
		v := f.value(u)
		if v == "" || strings.ContainsAny(v, " \t\r\n<>&\"'") {
			return fmt.Errorf("%s: invalid value %q", f.name, v)
		}

		p, err := url.Parse(v)
		if err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" {
			return fmt.Errorf("%s: %q is not an absolute http(s) URL", f.name, v)
		}
	}

	return nil
}

// Complete reports whether all four values are set.
func Complete(u URLs) bool {
	return u.Marge != "" && u.BMX != "" && u.SwUpdate != "" && u.Stats != ""
}

var getpdoBlock = regexp.MustCompile(`(?s)(margeServerUrl|statsServerUrl|swUpdateUrl|bmxRegistryUrl)\s*\{\s*text:\s*"([^"]*)"\s*\}`)

// ParseGetpdo reads the URLs out of `getpdo CurrentSystemConfiguration`.
func ParseGetpdo(s string) (URLs, bool) {
	var u URLs

	n := 0

	for _, m := range getpdoBlock.FindAllStringSubmatch(s, -1) {
		for _, f := range urlFields {
			if f.name == m[1] {
				f.set(&u, m[2])
				n++
			}
		}
	}

	return u, n >= 4
}

var cfgElem = regexp.MustCompile(`(?s)<(margeServerUrl|statsServerUrl|swUpdateUrl|bmxRegistryUrl)>\s*([^<]*?)\s*</(margeServerUrl|statsServerUrl|swUpdateUrl|bmxRegistryUrl)>`)

// ParseCfg reads the URLs out of SoundTouchSdkPrivateCfg.xml.
func ParseCfg(xml string) (URLs, bool) {
	var u URLs

	n := 0

	for _, m := range cfgElem.FindAllStringSubmatch(xml, -1) {
		for _, f := range urlFields {
			if f.name == m[1] {
				f.set(&u, unescapeXML(m[2]))
				n++
			}
		}
	}

	return u, n >= 4
}

// RewriteCfg replaces exactly the four URL elements and leaves every other
// byte of the file untouched. It fails when an element is missing, so a
// malformed file is never "fixed" by guessing.
func RewriteCfg(xml string, u URLs) (string, error) {
	if err := Validate(u); err != nil {
		return "", err
	}

	seen := map[string]bool{}

	out := cfgElem.ReplaceAllStringFunc(xml, func(m string) string {
		sub := cfgElem.FindStringSubmatch(m)
		for _, f := range urlFields {
			if f.name == sub[1] {
				seen[f.name] = true
				return "<" + f.name + ">" + f.value(u) + "</" + f.name + ">"
			}
		}

		return m
	})

	for _, f := range urlFields {
		if !seen[f.name] {
			return "", fmt.Errorf("config has no <%s> element", f.name)
		}
	}

	return out, nil
}

func unescapeXML(s string) string {
	return strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&apos;", "'").Replace(s)
}
