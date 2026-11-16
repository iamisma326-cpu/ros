package servicios

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"crm-wa/backend/interno/canal"
	"crm-wa/backend/interno/modelos"
)

// transporteQueApistaAvisos guarda lo enviado al chat de aviso.
type transporteQueApistaAvisos struct {
	mu       sync.Mutex
	enviados []string
}

func (t *transporteQueApistaAvisos) Arrancar(context.Context) error { return nil }
func (t *transporteQueApistaAvisos) Detener(context.Context) error  { return nil }
func (t *transporteQueApistaAvisos) Eventos() <-chan canal.Evento   { return nil }
func (t *transporteQueApistaAvisos) Estado() canal.Estado           { return canal.Estado{} }
func (t *transporteQueApistaAvisos) NombreChat(context.Context, string) (string, error) {
	return "", nil
}
func (t *transporteQueApistaAvisos) DescargarMedia(context.Context, string, string) ([]byte, error) {
	return nil, errors.New("sin media")
}
func (t *transporteQueApistaAvisos) Reaccionar(context.Context, string, string, string) error {
	return nil
}
func (t *transporteQueApistaAvisos) Enviar(_ context.Context, chatJID, texto string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.enviados = append(t.enviados, chatJID+"|"+texto)
	return "wamid.aviso", nil
}

// TestProgramacionRotaAvisaAlDueno: un cron invalido no puede morir en silencio.
//
// la programacion sigue en la lista, el dueno cree que la vigilancia funciona
// y no se entera de que lleva dias sin ejecutarse.
func TestProgramacionRotaAvisaAlDueno(t *testing.T) {
	wa := &transporteQueApistaAvisos{}
	s := &ServicioProgramaciones{
		WA:        wa,
		ChatAviso: "dueno@s.whatsapp.net",
	}

	p := modelos.Programacion{
		ID: 7, Nombre: "vigilar bandeja", Cron: "esto no es un cron",
		Zona: "America/Lima", Instruccion: "mira la bandeja",
	}

	// se llama al aviso directamente: Revisar necesita base de datos
	s.avisarFallo(context.Background(), p, "su cron no es válido (campo de mas)")

	if len(wa.enviados) != 1 {
		t.Fatalf("esperaba un aviso y hubo %d", len(wa.enviados))
	}
	aviso := wa.enviados[0]
	if !strings.HasPrefix(aviso, "dueno@s.whatsapp.net|") {
		t.Errorf("el aviso no fue al chat configurado: %q", aviso)
	}
	if !strings.Contains(aviso, "vigilar bandeja") {
		t.Errorf("el aviso no dice que programacion fallo: %q", aviso)
	}
	if !strings.Contains(aviso, "cron") {
		t.Errorf("el aviso no lleva el motivo: %q", aviso)
	}
}

// TestSinChatAvisoNoSeMandaNada: sin destino no hay a quien avisar.
func TestSinChatAvisoNoSeMandaNada(t *testing.T) {
	wa := &transporteQueApistaAvisos{}
	s := &ServicioProgramaciones{WA: wa} // ChatAviso vacio

	s.avisarFallo(context.Background(), modelos.Programacion{ID: 1, Nombre: "x"}, "motivo")

	if len(wa.enviados) != 0 {
		t.Errorf("mando %d avisos sin chat configurado", len(wa.enviados))
	}
}

// TestRecortarNoRompeUnicode: un nombre con acentos no puede partirse a la mitad.
func TestRecortarNoRompeUnicode(t *testing.T) {
	largo := strings.Repeat("ñ", 400)
	corto := recortar(largo, 300)

	if len([]rune(corto)) != 301 { // 300 + el caracter de puntos suspensivos
		t.Errorf("recorto a %d runas, esperaba 301", len([]rune(corto)))
	}
	if !strings.HasSuffix(corto, "…") {
		t.Error("no marca que recorto")
	}

	// un texto corto pasa intacto
	if recortar("hola", 300) != "hola" {
		t.Error("cambio un texto que cabia")
	}
}

// TestTurnoProgramadoFallidoAvisa: nadie mira ese chat a las 3 de la mañana.
//
// un turno que viene de una programacion y falla deja la vigilancia muda: el
// dueno cree que sigue funcionando. el aviso va al chat de aviso, no al chat
// que se queria vigilar (que puede ser justo el que fallo).
func TestTurnoProgramadoFallidoAvisa(t *testing.T) {
	wa := &transporteQueApistaAvisos{}
	s := &ServicioTurnos{WA: wa, ChatAviso: "dueno@s.whatsapp.net"}

	s.avisarTurnoProgramadoFallido(context.Background(),
		"cliente@s.whatsapp.net", errors.New("el modelo devolvio 429"))

	if len(wa.enviados) != 1 {
		t.Fatalf("esperaba un aviso y hubo %d", len(wa.enviados))
	}
	aviso := wa.enviados[0]
	if !strings.HasPrefix(aviso, "dueno@s.whatsapp.net|") {
		t.Errorf("el aviso no fue al chat del dueno: %q", aviso)
	}
	if !strings.Contains(aviso, "429") {
		t.Errorf("el aviso no lleva el detalle: %q", aviso)
	}
}

// TestNoSeAvisaAlMismoChatQueFallo: si el destino es el chat golpeado, se
// calla. el dueno no necesita que le digan en el chat roto que el chat roto
// esta roto.
func TestNoSeAvisaAlMismoChatQueFallo(t *testing.T) {
	wa := &transporteQueApistaAvisos{}
	s := &ServicioTurnos{WA: wa, ChatAviso: "cliente@s.whatsapp.net"}

	s.avisarTurnoProgramadoFallido(context.Background(),
		"cliente@s.whatsapp.net", errors.New("fallo"))

	if len(wa.enviados) != 0 {
		t.Errorf("aviso al mismo chat que fallo: %d envios", len(wa.enviados))
	}
}
