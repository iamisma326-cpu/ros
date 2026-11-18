package controladores

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"ros/backend/interno/modelos"
)

func TestSlugDeTituloEsEstable(t *testing.T) {
	casos := map[string]string{
		"Vive en Lima":        "vive-en-lima",
		"vive en lima":        "vive-en-lima",
		"VIVE EN LIMA":        "vive-en-lima",
		"Café sin azúcar":     "cafe-sin-azucar",
		"  espacios  raros  ": "espacios-raros",
		"¿Dónde vive?":        "donde-vive",
		"Niño/Peña 2024":      "nino-pena-2024",
	}
	for entrada, esperado := range casos {
		if salida := slugDeTitulo(entrada); salida != esperado {
			t.Errorf("%q -> %q, esperaba %q", entrada, salida, esperado)
		}
	}
}

func TestSlugNuncaEmpiezaNiAcabaEnGuion(t *testing.T) {
	for _, entrada := range []string{"-hola-", "!!!", "  ...  ", "a"} {
		salida := slugDeTitulo(entrada)
		if len(salida) > 0 && (salida[0] == '-' || salida[len(salida)-1] == '-') {
			t.Errorf("%q -> %q, no puede tener guion en los bordes", entrada, salida)
		}
	}
}

func TestUnaTareaLlegaConLasClavesDeLaPantalla(t *testing.T) {
	cuerpo, err := json.Marshal(tareaUI{
		ID: "7", Title: "Llamar", Status: "queued",
		CreatedAt: "2026-11-16T00:00:00Z", UpdatedAt: "2026-11-16T00:00:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	var leido map[string]any
	if err := json.Unmarshal(cuerpo, &leido); err != nil {
		t.Fatal(err)
	}
	for _, clave := range []string{"id", "title", "status", "doneWhen", "waitingFor",
		"createdAt", "updatedAt", "question", "nextCheck", "closedAt"} {
		if _, hay := leido[clave]; !hay {
			t.Errorf("falta la clave %q en la tarea", clave)
		}
	}
}

func TestLosEstadosDeTareaSeTraducen(t *testing.T) {
	casos := map[string]string{
		modelos.TareaPendiente: "queued",
		modelos.TareaEnCurso:   "working",
		modelos.TareaHecha:     "done",
		modelos.TareaCancelada: "cancelled",
	}
	for interno, esperado := range casos {
		if salida := estadoTareaUI(interno); salida != esperado {
			t.Errorf("%q -> %q, esperaba %q", interno, salida, esperado)
		}
	}
}

func TestUnaProgramacionSinCronEsDeUnaVez(t *testing.T) {
	var p programacionUI
	cuerpo := `{"id":"1","title":"x","prompt":"y","kind":"once","cron":null,
		"timeZone":"UTC","enabled":true,"revision":1,"nextRun":null}`
	if err := json.Unmarshal([]byte(cuerpo), &p); err != nil {
		t.Fatal(err)
	}
	if p.Kind != "once" || p.Cron != nil {
		t.Errorf("una programacion de una vez salio %+v", p)
	}
}

func TestLaMemoriaTraeAreasYConteo(t *testing.T) {
	cuerpo, err := json.Marshal(map[string]any{
		"notes":  []notaUI{},
		"areas":  []string{"sobre-mi"},
		"counts": map[string]int{"sobre-mi": 0},
		"skills": []any{},
	})
	if err != nil {
		t.Fatal(err)
	}
	var leido map[string]any
	if err := json.Unmarshal(cuerpo, &leido); err != nil {
		t.Fatal(err)
	}
	for _, clave := range []string{"notes", "areas", "counts", "skills"} {
		if _, hay := leido[clave]; !hay {
			t.Errorf("falta la clave %q en la memoria", clave)
		}
	}
}

func TestLasRutasDeLaAgendaExisten(t *testing.T) {
	vacio := &ControladorLateral{}
	for _, ruta := range []struct{ metodo, patron string }{
		{http.MethodPost, "/api/schedules"},
		{http.MethodPatch, "/api/schedules/{id}"},
		{http.MethodDelete, "/api/schedules/{id}"},
		{http.MethodPost, "/api/schedules/{id}/run"},
	} {
		encontro := false
		for _, otra := range vacio.rutasDeAgenda() {
			if otra.metodo == ruta.metodo && otra.patron == ruta.patron {
				encontro = true
			}
		}
		if !encontro {
			t.Errorf("falta %s %s: la pantalla la llama y recibe 404", ruta.metodo, ruta.patron)
		}
	}
}

func TestUnaRepetidaSacaSuProximaFecha(t *testing.T) {
	ahora := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	tipo, cron, fecha, proxima, problema := resolverTiempos(
		"recurring", "0 10 17 11 *", "", "America/Lima", ahora)
	if problema != "" {
		t.Fatalf("un cron valido fue rechazado: %s", problema)
	}
	if tipo != modelos.TipoRepetida || cron != "0 10 17 11 *" || fecha != nil {
		t.Errorf("quedo mal clasificada: tipo=%s cron=%q fecha=%v", tipo, cron, fecha)
	}
	if proxima.UTC().Format("2006-01-02T15:04") != "2026-11-17T15:00" {
		t.Errorf("proxima = %s", proxima.UTC())
	}
}

func TestUnaSolaVezGuardaSuFechaSinCron(t *testing.T) {
	ahora := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	tipo, cron, fecha, proxima, problema := resolverTiempos(
		"once", "", "2026-12-01T09:30:00Z", "UTC", ahora)
	if problema != "" {
		t.Fatalf("una fecha futura fue rechazada: %s", problema)
	}
	if tipo != modelos.TipoUnaVez || cron != "" || fecha == nil {
		t.Fatalf("tipo=%s cron=%q fecha=%v", tipo, cron, fecha)
	}
	if !proxima.Equal(*fecha) {
		t.Errorf("una de una sola vez debe tocar en su fecha, no en %s", proxima)
	}
}

func TestLaAgendaRechazaLoImposible(t *testing.T) {
	ahora := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	casos := []struct {
		nombre, kind, cron, runAt, zona string
	}{
		{"repetida sin horario", "recurring", "", "", "UTC"},
		{"cron de cuatro campos", "recurring", "0 10 17 11", "", "UTC"},
		{"cron inventado", "recurring", "0 99 * * *", "", "UTC"},
		{"zona que no existe", "recurring", "0 10 * * *", "", "Marte/Olimpo"},
		{"una vez sin fecha", "once", "", "", "UTC"},
		{"una vez con fecha pasada", "once", "", "2026-11-01T09:00:00Z", "UTC"},
		{"una vez con texto en la fecha", "once", "", "mañana", "UTC"},
	}
	for _, caso := range casos {
		if _, _, _, _, problema := resolverTiempos(caso.kind, caso.cron, caso.runAt, caso.zona, ahora); problema == "" {
			t.Errorf("%s: se acepto y no deberia", caso.nombre)
		}
	}
}
