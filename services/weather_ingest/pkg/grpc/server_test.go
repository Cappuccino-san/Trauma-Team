package grpc

import (
	"context"
	"io"
	"math"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"traumateam/weather_ingest/pkg/noaa"
	"traumateam/weather_ingest/pkg/pb"
)

const bufSize = 1024 * 1024

func setupTestGRPC(t *testing.T) (*grpc.ClientConn, func()) {
	lis := bufconn.Listen(bufSize)
	s := grpc.NewServer()
	client := noaa.NewWeatherFeedClient()
	server := NewWeatherServer(client, nil)
	pb.RegisterWeatherIngestServiceServer(s, server)

	go func() {
		if err := s.Serve(lis); err != nil && err != grpc.ErrServerStopped {
			t.Logf("bufconn server stopped: %v", err)
		}
	}()

	conn, err := grpc.NewClient("passthrough://bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return lis.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("Failed to dial bufnet: %v", err)
	}

	cleanup := func() {
		conn.Close()
		s.GracefulStop()
		lis.Close()
	}

	return conn, cleanup
}

func TestGRPC_GetCurrentConditions(t *testing.T) {
	conn, cleanup := setupTestGRPC(t)
	defer cleanup()

	client := pb.NewWeatherIngestServiceClient(conn)
	ctx := context.Background()

	// 1. Valid station KAPA
	resp, err := client.GetCurrentConditions(ctx, &pb.StationConditionsRequest{
		StationId: "KAPA",
	})
	if err != nil {
		t.Fatalf("GetCurrentConditions KAPA failed: %v", err)
	}
	if resp.StationId != "KAPA" {
		t.Errorf("expected KAPA, got %s", resp.StationId)
	}
	if resp.Metar == nil || resp.Metar.StationId != "KAPA" {
		t.Errorf("expected METAR for KAPA, got %v", resp.Metar)
	}
	if resp.Metar.FlightCategory != pb.FlightRuleCategory_CATEGORY_VFR {
		t.Errorf("expected VFR, got %v", resp.Metar.FlightCategory)
	}

	// 2. Empty station ID returns InvalidArgument
	_, errEmpty := client.GetCurrentConditions(ctx, &pb.StationConditionsRequest{
		StationId: "",
	})
	if errEmpty == nil {
		t.Errorf("expected error for empty station_id")
	}
}

func TestGRPC_StreamWeatherFeeds(t *testing.T) {
	conn, cleanup := setupTestGRPC(t)
	defer cleanup()

	client := pb.NewWeatherIngestServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	stream, err := client.StreamWeatherFeeds(ctx, &pb.StreamWeatherRequest{
		Stations:               []string{"KAPA", "KLXV"},
		RefreshIntervalSeconds: 1,
	})
	if err != nil {
		t.Fatalf("StreamWeatherFeeds failed: %v", err)
	}

	// Receive first update
	update, err := stream.Recv()
	if err != nil {
		t.Fatalf("failed to receive stream update: %v", err)
	}
	if update.StationId != "KAPA" && update.StationId != "KLXV" {
		t.Errorf("expected KAPA or KLXV, got %s", update.StationId)
	}
	if update.Metar == nil {
		t.Errorf("expected populated METAR in stream update")
	}
}

func TestGRPC_EvaluateFlightMinimums(t *testing.T) {
	conn, cleanup := setupTestGRPC(t)
	defer cleanup()

	client := pb.NewWeatherIngestServiceClient(conn)
	ctx := context.Background()

	// Case 1: Mountainous Night Cross-Country to Aspen (KASE ceiling 900 ft vs 1000 ft req)
	resp, err := client.EvaluateFlightMinimums(ctx, &pb.FlightMinimumsEvaluationRequest{
		DepartureStation:   "KAPA",
		DestinationStation: "KASE",
		IsDay:              false,
		IsMountainous:      true,
		IsLocal:            false,
		Equipment: &pb.EquipmentFlags{
			NvgEquipped:   true,
			HtawsEquipped: true,
		},
	})
	if err != nil {
		t.Fatalf("EvaluateFlightMinimums failed: %v", err)
	}

	// Active convective SIGMET or Aspen 900 ft ceiling below minimums
	if resp.IsCompliant {
		t.Errorf("expected non-compliant for KASE 900 ft at night")
	}
	if resp.WorstCeilingFt > 1000.0 {
		t.Errorf("expected worst ceiling <= 1000 ft, got %.0f", resp.WorstCeilingFt)
	}
	if len(resp.StationReports) != 2 {
		t.Errorf("expected 2 station reports (KAPA, KASE), got %d", len(resp.StationReports))
	}

	// Case 2: IFR transition authorized under § 135.611
	respIFR, err := client.EvaluateFlightMinimums(ctx, &pb.FlightMinimumsEvaluationRequest{
		DepartureStation:       "KAPA",
		DestinationStation:     "KASE",
		IsDay:                  false,
		IsMountainous:          true,
		IsLocal:                false,
		IsIfrCertified:         true,
		HasIfrAlternate:        true,
		HasSevereWeatherRadar:  true,
		Equipment: &pb.EquipmentFlags{
			NvgEquipped:   true,
			HtawsEquipped: true,
		},
	})
	if err != nil {
		t.Fatalf("EvaluateFlightMinimums IFR failed: %v", err)
	}
	// If active convective SIGMET is preloaded, it will be DISQUALIFIED; otherwise IFR_REQUIRED
	if respIFR.Verdict != pb.DispatchVerdict_VERDICT_IFR_REQUIRED && respIFR.Verdict != pb.DispatchVerdict_VERDICT_DISQUALIFIED {
		t.Errorf("expected IFR_REQUIRED or DISQUALIFIED, got %v", respIFR.Verdict)
	}
}

func TestGRPC_StreamFlightMinimums(t *testing.T) {
	conn, cleanup := setupTestGRPC(t)
	defer cleanup()

	client := pb.NewWeatherIngestServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	stream, err := client.StreamFlightMinimums(ctx, &pb.StreamFlightMinimumsRequest{
		Parameters: &pb.FlightMinimumsEvaluationRequest{
			DepartureStation:   "KAPA",
			DestinationStation: "KLXV",
			IsDay:              true,
			IsMountainous:      false,
			IsLocal:            true,
		},
		RefreshIntervalSeconds: 1,
	})
	if err != nil {
		t.Fatalf("StreamFlightMinimums failed: %v", err)
	}

	update, err := stream.Recv()
	if err != nil && err != io.EOF {
		t.Fatalf("failed to receive flight minimums update: %v", err)
	}
	if update != nil {
		if update.Evaluation == nil {
			t.Errorf("expected populated evaluation in update")
		}
	}
}

func TestGRPC_FailClosedUnknownStation(t *testing.T) {
	conn, cleanup := setupTestGRPC(t)
	defer cleanup()

	client := pb.NewWeatherIngestServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// 1. GetCurrentConditions for unknown station ZZZZ must return codes.NotFound
	_, err := client.GetCurrentConditions(ctx, &pb.StationConditionsRequest{StationId: "ZZZZ"})
	if status.Code(err) != codes.NotFound {
		t.Errorf("expected codes.NotFound for unknown station ZZZZ, got %v", err)
	}

	// 2. EvaluateFlightMinimums with an unknown station in corridor must fail closed DISQUALIFIED
	resp, err := client.EvaluateFlightMinimums(ctx, &pb.FlightMinimumsEvaluationRequest{
		DepartureStation:     "KAPA",
		IntermediateStations: []string{"KXYZ"},
		DestinationStation:   "KDEN",
		IsDay:                true,
		IsMountainous:        false,
		IsLocal:              true,
	})
	if err != nil {
		t.Fatalf("EvaluateFlightMinimums returned unexpected transport error: %v", err)
	}
	if resp.IsCompliant {
		t.Errorf("expected fail-closed IsCompliant=false for unknown corridor station KXYZ")
	}
	if resp.Verdict != pb.DispatchVerdict_VERDICT_DISQUALIFIED {
		t.Errorf("expected VERDICT_DISQUALIFIED, got %v", resp.Verdict)
	}
	if resp.LimitingFactor != pb.LimitingFactor_NO_WEATHER_REPORTING_WITHIN_15NM {
		t.Errorf("expected NO_WEATHER_REPORTING_WITHIN_15NM, got %v", resp.LimitingFactor)
	}
}

func TestGRPC_EvaluateMissionKinematics_H145AndBell429(t *testing.T) {
	conn, cleanup := setupTestGRPC(t)
	defer cleanup()

	client := pb.NewWeatherIngestServiceClient(conn)
	ctx := context.Background()

	// 1. Airbus H145 at KLXV (High-DA OGE deficit)
	respH145, err := client.EvaluateMissionKinematics(ctx, &pb.MissionKinematicsRequest{
		AirframeId:         pb.AirframeId_AIRFRAME_H145,
		StationId:          "KLXV",
		StationElevationFt: 9927,
		TrueCourseDeg:      270,
		LegDistanceNm:      38,
		FuelWeightKg:       580,
		Payloads: []*pb.PayloadStationInput{
			{StationId: 0, WeightKg: 92},
			{StationId: 2, WeightKg: 100},
			{StationId: 6, WeightKg: 136.5},
			{StationId: 8, WeightKg: 73.5},
		},
	})
	if err != nil {
		t.Fatalf("EvaluateMissionKinematics H145 KLXV failed: %v", err)
	}
	if respH145.Verdict != "NO-GO" || respH145.LimitingFactor != "OGE_HOVER_SCENE_DEFICIT" {
		t.Errorf("expected NO-GO / OGE_HOVER_SCENE_DEFICIT at KLXV, got %s / %s", respH145.Verdict, respH145.LimitingFactor)
	}
	if respH145.DensityAltitudeFt < 13000 {
		t.Errorf("expected Leadville DA > 13000 ft, got %.1f", respH145.DensityAltitudeFt)
	}

	// 2. Bell 429 lowland nominal GO
	respBell, err := client.EvaluateMissionKinematics(ctx, &pb.MissionKinematicsRequest{
		AirframeId:         pb.AirframeId_AIRFRAME_BELL429,
		StationElevationFt: 1000,
		AltimeterInhg:      30.10,
		OatCelsius:         15,
		WindDirDeg:         270,
		WindSpeedKts:       10,
		TrueCourseDeg:      270,
		LegDistanceNm:      40,
		FuelWeightKg:       350,
		Payloads: []*pb.PayloadStationInput{
			{StationId: 0, WeightKg: 86.4},
			{StationId: 4, WeightKg: 93.6},
			{StationId: 6, WeightKg: 84.5},
			{StationId: 9, WeightKg: 45.5},
		},
	})
	if err != nil {
		t.Fatalf("EvaluateMissionKinematics Bell429 failed: %v", err)
	}
	if respBell.Verdict != "GO" || !respBell.IsFeasible {
		t.Errorf("expected Bell 429 nominal GO, got %s (%s)", respBell.Verdict, respBell.LimitingFactor)
	}

	// 3. Invalid inputs return codes.InvalidArgument
	_, errBadAF := client.EvaluateMissionKinematics(ctx, &pb.MissionKinematicsRequest{
		AirframeId: pb.AirframeId_AIRFRAME_UNSPECIFIED,
	})
	if status.Code(errBadAF) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument for unspecified airframe, got %v", errBadAF)
	}

	_, errNaN := client.EvaluateMissionKinematics(ctx, &pb.MissionKinematicsRequest{
		AirframeId:   pb.AirframeId_AIRFRAME_H145,
		FuelWeightKg: math.NaN(),
	})
	if status.Code(errNaN) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument for NaN fuel_weight_kg, got %v", errNaN)
	}

	_, errBadStation := client.EvaluateMissionKinematics(ctx, &pb.MissionKinematicsRequest{
		AirframeId:   pb.AirframeId_AIRFRAME_H145,
		FuelWeightKg: 350,
		Payloads:     []*pb.PayloadStationInput{{StationId: 999, WeightKg: 50}},
	})
	if status.Code(errBadStation) != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument for invalid station_id 999, got %v", errBadStation)
	}
}

func TestGRPC_EvaluateHemsMission_EC135P2Plus_FAR135267Duty(t *testing.T) {
	conn, cleanup := setupTestGRPC(t)
	defer cleanup()

	client := pb.NewWeatherIngestServiceClient(conn)
	ctx := context.Background()

	// Airbus EC135 P2+ 7-leg HEMS mission with Aux Tank hitting 14 CFR § 135.267 crew duty limit
	resp, err := client.EvaluateHemsMission(ctx, &pb.HemsMissionEvaluationRequest{
		AirframeId:           pb.AirframeId_AIRFRAME_EC135P2PLUS,
		BaseElevationFt:      2500,
		LzElevationFt:        2500,
		HospitalElevationFt:  2500,
		AltimeterInhg:        29.92,
		OatCelsius:           18.333333,
		TrueCourseDeg:        270,
		DistanceUnit:         "NM",
		Leg1Distance:         95,
		Leg2Distance:         67,
		Leg3Distance:         42,
		MaxAllowableSpeedKts: 110,
		LzLoiterMin:          5,
		ColdLoadRestartMin:   38,
		HospitalLoiterMin:    5,
		ColdUnloadRestartMin: 30,
		InitialFuelGal:       187,
		AuxFuelTankInstalled: true,
		PatientWeightKg:      131.541787,
		CrewDutyElapsedHr:    10.9,
		MaxDutyHr:            14.0,
		Payloads: []*pb.PayloadStationInput{
			{StationId: 0, WeightKg: 85.04},
			{StationId: 4, WeightKg: 56.36},
			{StationId: 5, WeightKg: 56.36},
		},
	})
	if err != nil {
		t.Fatalf("EvaluateHemsMission EC135P2+ failed: %v", err)
	}
	if resp.Verdict != "NO-GO" || resp.LimitingFactor != "FAR_135_267_CREW_DUTY_EXCEEDED" {
		t.Errorf("expected NO-GO / FAR_135_267_CREW_DUTY_EXCEEDED, got %s / %s", resp.Verdict, resp.LimitingFactor)
	}
	if resp.ProjectedDutyHr <= 14.05 || resp.ProjectedDutyHr >= 14.06 {
		t.Errorf("expected projected_duty_hr ~14.0545, got %.4f", resp.ProjectedDutyHr)
	}
	if resp.HotLoadSavingsRequiredMin < 3.0 || resp.HotLoadSavingsRequiredMin > 3.5 {
		t.Errorf("expected hot_load_savings_required_min ~3.27, got %.2f", resp.HotLoadSavingsRequiredMin)
	}
	if resp.PhaseTakeoff == nil || resp.PhaseBaseLanding == nil {
		t.Errorf("expected populated multi-leg phase states")
	}
}
