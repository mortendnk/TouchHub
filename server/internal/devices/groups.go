package devices

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/gesellix/bose-soundtouch/pkg/models"

	"github.com/mortendnk/touchhub/server/internal/events"
	"github.com/mortendnk/touchhub/server/internal/store"
)

// ApplyGroup forms a zone with the group's master and members. Members
// that are offline are skipped; the zone is formed with the rest.
func (m *Manager) ApplyGroup(ctx context.Context, g store.Group) error {
	master, err := m.Client(g.MasterID)
	if err != nil {
		return fmt.Errorf("master %s: %w", g.MasterID, err)
	}

	req := models.NewZoneRequest(g.MasterID)

	added := 0

	for _, id := range g.Members {
		if id == g.MasterID {
			continue
		}

		st, err := m.Get(id)
		if err != nil || !st.Online {
			m.log().Info("group member offline, skipped", "group", g.Name, "device", id)
			continue
		}

		req.AddMember(id, st.Host)
		added++
	}

	if added == 0 {
		return fmt.Errorf("no member of %q is online", g.Name)
	}

	if err := master.SetZone(req); err != nil {
		return fmt.Errorf("setZone on %s: %w", g.MasterID, err)
	}

	m.refreshGroup(ctx, g)

	return nil
}

// DissolveGroup ends the zone of the group's master.
func (m *Manager) DissolveGroup(ctx context.Context, g store.Group) error {
	st, err := m.Get(g.MasterID)
	if err != nil {
		return err
	}

	c, err := m.Client(g.MasterID)
	if err != nil {
		return err
	}

	if st.Zone != nil && st.Zone.Role == "master" {
		for _, mem := range st.Zone.Members {
			if mem.DeviceID == g.MasterID {
				continue
			}

			if err := c.RemoveZoneSlave(g.MasterID, mem.DeviceID, mem.IP); err != nil {
				return fmt.Errorf("remove %s: %w", mem.DeviceID, err)
			}
		}
	}

	m.refreshGroup(ctx, g)

	return nil
}

func (m *Manager) refreshGroup(ctx context.Context, g store.Group) {
	for _, id := range append([]string{g.MasterID}, g.Members...) {
		_, _ = m.RefreshNow(ctx, id)
	}
}

// GroupFormed reports whether the master currently leads a zone with all
// online members of the group.
func (m *Manager) GroupFormed(g store.Group) bool {
	st, err := m.Get(g.MasterID)
	if err != nil || st.Zone == nil || st.Zone.Role != "master" {
		return false
	}

	have := make([]string, 0, len(st.Zone.Members))
	for _, mem := range st.Zone.Members {
		have = append(have, mem.DeviceID)
	}

	for _, id := range g.Members {
		if id == g.MasterID {
			continue
		}

		if s, err := m.Get(id); err == nil && s.Online && !slices.Contains(have, id) {
			return false
		}
	}

	return true
}

// KeepGroups re-forms persistent, active groups that fell apart (speaker
// reboot, Wi-Fi loss), at most once per retry interval per group.
func (m *Manager) KeepGroups(ctx context.Context, every time.Duration) {
	lastTry := map[int64]time.Time{}

	t := time.NewTicker(every)
	defer t.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}

		groups, err := m.Store.ListGroups(ctx)
		if err != nil {
			continue
		}

		for _, g := range groups {
			if !g.Persistent || !g.Active || m.GroupFormed(g) {
				continue
			}

			if st, err := m.Get(g.MasterID); err != nil || !st.Online {
				continue
			}

			if time.Since(lastTry[g.ID]) < 2*every {
				continue
			}

			lastTry[g.ID] = time.Now()

			if err := m.ApplyGroup(ctx, g); err != nil {
				m.log().Info("re-forming group failed", "group", g.Name, "err", err)
				continue
			}

			m.log().Info("group re-formed", "group", g.Name)
			m.Hub.Publish(events.Event{Type: events.TypeGroups})
		}
	}
}
