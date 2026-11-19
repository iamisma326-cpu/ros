package servicios

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	openai "github.com/sashabaranov/go-openai"
)

// newServidorDeModelo levanta un proveedor de mentira que decide la respuesta
// mirando el cuerpo de la petición.
func newServidorDeModelo(t *testing.T, responder func(cuerpo string) (int, string)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cuerpo := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(cuerpo)
		codigo, salida := responder(string(cuerpo))
		w.Header().Set("content-type", "application/json")
		w.WriteHeader(codigo)
		_, _ = w.Write([]byte(salida))
	}))
}

// una imagen adjunta tiene que llegar como parte del mensaje, con el texto
// primero: es lo que hace que el modelo la vea en vez de contestar que no
// puede abrirla.
func TestLaImagenVaComoParteDelMensaje(t *testing.T) {
	convertidos := aMensajesOpenAI([]MensajeLLM{
		{Rol: "system", Contenido: "eres Rous"},
		{
			Rol: "user", Contenido: "que ves en la imagen",
			Imagenes: []ImagenLLM{{MIME: "image/png", Datos: []byte("\x89PNG\r\n")}},
		},
	})

	if len(convertidos) != 2 {
		t.Fatalf("esperaba 2 mensajes, hay %d", len(convertidos))
	}
	contenido := convertidos[1]
	if contenido.Content != "" {
		t.Errorf("con MultiContent el Content tiene que ir vacío, va %q", contenido.Content)
	}
	if len(contenido.MultiContent) != 2 {
		t.Fatalf("esperaba texto + imagen, hay %d partes", len(contenido.MultiContent))
	}
	if contenido.MultiContent[0].Text != "que ves en la imagen" {
		t.Errorf("la primera parte es %q", contenido.MultiContent[0].Text)
	}
	url := contenido.MultiContent[1].ImageURL
	if url == nil || !strings.HasPrefix(url.URL, "data:image/png;base64,") {
		t.Fatalf("la imagen no viaja como data url: %+v", url)
	}
	// el system prompt no se toca
	if convertidos[0].Content != "eres Rous" || len(convertidos[0].MultiContent) != 0 {
		t.Error("el mensaje de sistema cambió")
	}
}

// el modelo que no ve devuelve 400 hablando de imágenes; un 400 por otra cosa
// no puede hacer que se descarten las imágenes y se pierda la foto
func TestSoloSeReintentaCuandoElRechazoEsPorLaImagen(t *testing.T) {
	casos := []struct {
		mensaje string
		quiere  bool
	}{
		{"this model does not support image input", true},
		{"Invalid content type: image_url", true},
		{"the model does not support modality: image", true},
		{"maximum context length exceeded", false},
		{"invalid tool schema", false},
	}
	for _, caso := range casos {
		err := error(&openai.APIError{HTTPStatusCode: 400, Message: caso.mensaje})
		if obtuvo := elModeloNoVeImagenes(err); obtuvo != caso.quiere {
			t.Errorf("%q: obtuvo %v, quería %v", caso.mensaje, obtuvo, caso.quiere)
		}
	}
}

// el rechazo se recuerda: el segundo mensaje con foto no vuelve a pagar la
// llamada fallida. un modelo de texto puro rechazaría todas.
func TestNoSeGastaOtraLlamadaFallidaConElMismoModelo(t *testing.T) {
	var peticiones int
	var conImagen int
	srv := newServidorDeModelo(t, func(cuerpo string) (int, string) {
		peticiones++
		if strings.Contains(cuerpo, "image_url") {
			conImagen++
			return 400, `{"error":{"message":"the model does not support image input"}}`
		}
		return 200, `{"choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`
	})
	defer srv.Close()

	c, err := NuevoClienteLLM(ConfigLLM{Clave: "k", BaseURL: srv.URL, Modelo: "texto-puro"})
	if err != nil {
		t.Fatal(err)
	}
	mensaje := []MensajeLLM{{
		Rol: "user", Contenido: "que ves",
		Imagenes: []ImagenLLM{{MIME: "image/png", Datos: []byte("x")}},
	}}

	for i := 0; i < 2; i++ {
		if _, err := c.Completar(context.Background(), mensaje, nil); err != nil {
			t.Fatalf("vuelta %d: %v", i, err)
		}
	}
	if conImagen != 1 {
		t.Errorf("la imagen se mandó %d veces, esperaba solo la primera", conImagen)
	}
	if peticiones != 3 {
		t.Errorf("peticiones=%d, esperaba 3 (fallo, reintento y segunda vuelta sin imagen)", peticiones)
	}
}
