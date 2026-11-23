package servicios_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"ros/backend/interno/servicios"
)

type peticionGmail struct {
	Metodo   string
	Ruta     string
	Consulta string
	Cuerpo   []byte
}

func gmailDeMentira(t *testing.T, responder func(r *http.Request) (int, string)) (*httptest.Server, *[]peticionGmail) {
	t.Helper()
	peticiones := []peticionGmail{}
	servidor := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		crudo, _ := io.ReadAll(r.Body)
		peticiones = append(peticiones, peticionGmail{
			Metodo:   r.Method,
			Ruta:     r.URL.Path,
			Consulta: r.URL.RawQuery,
			Cuerpo:   crudo,
		})
		codigo, cuerpo := responder(r)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(codigo)
		_, _ = w.Write([]byte(cuerpo))
	}))
	t.Cleanup(servidor.Close)
	return servidor, &peticiones
}

func servicioGmail(t *testing.T, servidor *httptest.Server) *servicios.ServicioApps {
	t.Helper()
	s := servicioDePrueba(t, nuevoAlmacen())
	s.HTTP = servidor.Client()
	s.PermitirEndpointPrivado = true
	return s
}

func TestElCatalogoPoneGmailPorApiDeGoogle(t *testing.T) {
	app, hay := servicios.AppPorSlug("gmail")
	if !hay {
		t.Fatal("Gmail no está en el catálogo")
	}
	if app.Transporte != servicios.TransporteDirecto {
		t.Fatalf("Gmail es %q, debía ser una conexión directa por API", app.Transporte)
	}
	if !strings.Contains(app.Endpoint, "gmail.googleapis.com") {
		t.Errorf("el endpoint es %q", app.Endpoint)
	}
	scopes := strings.Join(app.Scopes, " ")
	for _, esperado := range []string{"gmail.modify", "gmail.send"} {
		if !strings.Contains(scopes, esperado) {
			t.Errorf("falta el scope %s en %q", esperado, scopes)
		}
	}
}

func TestListarCorreosPideLosMetadatosDeCadaUno(t *testing.T) {
	servidor, peticiones := gmailDeMentira(t, func(r *http.Request) (int, string) {
		switch {
		case r.URL.Path == "/users/me/messages":
			return 200, `{"messages":[{"id":"m1"},{"id":"m2"}]}`
		case strings.HasSuffix(r.URL.Path, "/m1"):
			return 200, `{"id":"m1","threadId":"t1","internalDate":"1700000000000","payload":{"headers":[` +
				`{"name":"From","value":"Ana <ana@x.com>"},{"name":"Subject","value":"Factura de octubre"}]}}`
		case strings.HasSuffix(r.URL.Path, "/m2"):
			return 200, `{"id":"m2","threadId":"t2","internalDate":"1700003600000","payload":{"headers":[` +
				`{"name":"From","value":"Luis <luis@x.com>"},{"name":"Subject","value":"Hola"}]}}`
		}
		return 404, `{"error":"no"}`
	})
	s := servicioGmail(t, servidor)

	salida, err := s.EjecutarDirecta(context.Background(),
		appDirecta("gmail", servidor.URL), "tk", "listar_correos",
		map[string]any{"consulta": "is:unread", "cuantos": float64(2)})
	if err != nil {
		t.Fatal(err)
	}
	for _, esperado := range []string{"Ana <ana@x.com>", "Factura de octubre", "[id: m1]", "Hola", "[id: m2]"} {
		if !strings.Contains(salida, esperado) {
			t.Errorf("la salida no trae %q:\n%s", esperado, salida)
		}
	}
	if len(*peticiones) != 3 {
		t.Fatalf("hizo %d peticiones, esperaba la búsqueda y dos metadatos", len(*peticiones))
	}
	busqueda, _ := url.ParseQuery((*peticiones)[0].Consulta)
	if busqueda.Get("q") != "is:unread" || busqueda.Get("maxResults") != "2" {
		t.Errorf("la búsqueda va con q=%q maxResults=%q", busqueda.Get("q"), busqueda.Get("maxResults"))
	}
	if !strings.Contains((*peticiones)[1].Consulta, "metadataHeaders=From") {
		t.Errorf("los metadatos no piden las cabeceras: %s", (*peticiones)[1].Consulta)
	}
}

func TestListarCorreosSinResultadosLoDice(t *testing.T) {
	servidor, _ := gmailDeMentira(t, func(r *http.Request) (int, string) {
		return 200, `{}`
	})
	s := servicioGmail(t, servidor)

	salida, err := s.EjecutarDirecta(context.Background(),
		appDirecta("gmail", servidor.URL), "tk", "listar_correos", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(salida, "no hay correos") {
		t.Errorf("la salida es %q", salida)
	}
}

func TestLeerCorreoDecodificaElCuerpo(t *testing.T) {
	cuerpo := base64.RawURLEncoding.EncodeToString([]byte("Hola, esto es el cuerpo."))
	servidor, _ := gmailDeMentira(t, func(r *http.Request) (int, string) {
		return 200, `{"id":"m1","threadId":"t1","internalDate":"1700000000000","snippet":"Hola","payload":{` +
			`"mimeType":"multipart/alternative","headers":[` +
			`{"name":"From","value":"Ana <ana@x.com>"},{"name":"To","value":"yo@x.com"},` +
			`{"name":"Subject","value":"Prueba"}],` +
			`"parts":[{"mimeType":"text/plain","body":{"data":"` + cuerpo + `"}}]}}`
	})
	s := servicioGmail(t, servidor)

	salida, err := s.EjecutarDirecta(context.Background(),
		appDirecta("gmail", servidor.URL), "tk", "leer_correo", map[string]any{"id": "m1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, esperado := range []string{"De: Ana <ana@x.com>", "Asunto: Prueba", "Hola, esto es el cuerpo."} {
		if !strings.Contains(salida, esperado) {
			t.Errorf("la salida no trae %q:\n%s", esperado, salida)
		}
	}
}

func TestEnviarCorreoArmaElMensajeRFC822(t *testing.T) {
	servidor, peticiones := gmailDeMentira(t, func(r *http.Request) (int, string) {
		return 200, `{"id":"enviado1","threadId":"hilo1"}`
	})
	s := servicioGmail(t, servidor)

	salida, err := s.EjecutarDirecta(context.Background(),
		appDirecta("gmail", servidor.URL), "tk", "enviar_correo",
		map[string]any{"para": "ana@x.com", "asunto": "Hola", "cuerpo": "Hola, te escribo para confirmar la reunion de manana.\n\nUn saludo."})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(salida, "enviado a ana@x.com") || !strings.Contains(salida, "enviado1") {
		t.Errorf("la salida es %q", salida)
	}
	if (*peticiones)[0].Metodo != http.MethodPost || (*peticiones)[0].Ruta != "/users/me/messages/send" {
		t.Errorf("la petición es %s %s", (*peticiones)[0].Metodo, (*peticiones)[0].Ruta)
	}
	var sobre map[string]any
	_ = json.Unmarshal((*peticiones)[0].Cuerpo, &sobre)
	raw, _ := sobre["raw"].(string)
	mensaje, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		t.Fatalf("el raw no es base64url: %v", err)
	}
	if !strings.Contains(string(mensaje), "To: ana@x.com") {
		t.Errorf("el mensaje no lleva destinatario:\n%s", mensaje)
	}
	if !strings.Contains(string(mensaje), "Subject: Te escribo para confirmar la reunion de manana") {
		t.Errorf("el mensaje no lleva el asunto sacado del cuerpo:\n%s", mensaje)
	}
}

func TestResponderCorreoMantieneElHilo(t *testing.T) {
	servidor, peticiones := gmailDeMentira(t, func(r *http.Request) (int, string) {
		if r.Method == http.MethodGet {
			return 200, `{"id":"m1","threadId":"hilo-1","payload":{"headers":[` +
				`{"name":"From","value":"Ana <ana@x.com>"},{"name":"Subject","value":"Factura"},` +
				`{"name":"Message-ID","value":"<abc@mail>"},{"name":"References","value":"<prev@mail>"}]}}`
		}
		return 200, `{"id":"enviado2","threadId":"hilo-1"}`
	})
	s := servicioGmail(t, servidor)

	_, err := s.EjecutarDirecta(context.Background(),
		appDirecta("gmail", servidor.URL), "tk", "responder_correo",
		map[string]any{"id": "m1", "cuerpo": "Gracias"})
	if err != nil {
		t.Fatal(err)
	}
	if len(*peticiones) != 2 {
		t.Fatalf("hizo %d peticiones, esperaba leer el original y enviar", len(*peticiones))
	}
	var sobre map[string]any
	_ = json.Unmarshal((*peticiones)[1].Cuerpo, &sobre)
	if sobre["threadId"] != "hilo-1" {
		t.Errorf("el envío no lleva el hilo: %v", sobre["threadId"])
	}
	raw, _ := base64.RawURLEncoding.DecodeString(sobre["raw"].(string))
	for _, esperado := range []string{"Subject: Re: Factura", "In-Reply-To: <abc@mail>", "References: <prev@mail> <abc@mail>"} {
		if !strings.Contains(string(raw), esperado) {
			t.Errorf("el mensaje no lleva %q:\n%s", esperado, raw)
		}
	}
}

func TestMarcarCorreoArchiva(t *testing.T) {
	servidor, peticiones := gmailDeMentira(t, func(r *http.Request) (int, string) {
		return 200, `{"id":"m1"}`
	})
	s := servicioGmail(t, servidor)

	salida, err := s.EjecutarDirecta(context.Background(),
		appDirecta("gmail", servidor.URL), "tk", "marcar_correo",
		map[string]any{"id": "m1", "accion": "archivar"})
	if err != nil {
		t.Fatal(err)
	}
	if salida != "correo archivado" {
		t.Errorf("la salida es %q", salida)
	}
	if !strings.Contains(string((*peticiones)[0].Cuerpo), "INBOX") || (*peticiones)[0].Ruta != "/users/me/messages/m1/modify" {
		t.Errorf("la petición no archiva: %s %s", (*peticiones)[0].Ruta, (*peticiones)[0].Cuerpo)
	}
}

func TestMarcarCorreoRechazaUnaAccionDesconocida(t *testing.T) {
	s := servicioDePrueba(t, nuevoAlmacen())
	app, _ := servicios.AppPorSlug("gmail")
	_, err := s.EjecutarDirecta(context.Background(), app, "tk", "marcar_correo",
		map[string]any{"id": "m1", "accion": "borrar"})
	if err == nil || !strings.Contains(err.Error(), "accion") {
		t.Fatalf("el error es %v", err)
	}
}
