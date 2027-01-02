package main

import (
	"encoding/json"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Ingordigia/homeassistant-addon-setecna/models"
	"github.com/Ingordigia/homeassistant-addon-setecna/pkg/config"
	"github.com/Ingordigia/homeassistant-addon-setecna/pkg/helpers"
	"github.com/Ingordigia/homeassistant-addon-setecna/pkg/homeassistant"
	"github.com/Ingordigia/homeassistant-addon-setecna/pkg/mqtt"
	"github.com/Ingordigia/homeassistant-addon-setecna/pkg/scraper"
)

var systemID string = os.Getenv("REG_SYSTEM_ID")
var username string = os.Getenv("REG_USER")
var password string = os.Getenv("REG_PASSWORD")

var mqttHost string = os.Getenv("MQTT_HOST")
var mqttPort string = os.Getenv("MQTT_PORT")
var mqttUser string = os.Getenv("MQTT_USER")
var mqttPassword string = os.Getenv("MQTT_PASSWORD")
var additionalServers string = os.Getenv("SERVER_URLS")

var advInt, isReadonly, debugDump bool

func main() {

	var err error
	advInt, err = helpers.GetenvBool("ADV_INT")
	if err != nil {
		log.Println("adv_int parameter non specified, default is false")
		advInt = false
	}
	isReadonly, err = helpers.GetenvBool("READONLY")
	if err != nil {
		log.Println("readonly parameter non specified, default is true")
		isReadonly = true
	}
	debugDump, err = helpers.GetenvBool("DEBUG_DUMP")
	if err != nil {
		debugDump = false
	}
	groups := loadEntityGroups()

	if mqttPort == "" {
		mqttPort = "1883"
	}

	availabilityTopic := "setecna/" + systemID + "/status"

	mqttServer := new(mqtt.MqttServer)
	// Connect publishes "online" to availabilityTopic via its OnConnect handler.
	mqttServer.Connect(mqttHost, mqttPort, mqttUser, mqttPassword, availabilityTopic)

	scraper := new(scraper.Scraper)
	scraper.Init(systemID, debugDump, additionalServers)

	// CONNECT TO SETECNA SERVERS
	for {
		err = scraper.Login(username, password)
		if err != nil {
			log.Print("Unable to login to Setecna servers: ", err)
			log.Print("Try again in 10 seconds")
			time.Sleep(time.Second * 10)
		} else {
			break
		}
	}
	log.Print("Connected to remote Setecna servers")

	go do(mqttServer, scraper, groups)

	quitChannel := make(chan os.Signal, 1)
	signal.Notify(quitChannel, syscall.SIGINT, syscall.SIGTERM)
	<-quitChannel
	//time for cleanup before exit
	mqttServer.PublishRetained(availabilityTopic, "offline")
	mqttServer.Disconnect()
	log.Println("Service stopped")
}

func do(m *mqtt.MqttServer, s *scraper.Scraper, groups map[string]bool) {

	var message []byte
	var fetchError, err error = nil, nil
	var sensor = new(models.Sensor)
	var number = new(models.Number)
	var selection = new(models.Select)
	var binarySensor = new(models.BinarySensor)
	var response scraper.Response

	// FETCH DATA FROM SETECNA SERVERS
	for {
		response, fetchError = s.Fetch()
		if fetchError != nil {
			log.Print("Unable to fetch data from Setecna servers: ", fetchError)
			log.Print("Logging in again and retrying in 10 seconds")
			if loginErr := s.Relogin(); loginErr != nil {
				log.Print("Unable to login to Setecna servers: ", loginErr)
			}
			time.Sleep(time.Second * 10)
		} else {
			break
		}
	}
	log.Print("Start creating entities in Home Assistant")

	responseMap := make(map[string]string)
	for _, num := range response.Data {
		responseMap[num.ID] = string(num.V)
	}

	// Populate the Home Assistant device-block sw_version from the station's
	// firmware/release identifiers before any entity discovery config is built.
	models.SwVersion = formatSwVersion(responseMap)

	// DEBUG: dump the parameters returned by the station that the add-on does
	// not (yet) map to an entity, so new parameters can be discovered/mapped.
	if debugDump {
		known := make(models.ParamsMap)
		known.AddEnabledParams(responseMap, isReadonly)
		known.AddDisabledParams(responseMap, isReadonly)
		unmapped := []map[string]string{}
		for _, num := range response.Data {
			if _, ok := known[num.ID]; !ok {
				unmapped = append(unmapped, map[string]string{"Id": num.ID, "V": string(num.V)})
			}
		}
		if derr := config.Save("/share/setecna_unmapped_ids.json", unmapped); derr != nil {
			log.Println("[debug] unmapped-ids dump failed:", derr)
		} else {
			log.Printf("[debug] wrote %d unmapped param ids to /share/setecna_unmapped_ids.json", len(unmapped))
		}
	}

	// MANAGE HA BUILT-IN ENTITIES
	if advInt && !isReadonly && groups["climates"] && groups["zones"] {
		// CREATE CLIMATE
		configMessages := homeassistant.CreateClimates(responseMap, systemID)
		m.BatchPublish(configMessages, 100)
	} else {
		// REMOVE CLIMATE
		configMessages := homeassistant.RemoveClimates(responseMap, systemID)
		m.BatchPublish(configMessages, 100)
	}

	// REMOVE UNDESIRED ENTITIES FROM HA
	toRemoveParams := make(models.ParamsMap)
	toRemoveParams.AddDisabledParams(responseMap, isReadonly)
	for paramKey, paramAttributes := range toRemoveParams {
		publishEntityRemoval(m, systemID, paramKey, paramAttributes)
	}
	publishStaleZoneDiscoveryCleanup(m, systemID, responseMap)

	// Build the complete active discovery map first. Excluded families are
	// explicitly removed with retained empty discovery payloads, so changing a
	// configuration toggle also cleans up entities created by earlier versions.
	allParams := make(models.ParamsMap)
	allParams.AddEnabledParams(responseMap, isReadonly)
	params := make(models.ParamsMap)
	for paramKey, paramAttributes := range allParams {
		if !entityGroupEnabled(paramKey, paramAttributes, groups) {
			publishEntityRemoval(m, systemID, paramKey, paramAttributes)
			continue
		}
		params[paramKey] = paramAttributes
	}
	for paramKey, paramAttributes := range params {
		// if _, ok := responseMap[paramKey]; ok { // Removed because LAST_UPDATE is not part of responseMap, maby I should add it and re-enable this check
		switch paramAttributes.EntityType {
		case "sensor":
			sensor.Init(systemID, paramKey, paramAttributes)
			message, err = json.Marshal(sensor)
			if err != nil {
				log.Println(err)
				return
			}
		case "number":
			number.Init(systemID, paramKey, paramAttributes)
			message, err = json.Marshal(number)
			if err != nil {
				log.Println(err)
				return
			}
		case "select":
			selection.Init(systemID, paramKey, paramAttributes)
			message, err = json.Marshal(selection)
			if err != nil {
				log.Println(err)
				return
			}
		case "binary_sensor":
			binarySensor.Init(systemID, paramKey, paramAttributes)
			message, err = json.Marshal(binarySensor)
			if err != nil {
				log.Println(err)
				return
			}
		}
		configMessage := mqtt.Message{
			Topic:   "homeassistant/" + paramAttributes.EntityType + "/" + systemID + "_" + paramKey + "/config",
			Message: string(message),
			Qos:     0,
			Retain:  true,
		}
		m.Publish(configMessage)
		time.Sleep(time.Millisecond * 100)
		// }
	}

	// START LISTENING FOR CHANGE
	if !isReadonly {
		go m.ListenForChange("homeassistant/+/+/set", s.Change(systemID, m.Publish))
	}

	// WAITING FOR HA TO CREATE ALL ENTITIES
	time.Sleep(time.Second * 1)

	log.Print("Entities created, starting main loop of data synchronization with Home Assistant")

	// START MAIN LOOP
	for {
		s.MaybeReturnToPrimary()
		if fetchError == nil {
			// log.Println("------------------")
			// log.Println(response)
			messages := s.FilterPendingValues(response, systemID, params)
			m.BatchPublish(messages, 100)
		} else {
			log.Print("Unable to fetch data from Setecna servers: ", fetchError)
			log.Print("Try again in 10 seconds")
		}
		time.Sleep(time.Second * 10)
		s.AskRefresh()
		time.Sleep(time.Second * 20)
		response, fetchError = s.Fetch()
		if fetchError != nil {
			// Keep login retries prompt so failover occurs inside the two-minute window.
			for fetchError != nil {
				log.Print("Fetch failed (", fetchError, "), logging in again")
				if loginErr := s.Relogin(); loginErr != nil {
					log.Print("Unable to login to Setecna servers: ", loginErr)
					time.Sleep(10 * time.Second)
					continue
				}
				response, fetchError = s.Fetch()
			}
		}
	}
}

func loadEntityGroups() map[string]bool {
	names := []string{
		"global", "dhw", "analog_inputs", "digital_inputs", "alarms",
		"zones", "circuits", "sources", "dehumidifier", "energy_meters",
		"calendars", "solar", "opentherm", "device", "diagnostics", "climates",
		"zone_technical", "pdc_priority", "pdc_acs_priority", "group_modes",
		"dot_release", "energy_high_words", "calendar_reference",
		"fan_1", "fan_2", "fan_3", "fan_4", "fan_5", "fan_6", "fan_7", "fan_8",
		"fan_1_renew", "fan_1_deum", "fan_1_intg", "fan_1_valv", "fan_1_boost_active", "fan_1_boost_remaining",
		"fan_2_renew", "fan_2_deum", "fan_2_intg", "fan_2_valv", "fan_2_boost_active", "fan_2_boost_remaining",
		"fan_3_renew", "fan_3_deum", "fan_3_intg", "fan_3_valv", "fan_3_boost_active", "fan_3_boost_remaining",
		"fan_4_renew", "fan_4_deum", "fan_4_intg", "fan_4_valv", "fan_4_boost_active", "fan_4_boost_remaining",
		"fan_5_renew", "fan_5_deum", "fan_5_intg", "fan_5_valv", "fan_5_boost_active", "fan_5_boost_remaining",
		"fan_6_renew", "fan_6_deum", "fan_6_intg", "fan_6_valv", "fan_6_boost_active", "fan_6_boost_remaining",
		"fan_7_renew", "fan_7_deum", "fan_7_intg", "fan_7_valv", "fan_7_boost_active", "fan_7_boost_remaining",
		"fan_8_renew", "fan_8_deum", "fan_8_intg", "fan_8_valv", "fan_8_boost_active", "fan_8_boost_remaining",
		"alarm_bitmask_a", "alarm_bitmask_b", "alarm_bitmask_c",
	}
	groups := make(map[string]bool, len(names))
	for _, name := range names {
		envName := "ENTITIES_" + strings.ToUpper(name)
		raw := strings.TrimSpace(os.Getenv(envName))
		enabled := true // Missing options on an existing installation preserve today's behavior.
		if raw != "" {
			value, parseErr := strconv.ParseBool(raw)
			if parseErr != nil {
				log.Printf("[config] invalid %s value %q; keeping enabled", envName, raw)
			} else {
				enabled = value
			}
		}
		groups[name] = enabled
	}
	return groups
}

func entityGroupFor(id string) string {
	switch {
	case strings.HasPrefix(id, "FAIN"):
		return "analog_inputs"
	case strings.HasPrefix(id, "FDIN"):
		return "digital_inputs"
	case id == "ALARM_A":
		return "alarm_bitmask_a"
	case id == "ALARM_B":
		return "alarm_bitmask_b"
	case id == "ALARM_C":
		return "alarm_bitmask_c"
	case strings.HasPrefix(id, "FALDIN"), strings.HasPrefix(id, "ALARM_"), id == "ANY_ALARM":
		return "alarms"
	case strings.HasPrefix(id, "Z") && (strings.HasSuffix(id, "_LINKED") || strings.HasSuffix(id, "_SENSOR_CHN") || strings.HasSuffix(id, "_TEMP_OFFSET")):
		return "zone_technical"
	case strings.HasPrefix(id, "Z"):
		return "zones"
	case strings.HasPrefix(id, "D") && len(id) > 1 && id[1] >= '1' && id[1] <= '8' && strings.HasSuffix(id, "_OUTPUT_RENEW"):
		return "fan_" + string(id[1]) + "_renew"
	case strings.HasPrefix(id, "D") && len(id) > 1 && id[1] >= '1' && id[1] <= '8' && strings.HasSuffix(id, "_OUTPUT_DEUM"):
		return "fan_" + string(id[1]) + "_deum"
	case strings.HasPrefix(id, "D") && len(id) > 1 && id[1] >= '1' && id[1] <= '8' && strings.HasSuffix(id, "_OUTPUT_INTG"):
		return "fan_" + string(id[1]) + "_intg"
	case strings.HasPrefix(id, "D") && len(id) > 1 && id[1] >= '1' && id[1] <= '8' && strings.HasSuffix(id, "_OUTPUT_VALV"):
		return "fan_" + string(id[1]) + "_valv"
	case strings.HasPrefix(id, "D") && len(id) > 1 && id[1] >= '1' && id[1] <= '8' && strings.HasSuffix(id, "_BOOST_ACTIVE"):
		return "fan_" + string(id[1]) + "_boost_active"
	case strings.HasPrefix(id, "D") && len(id) > 1 && id[1] >= '1' && id[1] <= '8' && strings.HasSuffix(id, "_BOOST_REMAINING"):
		return "fan_" + string(id[1]) + "_boost_remaining"
	case strings.HasPrefix(id, "D") && len(id) > 1 && id[1] >= '1' && id[1] <= '8':
		return "fan_" + string(id[1])
	case strings.Contains(id, "GRP") && strings.HasSuffix(id, "_MODE"):
		return "group_modes"
	case strings.Contains(id, "PDC") && strings.Contains(id, "ACS") && strings.Contains(id, "PRIORITY"):
		return "pdc_acs_priority"
	case strings.Contains(id, "PDC") && strings.Contains(id, "PRIORITY"):
		return "pdc_priority"
	case strings.HasPrefix(id, "EM") && (strings.HasSuffix(id, "_ACCHI") || strings.HasSuffix(id, "_ACC2HI")):
		return "energy_high_words"
	case strings.HasPrefix(id, "MT") && strings.HasSuffix(id, "_XREF"):
		return "calendar_reference"
	case id == "DOT_RELEASE":
		return "dot_release"
	case strings.Contains(id, "PRIORITY") && strings.Contains(id, "ACS"):
		return "pdc_acs_priority"
	case strings.Contains(id, "PRIORITY"):
		return "pdc_priority"
	case strings.HasPrefix(id, "C"):
		return "circuits"
	case strings.HasPrefix(id, "S") && len(id) > 1 && id[1] >= '1' && id[1] <= '3':
		return "sources"
		case strings.HasPrefix(id, "EM"):
		return "energy_meters"
	case strings.HasPrefix(id, "MT"):
		return "calendars"
	case strings.HasPrefix(id, "SOLAR_"):
		return "solar"
	case strings.HasPrefix(id, "OT_"):
		return "opentherm"
	case strings.HasPrefix(id, "ACS_"), id == "GLOBAL_T_ACS", id == "GLOBAL_SET_ACS", strings.HasPrefix(id, "GLOBAL_ACS"):
		return "dhw"
	case strings.HasPrefix(id, "GLOBAL_"):
		return "global"
	case id == "FIRMWARE_RELEASE", id == "LAST_UPDATE":
		return "device"
	default:
		return ""
	}
}

func entityGroupEnabled(id string, attr models.Attributes, groups map[string]bool) bool {
	if attr.EntityCategory == "diagnostic" && !groups["diagnostics"] {
		return false
	}
	// Alarm bitmasks have individual switches and also respect the existing
	// alarms master switch (which continues to control the summary alarm).
	if strings.HasPrefix(id, "ALARM_") && !groups["alarms"] {
		return false
	}
	// The existing dehumidifier switch remains the master VMC-family control;
	// individual Fan N switches provide a second, more granular level.
	if strings.HasPrefix(id, "D") && len(id) > 1 && id[1] >= '1' && id[1] <= '8' {
		fan := string(id[1])
		if !groups["dehumidifier"] || !groups["fan_"+fan] {
			return false
		}
	}
	group := entityGroupFor(id)
	if group == "" {
		return true
	}
	enabled, ok := groups[group]
	return !ok || enabled
}


// publishStaleZoneDiscoveryCleanup clears every retained entity config for
// zone slots whose REG descriptor is absent/zero. Old releases could leave
// sensors, controls and diagnostic entities behind even after the slot was
// excluded from the active ParamsMap. Climate configs are handled separately.
func publishStaleZoneDiscoveryCleanup(m *mqtt.MqttServer, systemID string, from map[string]string) {
	entityTypes := map[string][]string{
		"OUTPUT":       {"binary_sensor"},
		"TEMP":         {"sensor"},
		"ZONE_MODE":    {"sensor"},
		"ZONE_SET":     {"sensor"},
		"SENSOR_CHN":   {"sensor"},
		"DEUM":         {"binary_sensor"},
		"TEMP_OFFSET":  {"sensor"},
		"LINKED":       {"sensor"},
		"DEWPOINT":     {"sensor"},
		"FORCING":      {"sensor", "select"},
		"SET_CW":       {"sensor", "number"},
		"SET_EW":       {"sensor", "number"},
		"SET_CS":       {"sensor", "number"},
		"SET_ES":       {"sensor", "number"},
		"RH":           {"sensor"},
		"SET_RH":       {"sensor", "number"},
		"SET_RH_SENSOR":{"sensor"},
	}
	for i := 1; i <= 32; i++ {
		prefix := "Z" + strconv.Itoa(i)
		descr := from[prefix+"_DESCR"]
		sensor := from[prefix+"_SENSOR_CHN"]
		hasDescriptor := descr != "" && descr != "0"
		hasSensorChannel := sensor != "" && sensor != "0"
		if hasDescriptor && hasSensorChannel {
			continue
		}
		// A configured sensorless zone may legitimately retain its forcing
		// selector; every measurement/setpoint/technical entity is stale.
		keepForcing := hasDescriptor &&
			from[prefix+"_ZONE_XREF"] != "" && from[prefix+"_ZONE_XREF"] != "0"
		for suffix, domains := range entityTypes {
			if suffix == "FORCING" && keepForcing {
				continue
			}
			for _, domain := range domains {
				m.Publish(mqtt.Message{
					Topic:   "homeassistant/" + domain + "/" + systemID + "_" + prefix + "_" + suffix + "/config",
					Message: "",
					Qos:     0,
					Retain:  true,
				})
			}
		}
	}
}

func publishEntityRemoval(m *mqtt.MqttServer, systemID, paramKey string, attributes models.Attributes) {
	removeMessage := mqtt.Message{
		Topic:   "homeassistant/" + attributes.EntityType + "/" + systemID + "_" + paramKey + "/config",
		Message: "",
		Qos:     0,
		Retain:  true,
	}
	m.Publish(removeMessage)
	time.Sleep(time.Millisecond * 100)
}

// formatSwVersion builds the device-block sw_version from the station's firmware
// and DOT release identifiers, e.g. "FW 5170 / DOT 53577". Missing values are
// omitted; returns "" when neither is present.
func formatSwVersion(m map[string]string) string {
	fw := m["FIRMWARE_RELEASE"]
	dot := m["DOT_RELEASE"]
	switch {
	case fw != "" && dot != "":
		return "FW " + fw + " / DOT " + dot
	case fw != "":
		return "FW " + fw
	case dot != "":
		return "DOT " + dot
	default:
		return ""
	}
}
