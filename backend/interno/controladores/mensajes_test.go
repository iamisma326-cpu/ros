package controladores

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"ros/backend/interno/canal"
)

type transporteDePrueba struct {
	nombre string
	mime   string
	datos  []byte
	pie    string
	ch     chan canal.Evento
}

func (t *transporteDePrueba) Arrancar(context.Context) error { return nil }
func (t *transporteDePrueba) Detener(context.Context) error  { return nil }
func (t *transporteDePrueba) Eventos() <-chan canal.Evento {
	if t.ch == nil {
		t.ch = make(chan canal.Evento)
	}
	return t.ch
}
func (t *transporteDePrueba) Enviar(context.Context, string, string) (string, error) {
	return "texto-1", nil
}
func (t *transporteDePrueba) Estado() canal.Estado { return canal.Estado{} }
func (t *transporteDePrueba) NombreChat(context.Context, string) (string, error) {
	return "", nil
}
func (t *transporteDePrueba) Reaccionar(context.Context, string, string, string) error {
	return nil
}
func (t *transporteDePrueba) DescargarMedia(context.Context, string, string) ([]byte, error) {
	return nil, canal.ErrSinMedia
}
func (t *transporteDePrueba) EnviarArchivo(_ context.Context, _ string, nombre, mime string, datos []byte, pie string) (string, error) {
	t.nombre, t.mime, t.datos, t.pie = nombre, mime, datos, pie
	return "archivo-1", nil
}

func TestLaNotaDeVozLlegaComoAudioOgg(t *testing.T) {
	transporte := &transporteDePrueba{}
	controlador := &ControladorMensajes{WA: transporte}

	var cuerpo bytes.Buffer
	formulario := multipart.NewWriter(&cuerpo)
	if err := formulario.WriteField("chatJid", "51900000000@s.whatsapp.net"); err != nil {
		t.Fatal(err)
	}
	parte, err := formulario.CreateFormFile("archivo", "nota-de-voz.ogg")
	if err != nil {
		t.Fatal(err)
	}
	ogg := []byte{'O', 'g', 'g', 'S', 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 0}
	if _, err := parte.Write(ogg); err != nil {
		t.Fatal(err)
	}
	if err := formulario.Close(); err != nil {
		t.Fatal(err)
	}

	peticion := httptest.NewRequest(http.MethodPost, "/api/mensajes/archivo", &cuerpo)
	peticion.Header.Set("Content-Type", formulario.FormDataContentType())
	respuesta := httptest.NewRecorder()
	controlador.EnviarArchivo(respuesta, peticion)

	if respuesta.Code != http.StatusOK {
		t.Fatalf("codigo %d: %s", respuesta.Code, respuesta.Body.String())
	}
	if transporte.mime != "audio/ogg" {
		t.Fatalf("esperaba audio/ogg, llego %q", transporte.mime)
	}
	if transporte.pie != "" {
		t.Fatalf("el audio no lleva pie, llego %q", transporte.pie)
	}
	if !bytes.Equal(transporte.datos, ogg) {
		t.Fatalf("los bytes no llegaron intactos: %v", transporte.datos)
	}
}

func TestElArchivoSaleConSuNombreTipoYPie(t *testing.T) {
	transporte := &transporteDePrueba{}
	controlador := &ControladorMensajes{WA: transporte}

	var cuerpo bytes.Buffer
	formulario := multipart.NewWriter(&cuerpo)
	if err := formulario.WriteField("chatJid", "51900000000@s.whatsapp.net"); err != nil {
		t.Fatal(err)
	}
	if err := formulario.WriteField("pie", "  mira esto  "); err != nil {
		t.Fatal(err)
	}
	parte, err := formulario.CreateFormFile("archivo", "foto.png")
	if err != nil {
		t.Fatal(err)
	}
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	if _, err := parte.Write(png); err != nil {
		t.Fatal(err)
	}
	if err := formulario.Close(); err != nil {
		t.Fatal(err)
	}

	peticion := httptest.NewRequest(http.MethodPost, "/api/mensajes/archivo", &cuerpo)
	peticion.Header.Set("Content-Type", formulario.FormDataContentType())
	respuesta := httptest.NewRecorder()
	controlador.EnviarArchivo(respuesta, peticion)

	if respuesta.Code != http.StatusOK {
		t.Fatalf("codigo %d: %s", respuesta.Code, respuesta.Body.String())
	}
	if transporte.nombre != "foto.png" || transporte.mime != "image/png" || transporte.pie != "mira esto" {
		t.Fatalf("el archivo salio mal: %+v", transporte)
	}
	if !bytes.Equal(transporte.datos, png) {
		t.Fatalf("los bytes no llegaron intactos: %v", transporte.datos)
	}
}
