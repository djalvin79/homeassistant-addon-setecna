package models

import "strings"

// Switch is an MQTT-discovered Home Assistant switch. For derived controls,
// StateFrom lets the switch share the state topic of an existing REG parameter.
type Switch struct {
	CommandTemplate string `json:"command_template,omitempty"`
	CommandTopic string `json:"command_topic"`
	Device struct {
		Manufacturer string `json:"manufacturer"`
		Model string `json:"model"`
		Name string `json:"name"`
		Identifiers []string `json:"identifiers"`
		ConfigurationURL string `json:"configuration_url,omitempty"`
		SwVersion string `json:"sw_version,omitempty"`
	} `json:"device"`
	AvailabilityTopic string `json:"availability_topic,omitempty"`
	EntityCategory string `json:"entity_category,omitempty"`
	Name string `json:"name"`
	PayloadOn string `json:"payload_on"`
	PayloadOff string `json:"payload_off"`
	StateTopic string `json:"state_topic"`
	UniqueID string `json:"unique_id"`
	ValueTemplate string `json:"value_template,omitempty"`
}

func (s *Switch) Init(systemID, sensorID string, attributes Attributes) {
	s.CommandTemplate = attributes.CommandTemplate
	// A derived switch can send commands to a different existing REG parameter.
	commandID := sensorID
	if attributes.StateFrom != "" {
		if _, id, ok := strings.Cut(attributes.StateFrom, "/"); ok {
			commandID = id
		}
	}
	if sensorID == "Z19_FORCE_COMFORT" {
		commandID = "Z19_FORCING"
	}
	s.CommandTopic = "homeassistant/select/" + systemID + "_" + commandID + "/set"
	s.Device.Manufacturer = "Setecna"
	s.Device.Model = "REG system"
	s.Device.Name = systemID
	s.Device.Identifiers = []string{systemID}
	s.Device.ConfigurationURL = "https://www.s5a.eu/station/" + systemID
	s.Device.SwVersion = SwVersion
	s.AvailabilityTopic = "setecna/" + systemID + "/status"
	s.EntityCategory = "config"
	s.Name = attributes.Name
	s.PayloadOn = "ON"
	s.PayloadOff = "OFF"
	s.StateTopic = "homeassistant/switch/" + systemID + "_" + sensorID
	s.UniqueID = systemID + "_" + sensorID
	s.ValueTemplate = attributes.ValueTemplate
}
