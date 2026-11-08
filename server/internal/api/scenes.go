package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/mortendnk/touchhub/server/internal/automation"
	"github.com/mortendnk/touchhub/server/internal/events"
	"github.com/mortendnk/touchhub/server/internal/store"
)

func (s *Server) listScenes(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListScenes(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, list)
}

func (s *Server) validScene(sc *store.Scene) error {
	sc.Name = strings.TrimSpace(sc.Name)
	if sc.Name == "" {
		return errors.New("name required")
	}

	if len(sc.Actions) == 0 {
		return errors.New("a scene needs at least one action")
	}

	for i, a := range sc.Actions {
		if _, err := s.Devices.Get(a.DeviceID); err != nil {
			return fmt.Errorf("action %d: device %q: %w", i+1, a.DeviceID, err)
		}

		if a.Preset != 0 && (a.Preset < 1 || a.Preset > 6) {
			return fmt.Errorf("action %d: preset must be 1 to 6", i+1)
		}

		if a.Volume != nil && (*a.Volume < 0 || *a.Volume > 100) {
			return fmt.Errorf("action %d: volume must be 0 to 100", i+1)
		}

		if a.StationID != "" {
			if _, err := s.Store.GetStation(context.Background(), a.StationID); err != nil {
				return fmt.Errorf("action %d: station %q: %w", i+1, a.StationID, err)
			}
		}
	}

	return nil
}

func (s *Server) createScene(w http.ResponseWriter, r *http.Request) {
	var sc store.Scene
	if !decodeBody(w, r, &sc) {
		return
	}

	sc.ID = 0
	s.saveScene(w, r, sc, http.StatusCreated)
}

func (s *Server) saveScene(w http.ResponseWriter, r *http.Request, sc store.Scene, status int) {
	if err := s.validScene(&sc); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	id, err := s.Store.SaveScene(r.Context(), sc)
	if err != nil {
		writeErr(w, err)
		return
	}

	sc.ID = id
	s.Hub.Publish(events.Event{Type: events.TypeScenes})
	writeJSON(w, status, sc)
}

func (s *Server) updateScene(w http.ResponseWriter, r *http.Request) {
	id, err := intParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	var sc store.Scene
	if !decodeBody(w, r, &sc) {
		return
	}

	sc.ID = id
	s.saveScene(w, r, sc, http.StatusOK)
}

func (s *Server) deleteScene(w http.ResponseWriter, r *http.Request) {
	id, err := intParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	if err := s.Store.DeleteScene(r.Context(), id); err != nil {
		writeErr(w, err)
		return
	}

	s.Hub.Publish(events.Event{Type: events.TypeScenes})
	ok(w)
}

// SceneResult is the outcome of running a scene.
type SceneResult struct {
	Scene store.Scene       `json:"scene"`
	Steps []automation.Step `json:"steps"`
	OK    bool              `json:"ok"`
}

// runScene also serves as webhook: POST with an API key runs the scene.
func (s *Server) runScene(w http.ResponseWriter, r *http.Request) {
	id, err := intParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	sc, err := s.Store.GetScene(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}

	s.logger().Info("scene run", "scene", sc.Name, "remote", clientAddr(r), "agent", r.UserAgent())

	steps := s.Scenes.Run(context.WithoutCancel(r.Context()), sc)
	res := SceneResult{Scene: sc, Steps: steps, OK: true}

	for _, st := range steps {
		res.OK = res.OK && st.OK
	}

	writeJSON(w, http.StatusOK, res)
}

// createTVScene stores the "TV-Modus" template for the current devices.
func (s *Server) createTVScene(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !decodeBody(w, r, &req) {
		return
	}

	if strings.TrimSpace(req.Name) == "" {
		req.Name = "TV-Modus"
	}

	sc, err := automation.TVModeScene(req.Name, s.Devices.List())
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	s.saveScene(w, r, sc, http.StatusCreated)
}
