package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/universal-api/platform/internal/provider"
	"github.com/universal-api/platform/internal/providerpolicy"
	"github.com/universal-api/platform/providers/brightsky"
	"github.com/universal-api/platform/providers/openmeteo"
	"github.com/universal-api/platform/providers/sunrisesunset"
)

// clearDemoEnv isolates every setting --demo reads or writes. t.Setenv also
// restores them, because newDemoSession changes the process environment.
func clearDemoEnv(t *testing.T) {
	t.Helper()
	names := map[string]bool{}
	for _, entry := range os.Environ() {
		if name, _, _ := strings.Cut(entry, "="); strings.HasPrefix(name, "APP_") {
			names[name] = true
		}
	}
	for _, name := range []string{
		"APP_ENV", "APP_DB_DRIVER", "APP_CACHE_DRIVER", "APP_RELEASE_PROFILE", "APP_DEPLOYMENT_USE", "APP_BIND_HOST", "APP_PORT",
		"APP_DEV_CLIENT_KEY", "APP_PROVIDER_POLICY_FILE", "APP_PROVIDER_QUOTAS_JSON", "APP_REQUIRED_CAPABILITIES", "APP_LOG_LEVEL",
		"APP_ENABLE_OPEN_METEO_FORECAST", "APP_ENABLE_OPEN_METEO_GEOCODING", "APP_ENABLE_OPEN_METEO_AIR_QUALITY", "APP_ENABLE_OPEN_METEO_HISTORY",
		"APP_ENABLE_OPEN_METEO_MARINE", "APP_ENABLE_SUNRISE_SUNSET", "APP_ENABLE_BRIGHT_SKY", "APP_ENABLE_MET_NORWAY", "APP_MET_NORWAY_USER_AGENT",
	} {
		names[name] = true
	}
	for name := range names {
		t.Setenv(name, "")
	}
}

func TestDemoRefusesConflictingSettings(t *testing.T) {
	for name, value := range map[string]string{
		"APP_ENV":                  "production",
		"APP_DB_DRIVER":            "postgres",
		"APP_CACHE_DRIVER":         "redis",
		"APP_RELEASE_PROFILE":      "lean_v1",
		"APP_DEPLOYMENT_USE":       "commercial",
		"APP_DEV_CLIENT_KEY":       "operator-chosen-key-1234567890",
		"APP_PROVIDER_POLICY_FILE": "policy.json",
		"APP_PROVIDER_QUOTAS_JSON": "{}",
	} {
		t.Run(name, func(t *testing.T) {
			clearDemoEnv(t)
			t.Setenv(name, value)
			err := run([]string{"--demo", "--check-config"})
			if err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("want a refusal naming %s, got %v", name, err)
			}
			if os.Getenv(name) != value {
				t.Fatalf("--demo changed the operator's %s", name)
			}
		})
	}
}

func TestDemoFlagCombinations(t *testing.T) {
	clearDemoEnv(t)
	if err := run([]string{"--demo-outage", "open_meteo_forecast", "--check-config"}); err == nil {
		t.Fatal("--demo-outage accepted without --demo")
	}
	if err := run([]string{"--demo", "--service"}); err == nil {
		t.Fatal("--demo accepted as a service")
	}
	if err := run([]string{"--demo", "--check-config"}); err != nil {
		t.Fatalf("demo settings must pass ordinary validation: %v", err)
	}
	if os.Getenv("APP_ENABLE_MET_NORWAY") == "true" {
		t.Fatal("MET Norway enabled without an operator contact")
	}
}

func TestDemoEnablesMETNorwayOnlyWithOperatorContact(t *testing.T) {
	clearDemoEnv(t)
	t.Setenv("APP_MET_NORWAY_USER_AGENT", "example-app/1.0 https://example.invalid/contact")
	if err := run([]string{"--demo", "--check-config"}); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("APP_ENABLE_MET_NORWAY") != "true" {
		t.Fatal("MET Norway not enabled with an operator contact")
	}
}

func TestDemoKeysAreUniquePerRun(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 3; i++ {
		clearDemoEnv(t)
		demo, err := newDemoSession("", io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(demo.key, demoKeyPrefix) || len(demo.key) < 48 || seen[demo.key] {
			t.Fatal("demo key must be long, prefixed and unique per run")
		}
		seen[demo.key] = true
	}
}

func TestDemoPolicyLimitsBrightSkyToInteriorBox(t *testing.T) {
	policies, err := (&demoSession{}).policies()
	if err != nil {
		t.Fatal(err)
	}
	allowed := func(id, product string, lat, lon float64) bool {
		ok, _ := policies.Check(id, providerpolicy.Request{Product: product, DeploymentUse: "noncommercial", Latitude: &lat, Longitude: &lon})
		return ok
	}
	if !allowed("bright_sky", providerpolicy.ProductHourlyForecast, 52.52, 13.405) {
		t.Fatal("Berlin should be eligible")
	}
	for name, at := range map[string][2]float64{"New York": {40.7128, -74.006}, "Warsaw": {52.2297, 21.0122}, "Prague": {50.0755, 14.4378}} {
		if allowed("bright_sky", providerpolicy.ProductHourlyForecast, at[0], at[1]) {
			t.Fatalf("%s must not use Bright Sky", name)
		}
	}
	if allowed("nominatim", providerpolicy.ProductForwardGeocode, 52.52, 13.405) || allowed("us_nws", providerpolicy.ProductHourlyForecast, 40.7128, -74.006) {
		t.Fatal("demo enabled a source outside its list")
	}
}

type demoFixtures struct {
	openMeteo, brightSky, sun atomic.Int32
	hook                      func(*provider.Registry)
}

func newDemoFixtures(t *testing.T) *demoFixtures {
	t.Helper()
	f := &demoFixtures{}
	serve := func(count *atomic.Int32, body func(*http.Request) string) string {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			count.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, body(r))
		}))
		t.Cleanup(server.Close)
		return server.URL
	}
	next := time.Now().UTC().Truncate(time.Hour).Add(time.Hour)
	meteoURL := serve(&f.openMeteo, func(r *http.Request) string {
		q := r.URL.Query()
		return fmt.Sprintf(`{"latitude":%s,"longitude":%s,"utc_offset_seconds":0,"hourly":{"time":[%d,%d],"temperature_2m":[4.5,4.1],"relative_humidity_2m":[70,72],"weather_code":[3,3]}}`,
			q.Get("latitude"), q.Get("longitude"), next.Unix(), next.Add(time.Hour).Unix())
	})
	skyURL := serve(&f.brightSky, func(*http.Request) string {
		return fmt.Sprintf(`{"sources":[{"id":7,"observation_type":"forecast","distance":1200}],"weather":[{"timestamp":%q,"source_id":7,"temperature":2.5,"relative_humidity":80,"condition":"dry","icon":"cloudy"}]}`, next.Format(time.RFC3339))
	})
	sunURL := serve(&f.sun, func(r *http.Request) string {
		q := r.URL.Query()
		date := q.Get("date")
		return fmt.Sprintf(`{"date":%q,"tzid":"America/New_York","lat":%s,"lng":%s,"sun_status":"normal","sunrise":"%sT07:19:00-05:00","sunset":"%sT16:35:00-05:00"}`, date, q.Get("lat"), q.Get("lng"), date, date)
	})
	// Live adapters refuse private addresses, so fixtures need their own client.
	local := &http.Client{Timeout: 5 * time.Second}
	f.hook = func(registry *provider.Registry) {
		registry.Register(openmeteo.NewAdapter(meteoURL).WithHTTPClient(local))
		registry.Register(brightsky.NewAdapter(skyURL, 25000).WithHTTPClient(local))
		registry.Register(sunrisesunset.NewAdapter(sunURL).WithHTTPClient(local))
	}
	return f
}

// screen captures the single write that prints the demo instructions.
type screen chan string

func (s screen) Write(p []byte) (int, error) {
	s <- string(p)
	return len(p), nil
}

// startDemo runs the real gateway on a free loopback port and returns the exact
// text a developer sees.
func startDemo(t *testing.T, outage string, hook func(*provider.Registry)) (string, error) {
	t.Helper()
	clearDemoEnv(t)
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_PORT", strconv.Itoa(probe.Addr().(*net.TCPAddr).Port))
	_ = probe.Close()
	output := make(screen, 1)
	demo, err := newDemoSession(outage, output)
	if err != nil {
		t.Fatal(err)
	}
	demo.registryHook = hook
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runGatewayWith(ctx, func() {}, demo) }()
	select {
	case text := <-output:
		t.Cleanup(func() {
			cancel()
			if err := <-done; err != nil {
				t.Errorf("demo stopped with error: %v", err)
			}
		})
		return text, nil
	case err := <-done:
		cancel()
		return "", err
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("demo start timed out")
		return "", nil
	}
}

var printedRequest = regexp.MustCompile(`curl -H "X-API-Key: ([^"]+)" "([^"]+)"`)

// get sends a request exactly as printed on screen.
func get(t *testing.T, key, url string) (int, []byte) {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if key != "" {
		request.Header.Set("X-API-Key", key)
	}
	response, err := (&http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, body
}

type demoResult struct {
	Data struct {
		SchemaVersion string            `json:"schema_version"`
		Points        []json.RawMessage `json:"points"`
	} `json:"data"`
	Meta struct {
		Provider    string            `json:"provider"`
		Fallback    bool              `json:"fallback"`
		Attribution []json.RawMessage `json:"attribution"`
	} `json:"meta"`
}

func TestDemoPrintedRequestsWork(t *testing.T) {
	fixtures := newDemoFixtures(t)
	text, err := startDemo(t, "", fixtures.hook)
	if err != nil {
		t.Fatal(err)
	}
	requests := printedRequest.FindAllStringSubmatch(text, -1)
	if len(requests) != 3 {
		t.Fatalf("want three printed requests, got %d:\n%s", len(requests), text)
	}
	if status, _ := get(t, "", requests[0][2]); status != http.StatusUnauthorized {
		t.Fatalf("demo answered without a key: %d", status)
	}

	status, body := get(t, requests[0][1], requests[0][2])
	var forecast demoResult
	if err := json.Unmarshal(body, &forecast); err != nil || status != http.StatusOK {
		t.Fatalf("forecast: status %d, %v: %s", status, err, body)
	}
	if forecast.Meta.Provider != "open_meteo_forecast" || forecast.Meta.Fallback || len(forecast.Meta.Attribution) == 0 || len(forecast.Data.Points) == 0 {
		t.Fatalf("unexpected forecast: %s", body)
	}

	status, body = get(t, requests[1][1], requests[1][2])
	var bundle struct {
		Data map[string]demoResult `json:"data"`
	}
	if err := json.Unmarshal(body, &bundle); err != nil || status != http.StatusOK {
		t.Fatalf("datasets: status %d, %v: %s", status, err, body)
	}
	if bundle.Data["forecast"].Meta.Provider != "open_meteo_forecast" || bundle.Data["astronomy"].Meta.Provider != "sunrise_sunset" {
		t.Fatalf("want two data types from two sources: %s", body)
	}
	if fixtures.brightSky.Load() != 0 {
		t.Fatal("Bright Sky was called for New York")
	}
}

// Open-Meteo answers 429 when a shared network has used its free daily limit.
// The Berlin request printed for that case must still succeed.
func TestDemoPrintedAlternativeSurvivesUsedUpFreeLimit(t *testing.T) {
	fixtures := newDemoFixtures(t)
	limited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(limited.Close)
	text, err := startDemo(t, "", func(registry *provider.Registry) {
		fixtures.hook(registry)
		registry.Register(openmeteo.NewAdapter(limited.URL).WithHTTPClient(limited.Client()))
	})
	if err != nil {
		t.Fatal(err)
	}
	requests := printedRequest.FindAllStringSubmatch(text, -1)
	last := requests[len(requests)-1]
	status, body := get(t, last[1], last[2])
	var forecast demoResult
	if err := json.Unmarshal(body, &forecast); err != nil || status != http.StatusOK || forecast.Meta.Provider != "bright_sky" || !forecast.Meta.Fallback {
		t.Fatalf("status %d, %v: %s", status, err, body)
	}
}

func TestDemoOutageFallsBackToSecondSource(t *testing.T) {
	fixtures := newDemoFixtures(t)
	text, err := startDemo(t, "open_meteo_forecast", fixtures.hook)
	if err != nil {
		t.Fatal(err)
	}
	requests := printedRequest.FindAllStringSubmatch(text, -1)
	if len(requests) != 1 || !strings.Contains(text, "failing on purpose") {
		t.Fatalf("simulated outage is not clearly labelled:\n%s", text)
	}
	status, body := get(t, requests[0][1], requests[0][2])
	var forecast demoResult
	if err := json.Unmarshal(body, &forecast); err != nil || status != http.StatusOK {
		t.Fatalf("status %d, %v: %s", status, err, body)
	}
	if forecast.Meta.Provider != "bright_sky" || !forecast.Meta.Fallback || forecast.Data.SchemaVersion != "forecast.v1" {
		t.Fatalf("want a Bright Sky fallback in the same format: %s", body)
	}
	if fixtures.openMeteo.Load() != 0 {
		t.Fatal("a simulated outage must not contact the source")
	}
}

func TestDemoOutageRejectsUnknownSource(t *testing.T) {
	_, err := startDemo(t, "sunrise_sunset", nil)
	if err == nil || !strings.Contains(err.Error(), "bright_sky") || !strings.Contains(err.Error(), "open_meteo_forecast") {
		t.Fatalf("want an error listing the valid sources, got %v", err)
	}
}
