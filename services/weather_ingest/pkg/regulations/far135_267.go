package regulations

import (
	"fmt"
	"math"
	"traumateam/weather_ingest/pkg/models"
)

const (
	// FAR135267MaxDutyHours is the standard 14 CFR § 135.267 unscheduled single/two-pilot duty ceiling.
	FAR135267MaxDutyHours = 14.0
	// FAR135267CautionMarginMin triggers CAUTION when projected duty is within 30 minutes of limit.
	FAR135267CautionMarginMin = 30.0
)

// CrewDutyReport captures deterministic 14 CFR § 135.267 crew duty compliance.
type CrewDutyReport struct {
	IsCompliant               bool                   `json:"is_compliant"`
	Verdict                   models.DispatchVerdict `json:"verdict"`
	LimitingFactor            models.LimitingFactor  `json:"limiting_factor"`
	ElapsedDutyHr             float64                `json:"elapsed_duty_hr"`
	MissionFlightMin          float64                `json:"mission_flight_min"`
	MissionGroundMin          float64                `json:"mission_ground_min"`
	TotalMissionMin           float64                `json:"total_mission_min"`
	ProjectedDutyHr           float64                `json:"projected_duty_hr"`
	MaxDutyHr                 float64                `json:"max_duty_hr"`
	DutyMarginMin             float64                `json:"duty_margin_min"`
	HotLoadSavingsRequiredMin float64                `json:"hot_load_savings_required_min"`
	LegalRuleApplied          string                 `json:"legal_rule_applied"`
	Explanation               string                 `json:"explanation"`
}

// EvaluateCrewDuty135267 evaluates projected crew duty time under 14 CFR § 135.267.
func EvaluateCrewDuty135267(elapsedDutyHr, flightMin, groundMin, maxDutyHr float64) CrewDutyReport {
	if maxDutyHr <= 0 || math.IsNaN(maxDutyHr) || math.IsInf(maxDutyHr, 0) {
		maxDutyHr = FAR135267MaxDutyHours
	}
	if math.IsNaN(elapsedDutyHr) || math.IsInf(elapsedDutyHr, 0) || elapsedDutyHr < 0 ||
		math.IsNaN(flightMin) || math.IsInf(flightMin, 0) || flightMin < 0 ||
		math.IsNaN(groundMin) || math.IsInf(groundMin, 0) || groundMin < 0 {
		return CrewDutyReport{
			IsCompliant:      false,
			Verdict:          models.VerdictNoGo,
			LimitingFactor:   models.LimitMissingRequiredAircraftData,
			MaxDutyHr:        maxDutyHr,
			LegalRuleApplied: "14 CFR § 135.267 (Fail-Closed Invalid Duty Input)",
			Explanation:      "Invalid or non-finite crew duty parameters supplied.",
		}
	}

	totalMin := flightMin + groundMin
	projectedHr := elapsedDutyHr + (totalMin / 60.0)
	marginMin := (maxDutyHr - projectedHr) * 60.0

	if projectedHr > maxDutyHr+1e-9 {
		overMin := -marginMin
		return CrewDutyReport{
			IsCompliant:               false,
			Verdict:                   models.VerdictNoGo,
			LimitingFactor:            models.LimitFAR135267CrewDutyExceeded,
			ElapsedDutyHr:             elapsedDutyHr,
			MissionFlightMin:          flightMin,
			MissionGroundMin:          groundMin,
			TotalMissionMin:           totalMin,
			ProjectedDutyHr:           projectedHr,
			MaxDutyHr:                 maxDutyHr,
			DutyMarginMin:             marginMin,
			HotLoadSavingsRequiredMin: overMin,
			LegalRuleApplied:          "14 CFR § 135.267(d) Maximum Flight Crew Duty Period (14.0 hr)",
			Explanation: fmt.Sprintf("NO-GO: Projected duty %.2f hr exceeds %.1f hr limit by %.1f min (hot-load saving >= %.0f min or relief crew required).",
				projectedHr, maxDutyHr, overMin, math.Ceil(overMin)),
		}
	}

	if marginMin < FAR135267CautionMarginMin {
		return CrewDutyReport{
			IsCompliant:      true,
			Verdict:          models.VerdictCaution,
			LimitingFactor:   models.LimitNone,
			ElapsedDutyHr:    elapsedDutyHr,
			MissionFlightMin: flightMin,
			MissionGroundMin: groundMin,
			TotalMissionMin:  totalMin,
			ProjectedDutyHr:  projectedHr,
			MaxDutyHr:        maxDutyHr,
			DutyMarginMin:    marginMin,
			LegalRuleApplied: "14 CFR § 135.267(d) Duty Margin Caution (< 30 min buffer)",
			Explanation: fmt.Sprintf("CAUTION: Projected duty %.2f hr leaves only %.1f min margin under %.1f hr statutory limit.",
				projectedHr, marginMin, maxDutyHr),
		}
	}

	return CrewDutyReport{
		IsCompliant:      true,
		Verdict:          models.VerdictGo,
		LimitingFactor:   models.LimitNone,
		ElapsedDutyHr:    elapsedDutyHr,
		MissionFlightMin: flightMin,
		MissionGroundMin: groundMin,
		TotalMissionMin:  totalMin,
		ProjectedDutyHr:  projectedHr,
		MaxDutyHr:        maxDutyHr,
		DutyMarginMin:    marginMin,
		LegalRuleApplied: "14 CFR § 135.267(d) Compliant",
		Explanation: fmt.Sprintf("COMPLIANT: Projected duty %.2f hr (%.1f min margin under %.1f hr limit).",
			projectedHr, marginMin, maxDutyHr),
	}
}
