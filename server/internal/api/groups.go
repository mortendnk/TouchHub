package api

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/mortendnk/touchhub/server/internal/events"
	"github.com/mortendnk/touchhub/server/internal/store"
)

// GroupView is a stored group plus whether it is formed right now.
type GroupView struct {
	store.Group
	Formed bool `json:"formed"`
}

func (s *Server) groupView(g store.Group) GroupView {
	return GroupView{Group: g, Formed: s.Devices.GroupFormed(g)}
}

func (s *Server) listGroups(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListGroups(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}

	out := make([]GroupView, 0, len(list))
	for _, g := range list {
		out = append(out, s.groupView(g))
	}

	writeJSON(w, http.StatusOK, out)
}

func (s *Server) validGroup(g *store.Group) error {
	g.Name = strings.TrimSpace(g.Name)
	if g.Name == "" {
		return errors.New("name required")
	}

	if _, err := s.Devices.Get(g.MasterID); err != nil {
		return fmt.Errorf("master: %w", err)
	}

	members := []string{}

	for _, id := range g.Members {
		if id == g.MasterID || slices.Contains(members, id) {
			continue
		}

		if _, err := s.Devices.Get(id); err != nil {
			return fmt.Errorf("member %s: %w", id, err)
		}

		members = append(members, id)
	}

	if len(members) == 0 {
		return errors.New("a group needs at least one member besides the master")
	}

	g.Members = members

	return nil
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request) {
	var g store.Group
	if !decodeBody(w, r, &g) {
		return
	}

	g.ID, g.Active = 0, false

	if err := s.validGroup(&g); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	id, err := s.Store.SaveGroup(r.Context(), g)
	if err != nil {
		writeErr(w, err)
		return
	}

	g.ID = id
	s.Hub.Publish(events.Event{Type: events.TypeGroups})
	writeJSON(w, http.StatusCreated, s.groupView(g))
}

func (s *Server) loadGroup(w http.ResponseWriter, r *http.Request) (store.Group, bool) {
	id, err := intParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return store.Group{}, false
	}

	g, err := s.Store.GetGroup(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return g, false
	}

	return g, true
}

func (s *Server) updateGroup(w http.ResponseWriter, r *http.Request) {
	old, found := s.loadGroup(w, r)
	if !found {
		return
	}

	var g store.Group
	if !decodeBody(w, r, &g) {
		return
	}

	g.ID, g.Active = old.ID, old.Active

	if err := s.validGroup(&g); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	if _, err := s.Store.SaveGroup(r.Context(), g); err != nil {
		writeErr(w, err)
		return
	}

	s.Hub.Publish(events.Event{Type: events.TypeGroups})
	writeJSON(w, http.StatusOK, s.groupView(g))
}

func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request) {
	g, found := s.loadGroup(w, r)
	if !found {
		return
	}

	if err := s.Store.DeleteGroup(r.Context(), g.ID); err != nil {
		writeErr(w, err)
		return
	}

	s.Hub.Publish(events.Event{Type: events.TypeGroups})
	ok(w)
}

func (s *Server) applyGroup(w http.ResponseWriter, r *http.Request) {
	g, found := s.loadGroup(w, r)
	if !found {
		return
	}

	if err := s.Devices.ApplyGroup(r.Context(), g); err != nil {
		writeErr(w, err)
		return
	}

	g.Active = true
	_ = s.Store.SetGroupActive(r.Context(), g.ID, true)
	s.Hub.Publish(events.Event{Type: events.TypeGroups})
	writeJSON(w, http.StatusOK, s.groupView(g))
}

func (s *Server) dissolveGroup(w http.ResponseWriter, r *http.Request) {
	g, found := s.loadGroup(w, r)
	if !found {
		return
	}

	// Mark inactive first so the keeper does not re-form it meanwhile.
	g.Active = false
	_ = s.Store.SetGroupActive(r.Context(), g.ID, false)

	if err := s.Devices.DissolveGroup(r.Context(), g); err != nil {
		writeErr(w, err)
		return
	}

	s.Hub.Publish(events.Event{Type: events.TypeGroups})
	writeJSON(w, http.StatusOK, s.groupView(g))
}

// groupVolume sets the same level on master and members.
func (s *Server) groupVolume(w http.ResponseWriter, r *http.Request) {
	g, found := s.loadGroup(w, r)
	if !found {
		return
	}

	var req struct {
		Level int `json:"level"`
	}
	if !decodeBody(w, r, &req) {
		return
	}

	var errs []error

	for _, id := range append([]string{g.MasterID}, g.Members...) {
		st, err := s.Devices.Get(id)

		var c interface{ SetVolume(int) error }
		if err == nil {
			c, err = s.Devices.Client(id)
		}

		if err == nil {
			err = c.SetVolume(s.safeVolume(r.Context(), st, req.Level))
		}

		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", id, err))
			continue
		}

		s.Devices.Refresh(id)
	}

	if len(errs) > 0 {
		writeError(w, http.StatusBadGateway, errors.Join(errs...))
		return
	}

	writeJSON(w, http.StatusOK, s.groupView(g))
}
