package controladores

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func montarAdjuntos(repo bool) http.Handler {
	r := chi.NewRouter()
	c := &ControladorAdjuntos{}
	if repo {
		c.Repo = nil // el repositorio real necesita base; aquí se prueba el borde
	}
	c.Rutas(r)
	return r
}

func peticionConArchivo(nombre, contenido string) *http.Request {
	cuerpo := &bytes.Buffer{}
	escritor := multipart.NewWriter(cuerpo)
	parte, _ := escritor.CreateFormFile("file", nombre)
	_, _ = parte.Write([]byte(contenido))
	_ = escritor.Close()
	peticion := httptest.NewRequest(http.MethodPost, "/api/uploads", cuerpo)
	peticion.Header.Set("Content-Type", escritor.FormDataContentType())
	return peticion
}

// sin repositorio se dice que no está configurado, en vez de un 500 opaco.
func TestSubirSinRepositorio(t *testing.T) {
	rec := httptest.NewRecorder()
	montarAdjuntos(false).ServeHTTP(rec, peticionConArchivo("nota.txt", "hola"))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("codigo %d", rec.Code)
	}
}

// un nombre con barras o comillas no puede romper la cabecera al bajarlo.
func TestNombreSeguro(t *testing.T) {
	casos := map[string]string{
		"../../etc/passwd":       "passwd",
		`C:\Users\isma\foto.jpg`: "foto.jpg",
		`mal"nombre.txt`:         "malnombre.txt",
		"   ":                    "archivo",
		"":                       "archivo",
	}
	for entrada, quiero := range casos {
		if salida := nombreSeguro(entrada); salida != quiero {
			t.Errorf("nombreSeguro(%q)=%q, queria %q", entrada, salida, quiero)
		}
	}
}

// el html y el svg se sirven como texto: abrirlos en una pestaña no debe
// ejecutar lo que traiga el archivo.
func TestMimeSeguroDegradaHTML(t *testing.T) {
	if mime := mimeSeguro("x.html", []byte("<html><script>alert(1)</script>"), "text/html"); !strings.HasPrefix(mime, "text/plain") {
		t.Errorf("html servido como %q", mime)
	}
	if mime := mimeSeguro("x.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), "image/svg+xml"); !strings.HasPrefix(mime, "text/plain") {
		t.Errorf("svg servido como %q", mime)
	}
	if mime := mimeSeguro("nota.txt", []byte("hola que tal"), ""); !strings.HasPrefix(mime, "text/plain") {
		t.Errorf("txt servido como %q", mime)
	}
}

// un tamaño legible, no bytes crudos.
func TestTamanoLegible(t *testing.T) {
	casos := map[int64]string{
		512:             "512 B",
		2048:            "2 KB",
		3 * 1024 * 1024: "3.0 MB",
	}
	for entrada, quiero := range casos {
		if salida := tamanoLegible(entrada); salida != quiero {
			t.Errorf("tamanoLegible(%d)=%q, queria %q", entrada, salida, quiero)
		}
	}
}

// solo lo que es texto se pega en el prompt; una imagen se anuncia sin fingir
// que se ve.
func TestNotaDeAdjuntos(t *testing.T) {
	c := &ControladorInterfaz{}
	if c.notaDeAdjuntos(context.Background(), nil) != "" {
		t.Error("sin adjuntos no debe haber nota")
	}
	if !esTexto("text/markdown") || esTexto("image/png") {
		t.Error("esTexto mal clasificado")
	}
}
