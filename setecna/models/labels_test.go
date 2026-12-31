package models

import "testing"

func TestResolveExtendedFreeTextDescriptors(t *testing.T) {
	from := map[string]string{
		"Z19_DESCR":    "218",
		"_XFREEDESC27": "Ricircolo",
		"Z1_DESCR":     "199",
		"_XFREEDESC8":  "Soggiorno PT",
		"MT8_DESCR":    "240",
		"_FREEDESC1":   "Sanitario",
	}
	tests := []struct {
		key, want string
	}{
		{"Z19_DESCR", "Ricircolo"},
		{"Z1_DESCR", "Soggiorno PT"},
		{"MT8_DESCR", "Sanitario"},
	}
	for _, tt := range tests {
		if got := LabelOr(from, tt.key, "fallback"); got != tt.want {
			t.Errorf("LabelOr(%q) = %q, want %q", tt.key, got, tt.want)
		}
	}
}

func TestSortableZoneAndCalendarNames(t *testing.T) {
	from := map[string]string{
		"Z19_DESCR":    "218",
		"_XFREEDESC27": "Ricircolo",
		"MT7_DESCR":    "218",
	}
	if got, want := ZoneName(from, 19), "Zona 19 - Ricircolo"; got != want {
		t.Errorf("ZoneName = %q, want %q", got, want)
	}
	if got, want := ZoneName(from, 2), "Zona 02"; got != want {
		t.Errorf("ZoneName fallback = %q, want %q", got, want)
	}
	if got, want := CalendarName(from, 7), "Calendar 07 - Ricircolo"; got != want {
		t.Errorf("CalendarName = %q, want %q", got, want)
	}
}
