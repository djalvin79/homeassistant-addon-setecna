package scraper

import (
	"testing"

	"github.com/Ingordigia/homeassistant-addon-setecna/models"
)

func TestPumpOnlyZone19ForcingStateIsMirrored(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "forced comfort", value: "3", want: "ON"},
		{name: "automatic", value: "0", want: "OFF"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := Response{}
			r.Data = append(r.Data, struct {
				ID string     `json:"Id"`
				V  FlexString `json:"V"`
			}{ID: "Z19_FORCING", V: FlexString(tt.value)})

			params := make(models.ParamsMap)
			params["Z19_FORCE_COMFORT"] = models.Attributes{EntityType: "switch"}

			messages := r.GetUpdatedValues("TEST_SYSTEM", params)
			if len(messages) != 1 {
				t.Fatalf("got %d MQTT messages, want 1", len(messages))
			}
			if got, want := messages[0].Topic, "homeassistant/switch/TEST_SYSTEM_Z19_FORCE_COMFORT"; got != want {
				t.Fatalf("topic = %q, want %q", got, want)
			}
			if got := messages[0].Message; got != tt.want {
				t.Fatalf("state = %q, want %q", got, tt.want)
			}
		})
	}
}
