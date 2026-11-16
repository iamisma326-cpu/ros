// transporte meta: envio y estado. se usa un graph falso para no salir a
// internet ni necesitar credenciales reales.
package transportes

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"crm-wa/backend/interno/canal"
)

// graphFalso imita POST /{version}/{id}/messages y devuelve un wamid.
func graphFalso(t *testing.T, codigo int, respuesta string, visto *map[string]any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if visto != nil {
			cuerpo, _ := io.ReadAll(r.Body)
			var m map[string]any
			_ = json.Unmarshal(cuerpo, &m)
			*visto = m
			(*visto)["__ruta"] = r.URL.Path
			(*visto)["__auth"] = r.Header.Get("Authorization")
		}
		w.WriteHeader(codigo)
		_, _ = io.WriteString(w, respuesta)
	}))
}

func TestEnviarMandaTextoYDevuelveElID(t *testing.T) {
	var visto map[string]any
	srv := graphFalso(t, 200, `{"messages":[{"id":"wamid.SALIDA"}]}`, &visto)
	defer srv.Close()

	m := NuevoWhatsAppMeta(ConfigMeta{
		TokenAcceso: "TOKEN", IDNumero: "1234",
		VersionGraph: "v21.0", URLGraph: srv.URL,
	})

	id, err := m.Enviar(context.Background(), "51934707514@s.whatsapp.net", "hola")
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if id != "wamid.SALIDA" {
		t.Fatalf("id=%q", id)
	}

	// la ruta tiene que ser la de graph, con la version y el id del numero
	if ruta, _ := visto["__ruta"].(string); ruta != "/v21.0/1234/messages" {
		t.Errorf("ruta=%q", ruta)
	}
	if auth, _ := visto["__auth"].(string); auth != "Bearer TOKEN" {
		t.Errorf("auth=%q", auth)
	}
	if visto["messaging_product"] != "whatsapp" {
		t.Errorf("messaging_product=%v", visto["messaging_product"])
	}
	// el destinatario va sin sufijo y sin "+"
	if visto["to"] != "51934707514" {
		t.Errorf("to=%v", visto["to"])
	}
	texto, _ := visto["text"].(map[string]any)
	if texto["body"] != "hola" {
		t.Errorf("body=%v", texto["body"])
	}
}

// un error de graph debe traer el cuerpo: sin el, depurar es a ciegas.
func TestEnviarErrorDeGraphTraeElMotivo(t *testing.T) {
	srv := graphFalso(t, 400, `{"error":{"message":"numero invalido"}}`, nil)
	defer srv.Close()

	m := NuevoWhatsAppMeta(ConfigMeta{
		TokenAcceso: "T", IDNumero: "1", VersionGraph: "v21.0", URLGraph: srv.URL,
	})

	_, err := m.Enviar(context.Background(), "51934707514@lid", "")
	_ = err
	_, err = m.Enviar(context.Background(), "51934707514", "x")
	if err == nil {
		t.Fatal("esperaba error")
	}
	if !strings.Contains(err.Error(), "400") || !strings.Contains(err.Error(), "numero invalido") {
		t.Fatalf("el error deberia traer codigo y motivo, dio: %v", err)
	}
}

// un jid sin digitos no se puede enviar: mejor error claro que una llamada.
func TestEnviarJIDInvalido(t *testing.T) {
	m := NuevoWhatsAppMeta(ConfigMeta{TokenAcceso: "T", IDNumero: "1"})
	if _, err := m.Enviar(context.Background(), "algo@lid", "x"); err == nil {
		t.Fatal("un jid sin numero deberia fallar")
	}
	if _, err := m.Enviar(context.Background(), "51934707514", ""); err == nil {
		t.Fatal("texto vacio deberia fallar")
	}
}

// respuesta sin messages[0].id no es un exito silencioso.
func TestEnviarRespuestaSinID(t *testing.T) {
	srv := graphFalso(t, 200, `{"messages":[]}`, nil)
	defer srv.Close()

	m := NuevoWhatsAppMeta(ConfigMeta{TokenAcceso: "T", IDNumero: "1", URLGraph: srv.URL})
	if _, err := m.Enviar(context.Background(), "51934707514", "x"); err == nil {
		t.Fatal("sin id deberia fallar")
	}
}

// arrancar sin credenciales falla al arrancar, no al primer mensaje.
func TestArrancarSinCredenciales(t *testing.T) {
	if err := NuevoWhatsAppMeta(ConfigMeta{}).Arrancar(context.Background()); err == nil {
		t.Fatal("sin token deberia fallar")
	}
	m := NuevoWhatsAppMeta(ConfigMeta{TokenAcceso: "T"})
	if err := m.Arrancar(context.Background()); err == nil {
		t.Fatal("sin id de numero deberia fallar")
	}
}

// con credenciales queda vinculado y conectado: en meta no hay qr.
func TestArrancarMarcaVinculado(t *testing.T) {
	m := NuevoWhatsAppMeta(ConfigMeta{TokenAcceso: "T", IDNumero: "1"})
	if err := m.Arrancar(context.Background()); err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	e := m.Estado()
	if !e.Vinculado || !e.Conectado {
		t.Fatalf("estado=%+v, queria vinculado y conectado", e)
	}
}

// Empujar entrega al canal y deja de hacerlo tras Detener.
func TestEmpujarYDetener(t *testing.T) {
	m := NuevoWhatsAppMeta(ConfigMeta{TokenAcceso: "T", IDNumero: "1"})
	_ = m.Arrancar(context.Background())

	if !m.Empujar(canalEventoPrueba("51934707514@s.whatsapp.net")) {
		t.Fatal("deberia aceptar el evento")
	}
	select {
	case <-m.Eventos():
	default:
		t.Fatal("el evento deberia estar en el canal")
	}
}

func TestEmpujarTrasDetener(t *testing.T) {
	m := NuevoWhatsAppMeta(ConfigMeta{TokenAcceso: "T", IDNumero: "1"})
	_ = m.Arrancar(context.Background())
	_ = m.Detener(context.Background())

	if m.Empujar(canalEventoPrueba("51934707514")) {
		t.Fatal("tras detener no deberia aceptar eventos")
	}
}

// NombreChat no aplica en meta: devuelve "" para que la bandeja caiga al numero.
func TestNombreChatMetaDevuelveVacio(t *testing.T) {
	m := NuevoWhatsAppMeta(ConfigMeta{})
	nombre, err := m.NombreChat(context.Background(), "120363410887782001@g.us")
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if nombre != "" {
		t.Fatalf("nombre=%q, meta no expone nombres", nombre)
	}
}

// canalEventoPrueba arma un evento minimo para los tests de Empujar.
func canalEventoPrueba(jid string) canal.Evento {
	return canal.Evento{
		Tipo:      canal.EventoMensaje,
		MensajeID: "x",
		ChatJID:   jid,
		Texto:     "hola",
	}
}
