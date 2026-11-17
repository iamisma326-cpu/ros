package servicios_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// almacenDeModelos es la base de datos de mentira: guarda lo justo para probar
// el cifrado, la seleccion y la idempotencia.
type almacenDeModelos struct {
	mu          sync.Mutex
	conexiones  map[string]modelos.ConexionDeModelo
	seleccion   *modelos.SeleccionDeModelo
	boveda      map[string][]byte
	borrados    []string
	ultimoError string
}

func nuevoAlmacenDeModelos() *almacenDeModelos {
	return &almacenDeModelos{
		conexiones: map[string]modelos.ConexionDeModelo{},
		boveda:     map[string][]byte{},
	}
}

func (a *almacenDeModelos) ConexionesDeModelo(_ context.Context, _ string) ([]modelos.ConexionDeModelo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]modelos.ConexionDeModelo, 0, len(a.conexiones))
	for _, c := range a.conexiones {
		out = append(out, c)
	}
	return out, nil
}

func (a *almacenDeModelos) ConexionDeModeloPorID(_ context.Context, _, id string) (modelos.ConexionDeModelo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.conexiones[id]
	if !ok {
		return modelos.ConexionDeModelo{}, repositorios.ErrSinModelo
	}
	return c, nil
}

func (a *almacenDeModelos) GuardarConexionDeModelo(_ context.Context, c modelos.ConexionDeModelo) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for id, existente := range a.conexiones {
		if existente.Provider == c.Provider && existente.BaseURL == c.BaseURL {
			c.ID = id
			a.conexiones[id] = c
			return id, nil
		}
	}
	c.ID = uuid.NewString()
	a.conexiones[c.ID] = c
	return c.ID, nil
}

func (a *almacenDeModelos) ActualizarModelosDeConexion(_ context.Context, _, id string, catalogo []byte) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.conexiones[id]
	if !ok {
		return repositorios.ErrSinModelo
	}
	c.Modelos = catalogo
	a.conexiones[id] = c
	return nil
}

func (a *almacenDeModelos) MarcarErrorDeModelo(_ context.Context, id, motivo string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ultimoError = motivo
	c := a.conexiones[id]
	c.UltimoError = motivo
	a.conexiones[id] = c
	return nil
}

func (a *almacenDeModelos) RevocarConexionDeModelo(_ context.Context, _, id string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.conexiones[id]
	if !ok {
		return "", repositorios.ErrSinModelo
	}
	delete(a.conexiones, id)
	a.borrados = append(a.borrados, c.BovedaID)
	return c.BovedaID, nil
}

func (a *almacenDeModelos) SeleccionDeModelo(_ context.Context, _ string) (modelos.SeleccionDeModelo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.seleccion == nil {
		return modelos.SeleccionDeModelo{}, repositorios.ErrSinModelo
	}
	return *a.seleccion, nil
}

func (a *almacenDeModelos) GuardarSeleccionDeModelo(_ context.Context, _ string, s modelos.SeleccionDeModelo) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	copia := s
	a.seleccion = &copia
	return nil
}

func (a *almacenDeModelos) BorrarSeleccionDeModelo(_ context.Context, _ string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.seleccion = nil
	return nil
}

func (a *almacenDeModelos) GuardarEnBoveda(_ context.Context, _, _ string, blob []byte) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	id := uuid.NewString()
	a.boveda[id] = blob
	return id, nil
}

func (a *almacenDeModelos) LeerBoveda(_ context.Context, id string) ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	blob, ok := a.boveda[id]
	if !ok {
		return nil, errors.New("no esta")
	}
	return blob, nil
}

func (a *almacenDeModelos) BorrarBoveda(_ context.Context, id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.boveda, id)
	return nil
}

// proveedorDeMentira responde a GET /models con el catalogo que se le diga.
func proveedorDeMentira(t *testing.T, codigo int, cuerpo string) *httptest.Server {
	t.Helper()
	servidor := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(codigo)
		_, _ = w.Write([]byte(cuerpo))
	}))
	t.Cleanup(servidor.Close)
	return servidor
}

func servicioDeModelos(t *testing.T, almacen *almacenDeModelos, servidor *httptest.Server) *servicios.ServicioModelos {
	t.Helper()
	boveda, err := servicios.NuevaBoveda(base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")))
	if err != nil {
		t.Fatal(err)
	}
	s := &servicios.ServicioModelos{
		Repo:      almacen,
		Boveda:    boveda,
		OwnerID:   "dueno",
		MaxTokens: 2048,
	}
	if servidor != nil {
		s.HTTP = servidor.Client()
	}
	return s
}

// el catalogo de mentira trae un modelo de embeddings primero a proposito: es
// lo que pasa de verdad y lo que no puede acabar elegido para conversar.
const catalogoDeEjemplo = `{"data":[
	{"id":"openai/text-embedding-3-small","name":"Embedding","context_length":8191},
	{"id":"openai/gpt-4o-mini","name":"GPT-4o mini","context_length":128000,
	 "pricing":{"prompt":"0.00000015","completion":"0.0000006"}},
	{"id":"meta/llama","name":"Llama","context_length":32000}
]}`

// TestConectarGuardaLaClaveCifrada es el punto del asunto: la clave tiene que
// servir para hablar con el proveedor y no puede quedar legible en ningun lado.
func TestConectarGuardaLaClaveCifrada(t *testing.T) {
	almacen := nuevoAlmacenDeModelos()
	servidor := proveedorDeMentira(t, 200, catalogoDeEjemplo)
	s := servicioDeModelos(t, almacen, servidor)

	// el proveedor de mentira sustituye la url real: se usa compatible
	err := s.Conectar(context.Background(), servicios.PeticionDeClave{
		Provider: servicios.ProveedorCompatible,
		Key:      "sk-or-clave-secreta-1234",
		URL:      servidor.URL,
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(almacen.conexiones) != 1 {
		t.Fatalf("guardo %d conexiones", len(almacen.conexiones))
	}
	var guardada modelos.ConexionDeModelo
	for _, c := range almacen.conexiones {
		guardada = c
	}
	if guardada.ClaveFinal != "1234" {
		t.Errorf("la pista de la clave es %q", guardada.ClaveFinal)
	}
	if strings.Contains(string(guardada.Modelos), "secreta") {
		t.Error("la clave acabo dentro del catalogo")
	}
	for id, blob := range almacen.boveda {
		if strings.Contains(string(blob), "secreta") {
			t.Errorf("el blob %s tiene la clave en claro", id)
		}
	}
	// y se puede volver a leer descifrada
	clave, err := s.Config(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if clave.Clave != "sk-or-clave-secreta-1234" {
		t.Errorf("la clave descifrada es %q", clave.Clave)
	}
	if clave.Modelo != "openai/gpt-4o-mini" {
		t.Errorf("eligio el modelo %q", clave.Modelo)
	}
	if clave.BaseURL != servidor.URL {
		t.Errorf("la url es %q", clave.BaseURL)
	}
}

// TestUnaClaveRechazadaNoSeGuarda: validar antes de escribir es la diferencia
// entre un error hoy y una conexion rota manana.
func TestUnaClaveRechazadaNoSeGuarda(t *testing.T) {
	almacen := nuevoAlmacenDeModelos()
	servidor := proveedorDeMentira(t, 401, `{"error":{"message":"no autorizado"}}`)
	s := servicioDeModelos(t, almacen, servidor)

	err := s.Conectar(context.Background(), servicios.PeticionDeClave{
		Provider: servicios.ProveedorCompatible,
		Key:      "sk-mala",
		URL:      servidor.URL,
	})
	if err == nil {
		t.Fatal("acepto una clave que el proveedor rechaza")
	}
	if !strings.Contains(err.Error(), "rechazó esa clave") {
		t.Errorf("el error no lo explica: %s", err)
	}
	if len(almacen.conexiones) != 0 {
		t.Errorf("guardo %d conexiones con una clave mala", len(almacen.conexiones))
	}
	if len(almacen.boveda) != 0 {
		t.Errorf("guardo %d blobs con una clave mala", len(almacen.boveda))
	}
}

// TestUnProveedorQueNoExisteSeRechazaConSuNombre.
func TestUnProveedorQueNoExisteSeRechazaConSuNombre(t *testing.T) {
	s := servicioDeModelos(t, nuevoAlmacenDeModelos(), nil)
	err := s.Conectar(context.Background(), servicios.PeticionDeClave{
		Provider: "amazon-bedrock", Key: "x",
	})
	if !errors.Is(err, servicios.ErrProveedorDesconocido) {
		t.Fatalf("el error es %v", err)
	}
}

// TestSinNadaConectadoElEntornoSigueMandando: una instalacion que ya funciona
// por variables no puede quedarse sin modelo al estrenar la pantalla.
func TestSinNadaConectadoElEntornoSigueMandando(t *testing.T) {
	almacen := nuevoAlmacenDeModelos()
	s := servicioDeModelos(t, almacen, nil)
	s.Entorno = servicios.ConfigLLM{
		Clave: "clave-del-entorno", BaseURL: "https://openrouter.ai/api/v1",
		Modelo: "openai/gpt-4o-mini",
	}

	conexiones, seleccion, err := s.Listar(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(conexiones) != 1 {
		t.Fatalf("listo %d conexiones", len(conexiones))
	}
	if conexiones[0]["provider"] != "openrouter" {
		t.Errorf("el proveedor del entorno es %v", conexiones[0]["provider"])
	}
	if seleccion["connectionId"] != "entorno" {
		t.Errorf("la seleccion es %v", seleccion)
	}

	config, err := s.Config(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if config.Clave != "clave-del-entorno" || config.Modelo != "openai/gpt-4o-mini" {
		t.Errorf("el config del entorno es %+v", config)
	}
}

// TestNoSeEligeUnModeloQueNoEsta: el modelo tiene que salir del catalogo real.
func TestNoSeEligeUnModeloQueNoEsta(t *testing.T) {
	almacen := nuevoAlmacenDeModelos()
	servidor := proveedorDeMentira(t, 200, catalogoDeEjemplo)
	s := servicioDeModelos(t, almacen, servidor)

	if err := s.Conectar(context.Background(), servicios.PeticionDeClave{
		Provider: servicios.ProveedorCompatible, Key: "clave", URL: servidor.URL,
	}); err != nil {
		t.Fatal(err)
	}
	var conexion modelos.ConexionDeModelo
	for _, c := range almacen.conexiones {
		conexion = c
	}

	err := s.Seleccionar(context.Background(), modelos.SeleccionDeModelo{
		ConexionID: conexion.ID, ModeloID: "gpt-inventado",
	})
	if err == nil || !strings.Contains(err.Error(), "vuelve a cargar") {
		t.Fatalf("acepto un modelo que no existe: %v", err)
	}
}

// TestDesconectarUnModeloDosVecesNoEsUnError.
func TestDesconectarUnModeloDosVecesNoEsUnError(t *testing.T) {
	almacen := nuevoAlmacenDeModelos()
	servidor := proveedorDeMentira(t, 200, catalogoDeEjemplo)
	s := servicioDeModelos(t, almacen, servidor)

	if err := s.Conectar(context.Background(), servicios.PeticionDeClave{
		Provider: servicios.ProveedorCompatible, Key: "clave", URL: servidor.URL,
	}); err != nil {
		t.Fatal(err)
	}
	var conexion modelos.ConexionDeModelo
	for _, c := range almacen.conexiones {
		conexion = c
	}

	if err := s.Desconectar(context.Background(), conexion.ID); err != nil {
		t.Fatalf("la primera vez fallo: %v", err)
	}
	if err := s.Desconectar(context.Background(), conexion.ID); err != nil {
		t.Fatalf("la segunda vez fallo: %v", err)
	}
	// la clave no se queda huerfana en la boveda
	if len(almacen.boveda) != 0 {
		t.Errorf("quedaron %d claves en la boveda", len(almacen.boveda))
	}
	// y el agente no sigue apuntando a una conexion que ya no existe
	if almacen.seleccion != nil {
		t.Errorf("la seleccion sigue apuntando a %s", almacen.seleccion.ConexionID)
	}
}

// TestLaConfigCaeAlEntornoSiLaConexionElegidaDesaparece: borrar un proveedor
// no puede dejar al agente sin modelo por un puntero roto.
func TestLaConfigCaeAlEntornoSiLaConexionElegidaDesaparece(t *testing.T) {
	almacen := nuevoAlmacenDeModelos()
	s := servicioDeModelos(t, almacen, nil)
	s.Entorno = servicios.ConfigLLM{Clave: "clave-entorno", Modelo: "modelo-entorno"}

	almacen.seleccion = &modelos.SeleccionDeModelo{ConexionID: uuid.NewString(), ModeloID: "x"}

	config, err := s.Config(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if config.Clave != "clave-entorno" {
		t.Errorf("no cayo al entorno: %+v", config)
	}
}

// TestElCatalogoEntiendeLosDosFormatos: openai manda `data`, ollama `models`.
func TestElCatalogoEntiendeLosDosFormatos(t *testing.T) {
	almacen := nuevoAlmacenDeModelos()
	servidor := proveedorDeMentira(t, 200, `{"models":[{"name":"llama3"},{"name":"qwen"}]}`)
	s := servicioDeModelos(t, almacen, servidor)

	if err := s.Conectar(context.Background(), servicios.PeticionDeClave{
		Provider: servicios.ProveedorCompatible, Key: "clave", URL: servidor.URL,
	}); err != nil {
		t.Fatal(err)
	}
	var conexion modelos.ConexionDeModelo
	for _, c := range almacen.conexiones {
		conexion = c
	}
	var catalogo []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(conexion.Modelos, &catalogo); err != nil {
		t.Fatal(err)
	}
	if len(catalogo) != 2 || catalogo[0].ID != "llama3" {
		t.Errorf("el catalogo es %v", catalogo)
	}
}

// TestLaComprobacionExtraVaAntesDeGuardar: en los proveedores con catalogo
// publico la clave se comprueba aparte, y si falla no se guarda nada.
func TestLaComprobacionExtraVaAntesDeGuardar(t *testing.T) {
	almacen := nuevoAlmacenDeModelos()
	servidor := proveedorDeMentira(t, 200, catalogoDeEjemplo)
	s := servicioDeModelos(t, almacen, servidor)

	llamadas := 0
	s.VerificarClave = func(_ context.Context, provider, _, _ string, _ []map[string]any) (string, error) {
		llamadas++
		if provider != servicios.ProveedorCompatible {
			t.Errorf("comprobo el proveedor %q", provider)
		}
		return "", errors.New("openrouter no reconoce esa clave (401)")
	}

	err := s.Conectar(context.Background(), servicios.PeticionDeClave{
		Provider: servicios.ProveedorCompatible, Key: "clave", URL: servidor.URL,
	})
	if err == nil || !strings.Contains(err.Error(), "no reconoce esa clave") {
		t.Fatalf("el error es %v", err)
	}
	if llamadas != 1 {
		t.Errorf("comprobo %d veces", llamadas)
	}
	if len(almacen.conexiones) != 0 || len(almacen.boveda) != 0 {
		t.Error("guardo algo con una clave que no paso la comprobacion")
	}
}

// nvidiaDeMentira imita lo que hace nvidia de verdad: la lista de modelos es
// publica y el chat no.
func nvidiaDeMentira(t *testing.T, chat func(w http.ResponseWriter, modelo string)) *httptest.Server {
	t.Helper()
	servidor := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(catalogoDeEjemplo))
		case "/chat/completions":
			var peticion struct {
				Model string `json:"model"`
			}
			_ = json.NewDecoder(r.Body).Decode(&peticion)
			chat(w, peticion.Model)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(servidor.Close)
	return servidor
}

// conProveedorDeMentira sustituye la url de un proveedor durante la prueba.
func conProveedorDeMentira(t *testing.T, slug, url string) {
	t.Helper()
	anterior := servicios.Proveedores[slug]
	servicios.Proveedores[slug] = servicios.Proveedor{Nombre: anterior.Nombre, BaseURL: url}
	t.Cleanup(func() { servicios.Proveedores[slug] = anterior })
}

// TestNvidiaNoAceptaUnaClaveQueNvidiaRechaza: el catalogo de nvidia se puede
// pedir sin clave, asi que aceptarla por venir el catalogo es no comprobar
// nada. el chat si la exige.
func TestNvidiaNoAceptaUnaClaveQueNvidiaRechaza(t *testing.T) {
	servidor := nvidiaDeMentira(t, func(w http.ResponseWriter, _ string) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"status":403,"title":"Forbidden","detail":"Authorization failed"}`))
	})
	conProveedorDeMentira(t, "nvidia", servidor.URL)
	almacen := nuevoAlmacenDeModelos()
	s := servicioDeModelos(t, almacen, servidor)

	err := s.Conectar(context.Background(), servicios.PeticionDeClave{
		Provider: "nvidia", Key: "nvapi-inventada",
	})
	if err == nil || !strings.Contains(err.Error(), "no reconoce esa clave") {
		t.Fatalf("acepto una clave que nvidia rechaza: %v", err)
	}
	if len(almacen.conexiones) != 0 || len(almacen.boveda) != 0 {
		t.Error("guardo una conexion con una clave que nvidia no reconoce")
	}
}

// TestNvidiaAceptaLaClaveBuena: con el chat contestando, se guarda y se puede
// hablar con ella.
func TestNvidiaAceptaLaClaveBuena(t *testing.T) {
	var modelosProbados []string
	servidor := nvidiaDeMentira(t, func(w http.ResponseWriter, modelo string) {
		modelosProbados = append(modelosProbados, modelo)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"pong"}}]}`))
	})
	conProveedorDeMentira(t, "nvidia", servidor.URL)
	almacen := nuevoAlmacenDeModelos()
	s := servicioDeModelos(t, almacen, servidor)

	if err := s.Conectar(context.Background(), servicios.PeticionDeClave{
		Provider: "nvidia", Key: "nvapi-buena-1234",
	}); err != nil {
		t.Fatal(err)
	}
	if len(almacen.conexiones) != 1 {
		t.Fatalf("guardo %d conexiones", len(almacen.conexiones))
	}
	// el modelo de embeddings del catalogo no se usa para probar, y la conexion
	// se queda con alguno que si conversa (se prueban de tres en tres, asi que
	// el orden ya no es fijo)
	if len(modelosProbados) == 0 {
		t.Fatal("no probo ningun modelo")
	}
	for _, m := range modelosProbados {
		if strings.Contains(m, "embedding") {
			t.Errorf("probo con un modelo de embeddings: %v", modelosProbados)
		}
	}
	if almacen.seleccion == nil || strings.Contains(almacen.seleccion.ModeloID, "embedding") {
		t.Errorf("eligio %+v", almacen.seleccion)
	}
	if config, err := s.Config(context.Background()); err != nil || config.Clave != "nvapi-buena-1234" {
		t.Errorf("la clave guardada no vuelve: %v", err)
	}
}

// TestNvidiaPruebaOtroModeloSiElPrimeroEstaRetirado: nvidia retira modelos y
// contesta 410; eso no dice nada de la clave.
func TestNvidiaPruebaOtroModeloSiElPrimeroEstaRetirado(t *testing.T) {
	intentos := 0
	servidor := nvidiaDeMentira(t, func(w http.ResponseWriter, modelo string) {
		intentos++
		if intentos == 1 {
			w.WriteHeader(http.StatusGone)
			_, _ = w.Write([]byte(`{"status":410,"detail":"end of life"}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[]}`))
	})
	conProveedorDeMentira(t, "nvidia", servidor.URL)
	s := servicioDeModelos(t, nuevoAlmacenDeModelos(), servidor)

	if err := s.Conectar(context.Background(), servicios.PeticionDeClave{
		Provider: "nvidia", Key: "nvapi-buena",
	}); err != nil {
		t.Fatalf("un modelo retirado tumbo la conexion: %v", err)
	}
	if intentos != 2 {
		t.Errorf("probo %d modelos", intentos)
	}
}

// el catalogo real de inception, recortado a dos modelos: la lista de mercury se
// puede pedir sin clave, asi que no prueba nada por si sola.
const catalogoDeInception = `{"data":[
	{"id":"mercury-2","name":"Inception: Mercury 2","context_length":128000,
	 "max_output_length":50000,
	 "pricing":{"prompt":"0.00000025","completion":"0.00000075"}},
	{"id":"mercury-decide","name":"Inception: Mercury Decide","context_length":65536,
	 "pricing":{"prompt":"0.00000002","completion":"0"}}
]}`

func inceptionDeMentira(t *testing.T, rechaza bool) *httptest.Server {
	t.Helper()
	servidor := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(catalogoDeInception))
		case "/chat/completions":
			if rechaza {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":{"message":"Incorrect API key provided","type":"authentication_error"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"pong"}}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(servidor.Close)
	return servidor
}

// TestInceptionNoAceptaUnaClaveQueInceptionRechaza: su catalogo es publico, el
// chat no.
func TestInceptionNoAceptaUnaClaveQueInceptionRechaza(t *testing.T) {
	servidor := inceptionDeMentira(t, true)
	conProveedorDeMentira(t, "inception", servidor.URL)
	almacen := nuevoAlmacenDeModelos()
	s := servicioDeModelos(t, almacen, servidor)

	err := s.Conectar(context.Background(), servicios.PeticionDeClave{
		Provider: "inception", Key: "sk-inventada",
	})
	if err == nil || !strings.Contains(err.Error(), "no reconoce esa clave") {
		t.Fatalf("acepto una clave que inception rechaza: %v", err)
	}
	if len(almacen.conexiones) != 0 || len(almacen.boveda) != 0 {
		t.Error("guardo algo con una clave que inception no reconoce")
	}
}

// TestElCatalogoDeInceptionSeLeeConPrecioYContexto: lo que devuelve inception
// tiene la misma forma que openai, y el precio por token se pasa a precio por
// millon, que es como lo cuenta el tope de gasto.
func TestElCatalogoDeInceptionSeLeeConPrecioYContexto(t *testing.T) {
	servidor := inceptionDeMentira(t, false)
	conProveedorDeMentira(t, "inception", servidor.URL)
	almacen := nuevoAlmacenDeModelos()
	s := servicioDeModelos(t, almacen, servidor)

	if err := s.Conectar(context.Background(), servicios.PeticionDeClave{
		Provider: "inception", Key: "sk-buena-9999",
	}); err != nil {
		t.Fatal(err)
	}

	var conexion modelos.ConexionDeModelo
	for _, c := range almacen.conexiones {
		conexion = c
	}
	var catalogo []struct {
		ID            string `json:"id"`
		ContextWindow int    `json:"contextWindow"`
		Pricing       struct {
			Input  float64 `json:"input"`
			Output float64 `json:"output"`
		} `json:"pricing"`
	}
	if err := json.Unmarshal(conexion.Modelos, &catalogo); err != nil {
		t.Fatal(err)
	}
	if len(catalogo) != 2 || catalogo[0].ID != "mercury-2" {
		t.Fatalf("el catalogo es %+v", catalogo)
	}
	if catalogo[0].ContextWindow != 128000 {
		t.Errorf("la ventana de contexto es %d", catalogo[0].ContextWindow)
	}
	if catalogo[0].Pricing.Input != 0.25 || catalogo[0].Pricing.Output != 0.75 {
		t.Errorf("el precio por millon es %+v", catalogo[0].Pricing)
	}
	// la salida gratis se lee como gratis (0), no como "precio variable"
	if catalogo[1].Pricing.Output != 0 {
		t.Errorf("mercury-decide tiene salida a %v", catalogo[1].Pricing.Output)
	}
	if catalogo[1].Pricing.Input != 0.02 {
		t.Errorf("mercury-decide cobra %v por millon de entrada", catalogo[1].Pricing.Input)
	}
}

// nvidiaConCatalogo permite elegir el catalogo: hace falta para probar que se
// empieza por los modelos que suelen estar habilitados.
func nvidiaConCatalogo(t *testing.T, catalogo string,
	chat func(w http.ResponseWriter, modelo string)) *httptest.Server {
	t.Helper()
	servidor := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(catalogo))
		case "/chat/completions":
			var peticion struct {
				Model string `json:"model"`
			}
			_ = json.NewDecoder(r.Body).Decode(&peticion)
			chat(w, peticion.Model)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(servidor.Close)
	return servidor
}

// catalogoDeNvidia: los ids que de verdad devuelve nvidia, con los que suelen
// estar habilitados al final a proposito, para ver si se busca bien.
const catalogoDeNvidia = `{"data":[
	{"id":"moonshotai/kimi-k2.6","name":"Kimi"},
	{"id":"nvidia/nemotron-nano-3-30b","name":"Nemotron nano"},
	{"id":"meta/llama-3.1-8b-instruct","name":"Llama 8b"},
	{"id":"openai/gpt-oss-20b","name":"GPT OSS"}
]}`

// TestNvidiaNoCulpaALaClaveCuandoLaCuentaNoTieneModelos: el 404 «Not found for
// account» de NVIDIA no dice nada de la clave —la peticion va autenticada y el
// catalogo vino con ella—. Dice que la cuenta no tiene habilitado ese modelo.
// Antes se leia como «no me dejó comprobar la clave» y el dueño se quedaba
// mirando su clave, que estaba bien.
func TestNvidiaNoCulpaALaClaveCuandoLaCuentaNoTieneModelos(t *testing.T) {
	var probados []string
	servidor := nvidiaConCatalogo(t, catalogoDeNvidia, func(w http.ResponseWriter, modelo string) {
		probados = append(probados, modelo)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"status":404,"title":"Not Found","detail":` +
			`"Function '23d4f03a-b8a6-4adb-a183-7daa083a09cc': Not found for account 'nlkI5DJUTRI'"}`))
	})
	conProveedorDeMentira(t, "nvidia", servidor.URL)
	almacen := nuevoAlmacenDeModelos()
	s := servicioDeModelos(t, almacen, servidor)

	err := s.Conectar(context.Background(), servicios.PeticionDeClave{
		Provider: "nvidia", Key: "nvapi-buena-sin-modelos",
	})
	if err == nil {
		t.Fatal("acepto una clave con la que no se puede hablar")
	}
	if strings.Contains(err.Error(), "no reconoce esa clave") {
		t.Errorf("culpa a la clave: %v", err)
	}
	if !strings.Contains(err.Error(), "Public API Endpoints") {
		t.Errorf("no dice qué hay que pedir: %v", err)
	}
	if !strings.Contains(err.Error(), "acepta la clave") {
		t.Errorf("no aclara que la clave sí vale: %v", err)
	}
	// se probaron los cuatro del catalogo, no tres
	if len(probados) != 4 {
		t.Errorf("probo %d modelos: %v", len(probados), probados)
	}
	if len(almacen.conexiones) != 0 {
		t.Error("guardo una conexion con la que no se puede conversar")
	}
}

// TestNvidiaAceptaSiAlgunModeloSirve: la cuenta tiene algunos habilitados y
// otros no. Con tres intentos fijos se podía fallar por mala suerte del orden
// del catalogo.
func TestNvidiaAceptaSiAlgunModeloSirve(t *testing.T) {
	var probados []string
	servidor := nvidiaConCatalogo(t, catalogoDeNvidia, func(w http.ResponseWriter, modelo string) {
		probados = append(probados, modelo)
		if modelo == "openai/gpt-oss-20b" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"pong"}}]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"status":404,"title":"Not Found","detail":"Function 'x': Not found for account 'y'"}`))
	})
	conProveedorDeMentira(t, "nvidia", servidor.URL)
	almacen := nuevoAlmacenDeModelos()
	s := servicioDeModelos(t, almacen, servidor)

	if err := s.Conectar(context.Background(), servicios.PeticionDeClave{
		Provider: "nvidia", Key: "nvapi-buena-a-medias",
	}); err != nil {
		t.Fatalf("no acepto una cuenta que si tiene un modelo: %v", err)
	}
	// el que sirve es el cuarto del catalogo: con tres intentos en serie se
	// fallaba por orden, aunque la cuenta y la clave estuvieran bien
	if len(probados) < 2 {
		t.Errorf("no siguio probando hasta encontrar uno que sirve: %v", probados)
	}
	// y queda elegido ese, no el primero del catalogo (que devuelve 404)
	if almacen.seleccion == nil || almacen.seleccion.ModeloID != "openai/gpt-oss-20b" {
		t.Errorf("eligio %+v", almacen.seleccion)
	}
}

// TestUnErrorRaroDelProveedorSigueDiciendoseTalCual: si el chat contesta 500, la
// clave no se puede comprobar y se dice, en vez de inventar un motivo.
func TestUnErrorRaroDelProveedorSigueDiciendoseTalCual(t *testing.T) {
	servidor := nvidiaConCatalogo(t, catalogoDeNvidia, func(w http.ResponseWriter, _ string) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"detail":"boom"}`))
	})
	conProveedorDeMentira(t, "nvidia", servidor.URL)
	s := servicioDeModelos(t, nuevoAlmacenDeModelos(), servidor)

	err := s.Conectar(context.Background(), servicios.PeticionDeClave{
		Provider: "nvidia", Key: "nvapi-prueba-500",
	})
	if err == nil {
		t.Fatal("acepto la clave con el proveedor roto")
	}
	if strings.Contains(err.Error(), "Public API Endpoints") {
		t.Errorf("atribuye a la cuenta lo que es un 500: %v", err)
	}
	if !strings.Contains(err.Error(), "no me dejó comprobar") {
		t.Errorf("mensaje: %v", err)
	}
}

// TestUnModeloRetiradoNoCuentaComoClaveMala: NVIDIA retira modelos cada mes y
// contesta 410 «end of life». Eso no dice nada de la clave, así que se sigue con
// el siguiente del catálogo en vez de rendirse.
func TestUnModeloRetiradoNoCuentaComoClaveMala(t *testing.T) {
	servidor := nvidiaConCatalogo(t, catalogoDeNvidia, func(w http.ResponseWriter, modelo string) {
		if modelo == "moonshotai/kimi-k2.6" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusGone)
			_, _ = w.Write([]byte(`{"status":410,"title":"Gone","detail":"The model has reached its end of life"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"pong"}}]}`))
	})
	conProveedorDeMentira(t, "nvidia", servidor.URL)
	almacen := nuevoAlmacenDeModelos()
	s := servicioDeModelos(t, almacen, servidor)

	if err := s.Conectar(context.Background(), servicios.PeticionDeClave{
		Provider: "nvidia", Key: "nvapi-buena-con-retirado",
	}); err != nil {
		t.Fatalf("se rindio con un modelo retirado: %v", err)
	}
	// y no se queda con el retirado
	if almacen.seleccion == nil || almacen.seleccion.ModeloID == "moonshotai/kimi-k2.6" {
		t.Errorf("eligio %+v", almacen.seleccion)
	}
}

// TestUnModeloLentoNoDejaEsperandoAlDueno: el dueño veía «context deadline
// exceeded (Client.Timeout…)» después de esperar, con la clave buena. Un modelo
// colgado tiene que dejar pasar a los demás, no comerse la comprobación.
// nvidiaMudo da catalogo pero en el chat no contesta dentro de ningun plazo.
func nvidiaMudo(t *testing.T, catalogo string) *httptest.Server {
	t.Helper()
	servidor := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(catalogo))
			return
		}
		// leer el cuerpo primero: si no, el servidor no se entera del corte. y
		// dormir bastante mas que el plazo del cliente para que el corte llegue
		// siempre antes que la respuesta, sin carreras
		_, _ = io.Copy(io.Discard, r.Body)
		time.Sleep(1200 * time.Millisecond)
		w.WriteHeader(http.StatusGatewayTimeout)
	}))
	t.Cleanup(servidor.Close)
	return servidor
}

func TestUnModeloLentoNoDejaEsperandoAlDueno(t *testing.T) {
	servidor := nvidiaConCatalogo(t, catalogoDeNvidia, func(w http.ResponseWriter, modelo string) {
		if modelo == "moonshotai/kimi-k2.6" {
			// no contesta dentro del plazo: el cliente lo corta y aquí se acaba
			time.Sleep(2500 * time.Millisecond)
			w.WriteHeader(http.StatusGatewayTimeout)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"pong"}}]}`))
	})
	conProveedorDeMentira(t, "nvidia", servidor.URL)
	almacen := nuevoAlmacenDeModelos()
	s := servicioDeModelos(t, almacen, servidor)
	s.EsperaPorModelo = 2 * time.Second
	s.PresupuestoDePrueba = 3 * time.Second

	empezado := time.Now()
	if err := s.Conectar(context.Background(), servicios.PeticionDeClave{
		Provider: "nvidia", Key: "nvapi-buena-con-uno-lento",
	}); err != nil {
		t.Fatalf("un modelo colgado tumbo la conexion: %v", err)
	}
	if paso := time.Since(empezado); paso > 2500*time.Millisecond {
		t.Errorf("espero %s por un modelo colgado", paso)
	}
	if almacen.seleccion == nil || almacen.seleccion.ModeloID == "moonshotai/kimi-k2.6" {
		t.Errorf("eligio el que no contesta: %+v", almacen.seleccion)
	}
}

// TestSiNadieContestaSeDiceEsoYNoQueLaClaveEstaMal: cuando el proveedor se
// cuelga entero, la clave no se pudo comprobar; decir «clave mala» manda al
// dueño a mirar lo que está bien.
func TestSiNadieContestaSeDiceEsoYNoQueLaClaveEstaMal(t *testing.T) {
	servidor := nvidiaMudo(t, catalogoDeNvidia)
	conProveedorDeMentira(t, "nvidia", servidor.URL)
	almacen := nuevoAlmacenDeModelos()
	s := servicioDeModelos(t, almacen, servidor)
	s.EsperaPorModelo = 200 * time.Millisecond
	s.PresupuestoDePrueba = 600 * time.Millisecond

	err := s.Conectar(context.Background(), servicios.PeticionDeClave{
		Provider: "nvidia", Key: "nvapi-buena-pero-lento",
	})
	if err == nil {
		t.Fatal("conecto sin comprobar nada")
	}
	if !strings.Contains(err.Error(), "tardó demasiado") ||
		!strings.Contains(err.Error(), "No es que esté mal") {
		t.Errorf("el mensaje culpa a la clave: %v", err)
	}
	if strings.Contains(err.Error(), "no reconoce esa clave") {
		t.Errorf("dijo que la clave esta mal: %v", err)
	}
	if len(almacen.conexiones) != 0 {
		t.Errorf("guardo una conexion sin comprobar: %d", len(almacen.conexiones))
	}
}
