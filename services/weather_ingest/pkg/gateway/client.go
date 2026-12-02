package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"traumateam/weather_ingest/pkg/kinematics"
	"traumateam/weather_ingest/pkg/models"
	"traumateam/weather_ingest/pkg/noaa"
	"traumateam/weather_ingest/pkg/regulations"
)

const (
	writeWait         = 10 * time.Second
	pongWait          = 60 * time.Second
	pingPeriod        = (pongWait * 9) / 10
	maxMessageSize    = 65536
	actionReqTimeout  = 5 * time.Second
)

// isAllowedOrigin enforces a configurable WebSocket Origin allowlist to prevent cross-site WS hijacking.
func isAllowedOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		// Non-browser clients (CLI, Go tests, gRPC bridges) omit Origin.
		return true
	}

	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}

	hostname := strings.ToLower(u.Hostname())
	if hostname == "localhost" || hostname == "127.0.0.1" || hostname == "::1" {
		return true
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	if hostname == "cappuccino-san.github.io" {
		return true
	}

	if extra := os.Getenv("TRAUMATEAM_ALLOWED_ORIGINS"); extra != "" {
		for _, allowed := range strings.Split(extra, ",") {
			allowed = strings.TrimSpace(allowed)
			if allowed == "" {
				continue
			}
			if strings.EqualFold(origin, allowed) || strings.EqualFold(hostname, allowed) {
				return true
			}
		}
	}

	return false
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  2048,
	WriteBufferSize: 2048,
	CheckOrigin:     isAllowedOrigin,
}

// Client represents an active WebSocket connection to a frontend client.
type Client struct {
	hub           *Hub
	conn          *websocket.Conn
	send          chan []byte
	sendMu        sync.RWMutex
	closed        bool
	weatherClient *noaa.WeatherFeedClient
	subscriptions map[string]bool
	subMu         sync.RWMutex
	ctx           context.Context
	cancel        context.CancelFunc
}

// NewClient constructs a new WebSocket client.
func NewClient(hub *Hub, conn *websocket.Conn, weatherClient *noaa.WeatherFeedClient) *Client {
	ctx, cancel := context.WithCancel(context.Background())
	return &Client{
		hub:           hub,
		conn:          conn,
		send:          make(chan []byte, 256),
		weatherClient: weatherClient,
		subscriptions: make(map[string]bool),
		ctx:           ctx,
		cancel:        cancel,
	}
}

func (c *Client) requestContext() (context.Context, context.CancelFunc) {
	base := c.ctx
	if base == nil {
		base = context.Background()
	}
	return context.WithTimeout(base, actionReqTimeout)
}

// trySend attempts a non-blocking send to the client's outbound queue safely under sendMu.
func (c *Client) trySend(data []byte) bool {
	c.sendMu.RLock()
	defer c.sendMu.RUnlock()
	if c.closed {
		return false
	}
	select {
	case c.send <- data:
		return true
	default:
		return false
	}
}

// closeSend safely closes the send channel exactly once without racing trySend.
func (c *Client) closeSend() {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	if !c.closed {
		c.closed = true
		close(c.send)
	}
}

// IsSubscribed checks if the client is subscribed to a topic.
func (c *Client) IsSubscribed(topic string) bool {
	topic = strings.ToLower(strings.TrimSpace(topic))
	c.subMu.RLock()
	defer c.subMu.RUnlock()

	// Default: if no subscriptions configured, client receives all events
	if len(c.subscriptions) == 0 {
		return true
	}
	if c.subscriptions["all"] {
		return true
	}
	if c.subscriptions[topic] {
		return true
	}
	if strings.HasPrefix(topic, "station:") && c.subscriptions["station:*"] {
		return true
	}
	return false
}

// Subscribe adds topics to the client's subscription set.
func (c *Client) Subscribe(topics []string) {
	c.subMu.Lock()
	defer c.subMu.Unlock()
	for _, t := range topics {
		c.subscriptions[strings.ToLower(strings.TrimSpace(t))] = true
	}
}

// Unsubscribe removes topics from the client's subscription set.
func (c *Client) Unsubscribe(topics []string) {
	c.subMu.Lock()
	defer c.subMu.Unlock()
	for _, t := range topics {
		delete(c.subscriptions, strings.ToLower(strings.TrimSpace(t)))
	}
}

// readPump pumps messages from the websocket connection to the hub.
func (c *Client) readPump() {
	defer func() {
		if c.cancel != nil {
			c.cancel()
		}
		c.hub.unregister <- c
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("[WebSocket Client] read error: %v", err)
			}
			break
		}

		var req ClientEnvelope
		if err := json.Unmarshal(message, &req); err != nil {
			c.sendError("", "Invalid JSON request format")
			continue
		}

		c.handleClientAction(&req)
	}
}

func (c *Client) handleClientAction(req *ClientEnvelope) {
	switch req.Action {
	case ActionPing:
		resp := ServerEnvelope{
			Event:        EventPong,
			RequestID:    req.RequestID,
			TimestampUTC: time.Now().UTC().Format(time.RFC3339),
			Seq:          c.hub.NextSeq(),
			Payload: map[string]interface{}{
				"client_timestamp": req.Timestamp,
				"server_epoch_ms":  time.Now().UnixMilli(),
			},
		}
		c.sendJSON(resp)

	case ActionSubscribe:
		topics := make([]string, 0)
		for _, st := range req.Params.Stations {
			topics = append(topics, "station:"+strings.ToUpper(st))
		}
		topics = append(topics, req.Params.Topics...)
		c.Subscribe(topics)

		resp := ServerEnvelope{
			Event:        EventAck,
			RequestID:    req.RequestID,
			TimestampUTC: time.Now().UTC().Format(time.RFC3339),
			Seq:          c.hub.NextSeq(),
			Payload: map[string]interface{}{
				"status":        "SUBSCRIBED",
				"active_topics": topics,
			},
		}
		c.sendJSON(resp)

	case ActionUnsubscribe:
		topics := make([]string, 0)
		for _, st := range req.Params.Stations {
			topics = append(topics, "station:"+strings.ToUpper(st))
		}
		topics = append(topics, req.Params.Topics...)
		c.Unsubscribe(topics)

		resp := ServerEnvelope{
			Event:        EventAck,
			RequestID:    req.RequestID,
			TimestampUTC: time.Now().UTC().Format(time.RFC3339),
			Seq:          c.hub.NextSeq(),
			Payload: map[string]interface{}{
				"status":              "UNSUBSCRIBED",
				"unsubscribed_topics": topics,
			},
		}
		c.sendJSON(resp)

	case ActionGetConditions:
		stationID := req.Params.Station
		if stationID == "" && len(req.Params.Stations) > 0 {
			stationID = req.Params.Stations[0]
		}
		if stationID == "" {
			c.sendError(req.RequestID, "station must be specified for GET_CONDITIONS")
			return
		}

		if c.weatherClient == nil {
			c.sendError(req.RequestID, "weather client not configured")
			return
		}

		reqCtx, cancel := c.requestContext()
		defer cancel()
		metar, err := c.weatherClient.GetMETAR(reqCtx, stationID)
		if err != nil {
			c.sendError(req.RequestID, err.Error())
			return
		}

		resp := ServerEnvelope{
			Event:        EventWeatherSnapshot,
			RequestID:    req.RequestID,
			TimestampUTC: time.Now().UTC().Format(time.RFC3339),
			Seq:          c.hub.NextSeq(),
			StationID:    stationID,
			Payload:      metar,
		}
		c.sendJSON(resp)

	case ActionEvaluateMinimums:
		if c.weatherClient == nil {
			c.sendError(req.RequestID, "weather client not configured")
			return
		}
		c.handleEvaluateMinimums(req)

	case ActionEvaluateKinematics:
		if c.weatherClient == nil {
			c.sendError(req.RequestID, "weather client not configured")
			return
		}
		c.handleEvaluateKinematics(req)

	case ActionInjectPreset:
		if c.weatherClient == nil {
			c.sendError(req.RequestID, "weather client not configured")
			return
		}
		c.handleInjectPreset(req)

	default:
		c.sendError(req.RequestID, "Unsupported action: "+req.Action)
	}
}

func (c *Client) handleEvaluateKinematics(req *ClientEnvelope) {
	reqCtx, cancel := c.requestContext()
	defer cancel()

	stationID := req.Params.Station
	if stationID == "" {
		stationID = "KAPA"
	}
	metar, err := c.weatherClient.GetMETAR(reqCtx, stationID)
	if err != nil {
		c.sendError(req.RequestID, err.Error())
		return
	}

	if kp := req.Params.Kinematics; kp != nil && (kp.MultiLegMode || kp.Leg1Distance > 0 || kp.Leg2Distance > 0 || kp.CrewDutyElapsedHr > 0 || kp.ColdLoadRestartMin > 0 || kp.MaxAllowableSpeedKts > 0) {
		oatC := metar.TemperatureC
		if kp.OATCelsius != nil {
			oatC = *kp.OATCelsius
		} else if kp.OATFahrenheit != nil {
			oatC = kinematics.FahrenheitToCelsius(*kp.OATFahrenheit)
		}
		altInHg := metar.AltimeterInHg
		if kp.AltimeterInHg > 10.0 {
			altInHg = kp.AltimeterInHg
		}
		windDir := metar.WindDirDeg
		if kp.WindDirDeg != nil {
			windDir = *kp.WindDirDeg
		}
		windSpd := metar.WindSpeedKts
		if kp.WindSpeedKts != nil {
			windSpd = *kp.WindSpeedKts
		}
		payloads := make([]kinematics.PayloadStationInput, len(kp.Payloads))
		for i, p := range kp.Payloads {
			payloads[i] = kinematics.PayloadStationInput{
				StationID: kinematics.StationID(p.StationID),
				WeightKg:  p.WeightKg,
			}
		}
		lzElev := kp.LZElevationFt
		if lzElev == 0 {
			lzElev = kp.StationElevationFt
		}
		hReq := kinematics.HemsMissionRequest{
			Airframe:               kinematics.AirframeID(kp.AirframeID),
			BaseElevationFt:        kp.StationElevationFt,
			LZElevationFt:          lzElev,
			HospitalElevationFt:    kp.HospitalElevationFt,
			AltimeterInHg:          altInHg,
			OATCelsius:             oatC,
			WindDirDeg:             windDir,
			WindSpeedKts:           windSpd,
			TrueCourseDeg:          kp.TrueCourseDeg,
			DistanceUnit:           kp.DistanceUnit,
			Leg1Distance:           kp.Leg1Distance,
			Leg2Distance:           kp.Leg2Distance,
			Leg3Distance:           kp.Leg3Distance,
			MaxAllowableSpeedKts:   kp.MaxAllowableSpeedKts,
			LZLoiterMin:            kp.LZLoiterMin,
			ColdLoadRestartMin:     kp.ColdLoadRestartMin,
			HospitalLoiterMin:      kp.HospitalLoiterMin,
			ColdUnloadRestartMin:   kp.ColdUnloadRestartMin,
			BaseStartupMin:         kp.BaseStartupMin,
			BaseShutdownMin:        kp.BaseShutdownMin,
			InitialFuelKg:          kp.FuelWeightKg,
			InitialFuelGal:         kp.FuelGallons,
			AuxFuelTankInstalled:   kp.AuxFuelTankInstalled,
			PatientWeightKg:        kp.PatientWeightKg,
			CrewDutyElapsedHr:      kp.CrewDutyElapsedHr,
			MaxDutyHr:              kp.MaxDutyHr,
			IsIFRReserve:           kp.IsIFRReserve,
			IsElevatedHelipad:      kp.IsElevatedHelipad,
			StrictMissingDataMode:  kp.StrictMissingDataMode,
			HasExplicitEmptyWeight: kp.HasExplicitEmptyWeight,
			HasExplicitEmptyCG:     kp.HasExplicitEmptyCG,
			HasExplicitAltimeter:   kp.HasExplicitAltimeter,
			HasExplicitWinds:       kp.HasExplicitWinds,
			OverrideEmptyWeightKg:  kp.OverrideEmptyWeightKg,
			OverrideEmptyCGLongMM:  kp.OverrideEmptyCGLongMM,
			Payloads:               payloads,
		}
		eval, err := kinematics.EvaluateHemsMission(hReq)
		if err != nil {
			c.sendError(req.RequestID, err.Error())
			return
		}
		resp := ServerEnvelope{
			Event:        EventKinematicsEvaluation,
			RequestID:    req.RequestID,
			TimestampUTC: time.Now().UTC().Format(time.RFC3339),
			Seq:          c.hub.NextSeq(),
			StationID:    stationID,
			Payload:      eval,
			Metadata: map[string]string{
				"engine": "RUST_RFM_FFI_HEMS",
			},
		}
		c.sendJSON(resp)
		return
	}

	kReq := kinematics.MissionKinematicsRequest{
		Airframe:           kinematics.AirframeAirbusH145,
		StationElevationFt: 5885.0,
		Weather:            metar,
		TrueCourseDeg:      270.0,
		LegDistanceNM:      45.0,
		FuelWeightKg:       450.0,
		Payloads: []kinematics.PayloadStationInput{
			{StationID: kinematics.StationPilotRH, WeightKg: 88.0},
			{StationID: kinematics.StationCrewAttendantAftLH, WeightKg: 80.0},
			{StationID: kinematics.StationPrimaryPatientLitter, WeightKg: 92.0},
		},
	}

	if kp := req.Params.Kinematics; kp != nil {
		kReq.Airframe = kinematics.AirframeID(kp.AirframeID)
		if kp.StationElevationFt > 0 {
			kReq.StationElevationFt = kp.StationElevationFt
		}
		kReq.TrueCourseDeg = kp.TrueCourseDeg
		if kp.LegDistanceNM > 0 {
			kReq.LegDistanceNM = kp.LegDistanceNM
		}
		if kp.FuelWeightKg > 0 {
			kReq.FuelWeightKg = kp.FuelWeightKg
		}
		if len(kp.Payloads) > 0 {
			kReq.Payloads = make([]kinematics.PayloadStationInput, len(kp.Payloads))
			for i, p := range kp.Payloads {
				kReq.Payloads[i] = kinematics.PayloadStationInput{
					StationID: kinematics.StationID(p.StationID),
					WeightKg:  p.WeightKg,
				}
			}
		} else if kReq.Airframe == kinematics.AirframeBell429 {
			kReq.Payloads = []kinematics.PayloadStationInput{
				{StationID: kinematics.StationPilotRH, WeightKg: 88.0},
				{StationID: kinematics.StationCrewAttendantLH, WeightKg: 80.0},
				{StationID: kinematics.StationPrimaryPatientLitter, WeightKg: 92.0},
			}
		}
	}

	eval, err := kinematics.EvaluateMissionKinematics(kReq)
	if err != nil {
		c.sendError(req.RequestID, err.Error())
		return
	}

	resp := ServerEnvelope{
		Event:        EventKinematicsEvaluation,
		RequestID:    req.RequestID,
		TimestampUTC: time.Now().UTC().Format(time.RFC3339),
		Seq:          c.hub.NextSeq(),
		StationID:    stationID,
		Payload:      eval,
		Metadata: map[string]string{
			"engine": "RUST_RFM_FFI",
		},
	}
	c.sendJSON(resp)
}

func (c *Client) handleEvaluateMinimums(req *ClientEnvelope) {
	reqCtx, cancel := c.requestContext()
	defer cancel()

	var ctx models.RegulatoryContext
	if req.Params.RegulatoryContext != nil {
		rc := req.Params.RegulatoryContext
		ctx = models.RegulatoryContext{
			IsDay:                 rc.IsDay,
			IsMountainous:         rc.IsMountainous,
			IsLocalFlyingArea:     rc.IsLocal,
			AllowOpSpecA021Relief: rc.AllowOpSpecA021Relief,
			IsIFRCertified:        rc.IsIFRCertified,
			HasIFRAlternate:       rc.HasIFRAlternate,
			HasSevereWeatherRadar: rc.HasSevereWeatherRadar,
			PlannedCruiseAltMSL:   rc.PlannedCruiseAltMSL,
			HighestObstacleMSL:    rc.HighestObstacleMSL,
			Equipment: models.EquipmentFlags{
				NVGEquipped:            rc.Equipment.NVGEquipped,
				HTAWSEquipped:          rc.Equipment.HTAWSEquipped,
				RadarAltimeterEquipped: rc.Equipment.RadarAltimeterEquipped,
				AutopilotEquipped:      rc.Equipment.AutopilotEquipped,
			},
		}
	} else {
		// Default conservative day mountainous cross-country
		ctx = models.RegulatoryContext{
			IsDay:             true,
			IsMountainous:     true,
			IsLocalFlyingArea: false,
		}
	}

	requested := make([]string, 0)
	if req.Params.Corridor != nil {
		if st := strings.TrimSpace(req.Params.Corridor.Departure); st != "" {
			requested = append(requested, strings.ToUpper(st))
		}
		for _, st := range req.Params.Corridor.Intermediates {
			if st = strings.TrimSpace(st); st != "" {
				requested = append(requested, strings.ToUpper(st))
			}
		}
		if st := strings.TrimSpace(req.Params.Corridor.Destination); st != "" {
			requested = append(requested, strings.ToUpper(st))
		}
	} else if len(req.Params.Stations) > 0 {
		for _, st := range req.Params.Stations {
			if st = strings.TrimSpace(st); st != "" {
				requested = append(requested, strings.ToUpper(st))
			}
		}
	}

	if len(requested) == 0 {
		c.sendError(req.RequestID, "no valid corridor stations specified for evaluation")
		return
	}

	stations := make([]models.METAR, 0, len(requested))
	missing := make([]string, 0)
	for _, st := range requested {
		m, err := c.weatherClient.GetMETAR(reqCtx, st)
		if err != nil {
			missing = append(missing, st)
			continue
		}
		stations = append(stations, *m)
	}

	if len(missing) > 0 {
		rep := regulations.BuildMissingWeatherReport(missing, ctx)
		resp := ServerEnvelope{
			Event:        EventMinimumsEvaluation,
			RequestID:    req.RequestID,
			TimestampUTC: time.Now().UTC().Format(time.RFC3339),
			Seq:          c.hub.NextSeq(),
			Payload:      rep,
		}
		c.sendJSON(resp)
		return
	}

	hazards, _ := c.weatherClient.GetActiveHazards(reqCtx)
	hazardModels := make([]models.WeatherHazard, 0, len(hazards))
	for _, h := range hazards {
		hazardModels = append(hazardModels, *h)
	}

	rep := regulations.EvaluateCorridorCompliance(stations, hazardModels, ctx)

	resp := ServerEnvelope{
		Event:        EventMinimumsEvaluation,
		RequestID:    req.RequestID,
		TimestampUTC: time.Now().UTC().Format(time.RFC3339),
		Seq:          c.hub.NextSeq(),
		Payload:      rep,
	}
	c.sendJSON(resp)
}

func isValidStationCode(code string) bool {
	if len(code) < 3 || len(code) > 5 {
		return false
	}
	for _, r := range code {
		if !((r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
			return false
		}
	}
	return true
}

func (c *Client) handleInjectPreset(req *ClientEnvelope) {
	if req.Params.Preset == nil {
		c.sendError(req.RequestID, "preset payload is required for INJECT_PRESET")
		return
	}

	rawBytes, err := json.Marshal(req.Params.Preset)
	if err != nil {
		c.sendError(req.RequestID, "invalid preset payload encoding")
		return
	}
	var preset PresetPayload
	if err := json.Unmarshal(rawBytes, &preset); err != nil {
		c.sendError(req.RequestID, "invalid preset payload format: "+err.Error())
		return
	}

	// 1. Validate all station payloads before mutating state
	parsedMetars := make([]*models.METAR, 0, len(preset.Stations))
	for i, st := range preset.Stations {
		id := strings.ToUpper(strings.TrimSpace(st.StationID))
		if !isValidStationCode(id) {
			c.sendError(req.RequestID, fmt.Sprintf("invalid station_id at stations[%d]: %q", i, st.StationID))
			return
		}
		if st.VisibilitySM < 0 || st.CeilingAGLFt < 0 || st.WindSpeedKts < 0 || st.WindGustKts < 0 {
			c.sendError(req.RequestID, fmt.Sprintf("invalid negative weather value for station %s", id))
			return
		}
		var metar *models.METAR
		if raw := strings.TrimSpace(st.RawText); raw != "" {
			if m, parseErr := noaa.ParseMETAR(raw); parseErr == nil {
				m.StationID = id
				metar = m
			}
		}
		if metar == nil {
			vis := st.VisibilitySM
			if vis == 0 {
				vis = 10.0
			}
			ceil := st.CeilingAGLFt
			hasCeil := ceil > 0 && ceil < 20000
			if ceil == 0 {
				ceil = 25000.0
			}
			alt := st.AltimeterInHg
			if alt <= 0 {
				alt = 29.92
			}
			metar = &models.METAR{
				StationID:          id,
				ObservationTimeUTC: time.Now().UTC(),
				WindDirDeg:         st.WindDirDeg,
				WindSpeedKts:       st.WindSpeedKts,
				WindGustKts:        st.WindGustKts,
				VisibilitySM:       vis,
				CeilingAGLFt:       ceil,
				HasCeiling:         hasCeil,
				TemperatureC:       st.TemperatureC,
				DewpointC:          st.DewpointC,
				AltimeterInHg:      alt,
				FlightCategory:     models.FlightCategory(strings.ToUpper(strings.TrimSpace(st.FlightCategory))),
				RawText:            strings.TrimSpace(st.RawText),
			}
		}
		parsedMetars = append(parsedMetars, metar)
	}

	// 2. Persist validated stations in WeatherFeedClient
	updatedStations := make([]string, 0, len(parsedMetars))
	broadcastMetars := make([]*models.METAR, 0, len(parsedMetars))
	for _, m := range parsedMetars {
		if err := c.weatherClient.SetMETARData(m); err != nil {
			c.sendError(req.RequestID, "failed to store station "+m.StationID+": "+err.Error())
			return
		}
		reqCtx, cancel := c.requestContext()
		stored, getErr := c.weatherClient.GetMETAR(reqCtx, m.StationID)
		cancel()
		if getErr == nil {
			broadcastMetars = append(broadcastMetars, stored)
		} else {
			broadcastMetars = append(broadcastMetars, m)
		}
		updatedStations = append(updatedStations, m.StationID)
	}

	// 3. Persist hazards when preset specifies hazards
	hazardsUpdated := 0
	broadcastHazards := make([]*models.WeatherHazard, 0)
	if preset.Hazards != nil {
		c.weatherClient.ClearHazards()
		now := time.Now().UTC()
		for i, h := range preset.Hazards {
			active := true
			if h.Active != nil {
				active = *h.Active
			}
			poly := make([]models.GeoCoordinate, 0, len(h.Polygon))
			for _, pt := range h.Polygon {
				poly = append(poly, models.GeoCoordinate{Latitude: pt.Latitude, Longitude: pt.Longitude})
			}
			hzID := strings.TrimSpace(h.HazardID)
			if hzID == "" {
				hzID = fmt.Sprintf("PRESET-HAZ-%d", i+1)
			}
			advID := strings.TrimSpace(h.AdvisoryID)
			if advID == "" {
				advID = "CUSTOM SIGMET"
			}
			hzType := models.HazardType(strings.ToUpper(strings.TrimSpace(h.HazardType)))
			if hzType == "" {
				hzType = models.HazardTypeConvectiveSIGMET
			}
			sev := strings.ToUpper(strings.TrimSpace(h.Severity))
			if sev == "" {
				sev = "SEVERE"
			}
			maxAlt := h.MaxAltFt
			if maxAlt <= 0 {
				maxAlt = 45000.0
			}
			hazard := &models.WeatherHazard{
				HazardID:   hzID,
				AdvisoryID: advID,
				HazardType: hzType,
				Severity:   sev,
				ValidFrom:  now,
				ValidUntil: now.Add(4 * time.Hour),
				Summary:    h.Summary,
				MinAltFt:   h.MinAltFt,
				MaxAltFt:   maxAlt,
				Polygon:    poly,
				Active:     active,
				RawText:    h.RawText,
			}
			c.weatherClient.AddHazard(hazard)
			broadcastHazards = append(broadcastHazards, hazard)
			hazardsUpdated++
		}
	}

	// 4. If corridor is supplied, compute compliance report
	corridorEvaluated := false
	var corridorReport *models.ComplianceReport
	if preset.Corridor != nil && strings.TrimSpace(preset.Corridor.Departure) != "" && strings.TrimSpace(preset.Corridor.Destination) != "" {
		regCtx := models.RegulatoryContext{
			IsDay:             true,
			IsMountainous:     true,
			IsLocalFlyingArea: false,
			Equipment: models.EquipmentFlags{
				NVGEquipped:   true,
				HTAWSEquipped: true,
			},
		}
		if rc := preset.RegulatoryContext; rc != nil {
			regCtx.IsDay = rc.IsDay
			regCtx.IsMountainous = rc.IsMountainous
			regCtx.IsLocalFlyingArea = rc.IsLocal
			regCtx.AllowOpSpecA021Relief = rc.AllowOpSpecA021Relief
			regCtx.IsIFRCertified = rc.IsIFRCertified
			regCtx.HasIFRAlternate = rc.HasIFRAlternate
			regCtx.HasSevereWeatherRadar = rc.HasSevereWeatherRadar
			regCtx.PlannedCruiseAltMSL = rc.PlannedCruiseAltMSL
			regCtx.HighestObstacleMSL = rc.HighestObstacleMSL
			regCtx.Equipment = models.EquipmentFlags{
				NVGEquipped:            rc.Equipment.NVGEquipped,
				HTAWSEquipped:          rc.Equipment.HTAWSEquipped,
				RadarAltimeterEquipped: rc.Equipment.RadarAltimeterEquipped,
				AutopilotEquipped:      rc.Equipment.AutopilotEquipped,
			}
		}

		requested := []string{strings.ToUpper(strings.TrimSpace(preset.Corridor.Departure))}
		for _, inter := range preset.Corridor.Intermediates {
			if s := strings.TrimSpace(inter); s != "" {
				requested = append(requested, strings.ToUpper(s))
			}
		}
		requested = append(requested, strings.ToUpper(strings.TrimSpace(preset.Corridor.Destination)))

		reqCtx, cancel := c.requestContext()
		stationList := make([]models.METAR, 0, len(requested))
		missing := make([]string, 0)
		for _, st := range requested {
			m, err := c.weatherClient.GetMETAR(reqCtx, st)
			if err != nil {
				missing = append(missing, st)
				continue
			}
			stationList = append(stationList, *m)
		}
		hazards, _ := c.weatherClient.GetActiveHazards(reqCtx)
		cancel()

		var rep models.ComplianceReport
		if len(missing) > 0 {
			rep = regulations.BuildMissingWeatherReport(missing, regCtx)
		} else {
			hazardModels := make([]models.WeatherHazard, 0, len(hazards))
			for _, h := range hazards {
				hazardModels = append(hazardModels, *h)
			}
			rep = regulations.EvaluateCorridorCompliance(stationList, hazardModels, regCtx)
		}
		corridorReport = &rep
		corridorEvaluated = true
	}

	// 5. Acknowledge sender deterministically before fanning out hub broadcasts
	resp := ServerEnvelope{
		Event:        EventAck,
		RequestID:    req.RequestID,
		TimestampUTC: time.Now().UTC().Format(time.RFC3339),
		Seq:          c.hub.NextSeq(),
		Payload: map[string]interface{}{
			"status":             "PRESET_INJECTED",
			"name":               preset.Name,
			"stations_updated":   updatedStations,
			"hazards_updated":    hazardsUpdated,
			"corridor_evaluated": corridorEvaluated,
			"preset":             req.Params.Preset,
		},
	}
	c.sendJSON(resp)

	// 6. Fan out persisted updates across all subscribed hub clients
	for _, m := range broadcastMetars {
		c.hub.BroadcastWeatherUpdate(m.StationID, m)
	}
	for _, h := range broadcastHazards {
		c.hub.BroadcastHazardAlert(h)
	}
	if corridorReport != nil {
		c.hub.BroadcastMinimumsEvaluation(corridorReport)
	}
}

func (c *Client) sendJSON(v interface{}) {
	data, err := json.Marshal(v)
	if err == nil {
		c.trySend(data)
	}
}

func (c *Client) sendError(requestID, errMsg string) {
	resp := ServerEnvelope{
		Event:        EventError,
		RequestID:    requestID,
		TimestampUTC: time.Now().UTC().Format(time.RFC3339),
		Seq:          c.hub.NextSeq(),
		Error:        errMsg,
	}
	c.sendJSON(resp)
}

// writePump pumps messages from the hub to the websocket connection.
func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}

			// Drain queued messages as discrete WebSocket frames
			n := len(c.send)
			for i := 0; i < n; i++ {
				queued, ok := <-c.send
				if !ok {
					c.conn.WriteMessage(websocket.CloseMessage, []byte{})
					return
				}
				if err := c.conn.WriteMessage(websocket.TextMessage, queued); err != nil {
					return
				}
			}

		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
