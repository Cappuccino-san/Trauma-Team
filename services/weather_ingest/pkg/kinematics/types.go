package kinematics

import (
	"fmt"
	"traumateam/weather_ingest/pkg/models"
)

// AirframeID identifies the certified OEM rotorcraft model in the Rust RFM engine.
type AirframeID uint32

const (
	AirframeAirbusH145        AirframeID = 0
	AirframeBell429           AirframeID = 1
	AirframeAirbusEC135P2Plus AirframeID = 2
)

func (a AirframeID) String() string {
	switch a {
	case AirframeAirbusH145:
		return "Airbus H145 (BK117 D-2)"
	case AirframeBell429:
		return "Bell 429 GlobalRanger"
	case AirframeAirbusEC135P2Plus:
		return "Airbus EC135 P2+ (PW206B2)"
	default:
		return "Unknown Airframe"
	}
}

// StationID identifies an airframe mass-and-balance payload station in the Rust RFM engine.
type StationID uint32

const (
	StationPilotRH                StationID = 0
	StationCopilotLH              StationID = 1
	StationCrewAttendantAftLH     StationID = 2
	StationCrewAttendantAftRH     StationID = 3
	StationCrewAttendantLH        StationID = 4
	StationCrewAttendantRH        StationID = 5
	StationPrimaryPatientLitter   StationID = 6
	StationSecondaryPatientLitter StationID = 7
	StationMedicalCabinetRack     StationID = 8
	StationMedicalEquipmentRack   StationID = 9
	StationOxygenSystem           StationID = 10
	StationAftAvionicsCargo       StationID = 11
	StationAftBaggage             StationID = 12
	StationRescueHoistRH          StationID = 13
)

// PayloadStationInput represents a discrete payload weight placed at an aircraft station.
type PayloadStationInput struct {
	StationID StationID `json:"station_id"`
	WeightKg  float64   `json:"weight_kg"`
}

// cFfiPayloadItem mirrors Rust `#[repr(C)] pub struct FfiPayloadItem`.
type cFfiPayloadItem struct {
	StationID uint32
	Padding   uint32
	WeightKg  float64
}

// cFfiWeatherMissionInput mirrors Rust `#[repr(C)] pub struct FfiWeatherMissionInput`.
type cFfiWeatherMissionInput struct {
	AirframeID         uint32
	Padding            uint32
	StationElevationFt float64
	AltimeterInHg      float64
	OATCelsius         float64
	WindDirDeg         float64
	WindSpeedKts       float64
	TrueCourseDeg      float64
	LegDistanceNM      float64
	FuelWeightKg       float64
}

// cFfiMassBalanceResult mirrors Rust `#[repr(C)] pub struct FfiMassBalanceResult`.
type cFfiMassBalanceResult struct {
	StatusCode         int32
	LimitingFactorCode uint32
	IsGWCompliant      uint8
	IsLongCGCompliant  uint8
	IsLatCGCompliant   uint8
	IsOverallCompliant uint8
	Padding            uint32
	GrossWeightKg      float64
	CGLongMM           float64
	CGLatMM            float64
	FwdLimitMM         float64
	AftLimitMM         float64
	LeftLimitMM        float64
	RightLimitMM       float64
	FwdMarginMM        float64
	AftMarginMM        float64
	LeftMarginMM       float64
	RightMarginMM      float64
}

// cFfiPerformanceKinematicResult mirrors Rust `#[repr(C)] pub struct FfiPerformanceKinematicResult`.
type cFfiPerformanceKinematicResult struct {
	StatusCode              int32
	VerdictCode             uint32
	LimitingFactorCode      uint32
	IsFeasible              uint8
	IsWindFlyable           uint8
	Padding                 [2]uint8
	PressureAltitudeFt      float64
	DensityAltitudeFt       float64
	MaxIGEHoverWeightKg     float64
	MaxOGEHoverWeightKg     float64
	MaxOEICatAWeightKg      float64
	IGEMarginKg             float64
	OGEMarginKg             float64
	OEICatAMarginKg         float64
	CruiseTASKts            float64
	CruiseFuelFlowKgHr      float64
	HoverOGEFuelFlowKgHr    float64
	LoiterFuelFlowKgHr      float64
	GroundspeedKts          float64
	TrueHeadingDeg          float64
	WindCorrectionAngleDeg  float64
	HeadwindComponentKts    float64
	CrosswindComponentKts   float64
	LegETEMinutes           float64
	LegFuelBurnKg           float64
	RemainingFuelKg         float64
	ReserveFuel20MinKg      float64
	ReserveMarginKg         float64
	MassBalance             cFfiMassBalanceResult
}

// MassBalanceEvaluation is the idiomatic Go struct parsed from `FfiMassBalanceResult`.
type MassBalanceEvaluation struct {
	IsGWCompliant      bool    `json:"is_gw_compliant"`
	IsLongCGCompliant  bool    `json:"is_long_cg_compliant"`
	IsLatCGCompliant   bool    `json:"is_lat_cg_compliant"`
	IsOverallCompliant bool    `json:"is_overall_compliant"`
	LimitingFactor     string  `json:"limiting_factor"`
	GrossWeightKg      float64 `json:"gross_weight_kg"`
	CGLongMM           float64 `json:"cg_long_mm"`
	CGLatMM            float64 `json:"cg_lat_mm"`
	FwdLimitMM         float64 `json:"fwd_limit_mm"`
	AftLimitMM         float64 `json:"aft_limit_mm"`
	LeftLimitMM        float64 `json:"left_limit_mm"`
	RightLimitMM       float64 `json:"right_limit_mm"`
	FwdMarginMM        float64 `json:"fwd_margin_mm"`
	AftMarginMM        float64 `json:"aft_margin_mm"`
	LeftMarginMM       float64 `json:"left_margin_mm"`
	RightMarginMM      float64 `json:"right_margin_mm"`
}

// MissionKinematicsRequest combines meteorological data (from a decoded NOAA METAR)
// with mission route and payload parameters to be evaluated by the Rust physics core.
type MissionKinematicsRequest struct {
	Airframe           AirframeID            `json:"airframe"`
	StationElevationFt float64               `json:"station_elevation_ft"`
	Weather            *models.METAR         `json:"weather"`
	TrueCourseDeg      float64               `json:"true_course_deg"`
	LegDistanceNM      float64               `json:"leg_distance_nm"`
	FuelWeightKg       float64               `json:"fuel_weight_kg"`
	Payloads           []PayloadStationInput `json:"payloads"`
}

// MissionKinematicsEvaluation is the idiomatic Go struct parsed from `FfiPerformanceKinematicResult`.
type MissionKinematicsEvaluation struct {
	Airframe               string                `json:"airframe"`
	Verdict                string                `json:"verdict"`
	LimitingFactor         string                `json:"limiting_factor"`
	IsFeasible             bool                  `json:"is_feasible"`
	IsWindFlyable          bool                  `json:"is_wind_flyable"`
	PressureAltitudeFt     float64               `json:"pressure_altitude_ft"`
	DensityAltitudeFt      float64               `json:"density_altitude_ft"`
	MaxIGEHoverWeightKg    float64               `json:"max_ige_hover_weight_kg"`
	MaxOGEHoverWeightKg    float64               `json:"max_oge_hover_weight_kg"`
	MaxOEICatAWeightKg     float64               `json:"max_oei_cat_a_weight_kg"`
	IGEMarginKg            float64               `json:"ige_margin_kg"`
	OGEMarginKg            float64               `json:"oge_margin_kg"`
	OEICatAMarginKg        float64               `json:"oei_cat_a_margin_kg"`
	CruiseTASKts           float64               `json:"cruise_tas_kts"`
	CruiseFuelFlowKgHr     float64               `json:"cruise_fuel_flow_kg_hr"`
	HoverOGEFuelFlowKgHr   float64               `json:"hover_oge_fuel_flow_kg_hr"`
	LoiterFuelFlowKgHr     float64               `json:"loiter_fuel_flow_kg_hr"`
	GroundspeedKts         float64               `json:"groundspeed_kts"`
	TrueHeadingDeg         float64               `json:"true_heading_deg"`
	WindCorrectionAngleDeg float64               `json:"wind_correction_angle_deg"`
	HeadwindComponentKts   float64               `json:"headwind_component_kts"`
	CrosswindComponentKts  float64               `json:"crosswind_component_kts"`
	LegETEMinutes          float64               `json:"leg_ete_minutes"`
	LegFuelBurnKg          float64               `json:"leg_fuel_burn_kg"`
	RemainingFuelKg        float64               `json:"remaining_fuel_kg"`
	ReserveFuel20MinKg     float64               `json:"reserve_fuel_20min_kg"`
	ReserveMarginKg        float64               `json:"reserve_margin_kg"`
	MassBalance            MassBalanceEvaluation `json:"mass_balance"`
}

func decodeVerdictCode(code uint32) string {
	switch code {
	case 0:
		return "GO"
	case 1:
		return "CAUTION"
	default:
		return "NO-GO"
	}
}

func decodeLimitingFactorCode(code uint32) string {
	switch code {
	case 0:
		return "NONE"
	case 1:
		return "MTOW_EXCEEDED"
	case 2:
		return "MIN_WEIGHT_VIOLATION"
	case 3:
		return "LONGITUDINAL_CG_FORWARD_EXCEEDED"
	case 4:
		return "LONGITUDINAL_CG_AFT_EXCEEDED"
	case 5:
		return "LATERAL_CG_LEFT_EXCEEDED"
	case 6:
		return "LATERAL_CG_RIGHT_EXCEEDED"
	case 7:
		return "OGE_HOVER_SCENE_DEFICIT"
	case 8:
		return "IGE_HOVER_DEFICIT"
	case 9:
		return "OEI_CAT_A_HELIPAD_DEFICIT"
	case 10:
		return "FAR_135_615_CEILING_BELOW_MINIMUMS"
	case 11:
		return "FAR_135_615_VISIBILITY_BELOW_MINIMUMS"
	case 12:
		return "FAR_135_209_VFR_RESERVE_VIOLATION"
	case 13:
		return "IFR_RESERVE_VIOLATION"
	case 14:
		return "SEVERE_WEATHER_HAZARD"
	case 15:
		return "TERRAIN_OBSTACLE_CLEARANCE_VIOLATION"
	case 16:
		return "UNFLYABLE_WIND"
	case 17:
		return "FAR_135_267_CREW_DUTY_EXCEEDED"
	case 18:
		return "FUEL_TANK_CAPACITY_EXCEEDED"
	case 19:
		return "MISSING_REQUIRED_AIRCRAFT_DATA"
	default:
		return fmt.Sprintf("FFI_ERROR_CODE_%d", code)
	}
}

func marshalCPayloads(payloads []PayloadStationInput) []cFfiPayloadItem {
	if len(payloads) == 0 {
		return nil
	}
	out := make([]cFfiPayloadItem, len(payloads))
	for i, p := range payloads {
		out[i] = cFfiPayloadItem{
			StationID: uint32(p.StationID),
			Padding:   0,
			WeightKg:  p.WeightKg,
		}
	}
	return out
}

func parseMassBalanceResult(raw cFfiMassBalanceResult) MassBalanceEvaluation {
	return MassBalanceEvaluation{
		IsGWCompliant:      raw.IsGWCompliant != 0,
		IsLongCGCompliant:  raw.IsLongCGCompliant != 0,
		IsLatCGCompliant:   raw.IsLatCGCompliant != 0,
		IsOverallCompliant: raw.IsOverallCompliant != 0,
		LimitingFactor:     decodeLimitingFactorCode(raw.LimitingFactorCode),
		GrossWeightKg:      raw.GrossWeightKg,
		CGLongMM:           raw.CGLongMM,
		CGLatMM:            raw.CGLatMM,
		FwdLimitMM:         raw.FwdLimitMM,
		AftLimitMM:         raw.AftLimitMM,
		LeftLimitMM:        raw.LeftLimitMM,
		RightLimitMM       : raw.RightLimitMM,
		FwdMarginMM:        raw.FwdMarginMM,
		AftMarginMM:        raw.AftMarginMM,
		LeftMarginMM:       raw.LeftMarginMM,
		RightMarginMM:      raw.RightMarginMM,
	}
}

func parseKinematicsResult(airframe AirframeID, raw cFfiPerformanceKinematicResult) *MissionKinematicsEvaluation {
	return &MissionKinematicsEvaluation{
		Airframe:               airframe.String(),
		Verdict:                decodeVerdictCode(raw.VerdictCode),
		LimitingFactor:         decodeLimitingFactorCode(raw.LimitingFactorCode),
		IsFeasible:             raw.IsFeasible != 0,
		IsWindFlyable:          raw.IsWindFlyable != 0,
		PressureAltitudeFt:     raw.PressureAltitudeFt,
		DensityAltitudeFt:      raw.DensityAltitudeFt,
		MaxIGEHoverWeightKg:    raw.MaxIGEHoverWeightKg,
		MaxOGEHoverWeightKg:    raw.MaxOGEHoverWeightKg,
		MaxOEICatAWeightKg:     raw.MaxOEICatAWeightKg,
		IGEMarginKg:            raw.IGEMarginKg,
		OGEMarginKg:            raw.OGEMarginKg,
		OEICatAMarginKg:        raw.OEICatAMarginKg,
		CruiseTASKts:           raw.CruiseTASKts,
		CruiseFuelFlowKgHr:     raw.CruiseFuelFlowKgHr,
		HoverOGEFuelFlowKgHr:   raw.HoverOGEFuelFlowKgHr,
		LoiterFuelFlowKgHr:     raw.LoiterFuelFlowKgHr,
		GroundspeedKts:         raw.GroundspeedKts,
		TrueHeadingDeg:         raw.TrueHeadingDeg,
		WindCorrectionAngleDeg: raw.WindCorrectionAngleDeg,
		HeadwindComponentKts:   raw.HeadwindComponentKts,
		CrosswindComponentKts:  raw.CrosswindComponentKts,
		LegETEMinutes:          raw.LegETEMinutes,
		LegFuelBurnKg:          raw.LegFuelBurnKg,
		RemainingFuelKg:        raw.RemainingFuelKg,
		ReserveFuel20MinKg:     raw.ReserveFuel20MinKg,
		ReserveMarginKg:        raw.ReserveMarginKg,
		MassBalance:            parseMassBalanceResult(raw.MassBalance),
	}
}

// Unit conversion constants mirroring crates/traumateam_rfm/src/units.rs.
const (
	SMToNM               = 5280.0 / (1852.0 * 3.280839895013123)
	USGalToLiters        = 3.785411784
	JetAStdDensityKgPerL = 0.804
	JetAThermalBeta      = 0.00095
	LbsToKg              = 0.45359237
)

// SMToNauticalMiles converts statute miles to nautical miles.
func SMToNauticalMiles(sm float64) float64 {
	return sm * SMToNM
}

// FahrenheitToCelsius converts degrees Fahrenheit to degrees Celsius.
func FahrenheitToCelsius(f float64) float64 {
	return (f - 32.0) * 5.0 / 9.0
}

// GallonsToJetAKg converts US gallons of Jet-A1 to kilograms using temperature-adjusted density.
func GallonsToJetAKg(gallons, oatC float64) float64 {
	rho := JetAStdDensityKgPerL * (1.0 - JetAThermalBeta*(oatC-15.0))
	return gallons * USGalToLiters * rho
}

// cFfiHemsMissionInput mirrors Rust `#[repr(C)] pub struct FfiHemsMissionInput`.
type cFfiHemsMissionInput struct {
	AirframeID              uint32
	AuxFuelTankInstalled    uint8
	IsIFRReserve            uint8
	IsElevatedHelipad       uint8
	StrictMissingDataMode   uint8
	HasExplicitEmptyWeight  uint8
	HasExplicitEmptyCG      uint8
	HasExplicitAltimeter    uint8
	HasExplicitWinds        uint8
	Padding                 uint32
	BaseElevationFt         float64
	LZElevationFt           float64
	HospitalElevationFt     float64
	AltimeterInHg           float64
	OATCelsius              float64
	WindDirDeg              float64
	WindSpeedKts            float64
	TrueCourseDeg           float64
	Leg1DistanceNM          float64
	Leg2DistanceNM          float64
	Leg3DistanceNM          float64
	MaxAllowableSpeedKts    float64
	LZLoiterMin             float64
	ColdLoadRestartMin      float64
	HospitalLoiterMin       float64
	ColdUnloadRestartMin    float64
	BaseStartupMin          float64
	BaseShutdownMin         float64
	InitialFuelKg           float64
	PatientWeightKg         float64
	CrewDutyElapsedHr       float64
	MaxDutyHr               float64
	OverrideEmptyWeightKg   float64
	OverrideEmptyCGLongMM   float64
}

// cFfiHemsPhaseCg mirrors Rust `#[repr(C)] pub struct FfiHemsPhaseCg`.
type cFfiHemsPhaseCg struct {
	GrossWeightKg float64
	FuelKg        float64
	CGLongMM      float64
	CGLatMM       float64
	IsCompliant   uint8
	Padding       [7]uint8
}

// cFfiHemsMissionResult mirrors Rust `#[repr(C)] pub struct FfiHemsMissionResult`.
type cFfiHemsMissionResult struct {
	StatusCode                 int32
	VerdictCode                uint32
	LimitingFactorCode         uint32
	ViolationsMask             uint32
	IsFeasible                 uint8
	IsWindFlyable              uint8
	Padding                    [6]uint8
	LZPressureAltitudeFt       float64
	LZDensityAltitudeFt        float64
	RFMCruiseTASKts            float64
	EffectiveTASKts            float64
	GroundspeedKts             float64
	CruiseFuelFlowKgHr         float64
	TotalDistanceNM            float64
	Leg1ETEMin                 float64
	Leg2ETEMin                 float64
	Leg3ETEMin                 float64
	TotalFlightTimeMin         float64
	TotalGroundTimeMin         float64
	TotalMissionTimeMin        float64
	ProjectedDutyHr            float64
	MaxDutyHr                  float64
	DutyMarginMin              float64
	HotLoadSavingsRequiredMin  float64
	UsableFuelCapacityKg       float64
	FuelTankExcessKg           float64
	TotalFuelBurnKg            float64
	RestartFuelBurnKg          float64
	RemainingFuelKg            float64
	RequiredReserveFuelKg      float64
	ReserveMarginKg            float64
	ReserveMarginMin           float64
	MaxIGEHoverWeightKg        float64
	MaxOGEHoverWeightKg        float64
	MaxOEICatAWeightKg         float64
	LZIGEMarginKg              float64
	LZOGEMarginKg              float64
	HospitalOEIMarginKg        float64
	RequiredDefuelKg           float64
	PhaseTakeoff               cFfiHemsPhaseCg
	PhaseLZDeparture           cFfiHemsPhaseCg
	PhaseHospitalDeparture     cFfiHemsPhaseCg
	PhaseBaseLanding           cFfiHemsPhaseCg
	TakeoffMB                  cFfiMassBalanceResult
	LZMB                       cFfiMassBalanceResult
}

// HemsPhaseState represents Weight, Fuel, and CG coordinates at a discrete HEMS mission phase.
type HemsPhaseState struct {
	GrossWeightKg float64 `json:"gross_weight_kg"`
	FuelKg        float64 `json:"fuel_kg"`
	CGLongMM      float64 `json:"cg_long_mm"`
	CGLatMM       float64 `json:"cg_lat_mm"`
	IsCompliant   bool    `json:"is_compliant"`
}

// HemsMissionRequest configures a complete 3-transit / 7-phase HEMS mission evaluation.
type HemsMissionRequest struct {
	Airframe               AirframeID            `json:"airframe"`
	BaseElevationFt        float64               `json:"base_elevation_ft"`
	LZElevationFt          float64               `json:"lz_elevation_ft"`
	HospitalElevationFt    float64               `json:"hospital_elevation_ft"`
	AltimeterInHg          float64               `json:"altimeter_inhg"`
	OATCelsius             float64               `json:"oat_celsius"`
	WindDirDeg             float64               `json:"wind_dir_deg"`
	WindSpeedKts           float64               `json:"wind_speed_kts"`
	TrueCourseDeg          float64               `json:"true_course_deg"`
	DistanceUnit           string                `json:"distance_unit"` // "NM" (default) or "SM"
	Leg1Distance           float64               `json:"leg1_distance"`
	Leg2Distance           float64               `json:"leg2_distance"`
	Leg3Distance           float64               `json:"leg3_distance"`
	MaxAllowableSpeedKts   float64               `json:"max_allowable_speed_kts"`
	LZLoiterMin            float64               `json:"lz_loiter_min"`
	ColdLoadRestartMin     float64               `json:"cold_load_restart_min"`
	HospitalLoiterMin      float64               `json:"hospital_loiter_min"`
	ColdUnloadRestartMin   float64               `json:"cold_unload_restart_min"`
	BaseStartupMin         float64               `json:"base_startup_min"`
	BaseShutdownMin        float64               `json:"base_shutdown_min"`
	InitialFuelKg          float64               `json:"initial_fuel_kg"`
	InitialFuelGal         float64               `json:"initial_fuel_gal,omitempty"`
	AuxFuelTankInstalled   bool                  `json:"aux_fuel_tank_installed"`
	PatientWeightKg        float64               `json:"patient_weight_kg"`
	CrewDutyElapsedHr      float64               `json:"crew_duty_elapsed_hr"`
	MaxDutyHr              float64               `json:"max_duty_hr"`
	IsIFRReserve           bool                  `json:"is_ifr_reserve"`
	IsElevatedHelipad      bool                  `json:"is_elevated_helipad"`
	StrictMissingDataMode  bool                  `json:"strict_missing_data_mode"`
	HasExplicitEmptyWeight bool                  `json:"has_explicit_empty_weight"`
	HasExplicitEmptyCG     bool                  `json:"has_explicit_empty_cg"`
	HasExplicitAltimeter   bool                  `json:"has_explicit_altimeter"`
	HasExplicitWinds       bool                  `json:"has_explicit_winds"`
	OverrideEmptyWeightKg  float64               `json:"override_empty_weight_kg,omitempty"`
	OverrideEmptyCGLongMM  float64               `json:"override_empty_cg_long_mm,omitempty"`
	Payloads               []PayloadStationInput `json:"payloads"`
}

// HemsMissionEvaluation is the idiomatic Go response from `traumateam_eval_hems_mission_ffi`.
type HemsMissionEvaluation struct {
	Airframe                   string                `json:"airframe"`
	Verdict                    string                `json:"verdict"`
	LimitingFactor             string                `json:"limiting_factor"`
	ViolationsMask             uint32                `json:"violations_mask"`
	ActiveViolations           []string              `json:"active_violations"`
	ActionableAdvisory         string                `json:"actionable_advisory"`
	IsFeasible                 bool                  `json:"is_feasible"`
	IsWindFlyable              bool                  `json:"is_wind_flyable"`
	PressureAltitudeFt         float64               `json:"pressure_altitude_ft"`
	DensityAltitudeFt          float64               `json:"density_altitude_ft"`
	RFMCruiseTASKts            float64               `json:"rfm_cruise_tas_kts"`
	CruiseTASKts               float64               `json:"cruise_tas_kts"`
	GroundspeedKts             float64               `json:"groundspeed_kts"`
	CruiseFuelFlowKgHr         float64               `json:"cruise_fuel_flow_kg_hr"`
	TotalDistanceNM            float64               `json:"total_distance_nm"`
	Leg1ETEMin                 float64               `json:"leg1_ete_min"`
	Leg2ETEMin                 float64               `json:"leg2_ete_min"`
	Leg3ETEMin                 float64               `json:"leg3_ete_min"`
	TotalFlightTimeMin         float64               `json:"total_flight_time_min"`
	TotalGroundTimeMin         float64               `json:"total_ground_time_min"`
	TotalETEMinutes            float64               `json:"total_ete_minutes"`
	ProjectedDutyHr            float64               `json:"projected_duty_hr"`
	MaxDutyHr                  float64               `json:"max_duty_hr"`
	DutyMarginMin              float64               `json:"duty_margin_min"`
	HotLoadSavingsRequiredMin  float64               `json:"hot_load_savings_required_min"`
	UsableFuelCapacityKg       float64               `json:"usable_fuel_capacity_kg"`
	FuelTankExcessKg           float64               `json:"fuel_tank_excess_kg"`
	TotalFuelBurnKg            float64               `json:"total_fuel_burn_kg"`
	RestartFuelBurnKg          float64               `json:"restart_fuel_burn_kg"`
	RemainingFuelKg            float64               `json:"remaining_fuel_kg"`
	RequiredReserveFuelKg      float64               `json:"required_reserve_fuel_kg"`
	ReserveMarginKg            float64               `json:"reserve_margin_kg"`
	ReserveMarginMinutes       float64               `json:"reserve_margin_minutes"`
	MaxIGEHoverWeightKg        float64               `json:"max_ige_hover_weight_kg"`
	MaxOGEHoverWeightKg        float64               `json:"max_oge_hover_weight_kg"`
	MaxOEICatAWeightKg         float64               `json:"max_oei_cat_a_weight_kg"`
	IGEMarginKg                float64               `json:"ige_margin_kg"`
	OGEMarginKg                float64               `json:"oge_margin_kg"`
	OEICatAMarginKg            float64               `json:"oei_cat_a_margin_kg"`
	RequiredFuelOffloadKg      float64               `json:"required_fuel_offload_kg"`
	PhaseTakeoff               HemsPhaseState        `json:"phase_takeoff"`
	PhaseLZDeparture           HemsPhaseState        `json:"phase_lz_departure"`
	PhaseHospitalDeparture     HemsPhaseState        `json:"phase_hospital_departure"`
	PhaseBaseLanding           HemsPhaseState        `json:"phase_base_landing"`
	MassBalance                MassBalanceEvaluation `json:"mass_balance"`
	LZMassBalance              MassBalanceEvaluation `json:"lz_mass_balance"`
}

func boolToU8(b bool) uint8 {
	if b {
		return 1
	}
	return 0
}

func buildCFfiHemsInput(req HemsMissionRequest) cFfiHemsMissionInput {
	altInHg := req.AltimeterInHg
	if altInHg <= 10.0 {
		altInHg = 29.92
	}
	leg1 := req.Leg1Distance
	leg2 := req.Leg2Distance
	leg3 := req.Leg3Distance
	if req.DistanceUnit == "SM" || req.DistanceUnit == "sm" {
		leg1 = SMToNauticalMiles(leg1)
		leg2 = SMToNauticalMiles(leg2)
		leg3 = SMToNauticalMiles(leg3)
	}
	fuelKg := req.InitialFuelKg
	if fuelKg <= 0 && req.InitialFuelGal > 0 {
		fuelKg = GallonsToJetAKg(req.InitialFuelGal, req.OATCelsius)
	}
	maxDuty := req.MaxDutyHr
	if maxDuty <= 0 {
		maxDuty = 14.0
	}
	baseElev := req.BaseElevationFt
	hospElev := req.HospitalElevationFt
	if baseElev == 0 && req.LZElevationFt > 0 {
		baseElev = req.LZElevationFt
	}
	if hospElev == 0 && req.LZElevationFt > 0 {
		hospElev = req.LZElevationFt
	}
	return cFfiHemsMissionInput{
		AirframeID:             uint32(req.Airframe),
		AuxFuelTankInstalled:   boolToU8(req.AuxFuelTankInstalled),
		IsIFRReserve:           boolToU8(req.IsIFRReserve),
		IsElevatedHelipad:      boolToU8(req.IsElevatedHelipad),
		StrictMissingDataMode:  boolToU8(req.StrictMissingDataMode),
		HasExplicitEmptyWeight: boolToU8(req.HasExplicitEmptyWeight),
		HasExplicitEmptyCG:     boolToU8(req.HasExplicitEmptyCG),
		HasExplicitAltimeter:   boolToU8(req.HasExplicitAltimeter),
		HasExplicitWinds:       boolToU8(req.HasExplicitWinds),
		BaseElevationFt:        baseElev,
		LZElevationFt:          req.LZElevationFt,
		HospitalElevationFt:    hospElev,
		AltimeterInHg:          altInHg,
		OATCelsius:             req.OATCelsius,
		WindDirDeg:             req.WindDirDeg,
		WindSpeedKts:           req.WindSpeedKts,
		TrueCourseDeg:          req.TrueCourseDeg,
		Leg1DistanceNM:         leg1,
		Leg2DistanceNM:         leg2,
		Leg3DistanceNM:         leg3,
		MaxAllowableSpeedKts:   req.MaxAllowableSpeedKts,
		LZLoiterMin:            req.LZLoiterMin,
		ColdLoadRestartMin:     req.ColdLoadRestartMin,
		HospitalLoiterMin:      req.HospitalLoiterMin,
		ColdUnloadRestartMin:   req.ColdUnloadRestartMin,
		BaseStartupMin:         req.BaseStartupMin,
		BaseShutdownMin:        req.BaseShutdownMin,
		InitialFuelKg:          fuelKg,
		PatientWeightKg:        req.PatientWeightKg,
		CrewDutyElapsedHr:      req.CrewDutyElapsedHr,
		MaxDutyHr:              maxDuty,
		OverrideEmptyWeightKg:  req.OverrideEmptyWeightKg,
		OverrideEmptyCGLongMM:  req.OverrideEmptyCGLongMM,
	}
}

func decodeViolationsMask(mask uint32) []string {
	out := make([]string, 0)
	if mask&(1<<0) != 0 {
		out = append(out, "MISSING_REQUIRED_AIRCRAFT_DATA")
	}
	if mask&(1<<1) != 0 {
		out = append(out, "FUEL_TANK_CAPACITY_EXCEEDED")
	}
	if mask&(1<<2) != 0 {
		out = append(out, "MASS_BALANCE_ENVELOPE_VIOLATION")
	}
	if mask&(1<<3) != 0 {
		out = append(out, "UNFLYABLE_WIND")
	}
	if mask&(1<<4) != 0 {
		out = append(out, "OGE_HOVER_SCENE_DEFICIT")
	}
	if mask&(1<<5) != 0 {
		out = append(out, "IGE_HOVER_DEFICIT")
	}
	if mask&(1<<6) != 0 {
		out = append(out, "OEI_CAT_A_HELIPAD_DEFICIT")
	}
	if mask&(1<<7) != 0 {
		out = append(out, "FUEL_RESERVE_VIOLATION")
	}
	if mask&(1<<8) != 0 {
		out = append(out, "FAR_135_267_CREW_DUTY_EXCEEDED")
	}
	return out
}

func parseHemsPhase(raw cFfiHemsPhaseCg) HemsPhaseState {
	return HemsPhaseState{
		GrossWeightKg: raw.GrossWeightKg,
		FuelKg:        raw.FuelKg,
		CGLongMM:      raw.CGLongMM,
		CGLatMM:       raw.CGLatMM,
		IsCompliant:   raw.IsCompliant != 0,
	}
}

func parseHemsMissionResult(airframe AirframeID, raw cFfiHemsMissionResult) *HemsMissionEvaluation {
	limiting := decodeLimitingFactorCode(raw.LimitingFactorCode)
	advisory := ""
	switch limiting {
	case "MISSING_REQUIRED_AIRCRAFT_DATA":
		advisory = "FAIL-CLOSED: Provide verified tail BEW, Empty CG, QNH altimeter, and Winds Aloft before dispatch."
	case "FUEL_TANK_CAPACITY_EXCEEDED":
		advisory = fmt.Sprintf("VERIFY AUX TANK OR DEFUEL %.1f KG JET-A (EXCEEDS %.1f KG USABLE CAP)", raw.FuelTankExcessKg, raw.UsableFuelCapacityKg)
	case "FAR_135_267_CREW_DUTY_EXCEEDED":
		advisory = fmt.Sprintf("HOT-LOAD SAVING >= %.1f MIN OR ASSIGN RELIEF CREW (PROJECTED %.2f / %.1f HR)", raw.HotLoadSavingsRequiredMin, raw.ProjectedDutyHr, raw.MaxDutyHr)
	case "OGE_HOVER_SCENE_DEFICIT", "MTOW_EXCEEDED":
		advisory = fmt.Sprintf("DEFUEL %.1f KG JET-A OR OFFLOAD PAYLOAD", raw.RequiredDefuelKg)
	default:
		if raw.DutyMarginMin < 30.0 && raw.DutyMarginMin >= 0 {
			advisory = fmt.Sprintf("CAUTION: ONLY %.1f MIN UNDER 14 CFR § 135.267 DUTY LIMIT — CONSIDER HOT-LOAD", raw.DutyMarginMin)
		}
	}

	return &HemsMissionEvaluation{
		Airframe:                  airframe.String(),
		Verdict:                   decodeVerdictCode(raw.VerdictCode),
		LimitingFactor:            limiting,
		ViolationsMask:            raw.ViolationsMask,
		ActiveViolations:          decodeViolationsMask(raw.ViolationsMask),
		ActionableAdvisory:        advisory,
		IsFeasible:                raw.IsFeasible != 0,
		IsWindFlyable:             raw.IsWindFlyable != 0,
		PressureAltitudeFt:        raw.LZPressureAltitudeFt,
		DensityAltitudeFt:         raw.LZDensityAltitudeFt,
		RFMCruiseTASKts:           raw.RFMCruiseTASKts,
		CruiseTASKts:              raw.EffectiveTASKts,
		GroundspeedKts:            raw.GroundspeedKts,
		CruiseFuelFlowKgHr:        raw.CruiseFuelFlowKgHr,
		TotalDistanceNM:           raw.TotalDistanceNM,
		Leg1ETEMin:                raw.Leg1ETEMin,
		Leg2ETEMin:                raw.Leg2ETEMin,
		Leg3ETEMin:                raw.Leg3ETEMin,
		TotalFlightTimeMin:        raw.TotalFlightTimeMin,
		TotalGroundTimeMin:        raw.TotalGroundTimeMin,
		TotalETEMinutes:           raw.TotalMissionTimeMin,
		ProjectedDutyHr:           raw.ProjectedDutyHr,
		MaxDutyHr:                 raw.MaxDutyHr,
		DutyMarginMin:             raw.DutyMarginMin,
		HotLoadSavingsRequiredMin: raw.HotLoadSavingsRequiredMin,
		UsableFuelCapacityKg:      raw.UsableFuelCapacityKg,
		FuelTankExcessKg:          raw.FuelTankExcessKg,
		TotalFuelBurnKg:           raw.TotalFuelBurnKg,
		RestartFuelBurnKg:         raw.RestartFuelBurnKg,
		RemainingFuelKg:           raw.RemainingFuelKg,
		RequiredReserveFuelKg:     raw.RequiredReserveFuelKg,
		ReserveMarginKg:           raw.ReserveMarginKg,
		ReserveMarginMinutes:      raw.ReserveMarginMin,
		MaxIGEHoverWeightKg:       raw.MaxIGEHoverWeightKg,
		MaxOGEHoverWeightKg:       raw.MaxOGEHoverWeightKg,
		MaxOEICatAWeightKg:        raw.MaxOEICatAWeightKg,
		IGEMarginKg:               raw.LZIGEMarginKg,
		OGEMarginKg:               raw.LZOGEMarginKg,
		OEICatAMarginKg:           raw.HospitalOEIMarginKg,
		RequiredFuelOffloadKg:     raw.RequiredDefuelKg,
		PhaseTakeoff:              parseHemsPhase(raw.PhaseTakeoff),
		PhaseLZDeparture:          parseHemsPhase(raw.PhaseLZDeparture),
		PhaseHospitalDeparture:    parseHemsPhase(raw.PhaseHospitalDeparture),
		PhaseBaseLanding:          parseHemsPhase(raw.PhaseBaseLanding),
		MassBalance:               parseMassBalanceResult(raw.TakeoffMB),
		LZMassBalance:             parseMassBalanceResult(raw.LZMB),
	}
}
