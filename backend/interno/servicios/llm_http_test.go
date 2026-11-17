// el cliente real hablando por http: serializacion, tool_calls y coste.
//
// los demas tests usan llmFalso, que es un modelo de mentira en Go. este habla
// el dialecto de verdad por un socket, que es donde se rompen las cosas.
package servicios

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"ros/backend/interno/modelos"
	"strings"
	"testing"
	"time"
)

func servidorFalso(t *testing.T, respuestas ...string) (*httptest.Server, *[]byte) {
	t.Helper()
	i := 0
	var ultimaPeticion []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cuerpo := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(cuerpo)
		ultimaPeticion = cuerpo

		if i >= len(respuestas) {
			i = len(respuestas) - 1
		}
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(respuestas[i]))
		i++
	}))
	return srv, &ultimaPeticion
}

func TestClienteLLMHablaHTTP(t *testing.T) {
	srv, pedido := servidorFalso(t, `{"id":"x","choices":[{"index":0,
		"message":{"role":"assistant","content":"hola"},
		"finish_reason":"stop"}],
		"usage":{"prompt_tokens":100,"completion_tokens":50}}`)
	defer srv.Close()

	c, err := NuevoClienteLLM(ConfigLLM{
		Clave: "k", BaseURL: srv.URL, Modelo: "m",
		PrecioEntradaUSD: 1, PrecioSalidaUSD: 2,
	})
	if err != nil {
		t.Fatalf("no pude crear el cliente: %v", err)
	}

	resp, err := c.Completar(context.Background(),
		[]MensajeLLM{{Rol: "user", Contenido: "hola"}}, nil)
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if resp.Texto != "hola" {
		t.Errorf("texto=%q", resp.Texto)
	}
	if resp.TokensEntrada != 100 || resp.TokensSalida != 50 {
		t.Errorf("tokens=%d/%d", resp.TokensEntrada, resp.TokensSalida)
	}

	// 100 tokens a 1usd/millon + 50 a 2usd/millon = 0.0001 + 0.0001
	if coste := c.Coste(resp); coste < 0.00019 || coste > 0.00021 {
		t.Errorf("coste=%v, esperaba ~0.0002", coste)
	}

	// el modelo y el maximo viajaron de verdad
	var cuerpo map[string]any
	if err := json.Unmarshal(*pedido, &cuerpo); err != nil {
		t.Fatalf("la peticion no era json: %v", err)
	}
	if cuerpo["model"] != "m" {
		t.Errorf("model=%v", cuerpo["model"])
	}
	if cuerpo["max_tokens"] == nil {
		t.Error("no mando max_tokens")
	}
}

func TestClienteLLMToolCalls(t *testing.T) {
	srv, pedido := servidorFalso(t, `{"id":"x","choices":[{"index":0,
		"message":{"role":"assistant","content":"","tool_calls":[
			{"id":"c1","type":"function","function":{"name":"send_message","arguments":"{\"texto\":\"hey\"}"}}]},
		"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`)
	defer srv.Close()

	c, _ := NuevoClienteLLM(ConfigLLM{Clave: "k", BaseURL: srv.URL, Modelo: "m",
		PrecioEntradaUSD: 0.15, PrecioSalidaUSD: 0.60})

	resp, err := c.Completar(context.Background(),
		[]MensajeLLM{{Rol: "user", Contenido: "saluda"}},
		[]DefinicionHerramienta{{Nombre: "send_message", Descripcion: "manda",
			Esquema: map[string]any{"type": "object"}}})
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if len(resp.Llamadas) != 1 {
		t.Fatalf("llamadas=%d", len(resp.Llamadas))
	}
	if resp.Llamadas[0].Nombre != "send_message" {
		t.Errorf("nombre=%q", resp.Llamadas[0].Nombre)
	}
	if resp.Llamadas[0].Argumentos != `{"texto":"hey"}` {
		t.Errorf("args=%q", resp.Llamadas[0].Argumentos)
	}
	if resp.Motivo != "tool_calls" {
		t.Errorf("motivo=%q", resp.Motivo)
	}

	// la herramienta viajo en el cuerpo
	var cuerpo map[string]any
	_ = json.Unmarshal(*pedido, &cuerpo)
	if cuerpo["tools"] == nil {
		t.Error("no mando las herramientas")
	}
}

func TestClienteLLMSinClave(t *testing.T) {
	if _, err := NuevoClienteLLM(ConfigLLM{}); err != ErrSinLLM {
		t.Errorf("err=%v, queria ErrSinLLM", err)
	}
}

func TestClienteLLMErrorDelServidor(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		_, _ = w.Write([]byte(`{"error":{"message":"boom"}}`))
	}))
	defer srv.Close()

	c, _ := NuevoClienteLLM(ConfigLLM{Clave: "k", BaseURL: srv.URL, Modelo: "m",
		PrecioEntradaUSD: 0.15, PrecioSalidaUSD: 0.60})
	if _, err := c.Completar(context.Background(), []MensajeLLM{{Rol: "user", Contenido: "x"}}, nil); err == nil {
		t.Fatal("deberia fallar")
	}
}

// el bucle completo por http: piensa, llama a send_message, habla de verdad.
//
// los tests del agente usan llmFalso, que es un modelo de mentira en Go.
// este pasa por el cliente http de verdad, que es donde se rompen las cosas.
func TestAgenteCompletoPorHTTP(t *testing.T) {
	srv, _ := servidorFalso(t,
		// vuelta 1: pide mandar un mensaje
		`{"id":"1","choices":[{"index":0,"message":{"role":"assistant","content":"",
			"tool_calls":[{"id":"c1","type":"function","function":{
				"name":"send_message","arguments":"{\"texto\":\"Hola, ya te atiendo\"}"}}]},
			"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":80,"completion_tokens":20}}`,
		// vuelta 2: cierra
		`{"id":"2","choices":[{"index":0,"message":{"role":"assistant",
			"content":"ya saludé al cliente"},"finish_reason":"stop"}],
			"usage":{"prompt_tokens":120,"completion_tokens":15}}`)
	defer srv.Close()

	cliente, err := NuevoClienteLLM(ConfigLLM{Clave: "k", BaseURL: srv.URL, Modelo: "m",
		PrecioEntradaUSD: 0.15, PrecioSalidaUSD: 0.60})
	if err != nil {
		t.Fatal(err)
	}

	wa := &transporteQueApista{}
	ejec := &ejecutorFalso{
		defs:       []DefinicionHerramienta{{Nombre: "send_message"}},
		resultados: map[string]string{"send_message": "enviado"},
	}
	ag := &Agente{
		LLM: cliente, Repo: &repoFalso{}, Herramientas: ejec, LimiteVueltas: 8,
	}

	res, err := ag.Ejecutar(context.Background(), EntradaAgente{
		TurnoID: 1, ChatJID: "j@s.whatsapp.net", MsgID: "m1",
		Instruccion: "el cliente saluda", OwnerID: "dueno", HiloID: 1,
	}, wa)
	if err != nil {
		t.Fatalf("el bucle fallo: %v", err)
	}

	// la herramienta se ejecuto
	if len(ejec.llamadas) != 1 || ejec.llamadas[0] != "send_message" {
		t.Fatalf("llamadas=%v", ejec.llamadas)
	}
	// el turno cerro con la respuesta final de la segunda vuelta
	if res.Respuesta != "ya saludé al cliente" {
		t.Errorf("respuesta=%q", res.Respuesta)
	}
	// hubo dos llamadas al modelo, con gasto contabilizado
	if res.Vueltas != 2 {
		t.Errorf("vueltas=%d, queria 2", res.Vueltas)
	}
	if res.CosteUSD <= 0 {
		t.Error("no contabilizo el gasto")
	}
}

// transporteQueApista apunta lo que se manda, sin red.
type transporteQueApista struct {
	transporteNulo
	enviados []string
}

func (t *transporteQueApista) Enviar(_ context.Context, _, texto string) (string, error) {
	t.enviados = append(t.enviados, texto)
	return "wamid.1", nil
}

// al preguntar, el bucle se detiene: no sigue gastando vueltas.
func TestAgenteSeDetieneAlPreguntar(t *testing.T) {
	llamadas := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		llamadas++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(respuestaPregunta))
	}))
	defer srv.Close()

	cliente, err := NuevoClienteLLM(ConfigLLM{Clave: "k", BaseURL: srv.URL, Modelo: "m"})
	if err != nil {
		t.Fatal(err)
	}

	// la herramienta se arma por turno, como en produccion: es la unica forma
	// de que escriba en el mismo sitio que el bucle luego lee
	ag := &Agente{
		LLM: cliente, Repo: &repoFalso{}, LimiteVueltas: 8,
		Registrar: func(hctx ContextoHerramientas) EjecutorHerramientas {
			return ejecutorPreguntar{pregunta: hctx.Pregunta}
		},
	}
	res, err := ag.Ejecutar(context.Background(), EntradaAgente{
		TurnoID: 1, ChatJID: "j@s.whatsapp.net", Instruccion: "pide el catalogo",
		OwnerID: "dueno", HiloID: 1,
	}, &transporteQueApista{})
	if err != nil {
		t.Fatalf("el bucle fallo: %v", err)
	}

	if res.Pregunta == nil {
		t.Fatal("no reporto la pregunta hecha")
	}
	if res.Pregunta.Texto != "todo o nuevo" {
		t.Errorf("pregunta=%q", res.Pregunta.Texto)
	}
	if len(res.Pregunta.Opciones) != 2 {
		t.Errorf("opciones=%v", res.Pregunta.Opciones)
	}
	if llamadas != 1 {
		t.Errorf("hizo %d llamadas al modelo, queria 1: siguio gastando tras preguntar", llamadas)
	}
}

// ejecutorPreguntar simula ask_user: deja la pregunta donde el bucle la lee.
type ejecutorPreguntar struct{ pregunta *modelos.Pregunta }

func (e ejecutorPreguntar) Definiciones() []DefinicionHerramienta {
	return []DefinicionHerramienta{{Nombre: "ask_user"}}
}

func (e ejecutorPreguntar) Ejecutar(_ context.Context, nombre string, _ json.RawMessage) (string, error) {
	if nombre != "ask_user" {
		return "nada", nil
	}
	e.pregunta.Texto = "todo o nuevo"
	e.pregunta.Opciones = []string{"todo", "nuevo"}
	return "pregunta enviada; el turno queda esperando la respuesta", nil
}

// respuestaPregunta es una vuelta del modelo que pide preguntar al cliente.
const respuestaPregunta = `{"id":"1","choices":[{"index":0,"message":{"role":"assistant","content":"",
	"tool_calls":[{"id":"c1","type":"function","function":{
		"name":"ask_user","arguments":"{\"pregunta\":\"todo o nuevo\",\"opciones\":[\"todo\",\"nuevo\"]}"}}]},
	"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":50,"completion_tokens":10}}`

// TestUn503PasajeroNoCierraElTurno: NVIDIA contesta 503 «content safety
// screening is temporarily unavailable» cuando su filtro de seguridad se cae un
// rato. Al dueño le salía «algo se rompió al ejecutar tu encargo» por un fallo
// de dos segundos del proveedor, con el turno entero perdido.
func TestUn503PasajeroNoCierraElTurno(t *testing.T) {
	tiradas := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tiradas++
		if tiradas < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":{"message":"content safety screening is temporarily unavailable"}}`))
			return
		}
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(`{"id":"x","choices":[{"index":0,
			"message":{"role":"assistant","content":"hola"},
			"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":2}}`))
	}))
	defer srv.Close()

	c, _ := NuevoClienteLLM(ConfigLLM{Clave: "k", BaseURL: srv.URL, Modelo: "m"})
	c.esperaDeReintento = time.Millisecond

	resp, err := c.Completar(context.Background(), []MensajeLLM{{Rol: "user", Contenido: "hola"}}, nil)
	if err != nil {
		t.Fatalf("se rindio con un 503 pasajero: %v", err)
	}
	if resp.Texto != "hola" {
		t.Errorf("texto=%q", resp.Texto)
	}
	if tiradas != 3 {
		t.Errorf("tiro %d veces", tiradas)
	}
}

// TestSiElProveedorSigueCaidoSeDiceQueEsSuFallo: cuando no se recupera, el
// mensaje tiene que decir que el fallo es del proveedor y que se puede volver a
// intentar, no «algo se rompió».
func TestSiElProveedorSigueCaidoSeDiceQueEsSuFallo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":{"message":"content safety screening is temporarily unavailable"}}`))
	}))
	defer srv.Close()

	c, _ := NuevoClienteLLM(ConfigLLM{Clave: "k", BaseURL: srv.URL, Modelo: "m"})
	c.esperaDeReintento = time.Millisecond

	_, err := c.Completar(context.Background(), []MensajeLLM{{Rol: "user", Contenido: "x"}}, nil)
	if err == nil {
		t.Fatal("deberia fallar")
	}
	if !strings.Contains(err.Error(), "fallo pasajero") ||
		!strings.Contains(err.Error(), "espera un minuto") {
		t.Errorf("mensaje: %v", err)
	}
	if strings.Contains(err.Error(), "content safety screening") == false {
		t.Errorf("no dice lo que contesto el proveedor: %v", err)
	}
}

// TestUnRechazoDeVerdadNoSeReintenta: si el proveedor dice «tu clave no vale» o
// «ese modelo no existe», reintentar tres veces es perder el tiempo y gastar
// cuota. solo se reintenta lo pasajero.
func TestUnRechazoDeVerdadNoSeReintenta(t *testing.T) {
	tiradas := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tiradas++
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"message":"model not found"}}`))
	}))
	defer srv.Close()

	c, _ := NuevoClienteLLM(ConfigLLM{Clave: "k", BaseURL: srv.URL, Modelo: "m"})
	c.esperaDeReintento = time.Millisecond

	if _, err := c.Completar(context.Background(), []MensajeLLM{{Rol: "user", Contenido: "x"}}, nil); err == nil {
		t.Fatal("deberia fallar")
	}
	if tiradas != 1 {
		t.Errorf("reintento %d veces un 404", tiradas)
	}
}
