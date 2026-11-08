// Package cloudemu replaces the Bose SoundTouch cloud for migrated speakers:
// marge (accounts, presets, recents, sources), the BMX content registry with
// the orion LOCAL_INTERNET_RADIO adapter, the software update endpoint and
// the stats sink.
//
// Marge and BMX are served by the handlers of github.com/gesellix/bose-soundtouch
// (soundtouch-service), whose behaviour has been validated against real
// speakers. TouchHub mounts only the speaker-facing routes and adds its own
// swupdate (default "no update", opt-in per device) and stats counters.
package cloudemu

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gesellix/bose-soundtouch/pkg/service/datastore"
	"github.com/gesellix/bose-soundtouch/pkg/service/handlers"
	"github.com/gesellix/bose-soundtouch/pkg/service/setup"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/mortendnk/touchhub/server/internal/store"
)

// Options configures the emulation.
type Options struct {
	PublicURL   string // base URL speakers reach us under, http only
	DataDir     string // cloud mirror lives in <DataDir>/cloud
	FirmwareDir string // .stu files for opt-in updates
	Store       *store.Store
	Logger      *slog.Logger
}

// Emulator is the cloud replacement.
type Emulator struct {
	opts Options
	gs   *handlers.Server
	ds   *datastore.DataStore
	log  *slog.Logger
	sw   *swUpdate
}

// New prepares the emulator and its data directory.
func New(opts Options) (*Emulator, error) {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}

	opts.PublicURL = strings.TrimSuffix(opts.PublicURL, "/")

	cloudDir := filepath.Join(opts.DataDir, "cloud")
	if err := os.MkdirAll(cloudDir, 0o750); err != nil {
		return nil, err
	}

	ds := datastore.NewDataStore(cloudDir)
	gs := handlers.NewServer(ds, setup.NewManager(opts.PublicURL, ds, nil), opts.PublicURL, true, false, false)

	return &Emulator{
		opts: opts,
		gs:   gs,
		ds:   ds,
		log:  opts.Logger.With("component", "cloudemu"),
		sw:   &swUpdate{store: opts.Store, firmwareDir: opts.FirmwareDir, publicURL: opts.PublicURL},
	}, nil
}

// URLs are the four values written into a speaker's configuration.
type URLs struct {
	Marge    string `json:"marge"`
	BMX      string `json:"bmx"`
	SwUpdate string `json:"swupdate"`
	Stats    string `json:"stats"`
}

// URLsFor derives the speaker configuration for a TouchHub base URL. The
// layout matches what the mounted handlers serve (and what gesellix uses),
// so speakers migrated by either tool work with both.
func URLsFor(base string) URLs {
	base = strings.TrimSuffix(base, "/")

	return URLs{
		Marge:    base,
		BMX:      base + "/bmx/registry/v1/services",
		SwUpdate: base + "/updates/soundtouch",
		Stats:    base,
	}
}

// BoseURLs is the factory configuration, used for revert.
var BoseURLs = URLs{
	Marge:    "https://streaming.bose.com",
	BMX:      "https://content.api.bose.io/bmx/registry/v1/services",
	SwUpdate: "https://worldwide.bose.com/updates/soundtouch",
	Stats:    "https://events.api.bosecm.com",
}

// URLs returns the configuration for this instance.
func (e *Emulator) URLs() URLs { return URLsFor(e.opts.PublicURL) }

// Handler returns a router with all speaker-facing cloud routes.
func (e *Emulator) Handler() http.Handler {
	r := chi.NewRouter()
	e.Mount(r)

	return r
}

// Mount registers the cloud routes on r.
func (e *Emulator) Mount(r chi.Router) {
	s := e.gs

	r.Group(func(r chi.Router) {
		r.Use(s.ClientIPMiddleware(), s.OriginMiddleware, middleware.Recoverer, s.PeerObserverMiddleware, e.logUnknown)

		r.Route("/bmx", func(r chi.Router) {
			r.Get("/registry/v1/services", s.HandleBMXRegistry)
			r.Get("/registry/v1/servicesAvailability", s.HandleBMXServicesAvailability)
			r.Route("/tunein", func(r chi.Router) {
				r.Get("/", s.HandleTuneInService)
				r.Get("/v1/playback/station/{stationID}", s.HandleTuneInPlayback)
				r.Get("/v1/playback/episodes/{podcastID}", s.HandleTuneInPodcastInfo)
				r.Get("/v1/playback/episode/{podcastID}", s.HandleTuneInPlaybackPodcast)
				r.Post("/v1/token", s.HandleTuneInToken)
				r.Post("/v1/report", s.HandleTuneInReport)
				r.Get("/v1/navigate", s.HandleTuneInNavigate)
				r.Get("/v1/navigate/*", s.HandleTuneInNavigate)
				r.Get("/v1/search", s.HandleTuneInSearch)
				r.Get("/v1/search/next", s.HandleTuneInSearchNext)
				r.Post("/v1/favorite/{stationID}", s.HandleTuneInFavorite)
				r.Delete("/v1/favorite/{stationID}", s.HandleTuneInDeleteFavorite)
			})
		})

		r.Get("/core02/svc-bmx-adapter-orion/prod/orion", s.HandleOrionService)
		r.Post("/core02/svc-bmx-adapter-orion/prod/orion/token", s.HandleOrionToken)
		r.Get("/core02/svc-bmx-adapter-orion/prod/orion/station", s.HandleOrionPlayback)
		r.Get("/custom/v1/playback/{encodedURL}", s.HandleCustomPlayback)

		r.Route("/streaming", func(r chi.Router) {
			r.Get("/sourceproviders", s.HandleMargeSourceProviders)
			r.Post("/account", s.HandleMargeCreateAccount)
			r.Post("/account/login", s.HandleMargeLogin)
			r.Post("/account/{account}/source", s.HandleMargeAddSource)
			r.Delete("/account/{account}/source/{sourceID}", s.HandleMargeDeleteSource)

			r.Route("/account/{account}", func(r chi.Router) {
				r.Get("/emailaddress", s.HandleMargeGetEmailAddress)
				r.Get("/full", s.HandleMargeAccountFull)
				r.Get("/sources", s.HandleMargeAccountSources)
				r.Get("/devices", s.HandleMargeAccountDevices)
				r.Get("/presets", s.HandleMargeAccountPresets)
				r.Get("/presets/all", s.HandleMargeAccountPresets)
				r.Get("/provider_settings", s.HandleMargeProviderSettings)

				r.Route("/device", func(r chi.Router) {
					r.Post("/", s.HandleMargeAddDevice)
					r.Post("/{device}", s.HandleMargeAddDevice)
					r.Put("/{device}", s.HandleMargeUpdateDevice)
					r.Delete("/{device}", s.HandleMargeRemoveDevice)
					r.Get("/{device}/presets", s.HandleMargePresets)
					r.Post("/{device}/presets/{presetNumber}", s.HandleMargeUpdatePreset)
					r.Put("/{device}/preset/{presetNumber}", s.HandleMargeUpdatePreset)
					r.Delete("/{device}/preset/{presetNumber}", s.HandleMargeRemovePreset)
					r.Get("/{device}/recent", s.HandleMargeRecents)
					r.Get("/{device}/recents", s.HandleMargeRecents)
					r.Post("/{device}/recent", s.HandleMargeAddRecent)
					r.Get("/{device}/group", s.HandleMargeDeviceGroup)
					r.Get("/{device}/group/", s.HandleMargeDeviceGroup)
					r.Get("/{device}/group/server", s.HandleMargeDeviceGroupServer)
					r.Get("/{device}/group/member", s.HandleMargeDeviceGroupMember)
				})

				r.Post("/group", s.HandleMargeAddGroup)
				r.Post("/group/", s.HandleMargeAddGroup)
				r.Post("/group/{groupId}", s.HandleMargeModifyGroup)
				r.Delete("/group/{groupId}", s.HandleMargeDeleteGroup)
				r.Delete("/group", s.HandleMargeDeleteAccountGroups)
				r.Delete("/group/", s.HandleMargeDeleteAccountGroups)
			})

			r.Get("/device/{device}/streaming_token", s.HandleMargeStreamingToken)
			r.Get("/device_setting/account/{account}/device/{device}/device_settings", s.HandleMargeGetDeviceSettings)
			r.Post("/device_setting/account/{account}/device/{device}/device_settings", s.HandleMargeUpdateDeviceSettings)
			r.Get("/software/update/account/{account}", s.HandleMargeSoftwareUpdate)
			r.Post("/support/power_on", e.count("support.power_on", s.HandleMargePowerOn))
			r.Post("/support/customersupport", e.count("support.customersupport", s.HandleMargeCustomerSupport))
			r.Post("/stats/usage", e.count("stats.usage", s.HandleUsageStats))
			r.Post("/stats/error", e.count("stats.error", s.HandleErrorStats))
			r.Post("/music/musicprovider/{providerID}/is_eligible", s.HandleMusicProviderIsEligible)
			r.Post("/music/musicprovider/{providerID}/trial/is_eligible", s.HandleMusicProviderIsEligible)
			r.Get("/resources/api_versions.xml", s.HandleMargeAPIVersions)
		})

		r.Route("/customer", func(r chi.Router) {
			r.Get("/account/{account}", s.HandleMargeAccountProfile)
			r.Post("/account/{account}", s.HandleMargeUpdateAccountProfile)
		})

		r.Route("/oauth", func(r chi.Router) {
			r.Post("/device/{deviceID}/music/musicprovider/{sourceID}/token", s.HandleBoseLegacyToken)
			r.Post("/account/{account}/music/musicprovider/{sourceID}/token/cs", s.HandleBoseAccountToken)
			r.Post("/device/{deviceID}/music/musicprovider/{sourceID}/token/cs1", s.HandleBoseToken)
			r.Post("/device/{deviceID}/music/musicprovider/{sourceID}/token/cs3", s.HandleBoseToken)
		})

		r.Route("/v1", func(r chi.Router) {
			r.Post("/stapp/{deviceId}", e.count("stats.stapp", s.HandleAppEvents))
			r.Post("/scmudc/{deviceId}", e.count("stats.scmudc", s.HandleAppEvents))
			r.Get("/blacklist/{deviceId}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusMethodNotAllowed) })
			r.Get("/auth", s.HandleSpeakerAuth)
		})

		// Own implementation: never offer an update unless approved.
		r.Get("/updates/soundtouch", e.sw.handleIndex)
		r.Get("/updates/files/{token}/{name}", e.sw.handleFile)
	})
}

// count wraps h and increments a stats counter (the stats sink).
func (e *Emulator) count(name string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if e.opts.Store != nil {
			if err := e.opts.Store.IncCounter(context.WithoutCancel(r.Context()), name); err != nil {
				e.log.Warn("stats counter", "err", err)
			}
		}

		h(w, r)
	}
}

// logUnknown logs requests that end in 404 so new speaker calls surface.
func (e *Emulator) logUnknown(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)

		if ww.Status() == http.StatusNotFound || ww.Status() == http.StatusMethodNotAllowed {
			e.log.Info("unhandled cloud request", "method", r.Method, "path", r.URL.Path, "status", ww.Status(), "remote", r.RemoteAddr)
		}
	})
}
