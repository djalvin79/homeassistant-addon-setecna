<!-- https://developers.home-assistant.io/docs/add-ons/presentation#keeping-a-changelog -->

## 1.4.5

- **Zone 19 – dedicated comfort-forcing switch:** when the configured pump-only zone 19 is detected (even with SENSOR_CHN=0) and the add-on is writable, expose a dedicated Home Assistant switch. ON sends Z19_FORCING=3 (forced comfort); OFF sends Z19_FORCING=0 (automatic/calendar control). The switch state is mirrored directly from the raw Z19_FORCING value; commands are sent through the existing Setecna parameter write path. This avoids creating a thermostat or requiring a room-temperature sensor.
- **History compatibility:** keep the existing Z19_FORCING select and all existing sensor/climate parameter IDs. The new switch uses a new unique ID (<systemID>_Z19_FORCE_COMFORT); it does not replace an existing entity or change its domain.
- **Add-on metadata:** set the add-on version to 1.4.5 and correct repository links to this fork.
- **Documentation:** describe the zone 19 switch and its exact ON/OFF semantics. OFF restores automatic scheduling; it does not force the pump off.
- **Preserved fork fixes:** signed negative temperature decoding, automatic session relogin with a fresh cookie jar/full refresh, and LAST_UPDATE timestamp publication remain in place.

## 1.4.0

- **OpenTherm cascade (boilers):** stations that drive one or more boilers over OpenTherm now expose them. For every enabled generator (OT_G{n}_ENABLE ≠ 0): status (off / heating / DHW / flame / lockout / no communication), flame and fault binary sensors, request, power, flow / return / requested temperatures and error code. Cascade level: active generators, heating and DHW request temperatures, cascade flow temperature. The family is absent on stations without OpenTherm generators.
- **DHW:** added the DHW auxiliary state binary sensor (ACS_AUX_OUTPUT), on when the auxiliary / second-stage generator is called for domestic hot water.
- Internal: an entity can read another parameter's state topic (Attributes.StateFrom), used to expose single bits of a status word as binary sensors.

## 1.3.0

Data-enrichment release — maps many parameters the station already reported but the add-on ignored.

- Entities use user free-text labels; changing a label changes only the friendly name, not entity IDs.
- Device card includes firmware/DOT release diagnostics.
- Zones: sensor channel, dehumidify demand, temperature offset, linked zone and dewpoint.
- Circuits: pump state and mode; configured circuits without a temperature probe are retained.
- Sources: flow / auxiliary temperature, priority and 0-10V modulation.
- Calendars: program reference.
- Alarms: active state and raw bitmasks.
- Solar thermal: pump, status and collector/tank temperatures.
- Energy meters: high-word diagnostic registers for totals beyond 6553.5 kWh.

## 1.2.1

- Fix optional MQTT settings so they can be left unset.

## 1.2.0

- Merge upstream 1.1.2, add manual MQTT broker settings, correct fan flow command scaling, improve availability and retained MQTT state, and add opt-in debug dumps.

## 1.1.2

- Dependency and add-on builder updates.

## 1.1.1

- Add network capability for Home Assistant Supervised on Debian 12.

## 1.1.0

- Add calendar mode/forcing controls and revise zone-active detection.

## 1.0.1

- Fix decimal command templates for climate entities.

## 1.0.0

- Initial release.