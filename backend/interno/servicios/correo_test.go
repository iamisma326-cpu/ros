package servicios

import (
	"strings"
	"testing"
)

func TestElAsuntoSeSacaDelCuerpo(t *testing.T) {
	destino, asunto, cuerpo, err := PrepararCorreoNuevo(
		"ana@x.com", "",
		"Hola, te escribo para confirmar la reunión de mañana.\n\nUn saludo.")
	if err != nil {
		t.Fatal(err)
	}
	if destino != "ana@x.com" {
		t.Errorf("el destino es %q", destino)
	}
	if asunto != "Te escribo para confirmar la reunión de mañana" {
		t.Errorf("el asunto es %q", asunto)
	}
	if !strings.Contains(cuerpo, "Hola") || !strings.Contains(cuerpo, "Un saludo") {
		t.Errorf("el cuerpo quedó raro: %q", cuerpo)
	}
}

func TestUnCorreoDeUnaPalabraSeRechaza(t *testing.T) {
	_, _, _, err := PrepararCorreoNuevo("ana@x.com", "", "hola")
	if err == nil || !strings.Contains(err.Error(), "demasiado corto") {
		t.Fatalf("el error es %v", err)
	}
}

func TestUnCorreoBienEscritoNoSeToca(t *testing.T) {
	original := "Hola Ana:\n\nAdjunto la factura de octubre.\n\nUn saludo."
	_, asunto, cuerpo, err := PrepararCorreoNuevo("ana@x.com", "Factura de octubre", original)
	if err != nil {
		t.Fatal(err)
	}
	if asunto != "Factura de octubre" {
		t.Errorf("el asunto es %q", asunto)
	}
	if cuerpo != original {
		t.Errorf("el cuerpo cambió:\n%q", cuerpo)
	}
}

func TestAlCuerpoLeFaltanSaludoYDespedida(t *testing.T) {
	_, _, cuerpo, err := PrepararCorreoNuevo("ana@x.com", "Reunión",
		"Te escribo para confirmar la reunión del jueves a las diez.")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(cuerpo, "Hola:") {
		t.Errorf("no añadió saludo: %q", cuerpo)
	}
	if !strings.HasSuffix(cuerpo, "Un saludo.") {
		t.Errorf("no añadió despedida: %q", cuerpo)
	}
}

func TestUnAsuntoGenericoSeCambiaPorElDelCuerpo(t *testing.T) {
	_, asunto, _, err := PrepararCorreoNuevo("ana@x.com", "Prueba",
		"Hola, te escribo para confirmar la reunión de mañana.\n\nUn saludo.")
	if err != nil {
		t.Fatal(err)
	}
	if asunto != "Te escribo para confirmar la reunión de mañana" {
		t.Errorf("el asunto es %q", asunto)
	}
}

func TestElAsuntoEnMayusculasSeBaja(t *testing.T) {
	_, asunto, _, err := PrepararCorreoNuevo("ana@x.com", "FACTURA URGENTE DE OCTUBRE",
		"Hola, te envío la factura de octubre.\n\nUn saludo.")
	if err != nil {
		t.Fatal(err)
	}
	if asunto != "Factura urgente de octubre" {
		t.Errorf("el asunto es %q", asunto)
	}
}

func TestUnDestinatarioInvalidoNoPasa(t *testing.T) {
	_, _, _, err := PrepararCorreoNuevo("no-es-un-correo", "Asunto",
		"Hola, te escribo para confirmar la reunión.\n\nUn saludo.")
	if err == nil || !strings.Contains(err.Error(), "no es válida") {
		t.Fatalf("el error es %v", err)
	}
}

func TestComposioSendEmailRellenaAsuntoYFirma(t *testing.T) {
	args, err := NormalizarArgumentosGmail("send_email", map[string]any{
		"recipient_email": "ana@x.com",
		"body":            "Hola, te escribo para confirmar la reunión de mañana.\n\nUn saludo.",
	})
	if err != nil {
		t.Fatal(err)
	}
	if args["subject"] != "Te escribo para confirmar la reunión de mañana" {
		t.Errorf("el asunto es %q", args["subject"])
	}
	if args["include_signature"] != true {
		t.Errorf("no pide la firma: %v", args["include_signature"])
	}
	if !strings.Contains(args["body"].(string), "Un saludo") {
		t.Errorf("el cuerpo quedó %q", args["body"])
	}
}

func TestComposioRechazaElCorreoCorto(t *testing.T) {
	_, err := NormalizarArgumentosGmail("send_email", map[string]any{
		"recipient_email": "ana@x.com",
		"body":            "hola",
	})
	if err == nil || !strings.Contains(err.Error(), "demasiado corto") {
		t.Fatalf("el error es %v", err)
	}
}

func TestComposioReplyPermiteGracias(t *testing.T) {
	args, err := NormalizarArgumentosGmail("reply_to_thread", map[string]any{
		"recipient_email": "ana@x.com",
		"message_body":    "Gracias",
		"thread_id":       "hilo-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if args["message_body"] != "Gracias" {
		t.Errorf("el cuerpo es %q", args["message_body"])
	}
	if args["include_signature"] != true {
		t.Errorf("no pide la firma: %v", args["include_signature"])
	}
}
