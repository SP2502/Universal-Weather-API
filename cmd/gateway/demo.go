package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/universal-api/platform/internal/config"
	"github.com/universal-api/platform/internal/database"
	"github.com/universal-api/platform/internal/provider"
	"github.com/universal-api/platform/internal/providerpolicy"
)

const (
	demoKeyID       = "key-demo-1"
	demoKeyPrefix   = "uwa_demo_"
	demoKeyLifetime = 24 * time.Hour
)

// demoBudgets are deliberately small local ceilings for an evaluation run, not
// a statement of any vendor's allowance. Hosted Open-Meteo products share one
// group because they share one upstream allowance.
const demoBudgets = `{
 "open_meteo_forecast":{"per_minute":30,"per_day":300,"unit":"weighted_calls","cost_milli":1000,"group":"open_meteo"},
 "open_meteo_geocoding":{"per_minute":30,"per_day":300,"unit":"weighted_calls","cost_milli":1000,"group":"open_meteo"},
 "open_meteo_air_quality":{"per_minute":30,"per_day":300,"unit":"weighted_calls","cost_milli":1000,"group":"open_meteo"},
 "open_meteo_history":{"per_minute":30,"per_day":300,"unit":"weighted_calls","cost_milli":2000,"group":"open_meteo"},
 "open_meteo_marine":{"per_minute":30,"per_day":300,"unit":"weighted_calls","cost_milli":2000,"group":"open_meteo"},
 "met_norway":{"per_minute":30,"per_day":300},
 "bright_sky":{"per_minute":30,"per_day":300},
 "sunrise_sunset":{"per_minute":30,"per_day":300}
}`

// demoGermany lies wholly inside Germany. It is intentionally smaller than the
// country so the demo never needs, or implies, a reviewed national boundary.
var demoGermany = providerpolicy.Box{MinLatitude: 51.2, MaxLatitude: 53.0, MinLongitude: 9.5, MaxLongitude: 13.5}

// demoSession is one keyless evaluation run. It selects settings and then goes
// through the same validation, policy, quota and routing path as any gateway.
type demoSession struct {
	key    string
	outage string
	output io.Writer
	// registryHook lets tests replace live adapters with local fixtures.
	registryHook func(*provider.Registry)
}

// newDemoSession applies demo settings to this process. A conflicting operator
// setting is an error, never silently overridden: --demo must not be able to
// turn a configured deployment into an evaluation gateway.
func newDemoSession(outage string, output io.Writer) (*demoSession, error) {
	for _, fixed := range []struct{ name, value string }{
		{"APP_ENV", "development"},
		{"APP_DB_DRIVER", "memory"},
		{"APP_CACHE_DRIVER", "memory"},
		{"APP_RELEASE_PROFILE", experimental},
		{"APP_DEPLOYMENT_USE", "noncommercial"},
	} {
		if current := os.Getenv(fixed.name); current != "" && current != fixed.value {
			return nil, fmt.Errorf("--demo requires %s to be unset or %s", fixed.name, fixed.value)
		}
		if err := os.Setenv(fixed.name, fixed.value); err != nil {
			return nil, err
		}
	}
	for _, name := range []string{"APP_DEV_CLIENT_KEY", "APP_PROVIDER_POLICY_FILE", "APP_PROVIDER_QUOTAS_JSON"} {
		if os.Getenv(name) != "" {
			return nil, fmt.Errorf("--demo supplies its own settings; unset %s", name)
		}
	}
	defaults := map[string]string{
		"APP_PROVIDER_QUOTAS_JSON":          demoBudgets,
		"APP_REQUIRED_CAPABILITIES":         "forecast",
		"APP_LOG_LEVEL":                     "ERROR",
		"APP_ENABLE_OPEN_METEO_FORECAST":    "true",
		"APP_ENABLE_OPEN_METEO_GEOCODING":   "true",
		"APP_ENABLE_OPEN_METEO_AIR_QUALITY": "true",
		"APP_ENABLE_OPEN_METEO_HISTORY":     "true",
		"APP_ENABLE_OPEN_METEO_MARINE":      "true",
		"APP_ENABLE_SUNRISE_SUNSET":         "true",
		"APP_ENABLE_BRIGHT_SKY":             "true",
	}
	// MET Norway asks every caller to identify itself. The demo never invents a
	// contact, so this source stays off until the person running it supplies one.
	if os.Getenv("APP_MET_NORWAY_USER_AGENT") != "" {
		defaults["APP_ENABLE_MET_NORWAY"] = "true"
	}
	for name, value := range defaults {
		if os.Getenv(name) != "" {
			continue
		}
		if err := os.Setenv(name, value); err != nil {
			return nil, err
		}
	}
	secret := make([]byte, 24)
	if _, err := rand.Read(secret); err != nil {
		return nil, errors.New("unable to generate a demo client key")
	}
	return &demoSession{key: demoKeyPrefix + hex.EncodeToString(secret), outage: strings.TrimSpace(outage), output: output}, nil
}

// policies enables only the sources used by the demo, on top of the same
// default catalog that keeps every opt-in source disabled elsewhere.
func (d *demoSession) policies() (*providerpolicy.Catalog, error) {
	doc := providerpolicy.DefaultDocument()
	for i := range doc.Rules {
		switch doc.Rules[i].ProviderID {
		case "bright_sky":
			doc.Rules[i].Coverage = providerpolicy.Coverage{Kind: "boxes", Boxes: []providerpolicy.Box{demoGermany}}
			doc.Rules[i].Enabled = true
		case "open_meteo_forecast", "open_meteo_geocoding", "open_meteo_air_quality", "open_meteo_history", "open_meteo_marine", "met_norway", "sunrise_sunset":
			doc.Rules[i].Enabled = true
		}
	}
	return providerpolicy.NewCatalog(doc)
}

// seedKey stores the per-run key. Unlike APP_DEV_CLIENT_KEY it cannot be chosen
// or reused: it is random, read-only, expires, and dies with the process.
func (d *demoSession) seedKey(ctx context.Context, store database.Store) error {
	now := time.Now().UTC()
	expires := now.Add(demoKeyLifetime)
	return store.CreateAPIKey(ctx, &database.APIKey{
		ID:        demoKeyID,
		Name:      "Demo Key",
		KeyPrefix: demoKeyPrefix,
		KeyHash:   database.HashKey(d.key),
		Scopes:    []string{"weather:read", "geocode:read", "forecast:read", "air-quality:read", "history:read", "astronomy:read", "marine:read"},
		IsActive:  true,
		CreatedAt: now,
		ExpiresAt: &expires,
	})
}

// prepareRegistry applies the optional simulated outage. Forecast is the only
// demo product with more than one source, so it is the only one accepted.
func (d *demoSession) prepareRegistry(registry *provider.Registry) error {
	if d.registryHook != nil {
		d.registryHook(registry)
	}
	if d.outage == "" {
		return nil
	}
	forecasts, _ := registry.GetForecastProviders(context.Background())
	ids := make([]string, 0, len(forecasts))
	for _, source := range forecasts {
		id := source.Manifest().ID
		if id == d.outage {
			registry.Register(unavailableForecast{source})
			return nil
		}
		ids = append(ids, id)
	}
	return fmt.Errorf("--demo-outage must name an active forecast source: %s", strings.Join(ids, ", "))
}

// unavailableForecast keeps a source's real manifest, policy and priority but
// fails every fetch, so the ordinary fallback path handles it.
type unavailableForecast struct{ provider.ForecastProvider }

func (unavailableForecast) FetchForecast(context.Context, float64, float64) (*provider.RawForecastResponse, error) {
	return nil, fmt.Errorf("%w: simulated demo outage", provider.ErrProviderUnavailable)
}

// announce prints ready-to-paste requests once the listener is bound. Only
// double quotes are used so the commands work in Bash, PowerShell and cmd.
func (d *demoSession) announce(cfg *config.Config) {
	base := fmt.Sprintf("http://127.0.0.1:%d", cfg.Port)
	today := time.Now().UTC().Format("2006-01-02")
	request := func(path string) string {
		return fmt.Sprintf("  curl -H \"X-API-Key: %s\" \"%s%s\"\n", d.key, base, path)
	}
	var b strings.Builder
	b.WriteString("\nUniversal Weather API demo is running. No sign-up and no provider key needed.\n")
	if d.outage != "" {
		fmt.Fprintf(&b, "\nSimulated outage: %s is failing on purpose. Look for \"fallback\":true and the new \"provider\":\n", d.outage)
		b.WriteString(request("/v1/forecast?lat=52.52&lon=13.405&points=3"))
	} else {
		b.WriteString("\n1. A live forecast for New York:\n")
		b.WriteString(request("/v1/forecast?lat=40.7128&lon=-74.0060&points=3"))
		b.WriteString("\n2. Forecast and sun times in one request:\n")
		b.WriteString(request("/v1/datasets?datasets=forecast,astronomy&lat=40.7128&lon=-74.0060&forecast.points=3&astronomy.date=" + today))
		b.WriteString("   Add air-quality or marine to the datasets list for more.\n")
		b.WriteString("\n3. See failover: stop this demo, then start it again with --demo-outage open_meteo_forecast\n")
		b.WriteString("\nNew York forecast failed? Open-Meteo limits free use per network, so shared office, VPN and cloud\nconnections can run out for the day. Berlin has a second source that takes over:\n")
		b.WriteString(request("/v1/forecast?lat=52.52&lon=13.405&points=3"))
	}
	b.WriteString("\nOn older Windows PowerShell, type curl.exe instead of curl.\n")
	b.WriteString("This key is random, read-only and stops working when the demo stops, or after 24 hours.\n")
	b.WriteString("Evaluation only: Open-Meteo's free service is for noncommercial use, and you must show the attribution in each response.\n")
	if !isLoopbackBind(cfg.BindHost) {
		fmt.Fprintf(&b, "Listening on %s. In Docker, publish the port on 127.0.0.1 so only this computer can reach it.\n", cfg.ListenAddress())
	}
	b.WriteString("Press Ctrl+C to stop.\n\n")
	_, _ = io.WriteString(d.output, b.String())
}
