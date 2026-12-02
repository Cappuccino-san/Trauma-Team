package gateway

// Client actions supported by the WebSocket protocol.
const (
	ActionSubscribe          = "SUBSCRIBE"
	ActionUnsubscribe        = "UNSUBSCRIBE"
	ActionGetConditions      = "GET_CONDITIONS"
	ActionEvaluateMinimums   = "EVALUATE_MINIMUMS"
	ActionEvaluateKinematics = "EVALUATE_KINEMATICS"
	ActionInjectPreset       = "INJECT_PRESET"
	ActionPing               = "PING"
)

// Server events pushed over the WebSocket connection.
const (
	EventWeatherSnapshot      = "WEATHER_SNAPSHOT"
	EventWeatherUpdate        = "WEATHER_UPDATE"
	EventMinimumsEvaluation   = "MINIMUMS_EVALUATION"
	EventKinematicsEvaluation = "KINEMATICS_EVALUATION"
	EventHazardAlert          = "HAZARD_ALERT"
	EventPong                 = "PONG"
	EventAck                  = "ACK"
	EventError                = "ERROR"
)

// CorridorParams contains route station parameters.
type CorridorParams struct {
	Departure     string   `json:"departure"`
	Destination   string   `json:"destination"`
	Intermediates []string `json:"intermediates"`
}

// RegulatoryContextParams contains mission regulatory flags.
type RegulatoryContextParams struct {
	IsDay                 bool     `json:"is_day"`
	IsMountainous         bool     `json:"is_mountainous"`
	IsLocal               bool     `json:"is_local"`
	AllowOpSpecA021Relief bool     `json:"allow_opspec_a021_relief"`
	IsIFRCertified        bool     `json:"is_ifr_certified"`
	HasIFRAlternate       bool     `json:"has_ifr_alternate"`
	HasSevereWeatherRadar bool     `json:"has_severe_weather_radar"`
	PlannedCruiseAltMSL   float64  `json:"planned_cruise_alt_msl"`
	HighestObstacleMSL    float64  `json:"highest_obstacle_msl"`
	Equipment             struct {
		NVGEquipped            bool `json:"nvg_equipped"`
		HTAWSEquipped          bool `json:"htaws_equipped"`
		RadarAltimeterEquipped bool `json:"radar_altimeter_equipped"`
		AutopilotEquipped      bool `json:"autopilot_equipped"`
	} `json:"equipment"`
}

// KinematicsParams contains mission payload and route parameters for Rust FFI evaluation.
type KinematicsParams struct {
	AirframeID         uint32  `json:"airframe_id"`
	StationElevationFt float64 `json:"station_elevation_ft"`
	TrueCourseDeg      float64 `json:"true_course_deg"`
	LegDistanceNM      float64 `json:"leg_distance_nm"`
	FuelWeightKg       float64 `json:"fuel_weight_kg"`
	Payloads           []struct {
		StationID uint32  `json:"station_id"`
		WeightKg  float64 `json:"weight_kg"`
	} `json:"payloads"`

	// Extended Multi-Leg HEMS Mission Fields (EC135 P2+, Cold-Load, Speed Cap, 14 CFR § 135.267)
	MultiLegMode           bool     `json:"multi_leg_mode,omitempty"`
	DistanceUnit           string   `json:"distance_unit,omitempty"` // "NM" or "SM"
	Leg1Distance           float64  `json:"leg1_distance,omitempty"`
	Leg2Distance           float64  `json:"leg2_distance,omitempty"`
	Leg3Distance           float64  `json:"leg3_distance,omitempty"`
	MaxAllowableSpeedKts   float64  `json:"max_allowable_speed_kts,omitempty"`
	LZElevationFt          float64  `json:"lz_elevation_ft,omitempty"`
	HospitalElevationFt    float64  `json:"hospital_elevation_ft,omitempty"`
	AltimeterInHg          float64  `json:"altimeter_inhg,omitempty"`
	OATCelsius             *float64 `json:"oat_celsius,omitempty"`
	OATFahrenheit          *float64 `json:"oat_fahrenheit,omitempty"`
	WindDirDeg             *float64 `json:"wind_dir_deg,omitempty"`
	WindSpeedKts           *float64 `json:"wind_speed_kts,omitempty"`
	FuelGallons            float64  `json:"fuel_gallons,omitempty"`
	LZLoiterMin            float64  `json:"lz_loiter_min,omitempty"`
	ColdLoadRestartMin     float64  `json:"cold_load_restart_min,omitempty"`
	HospitalLoiterMin      float64  `json:"hospital_loiter_min,omitempty"`
	ColdUnloadRestartMin   float64  `json:"cold_unload_restart_min,omitempty"`
	BaseStartupMin         float64  `json:"base_startup_min,omitempty"`
	BaseShutdownMin        float64  `json:"base_shutdown_min,omitempty"`
	PatientWeightKg        float64  `json:"patient_weight_kg,omitempty"`
	CrewDutyElapsedHr      float64  `json:"crew_duty_elapsed_hr,omitempty"`
	MaxDutyHr              float64  `json:"max_duty_hr,omitempty"`
	AuxFuelTankInstalled   bool     `json:"aux_fuel_tank_installed,omitempty"`
	IsIFRReserve           bool     `json:"is_ifr_reserve,omitempty"`
	IsElevatedHelipad      bool     `json:"is_elevated_helipad,omitempty"`
	StrictMissingDataMode  bool     `json:"strict_missing_data_mode,omitempty"`
	HasExplicitEmptyWeight bool     `json:"has_explicit_empty_weight,omitempty"`
	HasExplicitEmptyCG     bool     `json:"has_explicit_empty_cg,omitempty"`
	HasExplicitAltimeter   bool     `json:"has_explicit_altimeter,omitempty"`
	HasExplicitWinds       bool     `json:"has_explicit_winds,omitempty"`
	OverrideEmptyWeightKg  float64  `json:"override_empty_weight_kg,omitempty"`
	OverrideEmptyCGLongMM  float64  `json:"override_empty_cg_long_mm,omitempty"`
}

// PresetStationInput defines a station METAR payload in INJECT_PRESET requests.
type PresetStationInput struct {
	StationID      string  `json:"station_id"`
	RawText        string  `json:"raw_text,omitempty"`
	WindDirDeg     float64 `json:"wind_dir_deg,omitempty"`
	WindSpeedKts   float64 `json:"wind_speed_kts,omitempty"`
	WindGustKts    float64 `json:"wind_gust_kts,omitempty"`
	VisibilitySM   float64 `json:"visibility_sm,omitempty"`
	CeilingAGLFt   float64 `json:"ceiling_agl_ft,omitempty"`
	TemperatureC   float64 `json:"temperature_c,omitempty"`
	DewpointC      float64 `json:"dewpoint_c,omitempty"`
	AltimeterInHg  float64 `json:"altimeter_inhg,omitempty"`
	FlightCategory string  `json:"flight_category,omitempty"`
}

// PresetHazardInput defines a SIGMET/AIRMET hazard payload in INJECT_PRESET requests.
type PresetHazardInput struct {
	HazardID   string `json:"hazard_id,omitempty"`
	AdvisoryID string `json:"advisory_id,omitempty"`
	HazardType string `json:"hazard_type,omitempty"`
	Severity   string `json:"severity,omitempty"`
	Summary    string `json:"summary,omitempty"`
	RawText    string `json:"raw_text,omitempty"`
	MinAltFt   float64 `json:"min_alt_ft,omitempty"`
	MaxAltFt   float64 `json:"max_alt_ft,omitempty"`
	Polygon    []struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"polygon,omitempty"`
	Active *bool `json:"active,omitempty"`
}

// PresetPayload defines the structured scenario payload for ActionInjectPreset.
type PresetPayload struct {
	Name              string                   `json:"name,omitempty"`
	Stations          []PresetStationInput     `json:"stations,omitempty"`
	Hazards           []PresetHazardInput      `json:"hazards,omitempty"`
	Corridor          *CorridorParams          `json:"corridor,omitempty"`
	RegulatoryContext *RegulatoryContextParams `json:"regulatory_context,omitempty"`
}

// ClientParams represents the polymorphic payload in client requests.
type ClientParams struct {
	Station           string                   `json:"station,omitempty"`
	Stations          []string                 `json:"stations,omitempty"`
	Topics            []string                 `json:"topics,omitempty"`
	Corridor          *CorridorParams          `json:"corridor,omitempty"`
	RegulatoryContext *RegulatoryContextParams `json:"regulatory_context,omitempty"`
	Kinematics        *KinematicsParams        `json:"kinematics,omitempty"`
	Preset            interface{}              `json:"preset,omitempty"`
}

// ClientEnvelope defines the inbound JSON contract from frontend clients (e.g. Svelte).
type ClientEnvelope struct {
	Action    string       `json:"action"`
	RequestID string       `json:"request_id,omitempty"`
	Timestamp int64        `json:"timestamp,omitempty"` // epoch ms for ping
	Params    ClientParams `json:"params,omitempty"`
}

// ServerEnvelope defines the outbound JSON contract streamed to frontend clients.
type ServerEnvelope struct {
	Event        string            `json:"event"`
	RequestID    string            `json:"request_id,omitempty"`
	TimestampUTC string            `json:"timestamp_utc"`
	Seq          uint64            `json:"seq"`
	StationID    string            `json:"station_id,omitempty"`
	Payload      interface{}       `json:"payload,omitempty"`
	Metadata     map[string]string `json:"metadata,omitempty"`
	Error        string            `json:"error,omitempty"`
}
