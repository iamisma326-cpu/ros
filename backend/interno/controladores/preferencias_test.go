package controladores

import "testing"

func TestPreferenciasSiempreTraenElContratoCompleto(t *testing.T) {
	p := preferenciasPorDefecto(nil)
	for _, clave := range []string{
		"speechVoice", "speechReply", "notificationRule", "rules", "timeZone",
		"locale", "hourCycle", "quietHoursEnabled", "quietStart", "quietEnd",
		"proactivePaused",
	} {
		if _, hay := p[clave]; !hay {
			t.Errorf("falta %q: el ajuste se pinta vacio", clave)
		}
	}
}

func TestLoGuardadoGanaAlDefecto(t *testing.T) {
	p := preferenciasPorDefecto(map[string]any{
		"timeZone":        "America/Lima",
		"proactivePaused": true,
	})
	if p["timeZone"] != "America/Lima" {
		t.Fatalf("timeZone %v", p["timeZone"])
	}
	if p["proactivePaused"] != true {
		t.Fatalf("proactivePaused %v", p["proactivePaused"])
	}
	if p["hourCycle"] != "auto" {
		t.Fatalf("hourCycle %v", p["hourCycle"])
	}
}
