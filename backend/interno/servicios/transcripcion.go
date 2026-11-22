package servicios

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"time"
)

const (
	groqTranscripcionesURL   = "https://api.groq.com/openai/v1/audio/transcriptions"
	maximoErrorTranscripcion = 400
)

// Transcripcion convierte una nota de voz en texto con el endpoint
// OpenAI-compatible de Groq. No guarda nada: recibe el audio, lo manda y
// devuelve el texto. El audio sigue viviendo como adjunto del mensaje.
type Transcripcion struct {
	Clave   string
	Modelo  string
	Idioma  string
	URL     string
	Cliente *http.Client
}

func NuevaTranscripcion(clave, modelo, idioma string) *Transcripcion {
	modelo = strings.TrimSpace(modelo)
	if modelo == "" {
		modelo = "whisper-large-v3-turbo"
	}
	idioma = strings.TrimSpace(idioma)
	if idioma == "" {
		idioma = "es"
	}
	return &Transcripcion{
		Clave:  strings.TrimSpace(clave),
		Modelo: modelo,
		Idioma: idioma,
		URL:    groqTranscripcionesURL,
		Cliente: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (t *Transcripcion) Disponible() bool {
	return t != nil && strings.TrimSpace(t.Clave) != ""
}

// Transcribir manda el audio a Groq y devuelve el texto limpio. Reintenta una
// vez si Groq responde 429/5xx o si hay un corte de red; nunca ante un 4xx de
// petición, que no se arregla repitiendo.
func (t *Transcripcion) Transcribir(
	ctx context.Context,
	audio []byte,
	nombre string,
	tipo string,
) (string, error) {
	if !t.Disponible() {
		return "", errors.New("falta GROQ_API_KEY")
	}
	if len(audio) == 0 {
		return "", errors.New("el audio está vacío")
	}
	if strings.TrimSpace(nombre) == "" {
		nombre = "audio.webm"
	}
	if strings.TrimSpace(tipo) == "" {
		tipo = "application/octet-stream"
	}
	cliente := t.Cliente
	if cliente == nil {
		cliente = &http.Client{Timeout: 30 * time.Second}
	}

	var ultimo error
	for intento := 0; intento < 2; intento++ {
		texto, reintentar, err := t.unaVez(ctx, cliente, audio, nombre, tipo)
		if err == nil {
			return texto, nil
		}
		ultimo = err
		if !reintentar {
			break
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(time.Duration(300*(intento+1)) * time.Millisecond):
		}
	}
	return "", ultimo
}

func (t *Transcripcion) unaVez(
	ctx context.Context,
	cliente *http.Client,
	audio []byte,
	nombre string,
	tipo string,
) (texto string, reintentar bool, err error) {
	var cuerpo bytes.Buffer
	escritor := multipart.NewWriter(&cuerpo)

	cabecera := textproto.MIMEHeader{}
	disposicion := mime.FormatMediaType("form-data", map[string]string{
		"name":     "file",
		"filename": nombre,
	})
	if disposicion == "" {
		disposicion = `form-data; name="file"; filename="audio.webm"`
	}
	cabecera.Set("Content-Disposition", disposicion)
	cabecera.Set("Content-Type", tipo)
	parte, err := escritor.CreatePart(cabecera)
	if err != nil {
		return "", false, fmt.Errorf("no pude preparar el audio: %w", err)
	}
	if _, err := parte.Write(audio); err != nil {
		return "", false, fmt.Errorf("no pude preparar el audio: %w", err)
	}
	for campo, valor := range map[string]string{
		"model":           t.Modelo,
		"language":        t.Idioma,
		"response_format": "json",
		"temperature":     "0",
	} {
		if err := escritor.WriteField(campo, valor); err != nil {
			return "", false, fmt.Errorf("no pude preparar la petición: %w", err)
		}
	}
	if err := escritor.Close(); err != nil {
		return "", false, fmt.Errorf("no pude preparar la petición: %w", err)
	}

	peticion, err := http.NewRequestWithContext(ctx, http.MethodPost, t.URL, &cuerpo)
	if err != nil {
		return "", false, fmt.Errorf("no pude preparar la petición: %w", err)
	}
	peticion.Header.Set("Authorization", "Bearer "+t.Clave)
	peticion.Header.Set("Content-Type", escritor.FormDataContentType())
	peticion.Header.Set("Accept", "application/json")

	respuesta, err := cliente.Do(peticion)
	if err != nil {
		return "", true, fmt.Errorf("no pude conectar con Groq: %w", err)
	}
	defer respuesta.Body.Close()
	datos, _ := io.ReadAll(io.LimitReader(respuesta.Body, 1<<20))

	if respuesta.StatusCode < 200 || respuesta.StatusCode >= 300 {
		reintentar = respuesta.StatusCode == http.StatusTooManyRequests || respuesta.StatusCode >= 500
		return "", reintentar, fmt.Errorf(
			"Groq respondió %d: %s",
			respuesta.StatusCode,
			mensajeDeGroq(datos),
		)
	}

	var salida struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(datos, &salida); err != nil {
		return "", false, fmt.Errorf("respuesta inválida de Groq: %w", err)
	}
	texto = strings.TrimSpace(salida.Text)
	if texto == "" {
		return "", false, errors.New("Groq devolvió una transcripción vacía")
	}
	return texto, false, nil
}

func mensajeDeGroq(datos []byte) string {
	var salida struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(datos, &salida) == nil && strings.TrimSpace(salida.Error.Message) != "" {
		return recortarMensajeGroq(salida.Error.Message, maximoErrorTranscripcion)
	}
	return recortarMensajeGroq(strings.TrimSpace(string(datos)), maximoErrorTranscripcion)
}

func recortarMensajeGroq(texto string, maximo int) string {
	texto = strings.TrimSpace(texto)
	if texto == "" {
		return "sin detalle"
	}
	runas := []rune(texto)
	if len(runas) <= maximo {
		return texto
	}
	return string(runas[:maximo]) + "…"
}
