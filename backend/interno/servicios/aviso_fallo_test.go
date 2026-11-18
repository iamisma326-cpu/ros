package servicios

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
)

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

func TestSinChatAvisoNoSeMandaNada(t *testing.T) {
	wa := &transporteQueApistaAvisos{}
	s := &ServicioProgramaciones{WA: wa}

	s.avisarFallo(context.Background(), modelos.Programacion{ID: 1, Nombre: "x"}, "motivo")

	if len(wa.enviados) != 0 {
		t.Errorf("mando %d avisos sin chat configurado", len(wa.enviados))
	}
}

func TestRecortarNoRompeUnicode(t *testing.T) {
	largo := strings.Repeat("ñ", 400)
	corto := recortar(largo, 300)

	if len([]rune(corto)) != 301 {
		t.Errorf("recorto a %d runas, esperaba 301", len([]rune(corto)))
	}
	if !strings.HasSuffix(corto, "…") {
		t.Error("no marca que recorto")
	}

	if recortar("hola", 300) != "hola" {
		t.Error("cambio un texto que cabia")
	}
}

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

func TestNoSeAvisaAlMismoChatQueFallo(t *testing.T) {
	wa := &transporteQueApistaAvisos{}
	s := &ServicioTurnos{WA: wa, ChatAviso: "cliente@s.whatsapp.net"}

	s.avisarTurnoProgramadoFallido(context.Background(),
		"cliente@s.whatsapp.net", errors.New("fallo"))

	if len(wa.enviados) != 0 {
		t.Errorf("aviso al mismo chat que fallo: %d envios", len(wa.enviados))
	}
}
