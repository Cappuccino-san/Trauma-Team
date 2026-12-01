package kinematics_test

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"traumateam/weather_ingest/pkg/gateway"
	"traumateam/weather_ingest/pkg/kinematics"
	"traumateam/weather_ingest/pkg/noaa"
	"traumateam/weather_ingest/pkg/regulations"
)

func employerPayloads() []kinematics.PayloadStationInput {
	crewKg := 436.0 * kinematics.LbsToKg
	return []kinematics.PayloadStationInput{
		{StationID: kinematics.StationPilotRH, WeightKg: crewKg * 0.43},
		{StationID: kinematics.StationCrewAttendantLH, WeightKg: crewKg * 0.285},
		{StationID: kinematics.StationCrewAttendantRH, WeightKg: crewKg * 0.285},
	}
}

func buildEmployerReq(unit string, auxTank, strictMode bool) kinematics.HemsMissionRequest {
	oatC := kinematics.FahrenheitToCelsius(65.0)
	return kinematics.HemsMissionRequest{
		Airframe:               kinematics.AirframeAirbusEC135P2Plus,
		BaseElevationFt:        2500.0,
		LZElevationFt:          2500.0,
		HospitalElevationFt:    2500.0,
		AltimeterInHg:          29.92,
		OATCelsius:             oatC,
		WindDirDeg:             0.0,
		WindSpeedKts:           0.0,
		TrueCourseDeg:          270.0,
		DistanceUnit:           unit,
		Leg1Distance:           95.0,
		Leg2Distance:           67.0,
		Leg3Distance:           42.0,
		MaxAllowableSpeedKts:   110.0,
		LZLoiterMin:            5.0,
		ColdLoadRestartMin:     38.0,
		HospitalLoiterMin:      5.0,
		ColdUnloadRestartMin:   30.0,
		BaseStartupMin:         0.0,
		BaseShutdownMin:        0.0,
		InitialFuelGal:         187.0,
		AuxFuelTankInstalled:   auxTank,
		PatientWeightKg:        290.0 * kinematics.LbsToKg,
		CrewDutyElapsedHr:      10.9,
		MaxDutyHr:              14.0,
		IsIFRReserve:           false,
		IsElevatedHelipad:      false,
		StrictMissingDataMode:  strictMode,
		HasExplicitEmptyWeight: false,
		HasExplicitEmptyCG:     false,
		HasExplicitAltimeter:   false,
		HasExplicitWinds:       false,
		Payloads:               employerPayloads(),
	}
}

func TestFFI_EmployerEC135P2Plus_NM_vs_SM_and_TankCapacity(t *testing.T) {
	// 1. Standard Tank + NM: NO-GO for FUEL_TANK_CAPACITY_EXCEEDED AND also flags FAR_135_267_CREW_DUTY_EXCEEDED
	evalStd, err := kinematics.EvaluateHemsMission(buildEmployerReq("NM", false, false))
	if err != nil {
		t.Fatalf("EvaluateHemsMission (std NM) failed: %v", err)
	}
	if evalStd.Verdict != "NO-GO" || evalStd.LimitingFactor != "FUEL_TANK_CAPACITY_EXCEEDED" {
		t.Errorf("expected NO-GO / FUEL_TANK_CAPACITY_EXCEEDED, got %s / %s", evalStd.Verdict, evalStd.LimitingFactor)
	}
	if math.Abs(evalStd.ProjectedDutyHr-14.054545) > 1e-3 {
		t.Errorf("expected projected duty ~14.0545 hr, got %.4f hr", evalStd.ProjectedDutyHr)
	}

	// 2. Aux Tank + NM: NO-GO strictly for FAR_135_267_CREW_DUTY_EXCEEDED
	evalAuxNM, err := kinematics.EvaluateHemsMission(buildEmployerReq("NM", true, false))
	if err != nil {
		t.Fatalf("EvaluateHemsMission (aux NM) failed: %v", err)
	}
	if evalAuxNM.Verdict != "NO-GO" || evalAuxNM.LimitingFactor != "FAR_135_267_CREW_DUTY_EXCEEDED" {
		t.Errorf("expected NO-GO / FAR_135_267_CREW_DUTY_EXCEEDED, got %s / %s", evalAuxNM.Verdict, evalAuxNM.LimitingFactor)
	}
	if evalAuxNM.HotLoadSavingsRequiredMin < 3.2 || evalAuxNM.HotLoadSavingsRequiredMin > 3.4 {
		t.Errorf("expected ~3.27 min hot-load savings required, got %.2f", evalAuxNM.HotLoadSavingsRequiredMin)
	}

	// 3. Aux Tank + SM: CAUTION (13.81 hr, 11.3 min margin under 14.0 hr)
	evalAuxSM, err := kinematics.EvaluateHemsMission(buildEmployerReq("SM", true, false))
	if err != nil {
		t.Fatalf("EvaluateHemsMission (aux SM) failed: %v", err)
	}
	if evalAuxSM.Verdict != "CAUTION" || !evalAuxSM.IsFeasible {
		t.Errorf("expected CAUTION / feasible for SM mode, got %s (feasible=%v)", evalAuxSM.Verdict, evalAuxSM.IsFeasible)
	}
	if evalAuxSM.ProjectedDutyHr < 13.80 || evalAuxSM.ProjectedDutyHr > 13.82 {
		t.Errorf("expected ~13.81 hr duty in SM mode, got %.4f hr", evalAuxSM.ProjectedDutyHr)
	}

	// 4. Strict Missing-Data Mode fails closed
	evalStrict, err := kinematics.EvaluateHemsMission(buildEmployerReq("SM", true, true))
	if err != nil {
		t.Fatalf("EvaluateHemsMission (strict) failed: %v", err)
	}
	if evalStrict.Verdict != "NO-GO" || evalStrict.LimitingFactor != "MISSING_REQUIRED_AIRCRAFT_DATA" {
		t.Errorf("expected NO-GO / MISSING_REQUIRED_AIRCRAFT_DATA, got %s / %s", evalStrict.Verdict, evalStrict.LimitingFactor)
	}

	// 5. NaN rejection across FFI boundary
	nanReq := buildEmployerReq("NM", true, false)
	nanReq.CrewDutyElapsedHr = math.NaN()
	if _, err := kinematics.EvaluateHemsMission(nanReq); err == nil {
		t.Errorf("expected error for NaN crew duty input, got nil")
	}
}

func TestRegulations_FAR135267_DutyBoundaries(t *testing.T) {
	under := regulations.EvaluateCrewDuty135267(12.99, 60.0, 0.0, 14.0)
	if !under.IsCompliant || under.Verdict != "CAUTION" {
		t.Errorf("expected 13.99 hr to be compliant CAUTION, got %s (compliant=%v)", under.Verdict, under.IsCompliant)
	}

	over := regulations.EvaluateCrewDuty135267(13.01, 60.0, 0.0, 14.0)
	if over.IsCompliant || over.Verdict != "NO-GO" || over.LimitingFactor != "FAR_135_267_CREW_DUTY_EXCEEDED" {
		t.Errorf("expected 14.01 hr to be NO-GO FAR_135_267_CREW_DUTY_EXCEEDED, got %s / %s", over.Verdict, over.LimitingFactor)
	}
}

func TestGateway_POST_Kinematics_EmployerEC135P2Plus(t *testing.T) {
	hub := gateway.NewHub()
	go hub.Run()
	client := noaa.NewWeatherFeedClient()
	handler := gateway.NewHandler(hub, client)

	body, err := json.Marshal(buildEmployerReq("NM", true, false))
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/kinematics", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from POST /api/v1/kinematics, got %d: %s", rec.Code, rec.Body.String())
	}

	var eval kinematics.HemsMissionEvaluation
	if err := json.Unmarshal(rec.Body.Bytes(), &eval); err != nil {
		t.Fatalf("unmarshal response failed: %v", err)
	}
	if eval.Verdict != "NO-GO" || eval.LimitingFactor != "FAR_135_267_CREW_DUTY_EXCEEDED" {
		t.Errorf("unexpected REST verdict: %s (%s)", eval.Verdict, eval.LimitingFactor)
	}
	if eval.Airframe != "Airbus EC135 P2+ (PW206B2)" {
		t.Errorf("unexpected airframe: %s", eval.Airframe)
	}
}
