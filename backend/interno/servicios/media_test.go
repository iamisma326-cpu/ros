package servicios

import (
	"context"
	"errors"
	"testing"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
)

func TestAEntradaAceptaMediaSinTexto(t *testing.T) {
	ev := canal.Evento{
		Tipo:        canal.EventoMensaje,
		MensajeID:   "wamid.FOTO",
		ChatJID:     "51934707514@s.whatsapp.net",
		AutorJID:    "51934707514@s.whatsapp.net",
		Texto:       "",
		MediaTipo:   canal.MediaImagen,
		MediaMIME:   "image/jpeg",
		MediaTamano: 2048,
	}

	mensaje, vale := AEntrada(ev)
	if !vale {
		t.Fatal("una foto sin pie debe guardarse")
	}
	if mensaje.Tipo != "imagen" {
		t.Errorf("tipo=%q, queria imagen", mensaje.Tipo)
	}
}

func TestAEntradaSigueDescartandoElVacio(t *testing.T) {
	ev := canal.Evento{
		Tipo:      canal.EventoMensaje,
		MensajeID: "x",
		ChatJID:   "51934707514@s.whatsapp.net",
	}
	if _, vale := AEntrada(ev); vale {
		t.Fatal("un mensaje vacio no debe guardarse")
	}
}

func TestAEntradaMediaConTexto(t *testing.T) {
	ev := canal.Evento{
		Tipo:      canal.EventoMensaje,
		MensajeID: "x",
		ChatJID:   "j",
		Texto:     "mira esto",
		MediaTipo: canal.MediaImagen,
		MediaMIME: "image/png",
	}
	mensaje, vale := AEntrada(ev)
	if !vale {
		t.Fatal("deberia guardarse")
	}
	if mensaje.Texto != "mira esto" {
		t.Errorf("texto=%q", mensaje.Texto)
	}
	if mensaje.Tipo != "imagen" {
		t.Errorf("tipo=%q", mensaje.Tipo)
	}
}

func TestAMedia(t *testing.T) {
	ev := canal.Evento{
		MensajeID:   "wamid.DOC",
		ChatJID:     "j",
		MediaTipo:   canal.MediaDocumento,
		MediaMIME:   "application/pdf",
		MediaNombre: "contrato.pdf",
		MediaTamano: 12345,
	}

	m, vale := AMedia(ev)
	if !vale {
		t.Fatal("deberia producir media")
	}
	if m.Tipo != "documento" || m.Nombre != "contrato.pdf" || m.Tamano != 12345 {
		t.Errorf("media mal: %+v", m)
	}
	if m.Contenido != nil {
		t.Error("no debe traer bytes")
	}
}

func TestAMediaSinAdjunto(t *testing.T) {
	if _, vale := AMedia(canal.Evento{MensajeID: "x", ChatJID: "j"}); vale {
		t.Fatal("un mensaje de texto no produce media")
	}
}

func TestAbrirNoDescargaDosVecesALaVez(t *testing.T) {
	s := &ServicioMedia{descargando: make(map[string]bool)}

	clave := "j|m"
	if !s.reclamar(clave) {
		t.Fatal("la primera debe pasar")
	}
	if s.reclamar(clave) {
		t.Fatal("la segunda debe rebotar")
	}
	if !s.reclamar("j|otro") {
		t.Fatal("otra clave debe pasar")
	}

	s.liberar(clave)
	if !s.reclamar(clave) {
		t.Fatal("tras liberar debe pasar")
	}
}

func TestGuardarSinRepoNoRompe(t *testing.T) {
	s := &ServicioMedia{}
	m := modelos.Media{MsgID: "x", ChatJID: "j", Tipo: "imagen"}
	if err := s.Guardar(context.Background(), m); err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
}

func TestPrecargarSinTransporte(t *testing.T) {
	n, err := (&ServicioMedia{}).Precargar(context.Background(), 10)
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if n != 0 {
		t.Errorf("bajados=%d", n)
	}
}

func TestAbrirConTransporteSinMedia(t *testing.T) {
	s := &ServicioMedia{descargando: make(map[string]bool), WA: &transporteSinMedia{}}
	if _, err := s.WA.DescargarMedia(context.Background(), "j", "m"); !errors.Is(err, canal.ErrSinMedia) {
		t.Fatalf("esperaba ErrSinMedia, dio %v", err)
	}
}

type transporteSinMedia struct{ transporteFalso }

func (t *transporteSinMedia) DescargarMedia(context.Context, string, string) ([]byte, error) {
	return nil, canal.ErrSinMedia
}
