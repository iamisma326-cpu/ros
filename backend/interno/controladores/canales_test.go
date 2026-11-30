package controladores

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ros/backend/interno/canal"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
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
	expira := time.Now().Add(60 * time.Second)
	s := traducirEnlace(canal.Estado{}, "2@abc", expira, true)
	if s["state"] != "awaiting_scan" {
		t.Fatalf("estado %v, queria awaiting_scan", s["state"])
	}
	if s["qr"] != "2@abc" {
		t.Fatalf("qr %v", s["qr"])
	}
	textoExpira, ok := s["expiresAt"].(string)
	if !ok {
		t.Fatal("falta expiresAt: la interfaz no esconde el QR caducado")
	}
	if _, err := time.Parse(time.RFC3339, textoExpira); err != nil {
		t.Fatalf("expiresAt no es RFC3339: %v", err)
	}
}

func TestEnlaceSinSesionNiQRSeQuedaConectando(t *testing.T) {
	if s := traducirEnlace(canal.Estado{}, "", time.Time{}, false); s["state"] != "connecting" {
		t.Fatalf("estado %v, queria connecting", s["state"])
	}
}

func TestEnlaceConSocketSinSesionNoSeCreeConectado(t *testing.T) {
	s := traducirEnlace(canal.Estado{Conectado: true}, "2@abc", time.Now().Add(20*time.Second), true)
	if s["state"] != "awaiting_scan" {
		t.Fatalf("estado %v, queria awaiting_scan", s["state"])
	}
	sinQR := traducirEnlace(canal.Estado{Conectado: true}, "", time.Time{}, false)
	if sinQR["state"] != "connecting" {
		t.Fatalf("estado %v con socket sin sesion, queria connecting", sinQR["state"])
	}
}

func TestEnlaceVinculadoSinSocketSeVeDesconectado(t *testing.T) {
	s := traducirEnlace(canal.Estado{Vinculado: true, Numero: "51987654321"}, "", time.Time{}, false)
	if s["state"] != "disconnected" {
		t.Fatalf("estado %v, queria disconnected", s["state"])
	}
	if s["accountHandle"] != "+51987654321" {
		t.Fatalf("handle %v", s["accountHandle"])
	}
}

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

type selectorFalso struct {
	activo      string
	falla       error
	registrados map[string]canal.Transporte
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
func (s *selectorFalso) Registrar(nombre string, t canal.Transporte) {
	if s.registrados == nil {
		s.registrados = map[string]canal.Transporte{}
	}
	s.registrados[nombre] = t
}
func (s *selectorFalso) Quitar(nombre string) {
	delete(s.registrados, nombre)
	if s.activo == nombre {
		s.activo = "whatsmeow"
	}
}
func (s *selectorFalso) EstadoDe(string) canal.Estado { return canal.Estado{} }

func TestVerTransporte(t *testing.T) {
	c := &ControladorCanales{
		Transportes: &selectorFalso{activo: "whatsmeow"},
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
	if cuerpo.Transports[1].Reason == "" {
		t.Errorf("sin credenciales meta necesita un motivo")
	}
}

func TestVerTransporteConCredencialesDeEntorno(t *testing.T) {
	c := &ControladorCanales{
		Transportes: &selectorFalso{activo: "whatsmeow"},
		MetaEntorno: transportes.ConfigMeta{
			TokenAcceso: "token", IDNumero: "1234", SecretoApp: "sec", TokenWebhook: "verif",
		},
	}
	rec := httptest.NewRecorder()
	c.VerTransporte(rec, httptest.NewRequest(http.MethodGet, "/api/channel-settings/whatsapp/transport", nil))
	var cuerpo struct {
		Transports []struct {
			ID        string `json:"id"`
			Available bool   `json:"available"`
		} `json:"transports"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cuerpo); err != nil {
		t.Fatal(err)
	}
	if len(cuerpo.Transports) != 2 || !cuerpo.Transports[1].Available {
		t.Fatalf("meta deberia estar disponible: %v", cuerpo.Transports)
	}
}

func TestCambiarTransporteAMetaSinCredenciales(t *testing.T) {
	c := &ControladorCanales{
		Transportes: &selectorFalso{activo: "whatsmeow"},
	}
	rec := httptest.NewRecorder()
	peticion := httptest.NewRequest(http.MethodPut, "/api/channel-settings/whatsapp/transport",
		strings.NewReader(`{"transport":"meta"}`))
	c.CambiarTransporte(rec, peticion)
	if rec.Code != http.StatusConflict {
		t.Fatalf("codigo %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "credenciales") {
		t.Errorf("respuesta: %s", rec.Body.String())
	}
}

func TestCambiarTransporteValido(t *testing.T) {
	selector := &selectorFalso{activo: "whatsmeow"}
	var guardado string
	c := &ControladorCanales{
		Transportes: selector,
		MetaEntorno: transportes.ConfigMeta{
			TokenAcceso: "token", IDNumero: "1234", SecretoApp: "sec", TokenWebhook: "verif",
		},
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

type repoCanalesFalso struct {
	canal repositorios.Canal
	falla error
}

func (r *repoCanalesFalso) Obtener(context.Context, string) (repositorios.Canal, error) {
	if r.falla != nil {
		return repositorios.Canal{}, r.falla
	}
	if r.canal.Proveedor == "" {
		r.canal = repositorios.Canal{Proveedor: proveedorWhatsApp, Modo: "linked"}
	}
	return r.canal, nil
}

func (r *repoCanalesFalso) Guardar(_ context.Context, c repositorios.Canal) error {
	c.MetaPhoneNumberID = r.canal.MetaPhoneNumberID
	c.MetaWABAID = r.canal.MetaWABAID
	c.MetaTokenCifrado = r.canal.MetaTokenCifrado
	c.MetaSecretoAppCifrado = r.canal.MetaSecretoAppCifrado
	c.MetaVerificarCifrado = r.canal.MetaVerificarCifrado
	c.MetaNumero = r.canal.MetaNumero
	c.MetaNombre = r.canal.MetaNombre
	r.canal = c
	return nil
}

func (r *repoCanalesFalso) GuardarMeta(_ context.Context, c repositorios.Canal) error {
	c.Habilitado = r.canal.Habilitado
	r.canal = c
	return nil
}

func (r *repoCanalesFalso) BorrarMeta(context.Context, string) error {
	r.canal.Modo = "linked"
	r.canal.MetaPhoneNumberID = ""
	r.canal.MetaWABAID = ""
	r.canal.MetaTokenCifrado = nil
	r.canal.MetaSecretoAppCifrado = nil
	r.canal.MetaVerificarCifrado = nil
	r.canal.MetaNumero = ""
	r.canal.MetaNombre = ""
	return nil
}

func (r *repoCanalesFalso) CambiarModo(_ context.Context, _, modo string) error {
	r.canal.Modo = modo
	return nil
}

func (r *repoCanalesFalso) Borrar(context.Context, string) error {
	r.canal = repositorios.Canal{Proveedor: proveedorWhatsApp, Modo: "linked"}
	return nil
}

func graphMetaFalso(t *testing.T, status int, cuerpo string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/subscribed_apps") {
			_, _ = io.WriteString(w, `{"success":true}`)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/phone_numbers") {
			_, _ = io.WriteString(w, `{"data":[{"id":"111222"}]}`)
			return
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, cuerpo)
	}))
}

func TestConectarMetaValidaGuardaCifraYActiva(t *testing.T) {
	srv := graphMetaFalso(t, http.StatusOK,
		`{"display_phone_number":"+51 934 707 514","verified_name":"Rous","quality_rating":"GREEN"}`)
	defer srv.Close()
	clave := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, servicios.TamanioClave))
	boveda, err := servicios.NuevaBoveda(clave)
	if err != nil {
		t.Fatal(err)
	}
	repo := &repoCanalesFalso{}
	selector := &selectorFalso{activo: "whatsmeow"}
	var elegido string
	c := &ControladorCanales{
		Repo:        repo,
		Boveda:      boveda,
		Transportes: selector,
		MetaCliente: srv.Client(),
		MetaEntorno: transportes.ConfigMeta{VersionGraph: "v21.0", URLGraph: srv.URL},
		GuardarTransporte: func(_ context.Context, nombre string) error {
			elegido = nombre
			return nil
		},
	}
	peticion := httptest.NewRequest(http.MethodPut, "/api/channel-settings/whatsapp/meta",
		strings.NewReader(`{"phoneNumberId":"111222","wabaId":"999888","accessToken":"`+
			strings.Repeat("a", 24)+`","appSecret":"`+strings.Repeat("b", 32)+`"}`))
	rec := httptest.NewRecorder()
	c.ConectarMeta(rec, peticion)

	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d cuerpo %s", rec.Code, rec.Body.String())
	}
	if repo.canal.Modo != "webhook" || repo.canal.MetaPhoneNumberID != "111222" ||
		repo.canal.MetaWABAID != "999888" || repo.canal.MetaNumero != "51934707514" {
		t.Fatalf("canal guardado=%+v", repo.canal)
	}
	if elegido != "meta" || selector.activo != "meta" {
		t.Fatalf("elegido=%q activo=%q", elegido, selector.activo)
	}
	token, err := boveda.Abrir(repo.canal.MetaTokenCifrado)
	if err != nil || string(token) != strings.Repeat("a", 24) {
		t.Fatalf("token cifrado no vuelve: %q %v", token, err)
	}
	var cuerpo struct {
		Channel struct {
			Mode          string `json:"mode"`
			VerifyToken   string `json:"verifyToken"`
			AccountHandle string `json:"accountHandle"`
		} `json:"channel"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cuerpo); err != nil {
		t.Fatal(err)
	}
	if cuerpo.Channel.Mode != "webhook" || cuerpo.Channel.AccountHandle != "51934707514" {
		t.Fatalf("respuesta=%+v", cuerpo.Channel)
	}
	if !tokenDeVerificacionValido(cuerpo.Channel.VerifyToken) {
		t.Fatalf("verifyToken=%q", cuerpo.Channel.VerifyToken)
	}
}

func TestConectarMetaNoGuardaSiMetaRechaza(t *testing.T) {
	srv := graphMetaFalso(t, http.StatusBadRequest,
		`{"error":{"message":"Invalid OAuth access token","error_data":{"details":"token expirado"}}}`)
	defer srv.Close()
	clave := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, servicios.TamanioClave))
	boveda, _ := servicios.NuevaBoveda(clave)
	repo := &repoCanalesFalso{}
	c := &ControladorCanales{
		Repo:        repo,
		Boveda:      boveda,
		Transportes: &selectorFalso{activo: "whatsmeow"},
		MetaCliente: srv.Client(),
		MetaEntorno: transportes.ConfigMeta{VersionGraph: "v21.0", URLGraph: srv.URL},
	}
	peticion := httptest.NewRequest(http.MethodPut, "/api/channel-settings/whatsapp/meta",
		strings.NewReader(`{"phoneNumberId":"111222","wabaId":"999888","accessToken":"`+
			strings.Repeat("a", 24)+`","appSecret":"`+strings.Repeat("b", 32)+`"}`))
	rec := httptest.NewRecorder()
	c.ConectarMeta(rec, peticion)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("codigo %d cuerpo %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "token expirado") {
		t.Fatalf("respuesta=%s", rec.Body.String())
	}
	if repo.canal.Modo == "webhook" || len(repo.canal.MetaTokenCifrado) > 0 {
		t.Fatalf("no debio guardar: %+v", repo.canal)
	}
}

func TestDesconectarMetaVuelveAWhatsmeow(t *testing.T) {
	clave := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, servicios.TamanioClave))
	boveda, _ := servicios.NuevaBoveda(clave)
	repo := &repoCanalesFalso{}
	selector := &selectorFalso{activo: "meta"}
	var elegido string
	c := &ControladorCanales{
		Repo:        repo,
		Boveda:      boveda,
		Transportes: selector,
		GuardarTransporte: func(_ context.Context, nombre string) error {
			elegido = nombre
			return nil
		},
	}
	rec := httptest.NewRecorder()
	c.DesconectarMeta(rec, httptest.NewRequest(http.MethodDelete,
		"/api/channel-settings/whatsapp/meta", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("codigo %d cuerpo %s", rec.Code, rec.Body.String())
	}
	if repo.canal.Modo != "linked" || len(repo.canal.MetaTokenCifrado) > 0 {
		t.Fatalf("canal=%+v", repo.canal)
	}
	if selector.activo != "whatsmeow" || elegido != "whatsmeow" {
		t.Fatalf("activo=%q elegido=%q", selector.activo, elegido)
	}
}

func TestTokenDeVerificacionGeneradoEsValido(t *testing.T) {
	token, err := tokenDeVerificacion()
	if err != nil {
		t.Fatal(err)
	}
	if !tokenDeVerificacionValido(token) {
		t.Fatalf("token=%q", token)
	}
	if tokenDeVerificacionValido("corto") || tokenDeVerificacionValido("con espacios y mas de 16") {
		t.Fatal("deberia rechazar tokens invalidos")
	}
}
