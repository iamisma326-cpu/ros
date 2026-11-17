package servicios_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"ros/backend/interno/servicios"
)

// apiDeMentira monta una api rest que apunta lo que le llega.
type apiDeMentira struct {
	servidor *httptest.Server
	metodos  []string
	rutas    []string
	cuerpos  []map[string]any
	tokens   []string
}

func nuevaAPI(t *testing.T, respuesta string, codigo int) *apiDeMentira {
	t.Helper()
	api := &apiDeMentira{}
	api.servidor = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cuerpo, _ := io.ReadAll(r.Body)
		var decodificado map[string]any
		_ = json.Unmarshal(cuerpo, &decodificado)
		api.metodos = append(api.metodos, r.Method)
		api.rutas = append(api.rutas, r.URL.Path+"?"+r.URL.RawQuery)
		api.cuerpos = append(api.cuerpos, decodificado)
		api.tokens = append(api.tokens, r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(codigo)
		_, _ = w.Write([]byte(respuesta))
	}))
	t.Cleanup(api.servidor.Close)
	return api
}

// servicioConAPI arma el servicio apuntando a la api de mentira.
func servicioConAPI(t *testing.T, api *apiDeMentira) *servicios.ServicioApps {
	t.Helper()
	almacen := nuevoAlmacen()
	s := servicioDePrueba(t, almacen)
	s.HTTP = api.servidor.Client()
	s.PermitirEndpointPrivado = true
	return s
}

func appDirecta(slug, base string) servicios.App {
	app, _ := servicios.AppPorSlug(slug)
	app.Endpoint = base
	return app
}

// TestLeerRangoPideLasCeldasYLasDevuelveEnFilas.
func TestLeerRangoPideLasCeldasYLasDevuelveEnFilas(t *testing.T) {
	api := nuevaAPI(t, `{"range":"Hoja 1!A1:B2","values":[["a","b"],["1","2"]]}`, 200)
	s := servicioConAPI(t, api)

	salida, err := s.EjecutarDirecta(context.Background(),
		appDirecta("googlesheets", api.servidor.URL+"/v4"), "tk-secreto", "leer_rango",
		map[string]any{"id": "abc123", "rango": "Hoja 1!A1:B2"})
	if err != nil {
		t.Fatal(err)
	}
	if salida != "a\tb\n1\t2" {
		t.Errorf("la salida es %q", salida)
	}
	if api.metodos[0] != http.MethodGet {
		t.Errorf("el metodo es %s", api.metodos[0])
	}
	if api.rutas[0] != "/v4/spreadsheets/abc123/values/Hoja 1!A1:B2?" {
		t.Errorf("la ruta es %q", api.rutas[0])
	}
	// el token va en la cabecera, nunca en la url
	if api.tokens[0] != "Bearer tk-secreto" {
		t.Errorf("la cabecera de autorizacion es %q", api.tokens[0])
	}
	if strings.Contains(api.rutas[0], "tk-secreto") {
		t.Errorf("el token se colo en la url: %s", api.rutas[0])
	}
}

// TestLeerRangoAceptaLaURLEntrada.
func TestLeerRangoAceptaLaURLEntrada(t *testing.T) {
	api := nuevaAPI(t, `{"values":[["x"]]}`, 200)
	s := servicioConAPI(t, api)

	_, err := s.EjecutarDirecta(context.Background(),
		appDirecta("googlesheets", api.servidor.URL+"/v4"), "tk", "leer_rango",
		map[string]any{"id": "https://docs.google.com/spreadsheets/d/ID-LARGO/edit#gid=0", "rango": "A1"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(api.rutas[0], "/spreadsheets/ID-LARGO/") {
		t.Errorf("no supe sacar el id de la url: %s", api.rutas[0])
	}
}

// TestEscribirRangoMandaLasFilasAnidadas: el modelo manda una sola fila plana y
// sheets espera una lista de filas.
func TestEscribirRangoMandaLasFilasAnidadas(t *testing.T) {
	// values.update contesta plano: asi lo hace google de verdad
	api := nuevaAPI(t, `{"spreadsheetId":"abc","updatedRange":"Hoja 1!A1:B1","updatedCells":2}`, 200)
	s := servicioConAPI(t, api)

	salida, err := s.EjecutarDirecta(context.Background(),
		appDirecta("googlesheets", api.servidor.URL+"/v4"), "tk", "escribir_rango",
		map[string]any{"id": "abc", "rango": "Hoja 1!A1", "valores": []any{"uno", "dos"}})
	if err != nil {
		t.Fatal(err)
	}
	if api.metodos[0] != http.MethodPut {
		t.Errorf("el metodo es %s", api.metodos[0])
	}
	if !strings.Contains(api.rutas[0], "valueInputOption=USER_ENTERED") {
		t.Errorf("la ruta no pide user_entered: %s", api.rutas[0])
	}
	filas, ok := api.cuerpos[0]["values"].([]any)
	if !ok || len(filas) != 1 {
		t.Fatalf("el cuerpo no lleva una fila: %v", api.cuerpos[0])
	}
	if celdas, ok := filas[0].([]any); !ok || len(celdas) != 2 {
		t.Errorf("la fila no lleva dos celdas: %v", filas[0])
	}
	if !strings.Contains(salida, "2 celdas") {
		t.Errorf("el resumen es %q", salida)
	}
}

// TestAnadirFilasUsaElVerboDeAppend.
func TestAnadirFilasUsaElVerboDeAppend(t *testing.T) {
	api := nuevaAPI(t, `{"updates":{"updatedRange":"Hoja 1!A5","updatedCells":1}}`, 200)
	s := servicioConAPI(t, api)

	_, err := s.EjecutarDirecta(context.Background(),
		appDirecta("googlesheets", api.servidor.URL+"/v4"), "tk", "anadir_filas",
		map[string]any{"id": "abc", "rango": "Hoja 1!A1", "valores": []any{[]any{"nuevo"}}})
	if err != nil {
		t.Fatal(err)
	}
	if api.metodos[0] != http.MethodPost || !strings.Contains(api.rutas[0], ":append") {
		t.Errorf("esperaba POST ...:append, fue %s %s", api.metodos[0], api.rutas[0])
	}
}

// TestLeerDocumentoSacaElTexto.
func TestLeerDocumentoSacaElTexto(t *testing.T) {
	api := nuevaAPI(t, `{"title":"Acta","body":{"content":[
		{"paragraph":{"elements":[{"textRun":{"content":"primera linea\n"}}]}},
		{"paragraph":{"elements":[{"textRun":{"content":"segunda linea\n"}}]}}
	]}}`, 200)
	s := servicioConAPI(t, api)

	salida, err := s.EjecutarDirecta(context.Background(),
		appDirecta("googledocs", api.servidor.URL+"/v1"), "tk", "leer_documento",
		map[string]any{"id": "doc-1"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(salida, "Acta") ||
		!strings.Contains(salida, "primera linea") ||
		!strings.Contains(salida, "segunda linea") {
		t.Errorf("la salida es %q", salida)
	}
}

// TestTareasSeListanYSeCrean.
func TestTareasSeListanYSeCrean(t *testing.T) {
	api := nuevaAPI(t, `{"items":[{"title":"pagar la luz","status":"needsAction","due":"2026-12-01T00:00:00.000Z"}]}`, 200)
	s := servicioConAPI(t, api)
	app := appDirecta("googletasks", api.servidor.URL+"/tasks/v1")

	salida, err := s.EjecutarDirecta(context.Background(), app, "tk", "listar_tareas", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(salida, "pagar la luz") {
		t.Errorf("la salida es %q", salida)
	}

	_, err = s.EjecutarDirecta(context.Background(), app, "tk", "crear_tarea",
		map[string]any{"titulo": "llamar al banco", "vence": "2026-12-05"})
	if err != nil {
		t.Fatal(err)
	}
	if api.cuerpos[1]["title"] != "llamar al banco" {
		t.Errorf("el cuerpo es %v", api.cuerpos[1])
	}
	if api.cuerpos[1]["due"] != "2026-12-05T00:00:00.000Z" {
		t.Errorf("la fecha es %v", api.cuerpos[1]["due"])
	}
}

// TestElCalendarioListaYCreaEventos: listar pide el calendario principal y
// crear manda inicio/fin como google los quiere (date para todo el dia,
// dateTime para una hora concreta).
func TestElCalendarioListaYCreaEventos(t *testing.T) {
	api := nuevaAPI(t, `{"items":[{"id":"ev1","summary":"Dentista","start":{"dateTime":"2026-12-03T15:00:00-05:00"},"location":"Clínica"}]}`, 200)
	s := servicioConAPI(t, api)
	app := appDirecta("googlecalendar", api.servidor.URL+"/calendar/v3")

	salida, err := s.EjecutarDirecta(context.Background(), app, "tk", "listar_eventos",
		map[string]any{"desde": "2026-12-01T00:00:00Z", "cuantos": float64(5)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(salida, "Dentista") || !strings.Contains(salida, "Clínica") {
		t.Errorf("la salida es %q", salida)
	}
	// el id viaja en el resumen: borrar_evento lo necesita y no hay otro sitio
	if !strings.Contains(salida, "[id: ev1]") {
		t.Errorf("la salida no trae el id: %q", salida)
	}
	if !strings.Contains(api.rutas[0], "timeMin=2026-12-01T00%3A00%3A00Z") {
		t.Errorf("la ruta es %q", api.rutas[0])
	}
	if !strings.Contains(api.rutas[0], "maxResults=5") {
		t.Errorf("no respeto el tope: %q", api.rutas[0])
	}

	_, err = s.EjecutarDirecta(context.Background(), app, "tk", "crear_evento",
		map[string]any{"titulo": "Cena", "inicio": "2026-12-24T20:00:00-05:00"})
	if err != nil {
		t.Fatal(err)
	}
	inicio := api.cuerpos[1]["start"].(map[string]any)
	if inicio["dateTime"] != "2026-12-24T20:00:00-05:00" {
		t.Errorf("el inicio es %v", inicio)
	}
	// sin fin, una hora despues: un evento de duracion cero no se ve en la agenda
	fin := api.cuerpos[1]["end"].(map[string]any)
	if fin["dateTime"] != "2026-12-24T21:00:00-05:00" {
		t.Errorf("el fin por defecto es %v", fin)
	}

	// solo fecha -> todo el dia, y el fin es el dia siguiente (fin exclusivo)
	_, err = s.EjecutarDirecta(context.Background(), app, "tk", "crear_evento",
		map[string]any{"titulo": "Vacaciones", "inicio": "2026-12-31"})
	if err != nil {
		t.Fatal(err)
	}
	if api.cuerpos[2]["start"].(map[string]any)["date"] != "2026-12-31" {
		t.Errorf("el dia es %v", api.cuerpos[2]["start"])
	}
	if api.cuerpos[2]["end"].(map[string]any)["date"] != "2027-01-01" {
		t.Errorf("el fin de un dia entero es %v", api.cuerpos[2]["end"])
	}
}

// TestDriveListaBuscaYCreaCarpetas: el scope es drive.file, asi que la busqueda
// tiene que decir `trashed=false` y escapar la comilla del nombre.
func TestDriveListaBuscaYCreaCarpetas(t *testing.T) {
	api := nuevaAPI(t, `{"files":[{"id":"f1","name":"notas.md","mimeType":"text/markdown","modifiedTime":"2026-11-02T10:00:00Z"}]}`, 200)
	s := servicioConAPI(t, api)
	app := appDirecta("googledrive", api.servidor.URL+"/drive/v3")

	salida, err := s.EjecutarDirecta(context.Background(), app, "tk", "listar_archivos", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(salida, "notas.md") || !strings.Contains(salida, "2026-11-02") {
		t.Errorf("la salida es %q", salida)
	}
	if !strings.Contains(api.rutas[0], "orderBy=modifiedTime+desc") {
		t.Errorf("la ruta es %q", api.rutas[0])
	}

	_, err = s.EjecutarDirecta(context.Background(), app, "tk", "buscar_archivos",
		map[string]any{"nombre": "o'brien"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(api.rutas[1], "name+contains+%27o%5C%27brien%27") {
		t.Errorf("no escapo la comilla: %q", api.rutas[1])
	}

	_, err = s.EjecutarDirecta(context.Background(), app, "tk", "crear_carpeta",
		map[string]any{"nombre": "Facturas 2026"})
	if err != nil {
		t.Fatal(err)
	}
	if api.cuerpos[2]["mimeType"] != "application/vnd.google-apps.folder" {
		t.Errorf("el cuerpo es %v", api.cuerpos[2])
	}
}

// TestLaAccionInventadaSeRechaza.
func TestLaAccionInventadaSeRechaza(t *testing.T) {
	api := nuevaAPI(t, `{}`, 200)
	s := servicioConAPI(t, api)

	if _, err := s.EjecutarDirecta(context.Background(),
		appDirecta("googlesheets", api.servidor.URL+"/v4"), "tk", "borrar_todo", nil); err == nil {
		t.Fatal("acepto una accion que no existe")
	}
	if len(api.metodos) != 0 {
		t.Errorf("llamo a la api sin permiso: %v", api.metodos)
	}
}

// TestElErrorDeLaAPILlegaConSuMotivo: sin el cuerpo del error, "403" no dice
// que falta ni que api habilitar.
func TestElErrorDeLaAPILlegaConSuMotivo(t *testing.T) {
	api := nuevaAPI(t, `{"error":{"message":"Google Sheets API has not been used in project 421024065591"}}`, 403)
	s := servicioConAPI(t, api)

	_, err := s.EjecutarDirecta(context.Background(),
		appDirecta("googlesheets", api.servidor.URL+"/v4"), "tk", "leer_rango",
		map[string]any{"id": "abc", "rango": "A1"})
	if err == nil {
		t.Fatal("un 403 no dio error")
	}
	if !strings.Contains(err.Error(), "403") || !strings.Contains(err.Error(), "has not been used") {
		t.Errorf("el error no explica nada: %s", err)
	}
}

// TestLlamarAppMandaUnaAppDirectaALaAPI comprueba el camino completo: el agente
// pide accion por `app_tool` y la conexion directa acaba en una peticion rest,
// sin pasar por el cliente mcp.
func TestLlamarAppMandaUnaAppDirectaALaAPI(t *testing.T) {
	api := nuevaAPI(t, `{"values":[["hola"]]}`, 200)

	original := servicios.Catalogo
	app, _ := servicios.AppPorSlug("googlesheets")
	app.Endpoint = api.servidor.URL + "/v4"
	servicios.Catalogo = append([]servicios.App{app}, original...)
	t.Cleanup(func() { servicios.Catalogo = original })

	almacen := nuevoAlmacen()
	a, s := adaptadorDePrueba(t, almacen)
	s.HTTP = api.servidor.Client()
	_ = s
	conectarDeja(t, almacen, s, "googlesheets",
		servicios.Tokens{AccessToken: "tk", ExpiraEn: time.Now().Add(time.Hour)})

	salida, err := a.LlamarApp(context.Background(), "dueno", "googlesheets", "leer_rango",
		map[string]any{"id": "abc", "rango": "A1"})
	if err != nil {
		t.Fatal(err)
	}
	if salida != "hola" {
		t.Errorf("la salida es %q", salida)
	}
	if api.tokens[0] != "Bearer tk" {
		t.Errorf("la cabecera es %q", api.tokens[0])
	}
}

// TestLaAccionDeUnaAppDirectaQueNoTocaEsaApp: pedirle a docs una accion de
// sheets no puede acabar en la api equivocada.
func TestLaAccionDeUnaAppDirectaQueNoTocaEsaApp(t *testing.T) {
	api := nuevaAPI(t, `{}`, 200)

	original := servicios.Catalogo
	app, _ := servicios.AppPorSlug("googledocs")
	app.Endpoint = api.servidor.URL + "/v1"
	servicios.Catalogo = append([]servicios.App{app}, original...)
	t.Cleanup(func() { servicios.Catalogo = original })

	almacen := nuevoAlmacen()
	a, s := adaptadorDePrueba(t, almacen)
	s.HTTP = api.servidor.Client()
	conectarDeja(t, almacen, s, "googledocs",
		servicios.Tokens{AccessToken: "tk", ExpiraEn: time.Now().Add(time.Hour)})

	if _, err := a.LlamarApp(context.Background(), "dueno", "googledocs", "leer_rango",
		map[string]any{"id": "x", "rango": "A1"}); err == nil {
		t.Fatal("docs acepto una accion de sheets")
	}
	if len(api.metodos) != 0 {
		t.Errorf("llamo a la api con una accion ajena: %v", api.metodos)
	}
}

// apiQueCambia responde distinto segun el metodo y la ruta, y apunta lo que
// llega. hace falta para las acciones de varios pasos: crear y luego escribir.
type llamada struct {
	metodo string
	ruta   string
	cuerpo map[string]any
}

type apiQueCambia struct {
	servidor *httptest.Server
	llamadas []llamada
	// responder decide que contesta cada llamada; si devuelve codigo 0 se usa 200
	responder func(l llamada, numero int) (int, string)
}

func nuevaAPIQueCambia(t *testing.T, responder func(l llamada, numero int) (int, string)) *apiQueCambia {
	t.Helper()
	api := &apiQueCambia{responder: responder}
	api.servidor = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cuerpo, _ := io.ReadAll(r.Body)
		var decodificado map[string]any
		_ = json.Unmarshal(cuerpo, &decodificado)
		l := llamada{metodo: r.Method, ruta: r.URL.RequestURI(), cuerpo: decodificado}
		api.llamadas = append(api.llamadas, l)
		codigo, respuesta := api.responder(l, len(api.llamadas))
		if codigo == 0 {
			codigo = 200
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(codigo)
		_, _ = w.Write([]byte(respuesta))
	}))
	t.Cleanup(api.servidor.Close)
	return api
}

func servicioConAPIQueCambia(t *testing.T, api *apiQueCambia) *servicios.ServicioApps {
	t.Helper()
	s := servicioDePrueba(t, nuevoAlmacen())
	s.HTTP = api.servidor.Client()
	s.PermitirEndpointPrivado = true
	return s
}

// TestCrearHojaLaLlenaEnLaMismaAccion es el fallo del turno 103: la hoja se
// creaba, el modelo contestaba el enlace y los cinco pokemon no estaban. ahora
// crear y escribir es una sola acción, así el turno no puede entregar un enlace
// a una hoja vacía.
func TestCrearHojaLaLlenaEnLaMismaAccion(t *testing.T) {
	api := nuevaAPIQueCambia(t, func(l llamada, _ int) (int, string) {
		if l.metodo == http.MethodPost {
			return 200, `{"spreadsheetId":"hoja-1","spreadsheetUrl":"https://docs.google.com/spreadsheets/d/hoja-1/edit"}`
		}
		return 200, `{"updates":{"updatedRange":"Hoja 1!A1:B6","updatedCells":12}}`
	})
	s := servicioConAPIQueCambia(t, api)

	salida, err := s.EjecutarDirecta(context.Background(),
		appDirecta("googlesheets", api.servidor.URL+"/v4"), "tk", "crear_hoja",
		map[string]any{"titulo": "Pokemon", "valores": []any{
			[]any{"Nombre", "Tipo"},
			[]any{"Pikachu", "Eléctrico"},
		}})
	if err != nil {
		t.Fatal(err)
	}

	if len(api.llamadas) != 2 {
		t.Fatalf("esperaba crear y escribir, hubo %d llamadas: %v", len(api.llamadas), api.llamadas)
	}
	if api.llamadas[0].metodo != http.MethodPost {
		t.Errorf("el primer paso es %s", api.llamadas[0].metodo)
	}
	// la pestaña la pone la acción: así el nombre que se le cuenta al modelo es
	// el de verdad y no puede fallar escribiendo en «Sheet1»
	pestanas, _ := api.llamadas[0].cuerpo["sheets"].([]any)
	if len(pestanas) != 1 {
		t.Fatalf("el cuerpo no crea la pestaña: %v", api.llamadas[0].cuerpo)
	}
	nombre := pestanas[0].(map[string]any)["properties"].(map[string]any)["title"]
	if nombre != "Hoja 1" {
		t.Errorf("la pestaña es %v", nombre)
	}

	if api.llamadas[1].metodo != http.MethodPut {
		t.Errorf("el segundo paso es %s", api.llamadas[1].metodo)
	}
	if !strings.Contains(api.llamadas[1].ruta, "/spreadsheets/hoja-1/values/") {
		t.Errorf("escribe en otra hoja? %s", api.llamadas[1].ruta)
	}
	if !strings.Contains(api.llamadas[1].ruta, "valueInputOption=USER_ENTERED") {
		t.Errorf("la escritura no pide user_entered: %s", api.llamadas[1].ruta)
	}
	filas, _ := api.llamadas[1].cuerpo["values"].([]any)
	if len(filas) != 2 {
		t.Errorf("las filas escritas son %v", api.llamadas[1].cuerpo["values"])
	}

	if !strings.Contains(salida, "https://docs.google.com/spreadsheets/d/hoja-1/edit") {
		t.Errorf("la salida no trae el enlace: %q", salida)
	}
	if !strings.Contains(salida, "12 celdas") {
		t.Errorf("la salida no dice que se escribió: %q", salida)
	}
}

// TestCrearHojaSinValoresNoEscribe: una hoja vacía solo se crea vacía cuando
// no se pidieron datos.
func TestCrearHojaSinValoresNoEscribe(t *testing.T) {
	api := nuevaAPIQueCambia(t, func(llamada, int) (int, string) {
		return 200, `{"spreadsheetId":"hoja-2","spreadsheetUrl":"https://docs.google.com/spreadsheets/d/hoja-2/edit"}`
	})
	s := servicioConAPIQueCambia(t, api)

	_, err := s.EjecutarDirecta(context.Background(),
		appDirecta("googlesheets", api.servidor.URL+"/v4"), "tk", "crear_hoja",
		map[string]any{"titulo": "Notas"})
	if err != nil {
		t.Fatal(err)
	}
	if len(api.llamadas) != 1 {
		t.Errorf("escribió sin datos: %v", api.llamadas)
	}
}

// TestCrearHojaCuentaSiSeCreoPeroNoSePudoEscribir: perder el enlace de una hoja
// que ya existe obliga al dueño a buscarla a mano.
func TestCrearHojaCuentaSiSeCreoPeroNoSePudoEscribir(t *testing.T) {
	api := nuevaAPIQueCambia(t, func(l llamada, _ int) (int, string) {
		if l.metodo == http.MethodPost {
			return 200, `{"spreadsheetId":"hoja-3","spreadsheetUrl":"https://docs.google.com/spreadsheets/d/hoja-3/edit"}`
		}
		return 500, `{"error":{"message":"backend error"}}`
	})
	s := servicioConAPIQueCambia(t, api)

	salida, err := s.EjecutarDirecta(context.Background(),
		appDirecta("googlesheets", api.servidor.URL+"/v4"), "tk", "crear_hoja",
		map[string]any{"titulo": "Pokemon", "valores": []any{[]any{"Pikachu"}}})
	if err != nil {
		t.Fatalf("perdió la hoja que ya había creado: %v", err)
	}
	if !strings.Contains(salida, "hoja-3") {
		t.Errorf("la salida no trae el enlace: %q", salida)
	}
	if !strings.Contains(salida, "no pude escribir los datos") {
		t.Errorf("no dice que quedó vacía: %q", salida)
	}
}

// TestEscribirRangoCorrigeLaPestanaInventada: el modelo pone «Sheet1» porque no
// sabe el idioma de la cuenta, y google contesta «Unable to parse range». antes
// eso costaba una vuelta entera del turno en listar_hojas.
func TestEscribirRangoCorrigeLaPestanaInventada(t *testing.T) {
	api := nuevaAPIQueCambia(t, func(l llamada, numero int) (int, string) {
		if l.metodo == http.MethodGet {
			return 200, `{"sheets":[{"properties":{"title":"Hoja 1"}}]}`
		}
		if numero == 1 {
			return 400, `{"error":{"code":400,"message":"Unable to parse range: Sheet1!A1:E6"}}`
		}
		return 200, `{"updates":{"updatedRange":"Hoja 1!A1:E6","updatedCells":30}}`
	})
	s := servicioConAPIQueCambia(t, api)

	salida, err := s.EjecutarDirecta(context.Background(),
		appDirecta("googlesheets", api.servidor.URL+"/v4"), "tk", "escribir_rango",
		map[string]any{"id": "abc", "rango": "Sheet1!A1", "valores": []any{[]any{"Pikachu"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(api.llamadas) != 3 {
		t.Fatalf("esperaba fallo, consulta y reintento; hubo %v", api.llamadas)
	}
	// el reintento va a la pestaña de verdad (la ruta la escapa el cliente, así
	// que se compara sobre la versión decodificada)
	real, _ := url.PathUnescape(api.llamadas[2].ruta)
	if !strings.Contains(real, "Hoja 1!A1") {
		t.Errorf("el reintento no usa la pestaña real: %s", real)
	}
	if !strings.Contains(salida, "30 celdas") {
		t.Errorf("la salida es %q", salida)
	}
}

// TestEscribirRangoNoReintentaSiElRangoEstaBien: un 500 no es un nombre mal
// puesto, y reintentarlo sería escribir dos veces.
func TestEscribirRangoNoReintentaSiElRangoEstaBien(t *testing.T) {
	api := nuevaAPIQueCambia(t, func(llamada, int) (int, string) {
		return 500, `{"error":{"message":"backend error"}}`
	})
	s := servicioConAPIQueCambia(t, api)

	_, err := s.EjecutarDirecta(context.Background(),
		appDirecta("googlesheets", api.servidor.URL+"/v4"), "tk", "escribir_rango",
		map[string]any{"id": "abc", "rango": "Hoja 1!A1", "valores": []any{[]any{"x"}}})
	if err == nil {
		t.Fatal("un 500 tiene que fallar")
	}
	if len(api.llamadas) != 1 {
		t.Errorf("reintentó sin motivo: %v", api.llamadas)
	}
}

// TestElResumenDeEscrituraEntiendeLasDosFormas: values.update contesta plano y
// values.append lo anida en `updates`. leer solo una dejaba el resumen en
// «escrito», sin confirmar que los datos llegaron.
func TestElResumenDeEscrituraEntiendeLasDosFormas(t *testing.T) {
	casos := map[string]string{
		`{"updatedRange":"Hoja 1!A1:C6","updatedCells":18}`:            "escritas 18 celdas en Hoja 1!A1:C6",
		`{"updates":{"updatedRange":"Hoja 1!A7:C7","updatedCells":3}}`: "escritas 3 celdas en Hoja 1!A7:C7",
		`{"error":{"message":"algo"}}`:                                 "escrito",
	}
	for cuerpo, esperado := range casos {
		api := nuevaAPI(t, cuerpo, 200)
		s := servicioConAPI(t, api)
		salida, err := s.EjecutarDirecta(context.Background(),
			appDirecta("googlesheets", api.servidor.URL+"/v4"), "tk", "escribir_rango",
			map[string]any{"id": "abc", "rango": "Hoja 1!A1", "valores": []any{[]any{"x"}}})
		if err != nil {
			t.Fatal(err)
		}
		if salida != esperado {
			t.Errorf("con %s la salida es %q, queria %q", cuerpo, salida, esperado)
		}
	}
}
