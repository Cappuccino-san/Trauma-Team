<script lang="ts">
  import {
    latestKinematics,
    kinematicsPresetStore,
    type KinematicsPreset
  } from '../stores/kinematics';
  import { latestComplianceReport } from '../stores/verdict';
  import {
    unitSystem,
    LBS_TO_KG,
    KG_TO_LBS,
    fahrenheitToCelsius,
    celsiusToFahrenheit,
    gallonsToJetAKg,
    jetAKgToGallons,
    smToNm
  } from '../stores/units';
  import { evaluateLocalMissionKinematics, getAirframeFfiId } from '../rfmPhysics';
  import { wsRouter, connectionState } from '../websocket';
  import { activeScenarioKey } from '../simulation/fixtures';
  import { isWeatherOrAirspaceLimitingFactor } from '../aviationTerminology';

  let expanded = false;
  let lastPresetRef: KinematicsPreset | null = null;

  // ForeFlight Mission Intake Controls (initialized to Real Test Case EC135 P2+ defaults when activated)
  let airframe = 'Airbus EC135 P2+ (PW206B2)';
  let distanceUnit: 'NM' | 'SM' = 'NM';
  let fuelInputUnit: 'GAL' | 'LBS' | 'KG' = 'GAL';
  let tempInputUnit: 'F' | 'C' = 'F';

  let leg1Dist = 95;
  let leg2Dist = 67;
  let leg3Dist = 42;
  let maxSpeedCapKts = 110;
  let lzLoiterMin = 5;
  let coldLoadMin = 38;
  let hospLoiterMin = 5;
  let coldUnloadMin = 30;
  let includeBaseStartupShutdown = false;

  let fuelDisplayVal = 187;
  let oatDisplayVal = 65;
  let lzElevFt = 2500;
  let qnhInHg = 29.92;
  let headwindKts = 0;

  let crewWeightLbs = 436;
  let patientWeightLbs = 290;
  let crewDutyElapsedHr = 10.9;
  let maxDutyHr = 14.0;
  let auxFuelTankInstalled = false;
  let strictMissingDataMode = false;
  let isIfr = false;

  $: isMultiLegActive = Boolean($latestKinematics.multi_leg_mode);
  $: projectedDutyHr = $latestKinematics.projected_duty_hr ?? crewDutyElapsedHr;
  $: dutyLimitHr = $latestKinematics.max_duty_hr ?? maxDutyHr;
  $: dutyPct = Math.min(100, Math.max(0, (projectedDutyHr / (dutyLimitHr || 14)) * 100));
  $: dutyMarginMin = $latestKinematics.duty_margin_min ?? (dutyLimitHr - projectedDutyHr) * 60;
  $: dutyTier =
    projectedDutyHr > dutyLimitHr + 1e-6
      ? 'duty-breach'
      : dutyMarginMin < 30
        ? 'duty-caution'
        : 'duty-ok';

  function syncFromPreset(preset: KinematicsPreset) {
    lastPresetRef = preset;
    if (!preset.multiLegMode) return;
    expanded = true;
    airframe = preset.airframe;
    distanceUnit = preset.distanceUnit ?? 'NM';
    fuelInputUnit = preset.fuelInputUnit ?? 'GAL';
    tempInputUnit = preset.tempInputUnit ?? 'F';
    leg1Dist = preset.leg1Distance ?? 95;
    leg2Dist = preset.leg2Distance ?? 67;
    leg3Dist = preset.leg3Distance ?? 42;
    maxSpeedCapKts = preset.maxAllowableSpeedKts ?? 110;
    lzLoiterMin = preset.lzLoiterMin ?? 5;
    coldLoadMin = preset.coldLoadRestartMin ?? 38;
    hospLoiterMin = preset.hospitalLoiterMin ?? 5;
    coldUnloadMin = preset.coldUnloadRestartMin ?? 30;
    includeBaseStartupShutdown = (preset.baseStartupMin ?? 0) > 0 || (preset.baseShutdownMin ?? 0) > 0;
    lzElevFt = preset.fieldElevFt;
    qnhInHg = preset.qnhInHg;
    headwindKts = preset.headwindKts;
    oatDisplayVal =
      tempInputUnit === 'F' ? Number(celsiusToFahrenheit(preset.oatC).toFixed(1)) : Number(preset.oatC.toFixed(1));
    fuelDisplayVal =
      fuelInputUnit === 'GAL'
        ? Number(jetAKgToGallons(preset.fuelKg, preset.oatC).toFixed(1))
        : fuelInputUnit === 'LBS'
          ? Number((preset.fuelKg * KG_TO_LBS).toFixed(0))
          : Number(preset.fuelKg.toFixed(1));
    crewWeightLbs = Math.round((preset.crewBaseKg ?? preset.crewKg ?? 197.8) * KG_TO_LBS);
    patientWeightLbs = Math.round((preset.patientWeightKg ?? 131.5) * KG_TO_LBS);
    crewDutyElapsedHr = preset.crewDutyElapsedHr ?? 10.9;
    maxDutyHr = preset.maxDutyHr ?? 14.0;
    auxFuelTankInstalled = Boolean(preset.auxFuelTankInstalled);
    strictMissingDataMode = Boolean(preset.strictMissingDataMode);
    isIfr = Boolean(preset.isIfr);
  }

  $: if ($kinematicsPresetStore && $kinematicsPresetStore !== lastPresetRef) {
    syncFromPreset($kinematicsPresetStore);
  }

  function currentOatC(): number {
    return tempInputUnit === 'F' ? fahrenheitToCelsius(oatDisplayVal) : oatDisplayVal;
  }

  function currentFuelKg(oatC: number): number {
    if (fuelInputUnit === 'GAL') return gallonsToJetAKg(fuelDisplayVal, oatC);
    if (fuelInputUnit === 'LBS') return fuelDisplayVal * LBS_TO_KG;
    return fuelDisplayVal;
  }

  function switchFuelUnit(next: 'GAL' | 'LBS' | 'KG') {
    if (next === fuelInputUnit) return;
    const oatC = currentOatC();
    const kg = currentFuelKg(oatC);
    fuelInputUnit = next;
    if (next === 'GAL') fuelDisplayVal = Number(jetAKgToGallons(kg, oatC).toFixed(1));
    else if (next === 'LBS') fuelDisplayVal = Number((kg * KG_TO_LBS).toFixed(0));
    else fuelDisplayVal = Number(kg.toFixed(1));
    evaluateIntake();
  }

  function switchTempUnit(next: 'F' | 'C') {
    if (next === tempInputUnit) return;
    const c = currentOatC();
    tempInputUnit = next;
    oatDisplayVal = next === 'F' ? Number(celsiusToFahrenheit(c).toFixed(1)) : Number(c.toFixed(1));
    evaluateIntake();
  }

  function evaluateIntake() {
    const oatC = currentOatC();
    const fuelKg = currentFuelKg(oatC);
    const crewKg = crewWeightLbs * LBS_TO_KG;
    const patientKg = patientWeightLbs * LBS_TO_KG;
    const totalNm =
      distanceUnit === 'SM'
        ? smToNm(leg1Dist + leg2Dist + leg3Dist)
        : leg1Dist + leg2Dist + leg3Dist;

    const preset: KinematicsPreset = {
      airframe,
      fieldElevFt: lzElevFt,
      oatC,
      qnhInHg,
      fuelKg,
      payloadKg: patientKg,
      crewKg,
      crewBaseKg: crewKg,
      crewAndLitterKg: crewKg + patientKg,
      specialtyGearKg: 0,
      sceneHoverMinutes: lzLoiterMin,
      headwindKts,
      legDistanceNm: totalNm,
      isIfr,
      multiLegMode: true,
      distanceUnit,
      fuelInputUnit,
      tempInputUnit,
      leg1Distance: leg1Dist,
      leg2Distance: leg2Dist,
      leg3Distance: leg3Dist,
      maxAllowableSpeedKts: maxSpeedCapKts,
      lzLoiterMin,
      coldLoadRestartMin: coldLoadMin,
      hospitalLoiterMin: hospLoiterMin,
      coldUnloadRestartMin: coldUnloadMin,
      baseStartupMin: includeBaseStartupShutdown ? 5 : 0,
      baseShutdownMin: includeBaseStartupShutdown ? 3 : 0,
      patientWeightKg: patientKg,
      crewDutyElapsedHr,
      maxDutyHr,
      auxFuelTankInstalled,
      strictMissingDataMode,
      hasExplicitEmptyWeight: false,
      hasExplicitEmptyCg: false,
      hasExplicitAltimeter: false,
      hasExplicitWinds: false
    };

    lastPresetRef = preset;
    kinematicsPresetStore.set(preset);
    const evaluated = evaluateLocalMissionKinematics(preset);
    latestKinematics.set(evaluated);

    // Sync top VerdictBanner deterministically unless weather hazard overrides
    const prev = $latestComplianceReport;
    if (prev && !isWeatherOrAirspaceLimitingFactor(prev.limiting_factor)) {
      const now = new Date().toISOString();
      const mappedVerdict =
        evaluated.verdict === 'NO-GO'
          ? 'NO-GO'
          : evaluated.verdict === 'CAUTION'
            ? 'MARGINAL'
            : 'APPROVED';
      const violationsStr = (evaluated.active_violations ?? []).join(', ') || 'NONE';
      latestComplianceReport.set({
        ...prev,
        is_compliant: evaluated.is_feasible,
        verdict: mappedVerdict,
        limiting_factor: (evaluated.limiting_factor === 'NONE'
          ? 'LIMITING_FACTOR_NONE'
          : evaluated.limiting_factor) as typeof prev.limiting_factor,
        legal_rule_applied:
          evaluated.limiting_factor === 'FAR_135_267_CREW_DUTY_EXCEEDED' ||
          evaluated.verdict === 'CAUTION'
            ? `14 CFR § 135.267 Duty (${evaluated.projected_duty_hr?.toFixed(2)} / ${maxDutyHr.toFixed(1)} HR) & RFM Envelope`
            : evaluated.limiting_factor === 'FUEL_TANK_CAPACITY_EXCEEDED'
              ? `EC135 P2+ Fuel System (${auxFuelTankInstalled ? '233 GAL AUX' : '179.9 GAL STD'}) & § 135.267`
              : evaluated.limiting_factor === 'MISSING_REQUIRED_AIRCRAFT_DATA'
                ? 'Fail-Closed Missing Aircraft / Environmental Data Firewall'
                : '14 CFR Part 135.L + § 135.267 + RFM Verified',
        explanation:
          evaluated.actionable_advisory ||
          `Multi-Leg HEMS (${distanceUnit}) verified: Duty ${evaluated.projected_duty_hr?.toFixed(2)}/${maxDutyHr.toFixed(1)} hr, OGE +${Math.round(evaluated.oge_margin_kg)} kg, Reserve +${Math.round(evaluated.reserve_margin_minutes ?? 0)} min.`,
        evaluation_time_utc: now,
        audit_trace: [
          `[INTAKE] ${airframe} | Legs=${leg1Dist}+${leg2Dist}+${leg3Dist} ${distanceUnit} (${totalNm.toFixed(1)} NM) | Cap=${maxSpeedCapKts} KT`,
          `[FUEL] ${fuelDisplayVal} ${fuelInputUnit} (${fuelKg.toFixed(1)} kg @ ${oatC.toFixed(1)}°C) | Tank=${auxFuelTankInstalled ? 'AUX 233 GAL' : 'STD 179.9 GAL'} | Burn=${evaluated.total_fuel_burn_kg?.toFixed(1)} kg (incl. ${evaluated.restart_fuel_burn_kg?.toFixed(0)} kg cold restarts)`,
          `[DUTY §135.267] Elapsed ${crewDutyElapsedHr.toFixed(2)}h + Flight ${evaluated.total_flight_time_min?.toFixed(1)}m + Ground ${evaluated.total_ground_time_min?.toFixed(1)}m = ${evaluated.projected_duty_hr?.toFixed(2)}h / ${maxDutyHr.toFixed(1)}h (Margin: ${(evaluated.duty_margin_min ?? 0) >= 0 ? '+' : ''}${evaluated.duty_margin_min?.toFixed(1)}m)`,
          `[W&B PHASES] TO ${evaluated.phase_takeoff?.gross_weight_kg.toFixed(0)}kg -> LZ+PT ${evaluated.phase_lz_departure?.gross_weight_kg.toFixed(0)}kg -> HOSP ${evaluated.phase_hospital_departure?.gross_weight_kg.toFixed(0)}kg -> BASE ${evaluated.phase_base_landing?.gross_weight_kg.toFixed(0)}kg`,
          `[VIOLATIONS] ${violationsStr}`
        ]
      });
    }

    // Also forward multi-leg evaluation to live Go/Rust C-FFI gateway when connected outside static presets
    if ($connectionState === 'CONNECTED' && $activeScenarioKey === null) {
      wsRouter.requestKinematicsEvaluation(
        {
          airframe_id: getAirframeFfiId(airframe),
          multi_leg_mode: true,
          distance_unit: distanceUnit,
          leg1_distance: leg1Dist,
          leg2_distance: leg2Dist,
          leg3_distance: leg3Dist,
          max_allowable_speed_kts: maxSpeedCapKts,
          station_elevation_ft: lzElevFt,
          lz_elevation_ft: lzElevFt,
          hospital_elevation_ft: lzElevFt,
          altimeter_inhg: qnhInHg,
          oat_celsius: oatC,
          fuel_weight_kg: fuelKg,
          lz_loiter_min: lzLoiterMin,
          cold_load_restart_min: coldLoadMin,
          hospital_loiter_min: hospLoiterMin,
          cold_unload_restart_min: coldUnloadMin,
          base_startup_min: includeBaseStartupShutdown ? 5 : 0,
          base_shutdown_min: includeBaseStartupShutdown ? 3 : 0,
          patient_weight_kg: patientKg,
          crew_duty_elapsed_hr: crewDutyElapsedHr,
          max_duty_hr: maxDutyHr,
          aux_fuel_tank_installed: auxFuelTankInstalled,
          is_ifr_reserve: isIfr,
          strict_missing_data_mode: strictMissingDataMode,
          payloads: [
            { station_id: 0, weight_kg: crewKg * 0.43 },
            { station_id: 4, weight_kg: crewKg * 0.285 },
            { station_id: 5, weight_kg: crewKg * 0.285 }
          ]
        },
        'KAPA'
      );
    }
  }
</script>

<section
  class="ff-intake-strip"
  data-testid="foreflight-intake-strip"
  aria-label="ForeFlight Mission Intake and 14 CFR 135.267 Crew Duty Strip"
>
  <div class="ff-top-bar">
    <div class="ff-title-group">
      <button
        type="button"
        class="ff-toggle-btn"
        data-testid="toggle-ff-intake"
        on:click={() => (expanded = !expanded)}
      >
        {expanded ? '▼' : '▶'} FOREFLIGHT MISSION INTAKE &amp; § 135.267 DUTY
      </button>

      {#if isMultiLegActive}
        <div class="quick-pills">
          <div class="seg-group" role="group" aria-label="Distance Unit Toggle">
            <button
              type="button"
              class="seg-btn"
              class:seg-active={distanceUnit === 'NM'}
              data-testid="dist-unit-nm"
              on:click={() => {
                distanceUnit = 'NM';
                evaluateIntake();
              }}
            >
              NM ({(leg1Dist + leg2Dist + leg3Dist).toFixed(0)} NM)
            </button>
            <button
              type="button"
              class="seg-btn"
              class:seg-active={distanceUnit === 'SM'}
              data-testid="dist-unit-sm"
              on:click={() => {
                distanceUnit = 'SM';
                evaluateIntake();
              }}
            >
              SM ({smToNm(leg1Dist + leg2Dist + leg3Dist).toFixed(1)} NM)
            </button>
          </div>

          <button
            type="button"
            class="flag-btn"
            class:flag-on={auxFuelTankInstalled}
            data-testid="toggle-aux-tank"
            on:click={() => {
              auxFuelTankInstalled = !auxFuelTankInstalled;
              evaluateIntake();
            }}
            title="Toggle EC135 P2+ Standard Tank (179.9 US gal) vs Optional Aux Tank (233.0 US gal)"
          >
            TANK: {auxFuelTankInstalled ? 'AUX 233 GAL' : 'STD 179.9 GAL'}
          </button>

          <button
            type="button"
            class="flag-btn"
            class:flag-strict={strictMissingDataMode}
            data-testid="toggle-strict-missing"
            on:click={() => {
              strictMissingDataMode = !strictMissingDataMode;
              evaluateIntake();
            }}
            title="Fail-Closed when tail BEW, Empty CG, QNH, or Winds are missing vs Representative Tail (ASSUMED)"
          >
            {strictMissingDataMode ? 'MODE: STRICT FAIL-CLOSED' : 'MODE: REP TAIL (ASSUMED)'}
          </button>

          <button
            type="button"
            class="flag-btn"
            class:flag-on={includeBaseStartupShutdown}
            data-testid="toggle-startup-buffer"
            on:click={() => {
              includeBaseStartupShutdown = !includeBaseStartupShutdown;
              evaluateIntake();
            }}
          >
            START/SHUT: {includeBaseStartupShutdown ? '5+3M' : '0M'}
          </button>
        </div>
      {/if}
    </div>

    <!-- Visual 14 CFR § 135.267 Crew Duty Limit Bar -->
    <div class="duty-meter-cluster {dutyTier}" data-testid="far135267-duty-bar">
      <div class="duty-meta">
        <span class="duty-lbl">14 CFR § 135.267 CREW DUTY</span>
        <span class="duty-readout" data-testid="duty-projected-readout">
          {projectedDutyHr.toFixed(2)} / {dutyLimitHr.toFixed(1)} HR
          ({dutyMarginMin >= 0 ? `+${dutyMarginMin.toFixed(1)}m` : `${dutyMarginMin.toFixed(1)}m OVER`})
        </span>
      </div>
      <div class="duty-track">
        <div class="duty-fill" style="width: {dutyPct}%"></div>
        <div class="duty-caution-tick" style="left: {((dutyLimitHr - 0.5) / dutyLimitHr) * 100}%"></div>
      </div>
    </div>
  </div>

  {#if expanded}
    <div class="ff-grid" data-testid="foreflight-intake-controls">
      <label class="ff-field">
        <span>L1 BASE→LZ ({distanceUnit})</span>
        <input type="number" min="0" step="1" bind:value={leg1Dist} on:input={evaluateIntake} />
      </label>
      <label class="ff-field">
        <span>L2 LZ→HOSP ({distanceUnit})</span>
        <input type="number" min="0" step="1" bind:value={leg2Dist} on:input={evaluateIntake} />
      </label>
      <label class="ff-field">
        <span>L3 HOSP→BASE ({distanceUnit})</span>
        <input type="number" min="0" step="1" bind:value={leg3Dist} on:input={evaluateIntake} />
      </label>
      <label class="ff-field">
        <span>OPS SPEED CAP (KT)</span>
        <input type="number" min="0" max="160" step="1" bind:value={maxSpeedCapKts} on:input={evaluateIntake} />
      </label>

      <div class="ff-field">
        <div class="ff-head">
          <span>FUEL</span>
          <span class="mini-units">
            {#each ['GAL', 'LBS', 'KG'] as u}
              <button
                type="button"
                class:u-act={fuelInputUnit === u}
                on:click={() => switchFuelUnit(u as 'GAL' | 'LBS' | 'KG')}
              >{u}</button>
            {/each}
          </span>
        </div>
        <input type="number" min="0" step="1" bind:value={fuelDisplayVal} on:input={evaluateIntake} />
      </div>

      <div class="ff-field">
        <div class="ff-head">
          <span>LZ OAT</span>
          <span class="mini-units">
            <button type="button" class:u-act={tempInputUnit === 'F'} on:click={() => switchTempUnit('F')}>°F</button>
            <button type="button" class:u-act={tempInputUnit === 'C'} on:click={() => switchTempUnit('C')}>°C</button>
          </span>
        </div>
        <input type="number" step="1" bind:value={oatDisplayVal} on:input={evaluateIntake} />
      </div>

      <label class="ff-field">
        <span>LZ ELEV (FT)</span>
        <input type="number" step="100" bind:value={lzElevFt} on:input={evaluateIntake} />
      </label>

      <label class="ff-field">
        <span>COLD LOAD / UNLOAD (M)</span>
        <div class="dual-input">
          <input type="number" min="0" step="1" bind:value={coldLoadMin} on:input={evaluateIntake} title="LZ Cold Load & Restart (min)" />
          <input type="number" min="0" step="1" bind:value={coldUnloadMin} on:input={evaluateIntake} title="Hospital Cold Unload & Restart (min)" />
        </div>
      </label>

      <label class="ff-field">
        <span>LZ / HOSP LOITER (M)</span>
        <div class="dual-input">
          <input type="number" min="0" step="1" bind:value={lzLoiterMin} on:input={evaluateIntake} />
          <input type="number" min="0" step="1" bind:value={hospLoiterMin} on:input={evaluateIntake} />
        </div>
      </label>

      <label class="ff-field">
        <span>CREW / PATIENT (LBS)</span>
        <div class="dual-input">
          <input type="number" min="100" step="5" bind:value={crewWeightLbs} on:input={evaluateIntake} title="Total Crew Weight (lbs)" />
          <input type="number" min="0" step="5" bind:value={patientWeightLbs} on:input={evaluateIntake} title="Patient Weight (lbs, LZ->Hospital only)" />
        </div>
      </label>

      <label class="ff-field">
        <span>DUTY ELAPSED (HR)</span>
        <input type="number" min="0" max="14" step="0.1" bind:value={crewDutyElapsedHr} on:input={evaluateIntake} data-testid="input-crew-duty-hr" />
      </label>
    </div>

    {#if ($latestKinematics.assumed_parameters ?? []).length > 0}
      <div class="assumptions-strip" data-testid="assumed-parameters-bar">
        <span class="assump-tag">ASSUMED INPUTS:</span>
        {#each $latestKinematics.assumed_parameters ?? [] as item}
          <span class="assump-chip">{item}</span>
        {/each}
        {#if ($latestKinematics.active_violations ?? []).length > 0}
          <span class="viol-tag">ALL ACTIVE FLAGS:</span>
          {#each $latestKinematics.active_violations ?? [] as v}
            <span class="viol-chip">{v}</span>
          {/each}
        {/if}
      </div>
    {/if}
  {/if}
</section>

<style>
  .ff-intake-strip {
    background: #0c1018;
    border: 1px solid var(--border-strong);
    border-top: none;
    padding: 5px 12px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .ff-top-bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
  }

  .ff-title-group {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
  }

  .ff-toggle-btn {
    font-size: 9px;
    font-weight: 800;
    letter-spacing: 0.08em;
    padding: 3px 8px;
    border: 1px solid rgba(0, 229, 255, 0.45);
    background: rgba(0, 229, 255, 0.09);
    color: var(--color-info);
  }

  .quick-pills {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px;
  }

  .seg-group {
    display: inline-flex;
    border: 1px solid var(--border-strong);
  }

  .seg-btn {
    font-size: 9px;
    font-weight: 700;
    padding: 3px 7px;
    background: var(--bg-void);
    color: var(--text-secondary);
    border: none;
  }

  .seg-btn.seg-active {
    background: rgba(0, 229, 255, 0.18);
    color: var(--color-info);
  }

  .flag-btn {
    font-size: 9px;
    font-weight: 700;
    padding: 3px 7px;
    background: var(--bg-void);
    border: 1px solid var(--border-strong);
    color: var(--text-secondary);
  }

  .flag-btn.flag-on {
    border-color: var(--color-go);
    color: var(--color-go);
    background: var(--color-go-bg);
  }

  .flag-btn.flag-strict {
    border-color: var(--color-nogo);
    color: var(--color-nogo);
    background: var(--color-nogo-bg);
  }

  .duty-meter-cluster {
    min-width: 245px;
    display: flex;
    flex-direction: column;
    gap: 3px;
  }

  .duty-meta {
    display: flex;
    justify-content: space-between;
    font-size: 9px;
    font-weight: 800;
    gap: 8px;
  }

  .duty-lbl {
    color: var(--text-muted);
    letter-spacing: 0.06em;
  }

  .duty-track {
    position: relative;
    height: 7px;
    background: var(--bg-void);
    border: 1px solid var(--border-hairline);
    overflow: hidden;
  }

  .duty-fill {
    height: 100%;
    transition: width 120ms linear;
  }

  .duty-caution-tick {
    position: absolute;
    top: 0;
    bottom: 0;
    width: 1px;
    background: rgba(255, 196, 0, 0.8);
  }

  .duty-ok .duty-readout {
    color: var(--color-go);
  }
  .duty-ok .duty-fill {
    background: var(--color-go);
  }

  .duty-caution .duty-readout {
    color: var(--color-caution);
  }
  .duty-caution .duty-fill {
    background: var(--color-caution);
  }

  .duty-breach .duty-readout {
    color: var(--color-nogo);
  }
  .duty-breach .duty-fill {
    background: var(--color-nogo);
  }

  .ff-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(115px, 1fr));
    gap: 6px;
    padding-top: 4px;
    border-top: 1px solid var(--border-hairline);
  }

  .ff-field {
    display: flex;
    flex-direction: column;
    gap: 2px;
    font-size: 8px;
    color: var(--text-muted);
    font-weight: 700;
  }

  .ff-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .mini-units {
    display: inline-flex;
    gap: 2px;
  }

  .mini-units button {
    font-size: 8px;
    padding: 0 4px;
    background: var(--bg-void);
    border: 1px solid var(--border-hairline);
    color: var(--text-muted);
  }

  .mini-units button.u-act {
    color: var(--color-info);
    border-color: var(--color-info);
  }

  .ff-field input {
    width: 100%;
    padding: 3px 5px;
    font-size: 10px;
    font-weight: 700;
    background: var(--bg-void);
    border: 1px solid var(--border-strong);
    color: var(--text-primary);
  }

  .dual-input {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 3px;
  }

  .assumptions-strip {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 5px;
    font-size: 8px;
    padding-top: 3px;
    border-top: 1px dashed var(--border-hairline);
  }

  .assump-tag {
    font-weight: 800;
    color: var(--color-caution);
  }

  .assump-chip {
    padding: 1px 5px;
    background: rgba(255, 196, 0, 0.1);
    border: 1px solid rgba(255, 196, 0, 0.4);
    color: #ffd54f;
  }

  .viol-tag {
    font-weight: 800;
    color: var(--color-nogo);
    margin-left: 6px;
  }

  .viol-chip {
    padding: 1px 5px;
    background: var(--color-nogo-bg);
    border: 1px solid var(--color-nogo);
    color: var(--color-nogo);
    font-weight: 700;
  }
</style>
