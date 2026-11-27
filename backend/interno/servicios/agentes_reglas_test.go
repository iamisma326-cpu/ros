package servicios

import (
	"testing"
)

// Las reglas de los agentes son deterministas: mismo texto, misma decisión,
// sin gastar un token. Por eso se pueden probar enteras sin base de datos.

func TestLaPalabraSeBuscaEntera(t *testing.T) {
	casos := []struct {
		texto  string
		clave  string
		quiero bool
	}{
		{"¿Cuál es el precio del plan?", "precio", true},
		{"PRECIO, por favor", "precio", true},
		{"Precio:", "precio", true},
		// el caso que importa: sin límites de palabra, «precio» se activaría
		// dentro de «apreciado» y el agente entraría en cualquier chat.
		{"Me siento apreciado", "precio", false},
		{"Ese precio-justo no existe", "precio", true},
		{"¿Tienen catálogo?", "catalogo", true},
		{"Quiero el CATÁLOGO", "catálogo", true},
		{"hablar con alguien por favor", "hablar con alguien", true},
		{"quiero hablar   con alguien", "hablar con alguien", false},
		{"", "precio", false},
		{"cualquier cosa", "", false},
	}
	for _, c := range casos {
		if got := contienePalabra(c.texto, c.clave); got != c.quiero {
			t.Errorf("contienePalabra(%q, %q) = %v, quiero %v", c.texto, c.clave, got, c.quiero)
		}
	}
}

func TestNormalizarQuitaTildesYMayusculas(t *testing.T) {
	if got := normalizar("  ¿CATÁLOGO de Precios? "); got != "¿catalogo de precios?" {
		t.Fatalf("normalizar dejó %q", got)
	}
	if got := normalizar("Año, señal, corazón"); got != "ano, senal, corazon" {
		t.Fatalf("normalizar dejó %q", got)
	}
}

func TestDisparadoPorPalabra(t *testing.T) {
	// tal como llega desde JSON: los arrays son []any, no []string.
	disparadores := map[string]any{
		"palabrasClave": []any{"precio", "descuento"},
	}
	if !disparado(disparadores, "Hola, ¿qué precio tiene?", nil) {
		t.Fatal("una palabra clave debería activar el agente")
	}
	if disparado(disparadores, "Hola, ¿cómo están?", nil) {
		t.Fatal("sin coincidencia el agente no debería activarse")
	}
}

func TestDisparadoPorEtiqueta(t *testing.T) {
	disparadores := map[string]any{
		"palabrasClave": []any{"precio"},
		"etiquetas":     []any{"Mayorista"},
	}
	if !disparado(disparadores, "buenas", []string{"mayorista"}) {
		t.Fatal("una etiqueta debería activar el agente sin importar mayúsculas")
	}
	// la etiqueta se compara entera: no es una palabra suelta en una frase.
	if disparado(disparadores, "buenas", []string{"mayorista-premium"}) {
		t.Fatal("una etiqueta más larga no debería coincidir")
	}
}

func TestSinDisparadoresNoSeActiva(t *testing.T) {
	if disparado(nil, "precio", []string{"mayorista"}) {
		t.Fatal("un agente sin disparadores nunca se activa por reglas")
	}
	if disparado(map[string]any{}, "precio", nil) {
		t.Fatal("un mapa vacío tampoco activa nada")
	}
}

func TestTraspasoDe(t *testing.T) {
	handoff := map[string]any{
		"palabrasClave": []any{"hablar con alguien", "humano"},
		"mensaje":       "Te paso con una persona.",
		"pausarIA":      true,
	}
	traspaso, hay := traspasoDe(handoff, "Quiero hablar con alguien, por favor")
	if !hay {
		t.Fatal("el texto pide una persona: debería haber traspaso")
	}
	if traspaso.Mensaje != "Te paso con una persona." || !traspaso.PausarIA {
		t.Fatalf("traspaso mal leído: %+v", traspaso)
	}
	if traspaso.Palabra != "hablar con alguien" {
		t.Fatalf("la palabra que lo disparó debería quedar anotada, quedó %q", traspaso.Palabra)
	}

	if _, hay := traspasoDe(handoff, "Quiero saber el precio"); hay {
		t.Fatal("un mensaje normal no debería traspasar")
	}
}

func TestHandoffSinPalabrasNoTraspasaNada(t *testing.T) {
	// el error que hay que evitar: un handoff sin palabras clave que se coma
	// todas las conversaciones.
	handoff := map[string]any{"mensaje": "Te paso con alguien", "pausarIA": true}
	if _, hay := traspasoDe(handoff, "hola, ¿tienen stock?"); hay {
		t.Fatal("sin palabras clave el handoff no se activa nunca")
	}
}

func TestListaDeAceptaTodasLasFormas(t *testing.T) {
	casos := []struct {
		valor  any
		quiero int
	}{
		{[]any{"precio", " stock ", ""}, 2},
		{[]string{"precio"}, 1},
		{"precio, stock ,", 2},
		{nil, 0},
		{42, 0},
	}
	for _, c := range casos {
		got := listaDe(map[string]any{"k": c.valor}, "k")
		if len(got) != c.quiero {
			t.Errorf("listaDe(%v) = %v, quiero %d elementos", c.valor, got, c.quiero)
		}
	}
}
