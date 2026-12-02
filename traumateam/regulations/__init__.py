"""TraumaTeam Regulations Package."""

from traumateam.regulations.far135_609 import (
    WeatherComplianceReport,
    WeatherMinimumRule,
    evaluate_far_135_609_compliance,
    get_far_135_609_minimums,
)
from traumateam.regulations.far135_615 import (
    evaluate_far_135_615_compliance,
    get_far_135_615_minimums,
)
from traumateam.regulations.fuel_reserves import (
    FuelReserveReport,
    evaluate_fuel_reserves,
)

__all__ = [
    "get_far_135_609_minimums",
    "evaluate_far_135_609_compliance",
    "get_far_135_615_minimums",
    "evaluate_far_135_615_compliance",
    "WeatherComplianceReport",
    "WeatherMinimumRule",
    "evaluate_fuel_reserves",
    "FuelReserveReport",
]
