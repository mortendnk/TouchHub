package automation

import (
	"testing"

	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/events"
)

func TestWebhookEvents(t *testing.T) {
	n := &Notifier{}
	state := func(standby bool, station string, vol int) events.Event {
		return events.Event{Type: events.TypeDeviceState, Data: devices.State{
			DeviceID: "D1", Name: "Kitchen", Volume: &devices.VolumeState{Level: vol},
			NowPlaying: &devices.NowPlaying{Standby: standby, Source: "LOCAL_INTERNET_RADIO", Station: station},
		}}
	}

	names := func(e events.Event) []string {
		var out []string
		for _, p := range n.derive(e) {
			out = append(out, p.Event)
		}

		return out
	}

	if got := names(state(true, "", 10)); got != nil {
		t.Fatalf("first state must not fire: %v", got)
	}

	for _, c := range []struct {
		e    events.Event
		want string
	}{
		{state(false, "Radio BOB!", 10), "power.on track.changed"},
		{state(false, "NDR 90,3", 10), "track.changed"},
		{state(false, "NDR 90,3", 14), "volume.changed"},
		{state(true, "", 14), "power.off"},
	} {
		got := ""
		for i, s := range names(c.e) {
			if i > 0 {
				got += " "
			}

			got += s
		}

		if got != c.want {
			t.Errorf("events = %q, want %q", got, c.want)
		}
	}
}
