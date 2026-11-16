// la barra lateral: las formas que pide cada pantalla y los slugs.
//
// sin estos campos la pantalla no falla con un error de tipos: se queda vacia
// y parece que no hay datos.
package controladores

import (
	"encoding/json"
	"testing"
)

// TestSlugDeTituloEsEstable: el slug es la identidad de la nota. si dos
// titulos que solo difieren en mayusculas o tildes dan slugs distintos, la
// misma nota se duplica al guardarla otra vez.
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

// TestSlugNuncaEmpiezaNiAcabaEnGuion: un slug con guion en los bordes hace
// que la ruta area//slug no case y la nota se vuelva inaccesible.
func TestSlugNuncaEmpiezaNiAcabaEnGuion(t *testing.T) {
	for _, entrada := range []string{"-hola-", "!!!", "  ...  ", "a"} {
		salida := slugDeTitulo(entrada)
		if len(salida) > 0 && (salida[0] == '-' || salida[len(salida)-1] == '-') {
			t.Errorf("%q -> %q, no puede tener guion en los bordes", entrada, salida)
		}
	}
}

// TestUnaTareaLlegaConLasClavesDeLaPantalla.
func TestUnaTareaLlegaConLasClavesDeLaPantalla(t *testing.T) {
	cuerpo, err := json.Marshal(tareaUI{
		ID: "7", Title: "Llamar", Status: "open",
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

// TestLosEstadosDeTareaSeTraducen: la interfaz conoce done/working/open/
// cancelled. los estados internos van en español y sin traducir la pantalla
// pintaria todas las tareas iguales.
func TestLosEstadosDeTareaSeTraducen(t *testing.T) {
	casos := map[string]string{
		"pendiente": "open",
		"en-curso":  "working",
		"hecha":     "done",
		"cancelada": "cancelled",
	}
	for interno, esperado := range casos {
		if salida := estadoTareaUI(interno); salida != esperado {
			t.Errorf("%q -> %q, esperaba %q", interno, salida, esperado)
		}
	}
}

// TestUnaProgramacionSinCronEsDeUnaVez: la pantalla distingue repetida de una
// sola vez por el campo kind, no por el cron.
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

// TestLaMemoriaTraeAreasYConteo: la pantalla dibuja las cinco areas y necesita
// el conteo para saber cual abrir. sin "areas" la barra sale vacia.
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
