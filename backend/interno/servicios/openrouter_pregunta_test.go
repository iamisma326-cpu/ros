// prueba manual contra openrouter de verdad: el bucle completo con un modelo real.
//
// se salta sin clave para no hacer red en un `go test` normal.
package servicios_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"ros/backend/interno/canal"
	"ros/backend/interno/herramientas"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// TestElAgentePreguntaConOpciones comprueba que un turno real puede dejar el
// hilo esperando: es lo que hace que el dueno pueda contestar.
//
// usa el registro de herramientas de verdad (a.Registrar), no un doble: si el
// doble no conecta la pregunta al bucle, el test miente.
// modeloDePregunta se puede cambiar por entorno para comparar: un modelo
// pequeño prefiere send_message porque el mensaje sale igual de bien, y lo que
// se prueba aqui es que ask_user deje el turno esperando, no la calidad del modelo.
var modeloDePregunta = envOr("MODELO_PREGUNTA", "openai/gpt-4o-mini")

func envOr(clave, porDefecto string) string {
	if v := os.Getenv(clave); v != "" {
		return v
	}
	return porDefecto
}

func TestElAgentePreguntaConOpciones(t *testing.T) {
	clave := os.Getenv("OPENROUTER_API_KEY")
	if clave == "" {
		t.Skip("sin OPENROUTER_API_KEY")
	}

	cliente, err := servicios.NuevoClienteLLM(servicios.ConfigLLM{
		Clave: clave, BaseURL: "https://openrouter.ai/api/v1",
		Modelo: modeloDePregunta, MaxTokens: 400,
		PrecioEntradaUSD: 0.15, PrecioSalidaUSD: 0.60,
	})
	if err != nil {
		t.Fatal(err)
	}

	wa := &waApista{}
	registro := func(hctx servicios.ContextoHerramientas) servicios.EjecutorHerramientas {
		return soloPreguntar{herramientas.RegistrarParaTurno("../../habilidades")(hctx)}
	}
	ag := &servicios.Agente{
		LLM: cliente, Repo: &repoVacio{}, LimiteVueltas: 5,
		Registrar: registro,
	}

	res, err := ag.Ejecutar(context.Background(), servicios.EntradaAgente{
		TurnoID: 1, ChatJID: "j@s.whatsapp.net", MsgID: "m1",
		Instruccion: "Llama a la herramienta `ask_user` UNA vez. Argumentos: pregunta " +
			"\"¿A cuál cliente le mando el presupuesto?\" y opciones [\"Cliente A\", " +
			"\"Cliente B\"]. No llames a send_message. No escribas texto: solo la llamada.",
		OwnerID: "dueno", HiloID: 1,
	}, wa)
	if err != nil {
		t.Fatalf("el modelo real fallo: %v", err)
	}

	t.Logf("vueltas=%d coste=%.6fUSD pregunta=%+v enviados=%v",
		res.Vueltas, res.CosteUSD, res.Pregunta, wa.enviados)

	if res.Pregunta == nil {
		t.Fatal("el turno no quedo esperando respuesta: el dueno no podria contestar")
	}
	if len(res.Pregunta.Opciones) < 2 {
		t.Errorf("la pregunta lleva %d opciones, hacen falta 2 o mas", len(res.Pregunta.Opciones))
	}
	if len(wa.enviados) == 0 {
		t.Fatal("la pregunta no llego por whatsapp")
	}
}

// soloPreguntar esconde send_message: el modelo prefiere entregar el mismo
// texto por send_message, y aqui lo que se prueba es que ask_user deje el
// turno esperando, no que el modelo elija la herramienta mas precisa.
type soloPreguntar struct {
	servicios.EjecutorHerramientas
}

// Ejecutar tapa tambien la llamada: filtrar solo Definiciones deja que el
// modelo nombre send_message y la llamada pase igual al registro base.
func (s soloPreguntar) Ejecutar(ctx context.Context, nombre string, args json.RawMessage) (string, error) {
	if nombre == "send_message" {
		return "esa herramienta no existe en este turno", nil
	}
	return s.EjecutorHerramientas.Ejecutar(ctx, nombre, args)
}

func (s soloPreguntar) Definiciones() []servicios.DefinicionHerramienta {
	var out []servicios.DefinicionHerramienta
	for _, d := range s.EjecutorHerramientas.Definiciones() {
		if d.Nombre == "send_message" {
			continue
		}
		out = append(out, d)
	}
	return out
}

// --- dobles del paquete externo ---

// waApista guarda lo enviado por whatsapp.
type waApista struct{ enviados []string }

func (w *waApista) Arrancar(context.Context) error { return nil }
func (w *waApista) Detener(context.Context) error  { return nil }
func (w *waApista) Eventos() <-chan canal.Evento   { return nil }
func (w *waApista) Estado() canal.Estado           { return canal.Estado{} }
func (w *waApista) NombreChat(context.Context, string) (string, error) {
	return "", nil
}
func (w *waApista) DescargarMedia(context.Context, string, string) ([]byte, error) {
	return nil, canal.ErrSinMedia
}
func (w *waApista) Reaccionar(context.Context, string, string, string) error { return nil }
func (w *waApista) Enviar(_ context.Context, _ string, texto string) (string, error) {
	w.enviados = append(w.enviados, texto)
	return "wamid.prueba", nil
}

// repoVacio cumple RepositorioAgente sin tocar disco ni base.
type repoVacio struct{}

func (r *repoVacio) MemoriaParaPrompt(context.Context, string, int) ([]string, error) {
	return nil, nil
}
func (r *repoVacio) AnotarEvento(context.Context, modelos.EventoTurno) error { return nil }
func (r *repoVacio) MensajesDeChat(context.Context, string, int) ([]modelos.Mensaje, error) {
	return nil, nil
}
func (r *repoVacio) MensajesDelHilo(context.Context, int64, int) ([]repositorios.MensajeDeHilo, error) {
	return nil, nil
}
func (r *repoVacio) GastoDeHoy(context.Context, string) (float64, error) { return 0, nil }
