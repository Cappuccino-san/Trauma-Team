package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"traumateam/weather_ingest/pkg/models"
	"traumateam/weather_ingest/pkg/noaa"
)

func setupTestGateway(t *testing.T) (*Hub, *httptest.Server, *noaa.WeatherFeedClient, func()) {
	weatherClient := noaa.NewWeatherFeedClient()
	hub := NewHub()
	go hub.Run()

	server := httptest.NewServer(NewHandler(hub, weatherClient))
	cleanup := func() {
		server.Close()
	}
	return hub, server, weatherClient, cleanup
}

func dialWS(t *testing.T, server *httptest.Server) *websocket.Conn {
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to dial websocket %s: %v", wsURL, err)
	}
	return conn
}

func TestGateway_ConnectAndPingPong(t *testing.T) {
	_, server, _, cleanup := setupTestGateway(t)
	defer cleanup()

	conn := dialWS(t, server)
	defer conn.Close()

	// Send JSON PING
	pingReq := ClientEnvelope{
		Action:    ActionPing,
		RequestID: "ping-101",
		Timestamp: 1730784000000,
	}
	if err := conn.WriteJSON(pingReq); err != nil {
		t.Fatalf("WriteJSON PING failed: %v", err)
	}

	// Read JSON PONG
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var resp ServerEnvelope
	if err := conn.ReadJSON(&resp); err != nil {
		t.Fatalf("ReadJSON PONG failed: %v", err)
	}

	if resp.Event != EventPong {
		t.Errorf("expected PONG event, got %s", resp.Event)
	}
	if resp.RequestID != "ping-101" {
		t.Errorf("expected request_id ping-101, got %s", resp.RequestID)
	}
}

func TestGateway_SubscribeAndBroadcast(t *testing.T) {
	hub, server, _, cleanup := setupTestGateway(t)
	defer cleanup()

	conn := dialWS(t, server)
	defer conn.Close()

	// Send SUBSCRIBE for station:KAPA
	subReq := ClientEnvelope{
		Action:    ActionSubscribe,
		RequestID: "sub-1",
		Params: ClientParams{
			Stations: []string{"KAPA"},
		},
	}
	if err := conn.WriteJSON(subReq); err != nil {
		t.Fatalf("WriteJSON SUBSCRIBE failed: %v", err)
	}

	// Read ACK
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var ackResp ServerEnvelope
	if err := conn.ReadJSON(&ackResp); err != nil {
		t.Fatalf("ReadJSON ACK failed: %v", err)
	}
	if ackResp.Event != EventAck {
		t.Errorf("expected ACK event, got %s", ackResp.Event)
	}

	// Broadcast weather update for KAPA
	time.Sleep(50 * time.Millisecond) // Allow subscription to settle
	metar := &models.METAR{
		StationID:          "KAPA",
		ObservationTimeUTC: time.Now().UTC(),
		WindDirDeg:         180,
		WindSpeedKts:       12,
		VisibilitySM:       10,
		CeilingAGLFt:       5000,
		FlightCategory:     models.FlightCategoryVFR,
	}
	hub.BroadcastWeatherUpdate("KAPA", metar)

	// Read WEATHER_UPDATE
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var updateResp ServerEnvelope
	if err := conn.ReadJSON(&updateResp); err != nil {
		t.Fatalf("ReadJSON WEATHER_UPDATE failed: %v", err)
	}

	if updateResp.Event != EventWeatherUpdate {
		t.Errorf("expected WEATHER_UPDATE event, got %s", updateResp.Event)
	}
	if updateResp.StationID != "KAPA" {
		t.Errorf("expected station KAPA, got %s", updateResp.StationID)
	}
}

func TestGateway_TopicFiltering(t *testing.T) {
	hub, server, _, cleanup := setupTestGateway(t)
	defer cleanup()

	conn := dialWS(t, server)
	defer conn.Close()

	// Subscribe only to KAPA
	subReq := ClientEnvelope{
		Action: ActionSubscribe,
		Params: ClientParams{
			Stations: []string{"KAPA"},
		},
	}
	conn.WriteJSON(subReq)

	var ack ServerEnvelope
	conn.SetReadDeadline(time.Now().Add(1 * time.Second))
	conn.ReadJSON(&ack)

	time.Sleep(50 * time.Millisecond)

	// Broadcast for KLXV (client is NOT subscribed to KLXV)
	metarLXV := &models.METAR{
		StationID:    "KLXV",
		VisibilitySM: 10,
	}
	hub.BroadcastWeatherUpdate("KLXV", metarLXV)

	// Attempt to read, should timeout without receiving KLXV
	conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	var unexp ServerEnvelope
	err := conn.ReadJSON(&unexp)
	if err == nil {
		t.Errorf("expected timeout, but received message for unrequested station: %v", unexp)
	}
}

func TestGateway_EvaluateMinimumsAction(t *testing.T) {
	_, server, _, cleanup := setupTestGateway(t)
	defer cleanup()

	conn := dialWS(t, server)
	defer conn.Close()

	evalReq := ClientEnvelope{
		Action:    ActionEvaluateMinimums,
		RequestID: "eval-1",
		Params: ClientParams{
			Corridor: &CorridorParams{
				Departure:   "KAPA",
				Destination: "KASE",
			},
			RegulatoryContext: &RegulatoryContextParams{
				IsDay:         false,
				IsMountainous: true,
				IsLocal:       false,
			},
		},
	}

	if err := conn.WriteJSON(evalReq); err != nil {
		t.Fatalf("WriteJSON EVALUATE_MINIMUMS failed: %v", err)
	}

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var evalResp ServerEnvelope
	if err := conn.ReadJSON(&evalResp); err != nil {
		t.Fatalf("ReadJSON EVALUATE_MINIMUMS failed: %v", err)
	}

	if evalResp.Event != EventMinimumsEvaluation {
		t.Errorf("expected MINIMUMS_EVALUATION event, got %s", evalResp.Event)
	}
	if evalResp.Payload == nil {
		t.Errorf("expected populated payload in evaluation response")
	}
}

func TestGateway_SlowConsumerProtection(t *testing.T) {
	hub, server, _, cleanup := setupTestGateway(t)
	defer cleanup()

	// Connect slow client that never reads from websocket
	slowConn := dialWS(t, server)
	defer slowConn.Close()

	// Subscribe to all
	sub := ClientEnvelope{
		Action: ActionSubscribe,
		Params: ClientParams{Topics: []string{"all"}},
	}
	slowConn.WriteJSON(sub)

	// Drain ack
	var ack ServerEnvelope
	slowConn.ReadJSON(&ack)

	// Flood broadcast channel with > 300 messages to trigger slow-consumer drop
	for i := 0; i < 300; i++ {
		hub.BroadcastWeatherUpdate("KAPA", &models.METAR{StationID: "KAPA"})
	}

	// Hub should continue running smoothly without blocking or crashing
	fastConn := dialWS(t, server)
	defer fastConn.Close()

	ping := ClientEnvelope{Action: ActionPing}
	if err := fastConn.WriteJSON(ping); err != nil {
		t.Fatalf("Fast client write failed: %v", err)
	}
	fastConn.SetReadDeadline(time.Now().Add(1 * time.Second))
	var pong ServerEnvelope
	if err := fastConn.ReadJSON(&pong); err != nil {
		t.Fatalf("Fast client read failed: %v", err)
	}
	if pong.Event != EventPong {
		t.Errorf("expected PONG, got %s", pong.Event)
	}
}

func TestGateway_RESTEndpoints(t *testing.T) {
	_, server, _, cleanup := setupTestGateway(t)
	defer cleanup()

	// 1. GET /healthz
	respHealth, err := http.Get(server.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz failed: %v", err)
	}
	if respHealth.StatusCode != http.StatusOK {
		t.Errorf("expected 200 OK for /healthz, got %d", respHealth.StatusCode)
	}

	// 2. GET /api/v1/conditions?station=KAPA
	respCond, err := http.Get(server.URL + "/api/v1/conditions?station=KAPA")
	if err != nil {
		t.Fatalf("GET /api/v1/conditions failed: %v", err)
	}
	if respCond.StatusCode != http.StatusOK {
		t.Errorf("expected 200 OK for /api/v1/conditions, got %d", respCond.StatusCode)
	}

	var data map[string]interface{}
	json.NewDecoder(respCond.Body).Decode(&data)
	if data["station_id"] != "KAPA" {
		t.Errorf("expected station_id KAPA, got %v", data["station_id"])
	}

	// 3. GET /api/v1/kinematics?station=KAPA (invokes Rust FFI physics engine)
	respKin, err := http.Get(server.URL + "/api/v1/kinematics?station=KAPA")
	if err != nil {
		t.Fatalf("GET /api/v1/kinematics failed: %v", err)
	}
	if respKin.StatusCode != http.StatusOK {
		t.Errorf("expected 200 OK for /api/v1/kinematics, got %d", respKin.StatusCode)
	}
}

func TestGateway_EvaluateKinematicsWebSocketAction(t *testing.T) {
	_, server, _, cleanup := setupTestGateway(t)
	defer cleanup()

	conn := dialWS(t, server)
	defer conn.Close()

	req := ClientEnvelope{
		Action:    ActionEvaluateKinematics,
		RequestID: "kin-101",
		Params: ClientParams{
			Station: "KAPA",
			Kinematics: &KinematicsParams{
				AirframeID:         0,
				StationElevationFt: 5885.0,
				TrueCourseDeg:      270.0,
				LegDistanceNM:      45.0,
				FuelWeightKg:       450.0,
			},
		},
	}

	if err := conn.WriteJSON(req); err != nil {
		t.Fatalf("WriteJSON EVALUATE_KINEMATICS failed: %v", err)
	}

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var resp ServerEnvelope
	if err := conn.ReadJSON(&resp); err != nil {
		t.Fatalf("ReadJSON EVALUATE_KINEMATICS failed: %v", err)
	}

	if resp.Event != EventKinematicsEvaluation {
		t.Errorf("expected KINEMATICS_EVALUATION event, got %s", resp.Event)
	}
	if resp.RequestID != "kin-101" {
		t.Errorf("expected request_id kin-101, got %s", resp.RequestID)
	}

	// Also verify Bell 429 (AirframeID: 1) with default payloads (BUG-04 regression check)
	reqBell := ClientEnvelope{
		Action:    ActionEvaluateKinematics,
		RequestID: "kin-bell429-default",
		Params: ClientParams{
			Station: "KAPA",
			Kinematics: &KinematicsParams{
				AirframeID:         1,
				StationElevationFt: 5885.0,
				TrueCourseDeg:      180.0,
				LegDistanceNM:      40.0,
				FuelWeightKg:       320.0,
			},
		},
	}

	if err := conn.WriteJSON(reqBell); err != nil {
		t.Fatalf("WriteJSON EVALUATE_KINEMATICS Bell 429 failed: %v", err)
	}

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var respBell ServerEnvelope
	if err := conn.ReadJSON(&respBell); err != nil {
		t.Fatalf("ReadJSON EVALUATE_KINEMATICS Bell 429 failed: %v", err)
	}

	if respBell.Event != EventKinematicsEvaluation {
		t.Errorf("expected KINEMATICS_EVALUATION event for Bell 429, got %s (error: %s)", respBell.Event, respBell.Error)
	}
	if respBell.RequestID != "kin-bell429-default" {
		t.Errorf("expected request_id kin-bell429-default, got %s", respBell.RequestID)
	}
}

func TestGateway_InjectPresetAction(t *testing.T) {
	_, server, _, cleanup := setupTestGateway(t)
	defer cleanup()

	conn := dialWS(t, server)
	defer conn.Close()

	req := ClientEnvelope{
		Action:    ActionInjectPreset,
		RequestID: "preset-test-1",
		Params: ClientParams{
			Preset: map[string]interface{}{
				"name": "TEST_PRESET",
			},
		},
	}

	if err := conn.WriteJSON(req); err != nil {
		t.Fatalf("WriteJSON INJECT_PRESET failed: %v", err)
	}

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var resp ServerEnvelope
	if err := conn.ReadJSON(&resp); err != nil {
		t.Fatalf("ReadJSON INJECT_PRESET failed: %v", err)
	}

	if resp.Event != EventAck {
		t.Errorf("expected ACK event, got %s", resp.Event)
	}
	if resp.RequestID != "preset-test-1" {
		t.Errorf("expected request_id preset-test-1, got %s", resp.RequestID)
	}
}

func TestGateway_OriginAllowlist(t *testing.T) {
	_, server, _, cleanup := setupTestGateway(t)
	defer cleanup()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws"

	// 1. Allowed localhost origin should upgrade cleanly
	hLocal := http.Header{}
	hLocal.Set("Origin", "http://localhost:5173")
	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, hLocal)
	if err != nil {
		t.Fatalf("expected localhost origin to be allowed, got err=%v", err)
	}
	conn.Close()
	if resp != nil && resp.StatusCode != http.StatusSwitchingProtocols {
		t.Errorf("expected 101 Switching Protocols, got %d", resp.StatusCode)
	}

	// 2. Untrusted third-party origin should be rejected with 403 Forbidden
	hEvil := http.Header{}
	hEvil.Set("Origin", "https://evil.example")
	connEvil, respEvil, err := websocket.DefaultDialer.Dial(wsURL, hEvil)
	if err == nil {
		connEvil.Close()
		t.Fatalf("expected untrusted origin https://evil.example to be rejected")
	}
	if respEvil == nil || respEvil.StatusCode != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden for untrusted origin, got resp=%v", respEvil)
	}

	// 3. Custom origin via TRAUMATEAM_ALLOWED_ORIGINS should be accepted
	t.Setenv("TRAUMATEAM_ALLOWED_ORIGINS", "https://dispatch.traumateam.internal")
	hCustom := http.Header{}
	hCustom.Set("Origin", "https://dispatch.traumateam.internal")
	connCustom, _, err := websocket.DefaultDialer.Dial(wsURL, hCustom)
	if err != nil {
		t.Fatalf("expected env-allowlisted origin to succeed, got err=%v", err)
	}
	connCustom.Close()
}

func TestGateway_ClientContextLifecycle(t *testing.T) {
	hub := NewHub()
	client := NewClient(hub, nil, nil)
	if client.ctx == nil {
		t.Fatal("expected NewClient to initialize non-nil context")
	}
	reqCtx, cancel := client.requestContext()
	defer cancel()
	if reqCtx == nil {
		t.Fatal("expected requestContext() to return non-nil context")
	}

	client.cancel()
	select {
	case <-client.ctx.Done():
	default:
		t.Fatal("expected client.ctx to be canceled after cancel()")
	}
}

func TestGateway_FailClosedUnknownICAOStation(t *testing.T) {
	_, server, weatherClient, cleanup := setupTestGateway(t)
	defer cleanup()
	weatherClient.ClearHazards()

	// 1. REST /api/v1/conditions?station=ZZZZ must fail closed with 404 Not Found
	respCond, err := http.Get(server.URL + "/api/v1/conditions?station=ZZZZ")
	if err != nil {
		t.Fatalf("GET /api/v1/conditions failed: %v", err)
	}
	respCond.Body.Close()
	if respCond.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 Not Found for unknown station ZZZZ, got %d", respCond.StatusCode)
	}

	// 2. REST /api/v1/minimums?station=KXYZ must fail closed with 404 Not Found
	respMin, err := http.Get(server.URL + "/api/v1/minimums?station=KXYZ")
	if err != nil {
		t.Fatalf("GET /api/v1/minimums failed: %v", err)
	}
	respMin.Body.Close()
	if respMin.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 Not Found for unknown station KXYZ, got %d", respMin.StatusCode)
	}

	// 3. WS EVALUATE_MINIMUMS on partial corridor containing unknown station must fail closed DISQUALIFIED
	conn := dialWS(t, server)
	defer conn.Close()

	evalReq := ClientEnvelope{
		Action:    ActionEvaluateMinimums,
		RequestID: "fail-closed-1",
		Params: ClientParams{
			Corridor: &CorridorParams{
				Departure:     "KAPA",
				Intermediates: []string{"ZZZZ"},
				Destination:   "KDEN",
			},
			RegulatoryContext: &RegulatoryContextParams{
				IsDay:         true,
				IsMountainous: false,
				IsLocal:       true,
			},
		},
	}
	if err := conn.WriteJSON(evalReq); err != nil {
		t.Fatalf("WriteJSON EVALUATE_MINIMUMS failed: %v", err)
	}

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var evalResp ServerEnvelope
	if err := conn.ReadJSON(&evalResp); err != nil {
		t.Fatalf("ReadJSON EVALUATE_MINIMUMS failed: %v", err)
	}
	if evalResp.Event != EventMinimumsEvaluation {
		t.Fatalf("expected MINIMUMS_EVALUATION event, got %s (err=%s)", evalResp.Event, evalResp.Error)
	}

	rawPayload, _ := json.Marshal(evalResp.Payload)
	var rep models.ComplianceReport
	if err := json.Unmarshal(rawPayload, &rep); err != nil {
		t.Fatalf("failed to decode ComplianceReport: %v", err)
	}
	if rep.IsCompliant {
		t.Errorf("expected fail-closed IsCompliant=false when corridor includes unknown station ZZZZ")
	}
	if rep.Verdict != models.VerdictDisqualified {
		t.Errorf("expected verdict DISQUALIFIED, got %s", rep.Verdict)
	}
	if rep.LimitingFactor != models.LimitNoWeatherWithin15NM {
		t.Errorf("expected limiting factor NO_WEATHER_REPORTING_WITHIN_15NM, got %s", rep.LimitingFactor)
	}
	if !strings.Contains(rep.Explanation, "ZZZZ") {
		t.Errorf("expected explanation to name missing station ZZZZ, got %q", rep.Explanation)
	}
}

func TestGateway_StationsEndpoint(t *testing.T) {
	_, server, _, cleanup := setupTestGateway(t)
	defer cleanup()

	resp, err := http.Get(server.URL + "/api/v1/stations")
	if err != nil {
		t.Fatalf("GET /api/v1/stations failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	var body struct {
		Stations []struct {
			ICAO   string  `json:"icao"`
			ElevFt float64 `json:"elev_ft"`
		} `json:"stations"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode /api/v1/stations response: %v", err)
	}

	found := map[string]float64{}
	for _, st := range body.Stations {
		found[st.ICAO] = st.ElevFt
	}
	for icao, wantElev := range map[string]float64{"KBOS": 20, "KLXV": 9927, "KAPA": 5885, "KGJT": 4858} {
		got, ok := found[icao]
		if !ok {
			t.Errorf("missing station %s in /api/v1/stations", icao)
		} else if got != wantElev {
			t.Errorf("station %s elevation: got %.1f, want %.1f", icao, got, wantElev)
		}
	}
}

func TestGateway_InjectPreset_MultiClientBroadcast(t *testing.T) {
	_, server, weatherClient, cleanup := setupTestGateway(t)
	defer cleanup()

	// Connect Client A (injector) and Client B (sibling dispatcher console)
	connA := dialWS(t, server)
	defer connA.Close()
	connB := dialWS(t, server)
	defer connB.Close()

	// Client B subscribes to KLXV + hazards + minimums
	subReq := ClientEnvelope{
		Action:    ActionSubscribe,
		RequestID: "sub-b-1",
		Params: ClientParams{
			Stations: []string{"KLXV"},
			Topics:   []string{"hazards", "minimums"},
		},
	}
	if err := connB.WriteJSON(subReq); err != nil {
		t.Fatalf("Client B SUBSCRIBE write failed: %v", err)
	}
	connB.SetReadDeadline(time.Now().Add(2 * time.Second))
	var subAck ServerEnvelope
	if err := connB.ReadJSON(&subAck); err != nil {
		t.Fatalf("Client B SUBSCRIBE ACK read failed: %v", err)
	}
	if subAck.Event != EventAck {
		t.Fatalf("expected ACK for Client B subscribe, got %s", subAck.Event)
	}

	// Client A injects a custom scenario with updated KLXV METAR, a SIGMET hazard, and a corridor
	injectReq := ClientEnvelope{
		Action:    ActionInjectPreset,
		RequestID: "inject-multi-1",
		Params: ClientParams{
			Preset: map[string]interface{}{
				"name": "CUSTOM_KLXV_SIGMET",
				"stations": []map[string]interface{}{
					{
						"station_id": "KLXV",
						"raw_text":   "KLXV 050600Z 27022G32KT 1SM +SN OVC004 M04/M05 A2965 RMK AO2",
					},
				},
				"hazards": []map[string]interface{}{
					{
						"hazard_id":   "HAZ-CUSTOM-99",
						"advisory_id": "CONVECTIVE SIGMET 99C",
						"hazard_type": "CONVECTIVE_SIGMET",
						"severity":    "SEVERE",
						"summary":     "Severe mountain wave and embedded TS over KLXV",
						"min_alt_ft":  0,
						"max_alt_ft":  42000,
					},
				},
				"corridor": map[string]interface{}{
					"departure":   "KAPA",
					"destination": "KLXV",
				},
				"regulatory_context": map[string]interface{}{
					"is_day":         true,
					"is_mountainous": true,
					"is_local":       false,
					"equipment": map[string]interface{}{
						"nvg_equipped":   true,
						"htaws_equipped": true,
					},
				},
			},
		},
	}
	if err := connA.WriteJSON(injectReq); err != nil {
		t.Fatalf("Client A INJECT_PRESET write failed: %v", err)
	}

	// Client A should receive EventAck
	connA.SetReadDeadline(time.Now().Add(2 * time.Second))
	var ackA ServerEnvelope
	if err := connA.ReadJSON(&ackA); err != nil {
		t.Fatalf("Client A ACK read failed: %v", err)
	}
	if ackA.Event != EventAck || ackA.RequestID != "inject-multi-1" {
		t.Fatalf("expected EventAck for inject-multi-1, got event=%s req=%s err=%s", ackA.Event, ackA.RequestID, ackA.Error)
	}

	// Client B should receive WEATHER_UPDATE (KLXV), HAZARD_ALERT, and MINIMUMS_EVALUATION
	seenEvents := map[string]bool{}
	connB.SetReadDeadline(time.Now().Add(3 * time.Second))
	for i := 0; i < 3; i++ {
		var env ServerEnvelope
		if err := connB.ReadJSON(&env); err != nil {
			t.Fatalf("Client B failed waiting for broadcast %d (seen=%v): %v", i+1, seenEvents, err)
		}
		seenEvents[env.Event] = true
		if env.Event == EventWeatherUpdate && env.StationID != "KLXV" {
			t.Errorf("expected WEATHER_UPDATE for KLXV, got %s", env.StationID)
		}
	}
	for _, want := range []string{EventWeatherUpdate, EventHazardAlert, EventMinimumsEvaluation} {
		if !seenEvents[want] {
			t.Errorf("Client B did not receive expected broadcast event %s (seen=%v)", want, seenEvents)
		}
	}

	// WeatherFeedClient state must reflect the injected KLXV observation
	updated, err := weatherClient.GetMETAR(context.Background(), "KLXV")
	if err != nil {
		t.Fatalf("expected KLXV in WeatherFeedClient, got err=%v", err)
	}
	if updated.CeilingAGLFt != 400.0 || updated.VisibilitySM != 1.0 {
		t.Errorf("expected persisted KLXV ceiling=400 vis=1.0, got ceiling=%.1f vis=%.1f", updated.CeilingAGLFt, updated.VisibilitySM)
	}
}

func TestGateway_InjectPreset_InvalidStationRejected(t *testing.T) {
	_, server, _, cleanup := setupTestGateway(t)
	defer cleanup()

	conn := dialWS(t, server)
	defer conn.Close()

	badReq := ClientEnvelope{
		Action:    ActionInjectPreset,
		RequestID: "inject-bad-1",
		Params: ClientParams{
			Preset: map[string]interface{}{
				"name": "BAD_PRESET",
				"stations": []map[string]interface{}{
					{"station_id": "INVALID!!", "visibility_sm": 10},
				},
			},
		},
	}
	if err := conn.WriteJSON(badReq); err != nil {
		t.Fatalf("WriteJSON failed: %v", err)
	}

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var resp ServerEnvelope
	if err := conn.ReadJSON(&resp); err != nil {
		t.Fatalf("ReadJSON failed: %v", err)
	}
	if resp.Event != EventError {
		t.Fatalf("expected ERROR for invalid station_id, got %s", resp.Event)
	}
}


