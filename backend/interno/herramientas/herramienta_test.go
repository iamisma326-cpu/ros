package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ros/backend/interno/canal"
)

type envios struct {
	textos     []string
	reacciones []string
	err        error
	// sinID imita un transporte que no devuelve el id del mensaje
	sinID bool
}

func (e *envios) Arrancar(context.Context) error                     { return nil }
func (e *envios) Detener(context.Context) error                      { return nil }
func (e *envios) Eventos() <-chan canal.Evento                       { return nil }
func (e *envios) Estado() canal.Estado                               { return canal.Estado{} }
func (e *envios) NombreChat(context.Context, string) (string, error) { return "", nil }
func (e *envios) DescargarMedia(context.Context, string, string) ([]byte, error) {
	return nil, canal.ErrSinMedia
}

func (e *envios) Enviar(_ context.Context, _ string, texto string) (string, error) {
	if e.err != nil {
		return "", e.err
	}
	e.textos = append(e.textos, texto)
	if e.sinID {
		return "", nil
	}
	return "wamid.ok", nil
}

func (e *envios) Reaccionar(_ context.Context, _, _, emoji string) error {
	if e.err != nil {
		return e.err
	}
	e.reacciones = append(e.reacciones, emoji)
	return nil
}

func nuevoCtx(wa canal.Transporte) (*Contexto, *string, *string) {
	resp, estado := "", ""
	return &Contexto{
		ChatJID:   "51999@s.whatsapp.net",
		MsgID:     "wamid.original",
		WA:        wa,
		Respuesta: &resp,
		Estado:    &estado,
	}, &resp, &estado
}

func TestEnviarMandaYDejaLaRespuesta(t *testing.T) {
	wa := &envios{}
	ctx, resp, _ := nuevoCtx(wa)
	r := NuevoRegistro()
	RegistrarPrioritarias(r, ctx)

	salida, err := r.Ejecutar(context.Background(), "send_message",
		json.RawMessage(`{"texto":"hola"}`))
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if len(wa.textos) != 1 || wa.textos[0] != "hola" {
		t.Errorf("textos=%v", wa.textos)
	}
	if *resp != "hola" {
		t.Errorf("la respuesta no se guardo: %q", *resp)
	}
	if !strings.Contains(salida, "wamid.ok") {
		t.Errorf("salida=%q", salida)
	}
}

func TestEnviarConCanalVacioEnChatWebNoUsaWhatsApp(t *testing.T) {
	wa := &envios{}
	resp, estado := "", ""
	ctx := &Contexto{
		ChatJID:   "web:dueno",
		MsgID:     "m1",
		WA:        wa,
		Respuesta: &resp,
		Estado:    &estado,
	}
	r := NuevoRegistro()
	RegistrarPrioritarias(r, ctx)

	salida, err := r.Ejecutar(context.Background(), "send_message",
		json.RawMessage(`{"texto":"hola"}`))
	if err != nil {
		t.Fatalf("no debia fallar: %v", err)
	}
	if len(wa.textos) != 0 {
		t.Errorf("no debia enviar por whatsapp: %v", wa.textos)
	}
	if resp != "hola" {
		t.Errorf("la respuesta no se guardo: %q", resp)
	}
	if !strings.Contains(salida, "web") {
		t.Errorf("salida=%q", salida)
	}
}

func TestEnviarConCanalVacioEnChatWhatsAppUsaTransporte(t *testing.T) {
	wa := &envios{}
	ctx, resp, _ := nuevoCtx(wa)
	r := NuevoRegistro()
	RegistrarPrioritarias(r, ctx)

	if _, err := r.Ejecutar(context.Background(), "send_message",
		json.RawMessage(`{"texto":"hola"}`)); err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if len(wa.textos) != 1 {
		t.Errorf("debia enviar por whatsapp: %v", wa.textos)
	}
	if *resp != "hola" {
		t.Errorf("respuesta: %q", *resp)
	}
}

func TestEnviarRechazaVacio(t *testing.T) {
	ctx, _, _ := nuevoCtx(&envios{})
	r := NuevoRegistro()
	RegistrarPrioritarias(r, ctx)

	if _, err := r.Ejecutar(context.Background(), "send_message",
		json.RawMessage(`{"texto":"   "}`)); err == nil {
		t.Fatal("deberia rechazar un mensaje vacio")
	}
}

func TestPreguntarNumeraLasOpciones(t *testing.T) {
	wa := &envios{}
	ctx, _, _ := nuevoCtx(wa)
	r := NuevoRegistro()
	RegistrarPrioritarias(r, ctx)

	_, err := r.Ejecutar(context.Background(), "ask_user",
		json.RawMessage(`{"pregunta":"¿Cuál?","opciones":["uno","dos"]}`))
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	enviado := wa.textos[0]
	for _, esperado := range []string{"¿Cuál?", "1. uno", "2. dos"} {
		if !strings.Contains(enviado, esperado) {
			t.Errorf("el mensaje no incluye %q: %q", esperado, enviado)
		}
	}
}

func TestPreguntarExigeDosOpciones(t *testing.T) {
	ctx, _, _ := nuevoCtx(&envios{})
	r := NuevoRegistro()
	RegistrarPrioritarias(r, ctx)

	if _, err := r.Ejecutar(context.Background(), "ask_user",
		json.RawMessage(`{"pregunta":"¿sí o no?","opciones":["sí"]}`)); err == nil {
		t.Fatal("una pregunta con una sola opcion no es una pregunta")
	}
}

func TestReaccionarUsaElMensajeDelTurno(t *testing.T) {
	wa := &envios{}
	ctx, _, _ := nuevoCtx(wa)
	r := NuevoRegistro()
	RegistrarPrioritarias(r, ctx)

	if _, err := r.Ejecutar(context.Background(), "react_to_message",
		json.RawMessage(`{"emoji":"👍"}`)); err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if len(wa.reacciones) != 1 || wa.reacciones[0] != "👍" {
		t.Errorf("reacciones=%v", wa.reacciones)
	}
}

func TestReaccionarSinMensajeOrigen(t *testing.T) {
	ctx, _, _ := nuevoCtx(&envios{})
	ctx.MsgID = ""
	r := NuevoRegistro()
	RegistrarPrioritarias(r, ctx)

	if _, err := r.Ejecutar(context.Background(), "react_to_message",
		json.RawMessage(`{"emoji":"👍"}`)); err == nil {
		t.Fatal("sin mensaje de origen no se puede reaccionar")
	}
}

func TestEstadoSeAnotaSinEscribirEnWhatsapp(t *testing.T) {
	wa := &envios{}
	ctx, _, estado := nuevoCtx(wa)
	r := NuevoRegistro()
	RegistrarPrioritarias(r, ctx)

	if _, err := r.Ejecutar(context.Background(), "set_status",
		json.RawMessage(`{"texto":"buscando"}`)); err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if *estado != "buscando" {
		t.Errorf("estado=%q", *estado)
	}
	if len(wa.textos) != 0 {
		t.Errorf("no deberia enviar nada: %v", wa.textos)
	}
}

func TestHabilidadesListaYLee(t *testing.T) {
	base := t.TempDir()
	buena := filepath.Join(base, "schedules-and-watches")
	if err := os.MkdirAll(buena, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buena, "SKILL.md"), []byte("# guia"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(base, "vacia"), 0o755); err != nil {
		t.Fatal(err)
	}

	ctx, _, _ := nuevoCtx(&envios{})
	ctx.DirectorioHabilidades = base
	r := NuevoRegistro()
	RegistrarPrioritarias(r, ctx)

	listado, err := r.Ejecutar(context.Background(), "skills", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if !strings.Contains(listado, "schedules-and-watches") {
		t.Errorf("el listado no la incluye: %q", listado)
	}
	if strings.Contains(listado, "vacia") {
		t.Errorf("una carpeta sin SKILL.md no deberia listarse: %q", listado)
	}

	leido, err := r.Ejecutar(context.Background(), "skills",
		json.RawMessage(`{"nombre":"schedules-and-watches"}`))
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if leido != "# guia" {
		t.Errorf("leido=%q", leido)
	}
}

func TestHabilidadesNoEscapaDelDirectorio(t *testing.T) {
	base := t.TempDir()
	ctx, _, _ := nuevoCtx(&envios{})
	ctx.DirectorioHabilidades = base
	r := NuevoRegistro()
	RegistrarPrioritarias(r, ctx)

	for _, malo := range []string{"../../etc/passwd", "..", "a/b"} {
		if _, err := r.Ejecutar(context.Background(), "skills",
			json.RawMessage(`{"nombre":"`+malo+`"}`)); err == nil {
			t.Errorf("%q deberia rechazarse", malo)
		}
	}
}

func TestRegistroDeUnaHerramientaDesconocida(t *testing.T) {
	r := NuevoRegistro()
	if _, err := r.Ejecutar(context.Background(), "no-existe", nil); err == nil {
		t.Fatal("deberia fallar")
	}
}

func TestDefinicionesOrdenadas(t *testing.T) {
	r := NuevoRegistro()
	for _, n := range []string{"zeta", "alfa", "media"} {
		nombre := n
		r.Registrar(Herramienta{Nombre: nombre, Ejecutar: func(context.Context, json.RawMessage) (string, error) {
			return "", nil
		}})
	}

	defs := r.Definiciones()
	var nombres []string
	for _, d := range defs {
		nombres = append(nombres, d.Nombre)
	}
	if strings.Join(nombres, ",") != "alfa,media,zeta" {
		t.Errorf("orden=%v", nombres)
	}
}

func TestHerramientaConError(t *testing.T) {
	r := NuevoRegistro()
	r.Registrar(Herramienta{
		Nombre: "rota",
		Ejecutar: func(context.Context, json.RawMessage) (string, error) {
			return "", errors.New("se rompio")
		},
	})
	if _, err := r.Ejecutar(context.Background(), "rota", nil); err == nil {
		t.Fatal("deberia propagar el error")
	}
}
