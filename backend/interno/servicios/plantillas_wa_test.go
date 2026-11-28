package servicios

import (
	"context"
	"testing"
	"time"

	"ros/backend/interno/modelos"
)

// La ventana de 24 h y el render de plantillas: las dos cosas que hacen que
// un envío por WhatsApp oficial no falle con un error que no explica nada.

func TestLaVentanaSeCierraALas24Horas(t *testing.T) {
	ahora := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

	// el cliente escribió hace una hora: abierta
	abierta := VentanaDe24Horas(modelos.CanalWhatsApp, ahora.Add(-1*time.Hour), ahora)
	if !abierta.Abierta || !abierta.Aplica {
		t.Fatalf("tenía que estar abierta: %+v", abierta)
	}
	if abierta.CierraEn == "" {
		t.Error("una ventana abierta tiene que decir cuándo cierra")
	}

	// hace 25 horas: cerrada
	cerrada := VentanaDe24Horas(modelos.CanalWhatsApp, ahora.Add(-25*time.Hour), ahora)
	if cerrada.Abierta {
		t.Fatalf("tenía que estar cerrada: %+v", cerrada)
	}
	if cerrada.Motivo == "" {
		t.Error("una ventana cerrada tiene que explicar por qué")
	}

	// el cliente nunca escribió: hay que empezar con plantilla
	sinMensajes := VentanaDe24Horas(modelos.CanalWhatsApp, time.Time{}, ahora)
	if sinMensajes.Abierta || !sinMensajes.Aplica {
		t.Fatalf("sin mensajes del cliente no hay ventana: %+v", sinMensajes)
	}

	// en web o telegram la regla no existe
	web := VentanaDe24Horas(modelos.CanalWeb, ahora.Add(-100*time.Hour), ahora)
	if !web.Abierta || web.Aplica {
		t.Fatalf("en web la ventana no aplica y siempre se puede escribir: %+v", web)
	}
}

func TestCuantasVariables(t *testing.T) {
	casos := map[string]int{
		"hola":                           0,
		"hola {{1}}":                     1,
		"{{1}} y {{2}}":                  2,
		"{{1}}, {{2}} y {{10}}":          10,
		"sin huecos pero {{texto}} raro": 0,
	}
	for cuerpo, quiero := range casos {
		if got := CuantasVariables(cuerpo); got != quiero {
			t.Errorf("CuantasVariables(%q) = %d, quiero %d", cuerpo, got, quiero)
		}
	}
}

func TestRenderRellenaYFallaSiFalta(t *testing.T) {
	cuerpo := "Hola {{1}}, tu pedido {{2}} sale mañana."
	texto, err := Render(cuerpo, []string{"Ana", "A-123"})
	if err != nil {
		t.Fatalf("no pude renderizar: %v", err)
	}
	if texto != "Hola Ana, tu pedido A-123 sale mañana." {
		t.Errorf("el texto quedó %q", texto)
	}

	if _, err := Render(cuerpo, []string{"Ana"}); err == nil {
		t.Fatal("si falta una variable no se puede mandar")
	}
	if _, err := Render(cuerpo, []string{"Ana", "   "}); err == nil {
		t.Fatal("una variable en blanco tampoco vale")
	}
}

// modeloDeMentira responde siempre lo mismo: para probar lo que el modelo
// contesta sin gastar ni depender de una clave.
type modeloDeMentira struct{ texto string }

func (m modeloDeMentira) Completar(ctx context.Context, mensajes []MensajeLLM,
	herramientas []DefinicionHerramienta) (RespuestaLLM, error) {
	return RespuestaLLM{Texto: m.texto}, nil
}

func TestValoresDeLaRespuesta(t *testing.T) {
	// la respuesta viene limpia
	valores := valoresDeLaRespuesta(`["María","consultas","vacunación"]`, 3)
	if len(valores) != 3 || valores[0] != "María" || valores[2] != "vacunación" {
		t.Fatalf("los valores quedaron %+v", valores)
	}
	// y puede venir con texto alrededor
	valores = valoresDeLaRespuesta("Claro, aquí van:\n[\"Firulais\",\"Martes 3 pm\"]", 3)
	if len(valores) != 3 || valores[0] != "Firulais" || valores[2] != "" {
		t.Fatalf("los valores con texto alrededor quedaron %+v", valores)
	}
	// si el modelo se salta del guion, los huecos quedan vacíos: los llena el dueño
	valores = valoresDeLaRespuesta("lo siento, no sé qué poner", 2)
	if len(valores) != 2 || valores[0] != "" || valores[1] != "" {
		t.Fatalf("una respuesta inútil debería dejar los huecos vacíos: %+v", valores)
	}
}
