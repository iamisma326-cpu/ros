package controladores

import (
	"strings"
	"testing"

	"ros/backend/interno/servicios"
)

func TestElCsvEscapaTextoYMedia(t *testing.T) {
	mensajes := []servicios.MensajeBandeja{
		{
			Momento: "2026-11-26T10:00:00Z", DesdeMi: true, Tipo: "texto",
			Texto: "Hola, \"equipo\"\nsegunda línea", Estado: "leido",
		},
		{
			Momento: "2026-11-26T10:01:00Z", Tipo: "audio",
			Media: &servicios.MediaBandeja{Tipo: "audio", MIME: "audio/ogg", Nombre: "nota.ogg"},
		},
		{
			Momento: "2026-11-26T10:02:00Z", Tipo: "texto", Texto: "=2+2",
		},
	}

	datos, err := csvDeConversacion(mensajes)
	if err != nil {
		t.Fatal(err)
	}
	texto := string(datos)
	if !strings.HasPrefix(texto, "\xEF\xBB\xBF") {
		t.Fatal("falta la marca UTF-8 para Excel")
	}
	if !strings.Contains(texto, `"Hola, ""equipo""`+"\n"+`segunda línea"`) {
		t.Fatalf("el texto no salió escapado: %q", texto)
	}
	if !strings.Contains(texto, "saliente,texto") {
		t.Fatalf("falta la dirección saliente: %q", texto)
	}
	if !strings.Contains(texto, "entrante,audio,,,,nota.ogg,audio/ogg,") {
		t.Fatalf("falta la fila del audio: %q", texto)
	}
	if !strings.Contains(texto, "'=2+2") {
		t.Fatalf("la fórmula no salió neutralizada: %q", texto)
	}
}
