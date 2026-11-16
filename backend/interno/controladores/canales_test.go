// la pantalla de canales no tiene adaptador en el cliente: si el estado no se
// llama exactamente como espera, el QR no aparece y el dialogo se queda en
// "Connecting to WhatsApp" para siempre.
package controladores

import (
	"testing"
	"time"

	"ros/backend/interno/canal"
)

func TestEnlaceConectadoTraeElNumero(t *testing.T) {
	s := traducirEnlace(canal.Estado{Vinculado: true, Conectado: true, Numero: "51987654321"},
		"", time.Time{}, false)
	if s["state"] != "connected" {
		t.Fatalf("estado %v, queria connected", s["state"])
	}
	if s["accountHandle"] != "+51987654321" {
		t.Fatalf("handle %v, queria +51987654321", s["accountHandle"])
	}
}

func TestEnlaceConQRPideEscanear(t *testing.T) {
	momento := time.Now()
	s := traducirEnlace(canal.Estado{}, "2@abc", momento, true)
	if s["state"] != "awaiting_scan" {
		t.Fatalf("estado %v, queria awaiting_scan", s["state"])
	}
	if s["qr"] != "2@abc" {
		t.Fatalf("qr %v", s["qr"])
	}
	expira, ok := s["expiresAt"].(string)
	if !ok {
		t.Fatal("falta expiresAt: la interfaz no esconde el QR caducado")
	}
	if _, err := time.Parse(time.RFC3339, expira); err != nil {
		t.Fatalf("expiresAt no es RFC3339: %v", err)
	}
}

func TestEnlaceSinSesionNiQRSeQuedaConectando(t *testing.T) {
	if s := traducirEnlace(canal.Estado{}, "", time.Time{}, false); s["state"] != "connecting" {
		t.Fatalf("estado %v, queria connecting", s["state"])
	}
}

func TestEnlaceConSesionCerradaPideVincularOtraVez(t *testing.T) {
	s := traducirEnlace(canal.Estado{UltimoError: "sesion cerrada desde el telefono"},
		"", time.Time{}, false)
	if s["state"] != "logged_out" {
		t.Fatalf("estado %v, queria logged_out", s["state"])
	}
}

func TestEnlaceConErrorSeVeComoFallo(t *testing.T) {
	s := traducirEnlace(canal.Estado{UltimoError: "no hay red"}, "", time.Time{}, false)
	if s["state"] != "failed" || s["error"] != "no hay red" {
		t.Fatalf("estado %v error %v", s["state"], s["error"])
	}
}

func TestSoloDigitosLimpiaElNumero(t *testing.T) {
	if n := soloDigitos("+51 987-654-321"); n != "51987654321" {
		t.Fatalf("numero %q", n)
	}
}
