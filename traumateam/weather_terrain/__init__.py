"""TraumaTeam Weather & Terrain Package."""

from traumateam.weather_terrain.terrain_clearance import (
    TerrainClearanceReport,
    evaluate_terrain_and_obstacles,
)
from traumateam.weather_terrain.weather_eval import (
    CorridorWeatherVerdict,
    evaluate_corridor_weather,
    interpolate_winds_aloft,
)

__all__ = [
    "interpolate_winds_aloft",
    "evaluate_corridor_weather",
    "CorridorWeatherVerdict",
    "evaluate_terrain_and_obstacles",
    "TerrainClearanceReport",
]
