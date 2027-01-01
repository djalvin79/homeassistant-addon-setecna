package models

import "testing"

func TestSensorlessZoneDoesNotExposeSetpointsOrHumidityDemand(t *testing.T) {
	from := map[string]string{
		"Z11_DESCR":      "1",
			"Z11_SENSOR_CHN": "1",
			"Z11_TEMP":       "32769",
			"Z11_RH":         "32769",
	}
	params := make(ParamsMap)
	params.AddEnabledParams(from, true)

	for _, id := range []string{
		"Z11_ZONE_SET", "Z11_SET_CW", "Z11_SET_EW",
		"Z11_SET_CS", "Z11_SET_ES", "Z11_SET_RH", "Z11_DEUM",
	} {
		if _, ok := params[id]; ok {
			t.Errorf("sensorless zone unexpectedly exposes %s", id)
		}
	}
}

func TestZoneWithTemperatureSensorKeepsTemperatureSetpoints(t *testing.T) {
	from := map[string]string{
		"Z1_DESCR":      "1",
		"Z1_SENSOR_CHN": "1",
		"Z1_TEMP":       "215",
		"Z1_RH":         "32769",
	}
	params := make(ParamsMap)
	params.AddEnabledParams(from, true)

	for _, id := range []string{"Z1_ZONE_SET", "Z1_SET_CW", "Z1_SET_EW", "Z1_SET_CS", "Z1_SET_ES"} {
		if _, ok := params[id]; !ok {
			t.Errorf("zone with temperature sensor is missing %s", id)
		}
	}
	if _, ok := params["Z1_DEUM"]; ok {
		t.Error("zone without RH sensor unexpectedly exposes dehumidify demand")
	}
}

func TestZoneWithHumiditySensorKeepsHumiditySetpointAndDemand(t *testing.T) {
	from := map[string]string{
		"Z2_DESCR":      "1",
		"Z2_SENSOR_CHN": "1",
		"Z2_TEMP":       "32769",
		"Z2_RH":         "550",
	}
	params := make(ParamsMap)
	params.AddEnabledParams(from, true)

	for _, id := range []string{"Z2_ZONE_SET", "Z2_SET_RH", "Z2_DEUM"} {
		if _, ok := params[id]; !ok {
			t.Errorf("zone with RH sensor is missing %s", id)
		}
	}
}
