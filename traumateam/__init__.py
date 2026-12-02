"""TraumaTeam: Deterministic HEMS Mission Feasibility & Dispatch Engine under FAA Part 135 Subpart L."""

from traumateam.dispatch.decision_engine import TraumaTeamDispatchEngine
from traumateam.models.mission import LegSpec, LegType, MissionProfile, PayloadItem, Waypoint
from traumateam.models.verdict import DispatchEvaluation, DispatchVerdict, LimitingFactor
from traumateam.models.weather import CorridorWeather, METARObservation, WindsAloftLayer

__version__ = "0.1.0"

__all__ = [
    "TraumaTeamDispatchEngine",
    "DispatchVerdict",
    "LimitingFactor",
    "DispatchEvaluation",
    "MissionProfile",
    "LegType",
    "PayloadItem",
    "Waypoint",
    "LegSpec",
    "CorridorWeather",
    "METARObservation",
    "WindsAloftLayer",
]
