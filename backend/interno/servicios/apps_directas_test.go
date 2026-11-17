package servicios_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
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
	api := nuevaAPI(t, `{"updates":{"updatedRange":"Hoja 1!A1:B1","updatedCells":2}}`, 200)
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
