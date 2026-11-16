// la pantalla de canales no tiene adaptador en el cliente: si el estado no se
// llama exactamente como espera, el QR no aparece y el dialogo se queda en
// "Connecting to WhatsApp" para siempre.
package controladores

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ros/backend/interno/canal"
	"ros/backend/interno/transportes"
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

// el fallo que dejaba el QR invisible: durante la vinculacion whatsmeow
// mantiene el socket abierto SIN sesion. si eso se traduce como "connected",
// la pantalla dice que esta vinculado y nunca pinta el codigo.
func TestEnlaceConSocketSinSesionNoSeCreeConectado(t *testing.T) {
	s := traducirEnlace(canal.Estado{Conectado: true}, "2@abc", time.Now(), true)
	if s["state"] != "awaiting_scan" {
		t.Fatalf("estado %v, queria awaiting_scan", s["state"])
	}
	sinQR := traducirEnlace(canal.Estado{Conectado: true}, "", time.Time{}, false)
	if sinQR["state"] != "connecting" {
		t.Fatalf("estado %v con socket sin sesion, queria connecting", sinQR["state"])
	}
}

// sesion vinculada con el socket caido: no es "connected" ni "connecting"
// eterno, es una reconexion, y la interfaz tiene que poder decirlo.
func TestEnlaceVinculadoSinSocketSeVeDesconectado(t *testing.T) {
	s := traducirEnlace(canal.Estado{Vinculado: true, Numero: "51987654321"}, "", time.Time{}, false)
	if s["state"] != "disconnected" {
		t.Fatalf("estado %v, queria disconnected", s["state"])
	}
	if s["accountHandle"] != "+51987654321" {
		t.Fatalf("handle %v", s["accountHandle"])
	}
}

// un QR viejo no tapa un error vivo: si la vinculacion fallo, la pantalla
// tiene que ofrecer "empezar de nuevo", no un codigo muerto.
func TestEnlaceConErrorNoPintaElQRViejo(t *testing.T) {
	s := traducirEnlace(canal.Estado{UltimoError: "no se pudo vincular: rechazado"},
		"2@abc", time.Now(), true)
	if s["state"] != "failed" {
		t.Fatalf("estado %v, queria failed", s["state"])
	}
	if _, hay := s["qr"]; hay {
		t.Fatal("con error no se ofrece QR")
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

// --- selector de transporte (R3.1) ---

type selectorFalso struct {
	activo string
	falla  error
}

func (s *selectorFalso) Activo() string { return s.activo }
func (s *selectorFalso) Elegir(nombre string) error {
	if s.falla != nil {
		return s.falla
	}
	s.activo = nombre
	return nil
}
func (s *selectorFalso) Disponibles() []transportes.TransporteDisponible {
	return []transportes.TransporteDisponible{
		{ID: "whatsmeow", Etiqueta: "Teléfono vinculado (QR)", Disponible: true},
	}
}

// el que está en uso y el que existe pero no está configurado: sin el segundo,
// el dueño no sabe que meta es una opción ni qué le falta.
func TestVerTransporte(t *testing.T) {
	c := &ControladorCanales{
		Transportes:   &selectorFalso{activo: "whatsmeow"},
		MetaFaltantes: []string{"WHATSAPP_ACCESS_TOKEN"},
	}
	rec := httptest.NewRecorder()
	c.VerTransporte(rec, httptest.NewRequest(http.MethodGet, "/api/channel-settings/whatsapp/transport", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d", rec.Code)
	}
	var cuerpo struct {
		Active     string `json:"active"`
		Transports []struct {
			ID        string `json:"id"`
			Available bool   `json:"available"`
			Reason    string `json:"reason"`
		} `json:"transports"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cuerpo); err != nil {
		t.Fatal(err)
	}
	if cuerpo.Active != "whatsmeow" {
		t.Errorf("activo=%q", cuerpo.Active)
	}
	if len(cuerpo.Transports) != 2 {
		t.Fatalf("transportes=%v", cuerpo.Transports)
	}
	if cuerpo.Transports[1].ID != "meta" || cuerpo.Transports[1].Available {
		t.Errorf("meta=%v", cuerpo.Transports[1])
	}
	if !strings.Contains(cuerpo.Transports[1].Reason, "WHATSAPP_ACCESS_TOKEN") {
		t.Errorf("motivo=%q", cuerpo.Transports[1].Reason)
	}
}

// elegir meta sin credenciales no puede funcionar: 409 y el motivo.
func TestCambiarTransporteAMetaSinCredenciales(t *testing.T) {
	c := &ControladorCanales{
		Transportes:   &selectorFalso{activo: "whatsmeow"},
		MetaFaltantes: []string{"WHATSAPP_ACCESS_TOKEN", "WHATSAPP_APP_SECRET"},
	}
	rec := httptest.NewRecorder()
	peticion := httptest.NewRequest(http.MethodPut, "/api/channel-settings/whatsapp/transport",
		strings.NewReader(`{"transport":"meta"}`))
	c.CambiarTransporte(rec, peticion)
	if rec.Code != http.StatusConflict {
		t.Fatalf("codigo %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "WHATSAPP_APP_SECRET") {
		t.Errorf("respuesta: %s", rec.Body.String())
	}
}

// con credenciales sí cambia, y se guarda para el próximo arranque.
func TestCambiarTransporteValido(t *testing.T) {
	selector := &selectorFalso{activo: "whatsmeow"}
	var guardado string
	c := &ControladorCanales{
		Transportes: selector,
		GuardarTransporte: func(ctx context.Context, nombre string) error {
			guardado = nombre
			return nil
		},
	}
	rec := httptest.NewRecorder()
	peticion := httptest.NewRequest(http.MethodPut, "/api/channel-settings/whatsapp/transport",
		strings.NewReader(`{"transport":"meta"}`))
	c.CambiarTransporte(rec, peticion)
	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d cuerpo %s", rec.Code, rec.Body.String())
	}
	if selector.activo != "meta" || guardado != "meta" {
		t.Errorf("activo=%q guardado=%q", selector.activo, guardado)
	}
}

func TestCambiarTransporteInvalido(t *testing.T) {
	c := &ControladorCanales{Transportes: &selectorFalso{activo: "whatsmeow"}}
	rec := httptest.NewRecorder()
	peticion := httptest.NewRequest(http.MethodPut, "/api/channel-settings/whatsapp/transport",
		strings.NewReader(`{"transport":"telegram"}`))
	c.CambiarTransporte(rec, peticion)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("codigo %d", rec.Code)
	}
}
