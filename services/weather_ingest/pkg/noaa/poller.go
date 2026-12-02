package noaa

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"traumateam/weather_ingest/pkg/models"
)

// FeedMode controls whether WeatherFeedClient operates deterministically offline or polls live NOAA AWC APIs.
type FeedMode string

const (
	FeedModeOffline FeedMode = "offline"
	FeedModeLive    FeedMode = "live"

	DefaultNOAABaseURL   = "https://aviationweather.gov"
	DefaultNOAAUserAgent = "TraumaTeam-HEMS-Dispatch/1.0"
)

// PollerConfig configures outbound NOAA AviationWeather.gov HTTP polling and cache TTL behavior.
type PollerConfig struct {
	Mode           FeedMode
	BaseURL        string
	PollInterval   time.Duration
	CacheTTL       time.Duration
	HTTPTimeout    time.Duration
	MaxRetries     int
	InitialBackoff time.Duration
	UserAgent      string
	HTTPClient     *http.Client
}

// DefaultPollerConfig returns safe offline defaults suitable for deterministic tests and air-gapped bases.
func DefaultPollerConfig() PollerConfig {
	return PollerConfig{
		Mode:           FeedModeOffline,
		BaseURL:        DefaultNOAABaseURL,
		PollInterval:   30 * time.Second,
		CacheTTL:       5 * time.Minute,
		HTTPTimeout:    8 * time.Second,
		MaxRetries:     3,
		InitialBackoff: 200 * time.Millisecond,
		UserAgent:      DefaultNOAAUserAgent,
	}
}

// HTTPFetcher polls NOAA Aviation Weather Center Data API endpoints with retry/backoff and ctx cancellation.
type HTTPFetcher struct {
	baseURL        string
	userAgent      string
	maxRetries     int
	initialBackoff time.Duration
	client         *http.Client
}

// NewHTTPFetcher creates a configured NOAA AWC HTTP fetcher.
func NewHTTPFetcher(cfg PollerConfig) *HTTPFetcher {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = DefaultNOAABaseURL
	}
	ua := strings.TrimSpace(cfg.UserAgent)
	if ua == "" {
		ua = DefaultNOAAUserAgent
	}
	timeout := cfg.HTTPTimeout
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	maxRetries := cfg.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}
	backoff := cfg.InitialBackoff
	if backoff <= 0 {
		backoff = 200 * time.Millisecond
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: timeout}
	}
	return &HTTPFetcher{
		baseURL:        baseURL,
		userAgent:      ua,
		maxRetries:     maxRetries,
		initialBackoff: backoff,
		client:         httpClient,
	}
}

func (f *HTTPFetcher) getWithRetry(ctx context.Context, endpoint string) ([]byte, error) {
	var lastErr error
	backoff := f.initialBackoff

	for attempt := 0; attempt <= f.maxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, fmt.Errorf("build NOAA request: %w", err)
		}
		req.Header.Set("User-Agent", f.userAgent)
		req.Header.Set("Accept", "text/plain, application/json")

		resp, err := f.client.Do(req)
		if err != nil {
			lastErr = err
		} else {
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
			resp.Body.Close()

			if readErr != nil {
				lastErr = readErr
			} else if resp.StatusCode == http.StatusNoContent {
				return nil, nil
			} else if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return body, nil
			} else if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
				lastErr = fmt.Errorf("NOAA AWC transient HTTP %d", resp.StatusCode)
			} else {
				return nil, fmt.Errorf("NOAA AWC HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
			}
		}

		if attempt < f.maxRetries {
			timer := time.NewTimer(backoff)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
			backoff *= 2
		}
	}

	return nil, fmt.Errorf("NOAA AWC fetch failed after %d attempts: %w", f.maxRetries+1, lastErr)
}

// FetchMETARs retrieves and parses raw METAR observations for the given ICAO station IDs.
func (f *HTTPFetcher) FetchMETARs(ctx context.Context, stationIDs []string) ([]*models.METAR, error) {
	if len(stationIDs) == 0 {
		return nil, nil
	}
	norm := make([]string, 0, len(stationIDs))
	for _, id := range stationIDs {
		if s := strings.ToUpper(strings.TrimSpace(id)); s != "" {
			norm = append(norm, s)
		}
	}
	if len(norm) == 0 {
		return nil, nil
	}

	endpoint := fmt.Sprintf("%s/api/data/metar?ids=%s&format=raw", f.baseURL, url.QueryEscape(strings.Join(norm, ",")))
	body, err := f.getWithRetry(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	if len(body) == 0 {
		return nil, nil
	}

	rawLines := extractRawObservations(body, "rawOb")
	parsed := make([]*models.METAR, 0, len(rawLines))
	for _, line := range rawLines {
		m, parseErr := ParseMETAR(line)
		if parseErr != nil {
			// Skip malformed lines safely without aborting the batch
			continue
		}
		if len(m.StationID) < 3 || len(m.StationID) > 5 {
			continue
		}
		// Require at least basic meteorological tokens (altimeter or wind or visibility) to filter garbage text
		if m.AltimeterInHg == 29.92 && m.VisibilitySM == 10.0 && m.WindSpeedKts == 0 && !strings.Contains(line, "KT") && !strings.Contains(line, "SM") && !strings.Contains(line, "A2") && !strings.Contains(line, "A3") && !strings.Contains(line, "Q") {
			continue
		}
		parsed = append(parsed, m)
	}
	return parsed, nil
}

// FetchTAFs retrieves and parses raw TAF forecasts for the given ICAO station IDs.
func (f *HTTPFetcher) FetchTAFs(ctx context.Context, stationIDs []string) ([]*models.TAF, error) {
	if len(stationIDs) == 0 {
		return nil, nil
	}
	norm := make([]string, 0, len(stationIDs))
	for _, id := range stationIDs {
		if s := strings.ToUpper(strings.TrimSpace(id)); s != "" {
			norm = append(norm, s)
		}
	}
	if len(norm) == 0 {
		return nil, nil
	}

	endpoint := fmt.Sprintf("%s/api/data/taf?ids=%s&format=raw", f.baseURL, url.QueryEscape(strings.Join(norm, ",")))
	body, err := f.getWithRetry(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	if len(body) == 0 {
		return nil, nil
	}

	rawBlocks := extractRawObservations(body, "rawTAF")
	parsed := make([]*models.TAF, 0, len(rawBlocks))
	for _, block := range rawBlocks {
		t, parseErr := ParseTAF(block)
		if parseErr != nil {
			continue
		}
		parsed = append(parsed, t)
	}
	return parsed, nil
}

// FetchSIGMETs retrieves and parses active AIRMET/SIGMET advisories from NOAA AWC.
func (f *HTTPFetcher) FetchSIGMETs(ctx context.Context) ([]*models.WeatherHazard, error) {
	endpoint := fmt.Sprintf("%s/api/data/airsigmet?format=raw", f.baseURL)
	body, err := f.getWithRetry(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	if len(body) == 0 {
		return nil, nil
	}

	rawBlocks := extractSIGMETBlocks(body)
	hazards := make([]*models.WeatherHazard, 0, len(rawBlocks))
	for _, block := range rawBlocks {
		h, parseErr := ParseSIGMET(block)
		if parseErr != nil {
			continue
		}
		hazards = append(hazards, h)
	}
	return hazards, nil
}

func extractRawObservations(body []byte, jsonField string) []string {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var records []map[string]interface{}
		if err := json.Unmarshal(body, &records); err == nil {
			out := make([]string, 0, len(records))
			for _, rec := range records {
				if val, ok := rec[jsonField].(string); ok && strings.TrimSpace(val) != "" {
					out = append(out, strings.TrimSpace(val))
				}
			}
			return out
		}
	}
	lines := strings.Split(strings.ReplaceAll(trimmed, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if s := strings.TrimSpace(l); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func extractSIGMETBlocks(body []byte) []string {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var records []map[string]interface{}
		if err := json.Unmarshal(body, &records); err == nil {
			out := make([]string, 0, len(records))
			for _, rec := range records {
				for _, key := range []string{"rawAirSigmet", "rawSigmet", "rawText"} {
					if val, ok := rec[key].(string); ok && strings.TrimSpace(val) != "" {
						out = append(out, strings.TrimSpace(val))
						break
					}
				}
			}
			return out
		}
	}
	normalized := strings.ReplaceAll(trimmed, "\r\n", "\n")
	rawParts := strings.Split(normalized, "\n\n")
	out := make([]string, 0, len(rawParts))
	for _, part := range rawParts {
		if s := strings.TrimSpace(part); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func metarSignature(m *models.METAR) string {
	if m == nil {
		return ""
	}
	return m.RawText + "|" + m.ObservationTimeUTC.UTC().Format(time.RFC3339)
}

// ConfigurePoller configures live/offline mode and outbound HTTP fetcher settings on WeatherFeedClient.
func (c *WeatherFeedClient) ConfigurePoller(cfg PollerConfig) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cfg.Mode != FeedModeLive {
		cfg.Mode = FeedModeOffline
	}
	if cfg.CacheTTL <= 0 {
		cfg.CacheTTL = 5 * time.Minute
	}
	c.pollerCfg = cfg
	if cfg.Mode == FeedModeLive {
		c.httpFetcher = NewHTTPFetcher(cfg)
	} else {
		c.httpFetcher = nil
	}
}

// PollOnce refreshes observations (in live mode) and returns ONLY METARs whose RawText or
// ObservationTimeUTC changed since the previous broadcast signature, preventing duplicate WS floods.
func (c *WeatherFeedClient) PollOnce(ctx context.Context, stationIDs []string) ([]*models.METAR, []*models.WeatherHazard, error) {
	c.mu.RLock()
	mode := c.pollerCfg.Mode
	fetcher := c.httpFetcher
	c.mu.RUnlock()

	changedMETARs := make([]*models.METAR, 0)
	var updatedHazards []*models.WeatherHazard

	if mode == FeedModeLive && fetcher != nil {
		fetchedMETARs, err := fetcher.FetchMETARs(ctx, stationIDs)
		if err != nil {
			return nil, nil, err
		}

		now := time.Now().UTC()
		c.mu.Lock()
		for _, m := range fetchedMETARs {
			sig := metarSignature(m)
			c.metarCache[m.StationID] = m
			c.metarFetchedAt[m.StationID] = now
			if c.lastBroadcastSig[m.StationID] != sig {
				c.lastBroadcastSig[m.StationID] = sig
				changedMETARs = append(changedMETARs, m)
			}
		}
		c.mu.Unlock()

		// Best-effort TAF & SIGMET refresh (do not discard fresh METARs if TAF/SIGMET endpoint has no data)
		if tafs, tafErr := fetcher.FetchTAFs(ctx, stationIDs); tafErr == nil && len(tafs) > 0 {
			c.mu.Lock()
			for _, t := range tafs {
				c.tafCache[t.StationID] = t
			}
			c.mu.Unlock()
		}
		if hazards, hazErr := fetcher.FetchSIGMETs(ctx); hazErr == nil && len(hazards) > 0 {
			c.mu.Lock()
			c.hazardsCache = hazards
			c.mu.Unlock()
			updatedHazards = hazards
		}

		return changedMETARs, updatedHazards, nil
	}

	// Offline mode: inspect local cache and emit only stations not yet broadcast (or changed via SetMETAR)
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, st := range stationIDs {
		id := strings.ToUpper(strings.TrimSpace(st))
		m, ok := c.metarCache[id]
		if !ok || m == nil {
			continue
		}
		sig := metarSignature(m)
		if c.lastBroadcastSig[id] != sig {
			c.lastBroadcastSig[id] = sig
			changedMETARs = append(changedMETARs, m)
		}
	}
	return changedMETARs, nil, nil
}
