package servicios

import (
	"strings"
	"testing"

	openai "github.com/sashabaranov/go-openai"
)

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
