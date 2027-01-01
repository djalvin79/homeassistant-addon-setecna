package homeassistant

import (
	"encoding/json"
	"fmt"
	"log"
	"strconv"

	"github.com/Ingordigia/homeassistant-addon-setecna/models"
	"github.com/Ingordigia/homeassistant-addon-setecna/pkg/helpers"
	"github.com/Ingordigia/homeassistant-addon-setecna/pkg/mqtt"
)

// validZoneSensor reports whether a REG sensor value is present. 32769 is the
// REG unavailable sentinel; zero remains a valid measurement (notably 0% RH).
func validZoneSensor(value string) bool {
	return value != "" && value != "32769"
}

// climateZoneAvailable requires a configured/displayable REG zone and at
// least one connected, readable temperature or humidity sensor. SENSOR_CHN
// alone is not sufficient: reserved zones can contain stale channel values.
func climateZoneAvailable(responseMap map[string]string, zone int) bool {
	prefix := "Z" + strconv.Itoa(zone) + "_"
	descr := responseMap[prefix+"DESCR"]
	if descr == "" || descr == "0" {
		return false
	}
	return validZoneSensor(responseMap[prefix+"TEMP"]) ||
		validZoneSensor(responseMap[prefix+"RH"])
}

func climateConfigTopic(systemID string, zone int) string {
	return "homeassistant/climate/" + systemID + "_zone_" + strconv.Itoa(zone) + "/config"
}

func CreateClimates(responseMap map[string]string, systemID string) (msgs mqtt.Messages) {
	var systemSeason helpers.Season
	if responseMap["GLOBAL_SEASON"] == strconv.Itoa(0) {
		systemSeason = helpers.Winter
	} else {
		systemSeason = helpers.Summer
	}

	// Publish a config or a retained tombstone for every zone. This also cleans
	// up climates created by older versions when a zone is no longer eligible.
	for i := 1; i <= 32; i++ {
		message := mqtt.Message{
			Topic:  climateConfigTopic(systemID, i),
			Qos:    0,
			Retain: true,
		}
		if !climateZoneAvailable(responseMap, i) {
			msgs = append(msgs, message)
			continue
		}

		zoneName := models.ZoneName(responseMap, i)
		var payload []byte
		var err error
		if validZoneSensor(responseMap["Z"+strconv.Itoa(i)+"_RH"]) {
			climate := new(models.ClimateWithHumidity)
			climate.Init(i, systemID, systemSeason, zoneName)
			payload, err = json.Marshal(climate)
		} else {
			climate := new(models.ClimateWithoutHumidity)
			climate.Init(i, systemID, systemSeason, zoneName)
			payload, err = json.Marshal(climate)
		}
		if err != nil {
			log.Println(err)
			return
		}
		message.Message = string(payload)
		msgs = append(msgs, message)
	}
	return msgs
}

// RemoveClimates clears every possible zone climate discovery topic. Do not
// gate cleanup on SENSOR_CHN: old retained configs may exist even when the
// current REG response no longer reports a channel for that zone.
func RemoveClimates(_ map[string]string, systemID string) (msgs mqtt.Messages) {
	for i := 1; i <= 32; i++ {
		msgs = append(msgs, mqtt.Message{
			Topic:  climateConfigTopic(systemID, i),
			Message: "",
			Qos:    0,
			Retain: true,
		})
	}
	return msgs
}
