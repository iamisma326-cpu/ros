package servicios

import (
	"strings"
	"testing"
)

// El troceado y la limpieza son la base de todo lo demás: si dos indexaciones
// del mismo texto dan fragmentos distintos, el hash no sirve y el agente cita
// cosas que ya no existen.

func TestElTroceadoCortaPorParrafo(t *testing.T) {
	texto := strings.Join([]string{
		"Envíos: llegamos a Lima en 24 horas y a provincias en 72.",
		"Devoluciones: se aceptan dentro de 15 días con el comprobante.",
		"Pagos: transferencia, tarjeta y efectivo contra entrega.",
	}, "\n\n")

	fragmentos := Trocear(texto)
	if len(fragmentos) != 1 {
		t.Fatalf("tres párrafos cortos caben en un fragmento y salieron %d", len(fragmentos))
	}
	if !strings.Contains(fragmentos[0], "Devoluciones") {
		t.Errorf("el fragmento perdió un párrafo: %q", fragmentos[0])
	}
}

func TestElTroceadoParteLoQueNoCabe(t *testing.T) {
	largo := strings.Repeat("palabra ", 900) // ~7.2k caracteres
	fragmentos := Trocear(largo)
	if len(fragmentos) < 4 {
		t.Fatalf("un texto largo tiene que dar varios fragmentos y dio %d", len(fragmentos))
	}
	for i, f := range fragmentos {
		if len(f) > tamanoFragmento+50 {
			t.Errorf("el fragmento %d mide %d caracteres", i, len(f))
		}
	}
}

func TestElTroceadoEsEstable(t *testing.T) {
	texto := "Uno.\n\n\nDos con   espacios.   \r\n\r\nTres."
	a := Trocear(texto)
	b := Trocear(texto)
	if len(a) != len(b) {
		t.Fatalf("dos troceados del mismo texto dieron %d y %d fragmentos", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("el fragmento %d cambió entre dos pasadas", i)
		}
	}
	if hashDe(limpiarTexto(texto)) != hashDe(limpiarTexto(texto)) {
		t.Fatal("el hash del mismo texto tiene que ser el mismo")
	}
}

func TestElHTMLSeQuedaConElTexto(t *testing.T) {
	html := `<html><head><title>Manual</title><style>p{color:red}</style></head>
<body><h1>Devoluciones</h1><p>Se aceptan en 15 días &amp; con ticket.</p>
<script>alert('no')</script></body></html>`

	texto := htmlATexto(html)
	if strings.Contains(texto, "alert") || strings.Contains(texto, "color:red") {
		t.Errorf("el script o el estilo se colaron: %q", texto)
	}
	if !strings.Contains(texto, "Devoluciones") || !strings.Contains(texto, "15 días") {
		t.Errorf("se perdió el contenido: %q", texto)
	}
	if !strings.Contains(texto, "&") {
		t.Errorf("la entidad &amp; no se decodificó: %q", texto)
	}
}

func TestTrocearVacio(t *testing.T) {
	if fragmentos := Trocear("   \n\n  "); len(fragmentos) != 0 {
		t.Fatalf("un texto vacío no tiene que dar fragmentos: %v", fragmentos)
	}
}
