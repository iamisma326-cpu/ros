// el bucle del agente, sin red y sin tokens.
//
// un modelo falso devuelve respuestas preparadas; asi se comprueba el bucle
// de verdad: cuantas vueltas da, que anota, y que pasa cuando una herramienta
// falla.
package servicios

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// --- dobles de prueba ---

// Coste permite probar el tope de gasto con el modelo falso.
func (l *llmFalso) Coste(r RespuestaLLM) float64 {
	return float64(r.TokensEntrada+r.TokensSalida) / 1_000_000 * l.PrecioPorMillon
}

type llmFalso struct {
	// PrecioPorMillon sirve para que el tope de gasto tenga algo que medir
	PrecioPorMillon float64
	// respuestas se entregan en orden, una por vuelta
	respuestas []RespuestaLLM
	vuelta     int
	// mensajesRecibidos guarda lo que se le mando, para inspeccionar
	mensajes [][]MensajeLLM
	err      error
}

func (l *llmFalso) Completar(_ context.Context, mensajes []MensajeLLM, _ []DefinicionHerramienta) (RespuestaLLM, error) {
	l.mensajes = append(l.mensajes, append([]MensajeLLM(nil), mensajes...))
	if l.err != nil {
		return RespuestaLLM{}, l.err
	}
	if l.vuelta >= len(l.respuestas) {
		return RespuestaLLM{Texto: "fin"}, nil
	}
	r := l.respuestas[l.vuelta]
	l.vuelta++
	return r, nil
}

type ejecutorFalso struct {
	defs       []DefinicionHerramienta
	resultados map[string]string
	errores    map[string]error
	llamadas   []string
	catalogo   []Habilidad
}

func (e *ejecutorFalso) Definiciones() []DefinicionHerramienta { return e.defs }

func (e *ejecutorFalso) Ejecutar(_ context.Context, nombre string, _ json.RawMessage) (string, error) {
	e.llamadas = append(e.llamadas, nombre)
	if err, ok := e.errores[nombre]; ok {
		return "", err
	}
	if r, ok := e.resultados[nombre]; ok {
		return r, nil
	}
	return "ok", nil
}

func (e *ejecutorFalso) Catalogo() []Habilidad { return e.catalogo }

type repoFalso struct {
	eventos  []modelos.EventoTurno
	memoria  []string
	mensajes []modelos.Mensaje
	hilo     []repositorios.MensajeDeHilo
}

func (r *repoFalso) MemoriaParaPrompt(context.Context, string, int) ([]string, error) {
	return r.memoria, nil
}

func (r *repoFalso) AnotarEvento(_ context.Context, e modelos.EventoTurno) error {
	r.eventos = append(r.eventos, e)
	return nil
}

func (r *repoFalso) MensajesDeChat(context.Context, string, int) ([]modelos.Mensaje, error) {
	return r.mensajes, nil
}

func (r *repoFalso) MensajesDelHilo(context.Context, int64, int) ([]repositorios.MensajeDeHilo, error) {
	return r.hilo, nil
}

type transporteNulo struct{}

func (transporteNulo) Arrancar(context.Context) error { return nil }
func (transporteNulo) Detener(context.Context) error  { return nil }
func (transporteNulo) Eventos() <-chan canal.Evento   { return nil }
func (transporteNulo) Enviar(context.Context, string, string) (string, error) {
	return "wamid.1", nil
}
func (transporteNulo) Estado() canal.Estado                               { return canal.Estado{} }
func (transporteNulo) NombreChat(context.Context, string) (string, error) { return "", nil }
func (transporteNulo) DescargarMedia(context.Context, string, string) ([]byte, error) {
	return nil, canal.ErrSinMedia
}
func (transporteNulo) Reaccionar(context.Context, string, string, string) error { return nil }

// --- pruebas ---

// sin herramientas pedidas el turno termina en una vuelta y no hay bucle.
func TestAgenteUnaVueltaSinHerramientas(t *testing.T) {
	llm := &llmFalso{respuestas: []RespuestaLLM{
		{Texto: "listo", TokensEntrada: 10, TokensSalida: 5},
	}}
	repo := &repoFalso{}
	a := &Agente{LLM: llm, Repo: repo, Herramientas: &ejecutorFalso{}}

	res, err := a.Ejecutar(context.Background(), EntradaAgente{
		ChatJID: "j@s.whatsapp.net", Instruccion: "hola",
	}, transporteNulo{})
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if res.Vueltas != 1 {
		t.Errorf("vueltas=%d, queria 1", res.Vueltas)
	}
	if res.Respuesta != "listo" {
		t.Errorf("respuesta=%q", res.Respuesta)
	}
	if res.TokensEntrada != 10 || res.TokensSalida != 5 {
		t.Errorf("tokens mal: %+v", res)
	}
}

// si el modelo pide una herramienta, se ejecuta y se le devuelve el resultado.
func TestAgenteEjecutaHerramientaYPideOtraVuelta(t *testing.T) {
	llm := &llmFalso{respuestas: []RespuestaLLM{
		{
			Llamadas: []LlamadaHerramienta{
				{ID: "c1", Nombre: "skills", Argumentos: `{"nombre":""}`},
			},
			Motivo: "tool_calls",
		},
		{Texto: "ya lo vi", Motivo: "stop"},
	}}
	ej := &ejecutorFalso{
		defs:       []DefinicionHerramienta{{Nombre: "skills"}},
		resultados: map[string]string{"skills": "catalogo: nada"},
	}
	a := &Agente{LLM: llm, Repo: &repoFalso{}, Herramientas: ej}

	res, err := a.Ejecutar(context.Background(), EntradaAgente{ChatJID: "j", Instruccion: "que sabes"}, transporteNulo{})
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if res.Vueltas != 2 {
		t.Errorf("vueltas=%d, queria 2", res.Vueltas)
	}
	if len(ej.llamadas) != 1 || ej.llamadas[0] != "skills" {
		t.Errorf("llamadas=%v", ej.llamadas)
	}

	// el segundo mensaje al modelo debe incluir el resultado como rol tool
	ultimo := llm.mensajes[len(llm.mensajes)-1]
	var hayTool bool
	for _, m := range ultimo {
		if m.Rol == "tool" && m.LlamadaID == "c1" && m.Contenido == "catalogo: nada" {
			hayTool = true
		}
	}
	if !hayTool {
		t.Error("el resultado de la herramienta no llego al modelo")
	}
}

// una herramienta que falla no rompe el turno: se le cuenta al modelo.
func TestAgenteHerramientaQueFallaNoRompeTurno(t *testing.T) {
	llm := &llmFalso{respuestas: []RespuestaLLM{
		{Llamadas: []LlamadaHerramienta{{ID: "c1", Nombre: "rota"}}},
		{Texto: "no pude, lo siento"},
	}}
	ej := &ejecutorFalso{
		defs:    []DefinicionHerramienta{{Nombre: "rota"}},
		errores: map[string]error{"rota": errors.New("se rompio")},
	}
	a := &Agente{LLM: llm, Repo: &repoFalso{}, Herramientas: ej}

	res, err := a.Ejecutar(context.Background(), EntradaAgente{ChatJID: "j", Instruccion: "x"}, transporteNulo{})
	if err != nil {
		t.Fatalf("un fallo de herramienta no debe tumbar el turno: %v", err)
	}
	if res.Respuesta != "no pude, lo siento" {
		t.Errorf("respuesta=%q", res.Respuesta)
	}

	// el error se anota como evento, para poder depurarlo despues
	var anotado bool
	for _, e := range a.Repo.(*repoFalso).eventos {
		if e.Herramienta == "rota" && strings.Contains(e.Contenido, "se rompio") {
			anotado = true
		}
	}
	if !anotado {
		t.Error("el fallo no quedo anotado")
	}
}

// un modelo que insiste no puede girar para siempre.
func TestAgenteCortaPorLimiteDeVueltas(t *testing.T) {
	loops := make([]RespuestaLLM, 0, 20)
	for i := 0; i < 20; i++ {
		loops = append(loops, RespuestaLLM{
			Llamadas: []LlamadaHerramienta{{ID: "c", Nombre: "skills"}},
		})
	}
	llm := &llmFalso{respuestas: loops}
	a := &Agente{
		LLM:           llm,
		Repo:          &repoFalso{},
		Herramientas:  &ejecutorFalso{defs: []DefinicionHerramienta{{Nombre: "skills"}}},
		LimiteVueltas: 5,
	}

	res, err := a.Ejecutar(context.Background(), EntradaAgente{ChatJID: "j", Instruccion: "x"}, transporteNulo{})
	if err == nil {
		t.Fatal("deberia cortar por limite")
	}
	if res.Vueltas != 5 {
		t.Errorf("vueltas=%d, queria 5", res.Vueltas)
	}
}

// un fallo del modelo se devuelve como error y se anota.
func TestAgenteModeloQueFalla(t *testing.T) {
	llm := &llmFalso{err: errors.New("sin red")}
	repo := &repoFalso{}
	a := &Agente{LLM: llm, Repo: repo, Herramientas: &ejecutorFalso{}}

	if _, err := a.Ejecutar(context.Background(), EntradaAgente{ChatJID: "j", Instruccion: "x"}, transporteNulo{}); err == nil {
		t.Fatal("deberia devolver error")
	}
	if len(repo.eventos) == 0 || repo.eventos[0].Tipo != modelos.EventoError {
		t.Error("no se anoto el error")
	}
}

// sin modelo configurado el turno falla claro, no se queda mudo.
func TestAgenteSinModelo(t *testing.T) {
	a := &Agente{}
	if _, err := a.Ejecutar(context.Background(), EntradaAgente{ChatJID: "j"}, transporteNulo{}); err == nil {
		t.Fatal("deberia fallar sin modelo")
	}
}

// el prompt que se manda incluye el contexto del turno.
func TestAgenteMandaContextoEnElPrompt(t *testing.T) {
	llm := &llmFalso{respuestas: []RespuestaLLM{{Texto: "ok"}}}
	a := &Agente{
		LLM:          llm,
		Repo:         &repoFalso{memoria: []string{"prefiere respuestas cortas"}},
		Herramientas: &ejecutorFalso{catalogo: []Habilidad{{Nombre: "schedules-and-watches"}}},
		NombreDueno:  "Isma",
	}

	if _, err := a.Ejecutar(context.Background(), EntradaAgente{ChatJID: "j", Instruccion: "hola"}, transporteNulo{}); err != nil {
		t.Fatalf("fallo: %v", err)
	}

	sistema := llm.mensajes[0][0].Contenido
	for _, esperado := range []string{"Rous ✨", "Isma", "prefiere respuestas cortas", "schedules-and-watches"} {
		if !strings.Contains(sistema, esperado) {
			t.Errorf("el prompt no menciona %q", esperado)
		}
	}
}

// en produccion el registro se arma por turno y a.Herramientas es nil. el
// catalogo tiene que salir del ejecutor del turno, no de a.Herramientas: si no,
// el prompt se queda sin mencionar ninguna habilidad y el agente nunca las lee.
func TestAgenteTomaElCatalogoDelEjecutorDelTurno(t *testing.T) {
	llm := &llmFalso{respuestas: []RespuestaLLM{{Texto: "ok"}}}
	ej := &ejecutorFalso{
		catalogo: []Habilidad{{Nombre: "calendar", Descripcion: "Planifica el dia."}},
	}
	a := &Agente{
		LLM:          llm,
		Repo:         &repoFalso{},
		Herramientas: nil, // como en produccion
		Registrar: func(ContextoHerramientas) EjecutorHerramientas {
			return ej
		},
	}

	if _, err := a.Ejecutar(context.Background(), EntradaAgente{ChatJID: "j", Instruccion: "hola"}, transporteNulo{}); err != nil {
		t.Fatalf("fallo: %v", err)
	}

	sistema := llm.mensajes[0][0].Contenido
	if !strings.Contains(sistema, "calendar") || !strings.Contains(sistema, "Planifica el dia.") {
		t.Errorf("el prompt no menciona la habilidad del ejecutor: %q", sistema)
	}
}

// el historial del chat entra como contexto y respeta quien hablo.
func TestAgenteIncluyeHistorial(t *testing.T) {
	llm := &llmFalso{respuestas: []RespuestaLLM{{Texto: "ok"}}}
	a := &Agente{
		LLM: llm,
		Repo: &repoFalso{mensajes: []modelos.Mensaje{
			{Texto: "oye", DesdeMi: false},
			{Texto: "dime", DesdeMi: true},
		}},
		Herramientas: &ejecutorFalso{},
	}

	if _, err := a.Ejecutar(context.Background(), EntradaAgente{ChatJID: "j", Instruccion: "nuevo"}, transporteNulo{}); err != nil {
		t.Fatalf("fallo: %v", err)
	}

	msgs := llm.mensajes[0]
	var usuarios, asistentes int
	for _, m := range msgs {
		switch m.Rol {
		case "user":
			usuarios++
		case "assistant":
			asistentes++
		}
	}
	if usuarios != 2 { // "oye" + la instruccion nueva
		t.Errorf("usuarios=%d, queria 2", usuarios)
	}
	if asistentes != 1 {
		t.Errorf("asistentes=%d, queria 1", asistentes)
	}
}

// el tope por turno corta de verdad. antes CosteUSD nunca se llenaba y el
// limite no podia saltar nunca.
func TestTopeDeGastoPorTurnoCorta(t *testing.T) {
	llm := &llmFalso{PrecioPorMillon: 1, respuestas: []RespuestaLLM{
		{Texto: "", TokensEntrada: 1_000_000, TokensSalida: 1_000_000,
			Llamadas: []LlamadaHerramienta{{ID: "1", Nombre: "x", Argumentos: "{}"}}},
		{Texto: "no deberia llegar aquí"},
	}}
	a := &Agente{
		LLM: llm, Repo: &repoFalso{}, Herramientas: &ejecutorFalso{},
		LimiteVueltas: 8, GastoMaximoUSD: 0.001, // tope bajisimo a proposito
	}

	res, err := a.Ejecutar(context.Background(), EntradaAgente{
		ChatJID: "j@s.whatsapp.net", Instruccion: "x", OwnerID: "d",
	}, transporteNulo{})
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if res.Vueltas != 1 {
		t.Errorf("vueltas=%d: el tope no corto", res.Vueltas)
	}
	// no se pidio una segunda respuesta al modelo
	if len(llm.mensajes) != 1 {
		t.Errorf("llamo al modelo %d veces", len(llm.mensajes))
	}
}

// sin precios el gasto es cero, pero el turno sigue funcionando.
func TestSinPreciosElTurnoSigue(t *testing.T) {
	llm := &llmFalso{respuestas: []RespuestaLLM{{Texto: "listo", TokensEntrada: 10, TokensSalida: 5}}}
	a := &Agente{LLM: llm, Repo: &repoFalso{}, Herramientas: &ejecutorFalso{}}

	res, err := a.Ejecutar(context.Background(), EntradaAgente{
		ChatJID: "j@s.whatsapp.net", Instruccion: "x", OwnerID: "d",
	}, transporteNulo{})
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if res.Respuesta != "listo" {
		t.Errorf("respuesta=%q", res.Respuesta)
	}
}

// TestAgenteCierraElTurnoCuandoSeAcabanLasVueltas: en produccion (turno 103) el
// agente creo la hoja, corrigio la pestaña, la escribio... y se quedo sin
// vueltas justo antes de entregar. el dueño no vio nada y el trabajo estaba
// hecho. ahora el turno siempre termina con una respuesta.
func TestAgenteCierraElTurnoCuandoSeAcabanLasVueltas(t *testing.T) {
	llm := &llmFalso{respuestas: []RespuestaLLM{
		{Llamadas: []LlamadaHerramienta{{ID: "c1", Nombre: "rota"}}},
		{Llamadas: []LlamadaHerramienta{{ID: "c2", Nombre: "rota"}}},
	}}
	a := &Agente{
		LLM:           llm,
		Repo:          &repoFalso{},
		Herramientas:  &ejecutorFalso{defs: []DefinicionHerramienta{{Nombre: "rota"}}},
		LimiteVueltas: 2,
	}

	res, err := a.Ejecutar(context.Background(), EntradaAgente{ChatJID: "j", Instruccion: "x"}, transporteNulo{})
	if err != nil {
		t.Fatalf("el turno no puede cerrarse en blanco: %v", err)
	}
	if res.Respuesta == "" {
		t.Error("el turno no dijo nada aunque habia trabajo hecho")
	}
	if res.Vueltas != 2 {
		t.Errorf("vueltas=%d, queria 2", res.Vueltas)
	}
	// la ultima llamada va SIN herramientas: solo puede contestar
	ultima := llm.mensajes[len(llm.mensajes)-1]
	if !strings.Contains(ultima[len(ultima)-1].Contenido, "Se acabó el presupuesto") {
		t.Errorf("la vuelta de cierre no pide la respuesta: %q", ultima[len(ultima)-1].Contenido)
	}
}

// TestElPromptDiceQueAppsHayConectadas: sin esto el modelo gasta una vuelta
// llamando a `apps` antes de cada accion, que es lo que hacia lento el turno.
func TestElPromptDiceQueAppsHayConectadas(t *testing.T) {
	llm := &llmFalso{respuestas: []RespuestaLLM{{Texto: "listo"}}}
	a := &Agente{
		LLM:          llm,
		Repo:         &repoFalso{},
		Apps:         &appsDelTurnoFalsas{},
		Herramientas: &ejecutorFalso{defs: []DefinicionHerramienta{{Nombre: "skills"}}},
	}

	if _, err := a.Ejecutar(context.Background(), EntradaAgente{ChatJID: "j", Instruccion: "x"}, transporteNulo{}); err != nil {
		t.Fatal(err)
	}

	sistema := llm.mensajes[0][0].Contenido
	if !strings.Contains(sistema, "Aplicaciones conectadas") {
		t.Error("el prompt no dice que apps hay conectadas")
	}
	if !strings.Contains(sistema, "googlesheets_crear_hoja") {
		t.Errorf("el prompt no nombra las acciones ya expuestas como herramientas")
	}
}

// appsDelTurnoFalsas es una app conectada con una accion.
type appsDelTurnoFalsas struct{}

func (appsDelTurnoFalsas) ListarApps(context.Context, string) ([]modelos.AppDelTurno, error) {
	return []modelos.AppDelTurno{{
		Slug:   "googlesheets",
		Nombre: "Google Sheets",
		Herramientas: []modelos.HerramientaDescubierta{{
			Nombre: "crear_hoja", Descripcion: "crea y llena una hoja",
		}},
	}}, nil
}

func (appsDelTurnoFalsas) LlamarApp(context.Context, string, string, string, map[string]any) (string, error) {
	return "ok", nil
}

// TestElPromptNoAnunciaComoHerramientaUnaAppEnorme.
//
// una app con 63 acciones se queda detras de `app_tool` (solo caben 24). el
// prompt la nombraba igual, con 24 acciones que NO son herramientas: el modelo
// las llamaba, no existian y el turno se gastaba en adivinar. medido en el
// turno 114 con Gmail de composio.
func TestElPromptNoAnunciaComoHerramientaUnaAppEnorme(t *testing.T) {
	llm := &llmFalso{respuestas: []RespuestaLLM{{Texto: "listo"}}}
	a := &Agente{
		LLM:          llm,
		Repo:         &repoFalso{},
		Apps:         &appsEnormes{},
		Herramientas: &ejecutorFalso{defs: []DefinicionHerramienta{{Nombre: "skills"}}},
	}

	if _, err := a.Ejecutar(context.Background(), EntradaAgente{ChatJID: "j", Instruccion: "x"}, transporteNulo{}); err != nil {
		t.Fatal(err)
	}

	sistema := llm.mensajes[0][0].Contenido
	if strings.Contains(sistema, "composio-gmail_enviar_correo") {
		t.Error("el prompt anuncia como herramienta una acción que está detrás de app_tool")
	}
	if !strings.Contains(sistema, "demasiadas para tenerlas una por una") {
		t.Error("el prompt no avisa de que hay que buscarlas")
	}
	if !strings.Contains(sistema, "`buscar_herramientas`") || !strings.Contains(sistema, "`app_tool`") {
		t.Errorf("el prompt no dice cómo llegar a ellas:\n%s", sistema)
	}
	if !strings.Contains(sistema, "63 acciones") {
		t.Error("el prompt no dice cuántas acciones tiene")
	}
}

// appsEnormes es una app con más acciones de las que caben como herramientas.
type appsEnormes struct{}

func (appsEnormes) ListarApps(context.Context, string) ([]modelos.AppDelTurno, error) {
	hs := make([]modelos.HerramientaDescubierta, 0, 63)
	for i := 0; i < 63; i++ {
		hs = append(hs, modelos.HerramientaDescubierta{
			Nombre: "accion_" + string(rune('a'+i%26)) + string(rune('a'+i/26)),
		})
	}
	return []modelos.AppDelTurno{{
		Slug: "composio-gmail", Nombre: "Gmail", Herramientas: hs,
	}}, nil
}

func (appsEnormes) LlamarApp(context.Context, string, string, string, map[string]any) (string, error) {
	return "ok", nil
}

// TestUnBuscadorGrandeSeQuedaDetrasDeAppTool.
//
// el buscador de composio son 22 acciones (caben por número) pero sus esquemas
// suman 42.000 caracteres: once mil tokens en cada turno. se quedan detrás de
// `app_tool` por tamaño, y el prompt tiene que decirlo igual que el registro.
func TestUnBuscadorGrandeSeQuedaDetrasDeAppTool(t *testing.T) {
	llm := &llmFalso{respuestas: []RespuestaLLM{{Texto: "listo"}}}
	a := &Agente{
		LLM:          llm,
		Repo:         &repoFalso{},
		Apps:         &appsGrandesPorTamano{},
		Herramientas: &ejecutorFalso{defs: []DefinicionHerramienta{{Nombre: "skills"}}},
	}

	if _, err := a.Ejecutar(context.Background(), EntradaAgente{ChatJID: "j", Instruccion: "x"}, transporteNulo{}); err != nil {
		t.Fatal(err)
	}

	sistema := llm.mensajes[0][0].Contenido
	if strings.Contains(sistema, "composio-search_web") {
		t.Error("anuncia como herramienta una acción que no cabe")
	}
	if !strings.Contains(sistema, "demasiadas para tenerlas una por una") {
		t.Errorf("no avisa:\n%s", sistema)
	}
}

// appsGrandesPorTamano: pocas acciones, esquemas enormes.
type appsGrandesPorTamano struct{}

func (appsGrandesPorTamano) ListarApps(context.Context, string) ([]modelos.AppDelTurno, error) {
	hs := make([]modelos.HerramientaDescubierta, 0, 22)
	for i := 0; i < 22; i++ {
		hs = append(hs, modelos.HerramientaDescubierta{
			Nombre:      "web",
			Esquema:     []byte(`{"type":"object","properties":{"query":{"type":"string"},"otro":{"type":"string"}}}`),
			Descripcion: strings.Repeat("x", 2000),
		})
	}
	return []modelos.AppDelTurno{{Slug: "composio-search", Nombre: "Composio Search", Herramientas: hs}}, nil
}

func (appsGrandesPorTamano) LlamarApp(context.Context, string, string, string, map[string]any) (string, error) {
	return "ok", nil
}

// Una vuelta vacia no es una respuesta: se le pide una vez mas, y si contesta,
// el turno entrega eso.
//
// En produccion (turno 125) el modelo devolvio texto vacio y sin herramientas,
// el turno cerro `done` con la respuesta en blanco y el dueño se quedo mirando
// una pantalla quieta, sin mensaje y sin error.
func TestUnaVueltaVaciaSeReintentaYNoCierraEnBlanco(t *testing.T) {
	llm := &llmFalso{respuestas: []RespuestaLLM{
		{Texto: ""},
		{Texto: "aquí está el resultado"},
	}}
	repo := &repoFalso{}
	a := &Agente{LLM: llm, Repo: repo, Herramientas: &ejecutorFalso{}}

	res, err := a.Ejecutar(context.Background(), EntradaAgente{ChatJID: "j", Instruccion: "hazlo"}, transporteNulo{})
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if res.Respuesta != "aquí está el resultado" {
		t.Errorf("respuesta=%q", res.Respuesta)
	}
	if res.Vueltas != 2 {
		t.Errorf("vueltas=%d, queria 2 (la vacia y la buena)", res.Vueltas)
	}
	// el empujon tiene que llegarle al modelo
	ultimo := llm.mensajes[len(llm.mensajes)-1]
	texto := ultimo[len(ultimo)-1].Contenido
	if !strings.Contains(texto, "No escribiste nada") {
		t.Errorf("no se le pidio otra vez: %q", texto)
	}
}

// Si se calla dos veces, el turno falla con un motivo. Un `done` vacio es peor:
// el dueño no distingue "no hizo nada" de "está roto".
func TestDosVueltasVaciasFallanElTurno(t *testing.T) {
	llm := &llmFalso{respuestas: []RespuestaLLM{{Texto: ""}, {Texto: "   "}}}
	a := &Agente{LLM: llm, Repo: &repoFalso{}, Herramientas: &ejecutorFalso{}}

	res, err := a.Ejecutar(context.Background(), EntradaAgente{ChatJID: "j", Instruccion: "hazlo"}, transporteNulo{})
	if err == nil {
		t.Fatalf("queria error, respuesta=%q", res.Respuesta)
	}
	if !strings.Contains(err.Error(), "no devolvio texto") {
		t.Errorf("error poco claro: %v", err)
	}
}

// El cierre por limite de vueltas pide el resultado, no la lista de pendientes.
//
// El texto anterior ("lo que ya hiciste y lo que quedó pendiente") es lo que
// devolvio el turno 126: «Pendiente: separar los estudiantes por carrera», es
// decir, el parte de guerra en vez del trabajo.
func TestElCierrePideElResultadoYNoLoQueFalta(t *testing.T) {
	llm := &llmFalso{respuestas: []RespuestaLLM{
		{Llamadas: []LlamadaHerramienta{{ID: "c1", Nombre: "skills", Argumentos: `{}`}}},
		{Llamadas: []LlamadaHerramienta{{ID: "c2", Nombre: "skills", Argumentos: `{}`}}},
		{Texto: "los nombres son A, B y C"},
	}}
	a := &Agente{
		LLM:           llm,
		Repo:          &repoFalso{},
		Herramientas:  &ejecutorFalso{defs: []DefinicionHerramienta{{Nombre: "skills"}}},
		LimiteVueltas: 2,
	}

	res, err := a.Ejecutar(context.Background(), EntradaAgente{ChatJID: "j", Instruccion: "hazlo"}, transporteNulo{})
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if res.Respuesta != "los nombres son A, B y C" {
		t.Errorf("respuesta=%q", res.Respuesta)
	}
	cierre := llm.mensajes[len(llm.mensajes)-1]
	texto := cierre[len(cierre)-1].Contenido
	if strings.Contains(texto, "quedó pendiente") {
		t.Errorf("el cierre sigue pidiendo la lista de pendientes: %q", texto)
	}
	if !strings.Contains(texto, "resultado que ya tienes") {
		t.Errorf("el cierre no pide el resultado: %q", texto)
	}
}
