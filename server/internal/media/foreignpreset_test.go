package media

import (
	"encoding/xml"
	"os"
	"testing"
)

func TestResolveForeignStationFromRealST20Presets(t *testing.T) {
	raw, err := os.ReadFile("../fakedevice/testdata/st20-real/presets.xml")
	if err != nil {
		t.Fatal(err)
	}

	var presets struct {
		Preset []struct {
			ID      int `xml:"id,attr"`
			Content struct {
				Location string `xml:"location,attr"`
			} `xml:"ContentItem"`
		} `xml:"preset"`
	}
	if err := xml.Unmarshal(raw, &presets); err != nil {
		t.Fatal(err)
	}

	if len(presets.Preset) != 6 {
		t.Fatalf("want 6 presets, got %d", len(presets.Preset))
	}

	for _, p := range presets.Preset {
		st, ok := ResolveForeignStation(p.Content.Location)
		if !ok || st.Name == "" || st.StreamURL == "" || st.Via != "soundploy.gmuth.de" {
			t.Errorf("preset %d: %+v ok=%v", p.ID, st, ok)
		}
	}
}

func TestResolveForeignStationRejects(t *testing.T) {
	for _, loc := range []string{
		"", "http://example.com/stream.mp3", "http://x/?data=!!!", "http://x/?data=e30=", // {} has no streamUrl
		"::bad url",
	} {
		if _, ok := ResolveForeignStation(loc); ok {
			t.Errorf("ResolveForeignStation(%q) unexpectedly ok", loc)
		}
	}
}

func TestResolveBoseOrionPresetFromRealST300(t *testing.T) {
	raw, err := os.ReadFile("../fakedevice/testdata/st300-real/presets.xml")
	if err != nil {
		t.Fatal(err)
	}

	var presets struct {
		Preset []struct {
			Content struct {
				Location string `xml:"location,attr"`
			} `xml:"ContentItem"`
		} `xml:"preset"`
	}
	if err := xml.Unmarshal(raw, &presets); err != nil {
		t.Fatal(err)
	}

	if len(presets.Preset) == 0 {
		t.Fatal("no presets in fixture")
	}

	// Bose's own orion adapter URL-escapes the base64 padding (%3D).
	st, ok := ResolveForeignStation(presets.Preset[0].Content.Location)
	if !ok || st.Name != "Radio BOB!" || st.Via != "content.api.bose.io" || st.StreamURL == "" {
		t.Errorf("resolved = %+v ok=%v", st, ok)
	}
}
