## 1.4.21

- **Per-fan operating status:** add independent visibility controls for renewal, dehumidification, integration, VMC collector valve, Boost active state and Boost remaining minutes for each Fan 1–8. The existing per-fan master switches and VMC/dehumidifier master switch remain in place.
- **Boost state:** derive a read-only binary sensor from the REG `D*_MAINOUT` status code (`192` = Boost); expose the remaining timer from `D*_DPLIMIT` in minutes. No Boost command switch or REG write is added in this release.
- **Compatibility:** existing fan flow-rate and output entity identifiers, MQTT state topics and unique IDs are preserved. New visibility options default to enabled; hiding an entity clears only its retained MQTT discovery configuration, allowing it to be restored later.

## 1.4.20

- **Zone DEUM semantics:** rename the misleading zone entity from *dehumidify demand* to *dehumidification only mode*. Its REG meaning is a configuration mode, not a live humidity demand; the existing parameter key, MQTT topic and unique ID are preserved.
- **Humidity setpoint readout:** add a dedicated sensor-domain readout for each zone with a valid RH probe, alongside the existing writable humidity setpoint number. The sensor reads the same state topic and does not create another REG command.
- **Stale zone cleanup:** clear retained discovery configs for all entity types belonging to zones whose REG descriptor is absent or zero, including measurements, setpoints, forcing controls and technical diagnostics. Climate cleanup remains handled by the existing climate discovery path.
- **Compatibility:** existing entity IDs, MQTT topics, unique IDs and Recorder history are preserved for existing entities; the humidity readout is additive.

## 1.4.19

- **Configuration UI:** put the technical and advanced entities separator on its own paragraph line in Italian and English translations.
- **Log wording:** correct the Setecna spelling in the connection log message.
- **Fan flow-rate range:** increase the maximum configurable flow rate for all fan profiles from 250 to 500 m³/h; raw REG scaling and command conversion are unchanged.

## 1.4.15

- **Independent alarm bitmask filters:** add separate enable/disable options for raw alarm bitmasks A, B and C. They remain subordinate to the existing alarms master switch; the *Alarm active* summary can stay enabled while individual raw bitmasks are hidden.
- **Compatibility:** all three options default to enabled, preserving the existing entity set on upgrade. Existing alarm entity IDs, MQTT topics and unique IDs are unchanged.

## 1.4.14

- **Configurable entity visibility:** extend the existing family switches with independent controls for technical zone parameters, PDC and PDC ACS priority parameters, group modes, DOT release sensor, energy-meter high words, and calendar renewal references. All new switches default to enabled to preserve the existing entity set after upgrade.
- **Per-fan controls:** add independent Fan 1–8 switches. Each switch controls all entities for that fan (flow-rate sensors/numbers and renew/dehumidify states), while the existing VMC/dehumidifier master switch remains available.
- **Sensor-aware zone setpoints:** hide zone setpoint entities when neither an ambient temperature (T) nor humidity (TH) sensor is available. Forcing controls remain available for configured sensorless zones.
- **Humidity demand correction:** expose a zone's dehumidify-demand entity only when its matching RH sensor is available. Missing or unavailable RH values no longer create phantom demand entities.
- **Compatibility and history:** all existing REG parameter IDs, MQTT state topics, discovery topics, unique IDs and entity naming inputs remain unchanged for retained entities. New filters default to enabled, and excluded entities are removed through retained MQTT discovery tombstones so they can be restored by re-enabling the option.
- **Tests:** add regression coverage for sensorless zones, temperature-only zones and humidity-equipped zones.

- **Select-only Updating diagnostics:** every writable MQTT select receives its own diagnostic status sensor. It reports Updating immediately, then Confirmed only after a fresh REG readback; failures/timeouts are reported separately. Select option lists remain unchanged, and non-select entities do not receive Updating sensors.
- **Immediate Home Assistant feedback for all writable parameters:** when a command arrives on MQTT, publish its already-transformed raw REG value immediately on the same entity state topic. This applies to selectors, calendar forcing, numeric setpoints (temperature/humidity) and other writable entities without adding per-entity Updating sensors.
- **REG remains the source of truth:** keep the pending target for each parameter and suppress older REG readbacks until a post-write read confirms the exact requested value. A newer command supersedes the older target; older queued commands are skipped and older results cannot clear the latest target.
- **Failure recovery:** if the HTTP write fails or confirmation times out, restore the last value actually read from the REG on the existing state topic. Existing MQTT topics, unique IDs and Recorder history are preserved.

## 1.4.12

- **Reliable consecutive forcing commands:** MQTT callbacks now enqueue commands and return immediately; a dedicated worker sends writes sequentially so a second choice (for example Automatic while Comfort is still updating) is not blocked or lost. Superseded queued writes are skipped, and completion/failure of an older request cannot clear a newer target.
- **Forcing command status:** add a diagnostic sensor for writable forcing selectors with `Updating...`, `Confirmed`, `Command failed`, `Command queue full`, and `Timed out` states. A REG value is accepted as confirmation only after the corresponding HTTP write has completed.
- **Compatibility:** existing forcing selector entity IDs, MQTT command/state topics, REG parameter IDs and Recorder history remain unchanged; only the diagnostic status sensor is additive.

## 1.4.11

- **REG forcing command/state synchronization:** suppress stale REG delta values after a selector command until the REG reports the requested raw value or a two-minute confirmation timeout expires. HTTP request success is logged separately and is not treated as REG confirmation. Consecutive commands replace the pending target for the same parameter. Non-2xx command responses are reported as failures.

## 1.4.10

- **Zone discovery and sensorless technical-zone control:** expose zones only when the REG supplies a valid zone descriptor, so slots without a configured descriptor are not published even if a sensor-channel value is present. For configured zones without an ambient sensor, expose only the existing forcing parameter as the standard four-option Home Assistant selector. The selector uses the native REG mapping (0 automatic, 1 forced off, 2 forced economy, 3 forced comfort). No fake temperature entities or Climate entity are created for sensorless zones; existing zone identifiers and MQTT parameter topics remain unchanged.

## 1.4.9

- **REG label decoding:** correctly resolve the extended free-text descriptor range (including references 192–239), so configured zones and other entities use the corresponding REG labels.
- **Sortable zone and calendar names:** zones and their related Climate entities use `Zona NN - nome REG`; calendars use `Calendar NN - nome REG`. Two-digit numbering keeps entities in numeric order in Home Assistant. MQTT topics, unique IDs and parameter identifiers are unchanged.
- **Server failover:** after the first failed login on the primary portal, wait 10 seconds and try the next configured endpoint instead of waiting for three failures. While on a fallback, continue probing the primary every two minutes and return automatically as soon as it accepts login. Server changes still force a full data refresh.
- **Entity-family configuration:** add independent enable/disable options for general entities, DHW, analog and digital inputs, alarms, zones, circuits, sources, dehumidifiers/VMC, energy meters, calendars, solar thermal, OpenTherm, device diagnostics, diagnostic sensors and native Climate entities. All options default to enabled. Disabled families have their retained MQTT discovery entries cleared; re-enabling a family recreates its entities.
- **Compatibility:** retain the existing sensor unique IDs, MQTT state topics, calendar identifiers and parameter mappings so existing Recorder history and automations are not intentionally reset. The obsolete discovery cleanup record remains to remove stale configuration from earlier installations.

## 1.4.8

- **Build system migration:** remove deprecated `build.yaml` and the retired Home Assistant legacy builder action. Builds now use Docker BuildKit and the maintained Home Assistant composite actions.
- **Multi-architecture images:** retain the existing per-architecture GHCR image paths, `ghcr.io/djalvin79/amd64-setecna-addon` and `ghcr.io/djalvin79/aarch64-setecna-addon`. This avoids requiring a new GHCR package or changing package permissions.
- **Dockerfile:** consolidate architecture-specific Dockerfiles into one BuildKit-compatible Dockerfile, use the pinned multi-arch Home Assistant base image, and keep the Go build cross-compiled for the target architecture.
- **CI maintenance:** replace the legacy Docker login/build steps with the maintained BuildKit workflow. The new workflow builds on pull requests and publishes versioned and `latest` tags only from pushes to `main`.
- **Runtime compatibility:** no Setecna API, MQTT topic, discovery unique ID, entity mapping, configuration option, or REG data processing behavior is intentionally changed. The 1.4.7 executable service-script permission fix is retained.

## 1.4.7

- **Startup fix:** mark the s6 service entrypoint `rootfs/etc/services.d/setecna/run` as executable. This fixes the `Permission denied` error that prevented the add-on from starting after the 1.4.6 image was installed.
- **Release note:** no entity IDs, MQTT topics, discovery keys, options, or REG data handling are changed in this maintenance release. All 1.4.6 functionality is retained.

## 1.4.6

- **Calendar names:** calendar entities resolve their REG free-text descriptors; entity IDs and MQTT discovery keys remain unchanged.
- **Server failover:** try `https://s5a.eu` first, then `https://api.s5a.eu` and user-configured additional servers. After three failed login attempts within two minutes, switch to the next server. When running on a fallback, probe the primary every two minutes and automatically return when login succeeds. Switching server clears the delta timestamp so the next fetch is a full refresh.
- **Configuration:** add optional `additional_servers` setting (comma-, semicolon-, or newline-separated hostnames/URLs).
- **Retry cadence:** reduce login retry wait to 10 seconds so the three-failure threshold is reached within the configured two-minute window.
- **Preserved fork fixes:** signed negative temperature decoding, automatic session relogin with a fresh cookie jar/full refresh, and LAST_UPDATE timestamp publication remain in place.

<!-- https://developers.home-assistant.io/docs/add-ons/presentation#keeping-a-changelog -->

## 1.4.0

- **OpenTherm cascade (boilers):** stations that drive one or more boilers over OpenTherm now expose them. For every enabled generator (`OT_G{n}_ENABLE` ≠ 0): status (`off` / `heating` / `DHW` / `flame` / `lockout` / `no communication`, decoded like the web interface), a **flame** binary sensor and a **fault** binary sensor (both read from the status word), the current request (`none` / `heating` / `DHW` / `heating + DHW`), power, flow / return / requested temperatures and the error code. Cascade level: active generators, heating and DHW request temperatures, cascade flow temperature. The family is absent on stations without OpenTherm generators.
- **DHW:** added the *DHW auxiliary state* binary sensor (`ACS_AUX_OUTPUT`), on when the auxiliary / second-stage generator is called for domestic hot water.
- Internal: an entity can now read another parameter's state topic (`Attributes.StateFrom`), used to expose single bits of a status word.

## 1.3.0

Data-enrichment release — maps many parameters the station already reported but the add-on ignored. Derived from a live `getres` capture; new families are gated on presence, so stations without the relevant hardware see no extra entities.

- **Entities are named from your station labels.** A zone/circuit/source/analog input whose description points at a free-text label (`_FREEDESC`) now uses that label as its name — the name you set in the Setecna web-interface — instead of the generic *"Zone N"*. Climate entities are renamed too. Entity IDs are unchanged (only the friendly name), so existing automations/dashboards keep working.
- **Device card** now shows `sw_version` (from `FIRMWARE_RELEASE` / `DOT_RELEASE`), plus diagnostic *Firmware release* / *DOT release* sensors.
- **Zones:** added sensor channel, dehumidify demand, temperature offset, linked zone (diagnostic) and dewpoint (when a dewpoint probe is present).
- **Circuits:** now appear when they have a descriptor even without a temperature probe; added the circuit pump state and mode.
- **Sources:** added flow / auxiliary temperature, priority and 0-10V modulation.
- **Calendars:** added the program reference (diagnostic).
- **Alarms:** added an *Alarm active* binary sensor (`device_class: problem`) and the raw alarm bitmasks A/B/C (diagnostic).
- **Solar thermal:** added pump, status and collector/tank temperatures (only when a solar function is configured).
- **Energy:** added the import/export high-word diagnostic registers (`EM*_ACCHI` / `EM4_ACC2HI`); combine with the low word as `(ACCHI*65536 + ACCLO)/10` in a Home Assistant template sensor for totals beyond 6553.5 kWh.

## 1.2.1

- Fix: saving the configuration failed with `Missing required option 'mqtt_host'`. The optional `mqtt_host` / `mqtt_port` / `mqtt_user` / `mqtt_password` options had a `null` default in `options:`, which Home Assistant rejects when the field is left empty. They are now declared only in `schema:` (optional), so leaving them unset is valid. To use a manual external broker, set them via the add-on's "Edit in YAML".

## 1.2.0

Merges upstream **1.1.2** (network capability for HA Supervised / Debian 12, `MTx_MODE` sensor + `MTx_FORCING` selector, revised zone-active logic, climate command-template decimals fix, Alpine 3.23 base image, armv7 dropped) and adds:

- Fix `ERROR: Got unexpected response from the API: Service not enabled` crash at startup: the start script now guards the Supervisor MQTT lookup with `bashio::services.available` and exits with a clear, actionable message instead of crashing when no MQTT provider (e.g. the Mosquitto broker add-on) is published.
- Add optional `mqtt_host` / `mqtt_port` / `mqtt_user` / `mqtt_password` options so the add-on can use a manually configured external broker when no Supervisor MQTT service exists; manual settings take precedence over auto-discovery.
- Honour the broker port (Supervisor-provided or manual) instead of hardcoding 1883.
- Change the MQTT service dependency from `need` to `want`.
- Fix: fan flow-rate setpoints (`D*_SPEED_*`) were written ~100× too large because the per-parameter `command_template` was ignored.
- Fix: humidity-less zone `climate` entities had a non-unique `unique_id` that could collide across multiple stations.
- Entities are no longer all marked `diagnostic`: real measurements (temperatures, humidity, power, energy, operational states) are now primary entities, and `climate` is no longer demoted to `config`. Only alarms, generic digital inputs, tuning/hysteresis values and the last-update timestamp stay diagnostic.
- Entities now report availability via an MQTT Last-Will/birth on `setecna/<systemID>/status`, so they show as **unavailable** when the add-on stops or crashes.
- MQTT discovery (`.../config`) messages **and entity state** are published **retained**, so after a Home Assistant or broker restart entities keep their last value instead of showing as *unknown* until the add-on is restarted.
- Device card enriched with a `configuration_url` deep-link to the Setecna web UI.
- New optional `debug_dump` option writes the full raw `getres` payload and a list of not-yet-mapped parameter IDs to `/share` once at startup, to help discover additional data the station exposes. Default off.

## 1.1.2

- Bump home-assistant/builder from 2024.08.2 to 2025.03.0
- Bump docker/login-action from 3.3.0 to 3.4.0
- Bump docker/login-action from 3.4.0 to 3.7.0
- Bump actions/checkout from 4.2.2 to 4.2.1
- Bump actions/checkout from 4.2.1 to 4.2.2
- Bump home-assistant/builder from 2025.03.0 to 2025.11.0
- Bump frenck/action-addon-linter from 2.18 to 2.21

## 1.1.1

- Bump home-assistant/builder from 2024.08.1 to 2024.08.2
- Bump actions/checkout from 4.1.7 to 4.2.1
- Bump actions/checkout from 4.2.1 to 4.2.2
- Bump frenck/action-addon-linter from 2.15 to 2.17
- Add network capability to make this run on HA Supervised on Debian 12

## 1.1.0

- Add MTx_MODE as a sensor and MTx_FORCING as a selector to HomeAssistant
- **BREAKING CHANGE**: Change how a zone is considered active, now the plugin check if Zx_SENSOR_CHN != 0 instead of Zx_TEMP != 32769 (aligned with the web interface logic)

## 1.0.1

- Fixes decimals in command template for climate entities

## 1.0.0

- Initial release
