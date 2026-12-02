package noaa

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"traumateam/weather_ingest/pkg/models"
	"traumateam/weather_ingest/pkg/stations"
)

// ErrStationNotFound is returned when no weather observation/forecast exists for an ICAO station.
var ErrStationNotFound = errors.New("weather station not found in feed cache")

// WeatherFeedClient manages real-time NOAA AWC weather feeds with robust in-memory caching and offline mock fallbacks.
type WeatherFeedClient struct {
	mu               sync.RWMutex
	metarCache       map[string]*models.METAR
	metarFetchedAt   map[string]time.Time
	lastBroadcastSig map[string]string
	tafCache         map[string]*models.TAF
	windsCache       map[string]*models.WindsAloftForecast
	hazardsCache     []*models.WeatherHazard
	pollerCfg        PollerConfig
	httpFetcher      *HTTPFetcher
}

// NewWeatherFeedClient initializes the client with pre-loaded realistic sample data for Colorado HEMS corridor.
func NewWeatherFeedClient() *WeatherFeedClient {
	c := &WeatherFeedClient{
		metarCache:       make(map[string]*models.METAR),
		metarFetchedAt:   make(map[string]time.Time),
		lastBroadcastSig: make(map[string]string),
		tafCache:         make(map[string]*models.TAF),
		windsCache:       make(map[string]*models.WindsAloftForecast),
		hazardsCache:     make([]*models.WeatherHazard, 0),
		pollerCfg:        DefaultPollerConfig(),
	}
	c.initDefaultFixtures()
	return c
}

func (c *WeatherFeedClient) initDefaultFixtures() {
	// 1. Preload METARs
	metars := map[string]string{
		"KAPA": FixtureMETAR_KAPA,
		"KDEN": FixtureMETAR_KDEN,
		"KLXV": FixtureMETAR_KLXV,
		"KASE": FixtureMETAR_KASE,
		"KBJC": FixtureMETAR_KBJC,
		"KCOS": FixtureMETAR_KCOS,
		"KCYS": FixtureMETAR_KCYS,
		"KPUB": FixtureMETAR_P6SM,
		"KBOS": FixtureMETAR_KBOS,
		"KPWM": FixtureMETAR_KPWM,
		"KMHT": FixtureMETAR_KMHT,
		"KPVD": FixtureMETAR_KPVD,
	}
	for station, raw := range metars {
		if m, err := ParseMETAR(raw); err == nil {
			c.metarCache[station] = m
		}
	}

	// 2. Preload TAFs
	if tafKAPA, err := ParseTAF(FixtureTAF_KAPA); err == nil {
		c.tafCache["KAPA"] = tafKAPA
	}
	if tafKASE, err := ParseTAF(FixtureTAF_KASE); err == nil {
		c.tafCache["KASE"] = tafKASE
	}

	// 3. Preload Winds Aloft
	if forecasts, err := ParseWindsAloft(FixtureWindsAloft_FD); err == nil {
		for _, f := range forecasts {
			fc := f
			c.windsCache[f.StationID] = &fc
		}
	}

	// 4. Preload SIGMET hazards
	if h1, err := ParseSIGMET(FixtureSIGMET_Convective); err == nil {
		c.hazardsCache = append(c.hazardsCache, h1)
	}
	if h2, err := ParseSIGMET(FixtureSIGMET_Turbulence); err == nil {
		c.hazardsCache = append(c.hazardsCache, h2)
	}

	// 5. Preload New England Convective SIGMET over KMHT flight corridor
	hNE := &models.WeatherHazard{
		HazardID:   "SIGE-22E",
		AdvisoryID: "CONVECTIVE SIGMET 22E",
		HazardType: models.HazardTypeConvectiveSIGMET,
		Severity:   "SEVERE",
		ValidFrom:  time.Now().UTC(),
		ValidUntil: time.Now().UTC().Add(4 * time.Hour),
		Summary:    "LINE SEV TS 25 NM WIDE MOV FROM 24030KT. TOPS ABV FL450. HAIL TO 2 IN...WIND GUSTS TO 60KT POSS.",
		MinAltFt:   0,
		MaxAltFt:   45000.0,
		Polygon: []models.GeoCoordinate{
			{Latitude: 43.20, Longitude: -71.80},
			{Latitude: 43.15, Longitude: -71.10},
			{Latitude: 42.70, Longitude: -71.15},
			{Latitude: 42.75, Longitude: -71.85},
		},
		Active:  true,
		RawText: "WSUS31 KKCI 050555\nSIGE\nCONVECTIVE SIGMET 22E\nVALID UNTIL 0755Z\nNH MA ME\nLINE SEV TS 25 NM WIDE MOV FROM 24030KT. TOPS ABV FL450.",
	}
	c.hazardsCache = append(c.hazardsCache, hNE)
}

// GetMETAR retrieves the METAR observation for a given station.
// Fails closed with ErrStationNotFound if the station is not present in the feed cache.
func (c *WeatherFeedClient) GetMETAR(ctx context.Context, stationID string) (*models.METAR, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	stationID = strings.ToUpper(strings.TrimSpace(stationID))
	if m, ok := c.metarCache[stationID]; ok {
		return m, nil
	}

	return nil, fmt.Errorf("%w: METAR for %s", ErrStationNotFound, stationID)
}

// SetMETAR stores or overrides a station's METAR from raw METAR text.
func (c *WeatherFeedClient) SetMETAR(stationID, rawMETAR string) error {
	m, err := ParseMETAR(rawMETAR)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.metarCache[strings.ToUpper(strings.TrimSpace(stationID))] = m
	return nil
}

// SetMETARData stores or overrides a station's structured METAR directly.
func (c *WeatherFeedClient) SetMETARData(m *models.METAR) error {
	if m == nil {
		return fmt.Errorf("metar payload cannot be nil")
	}
	id := strings.ToUpper(strings.TrimSpace(m.StationID))
	if id == "" {
		return fmt.Errorf("station_id is required")
	}
	copyVal := *m
	copyVal.StationID = id
	if copyVal.ObservationTimeUTC.IsZero() {
		copyVal.ObservationTimeUTC = time.Now().UTC()
	}
	if copyVal.AltimeterInHg <= 0 {
		copyVal.AltimeterInHg = 29.92
	}
	if copyVal.FlightCategory == "" {
		copyVal.FlightCategory = determineFlightCategory(copyVal.CeilingAGLFt, copyVal.HasCeiling, copyVal.VisibilitySM)
	}
	if copyVal.PressureAltitudeFt == 0 && copyVal.DensityAltitudeFt == 0 {
		elevFt, _ := stations.ElevationFt(id)
		copyVal.PressureAltitudeFt = PressureAltitudeFt(elevFt, copyVal.AltimeterInHg)
		copyVal.DensityAltitudeFt = DensityAltitudeFt(copyVal.PressureAltitudeFt, copyVal.TemperatureC)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.metarCache[id] = &copyVal
	return nil
}

// GetTAF retrieves the TAF forecast for a station.
// Fails closed with ErrStationNotFound if no forecast is cached.
func (c *WeatherFeedClient) GetTAF(ctx context.Context, stationID string) (*models.TAF, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	stationID = strings.ToUpper(strings.TrimSpace(stationID))
	if t, ok := c.tafCache[stationID]; ok {
		return t, nil
	}

	return nil, fmt.Errorf("%w: TAF for %s", ErrStationNotFound, stationID)
}

// SetTAF stores or overrides a station's TAF.
func (c *WeatherFeedClient) SetTAF(stationID, rawTAF string) error {
	t, err := ParseTAF(rawTAF)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tafCache[strings.ToUpper(strings.TrimSpace(stationID))] = t
	return nil
}

// GetWindsAloft retrieves the winds aloft forecast for a station.
func (c *WeatherFeedClient) GetWindsAloft(ctx context.Context, stationID string) (*models.WindsAloftForecast, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	stationID = strings.ToUpper(strings.TrimSpace(stationID))
	// Try 3-letter VOR code
	shortID := stationID
	if len(shortID) == 4 && strings.HasPrefix(shortID, "K") {
		shortID = shortID[1:]
	}

	if w, ok := c.windsCache[shortID]; ok {
		return w, nil
	}
	if w, ok := c.windsCache[stationID]; ok {
		return w, nil
	}

	return nil, fmt.Errorf("%w: winds aloft for %s", ErrStationNotFound, stationID)
}

// GetActiveHazards returns all currently active SIGMET / convective advisories.
func (c *WeatherFeedClient) GetActiveHazards(ctx context.Context) ([]*models.WeatherHazard, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	active := make([]*models.WeatherHazard, 0, len(c.hazardsCache))
	now := time.Now().UTC()
	for _, h := range c.hazardsCache {
		if h.Active && (h.ValidUntil.IsZero() || h.ValidUntil.After(now)) {
			active = append(active, h)
		}
	}
	return active, nil
}

// AddHazard registers a new active SIGMET hazard and prunes expired advisories.
func (c *WeatherFeedClient) AddHazard(hazard *models.WeatherHazard) {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now().UTC()
	pruned := make([]*models.WeatherHazard, 0, len(c.hazardsCache)+1)
	for _, h := range c.hazardsCache {
		if h != nil && (h.ValidUntil.IsZero() || h.ValidUntil.After(now)) {
			pruned = append(pruned, h)
		}
	}
	pruned = append(pruned, hazard)
	c.hazardsCache = pruned
}

// ClearHazards clears all active hazards (useful for testing clean corridors).
func (c *WeatherFeedClient) ClearHazards() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.hazardsCache = make([]*models.WeatherHazard, 0)
}
