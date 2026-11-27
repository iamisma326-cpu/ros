package servicios

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"ros/backend/interno/repositorios"
)

// Los webhooks de salida.
//
// Se entregan con reintentos y con una firma HMAC del cuerpo. La firma no es
// adorno: la URL de un webhook viaja en un formulario y acaba en los registros
// del servidor, así que cualquiera que la vea podría mandar eventos falsos al
// CRM del dueño si el receptor no puede distinguirlos.

// Eventos que se publican. Una lista corta y concreta: un webhook de «todo»
// obliga al receptor a filtrar y le llega ruido que no pidió.
var EventosDeWebhook = map[string]string{
	"mensaje.entrante":   "llegó un mensaje de un cliente",
	"mensaje.saliente":   "salió un mensaje nuestro",
	"caso.abierto":       "una conversación quedó pendiente de una persona",
	"campania.terminada": "una campaña terminó de mandar",
	"turno.fallido":      "el agente no pudo responder",
}

type ServicioWebhooks struct {
	Repo    *repositorios.RepoWebhooks
	OwnerID string
	HTTP    *http.Client
	Clave   func() string // genera secretos; nil = secreto aleatorio normal
}

func NuevoServicioWebhooks(repo *repositorios.RepoWebhooks, ownerID string) *ServicioWebhooks {
	return &ServicioWebhooks{Repo: repo, OwnerID: ownerID, HTTP: &http.Client{Timeout: 15 * time.Second}}
}

func (s *ServicioWebhooks) Listar(ctx context.Context) ([]repositorios.Webhook, error) {
	return s.Repo.Listar(ctx, s.OwnerID)
}

// Crear valida la URL con el mismo filtro SSRF que las apps: un webhook que
// apunta a 127.0.0.1 es una forma de que el servidor se hable a sí mismo.
func (s *ServicioWebhooks) Crear(ctx context.Context, nombre, url string,
	eventos []string) (repositorios.Webhook, error) {

	nombre = strings.TrimSpace(nombre)
	url = strings.TrimSpace(url)
	if nombre == "" {
		return repositorios.Webhook{}, errors.New("el webhook necesita un nombre")
	}
	if _, err := URLPublicaValida(ctx, url); err != nil {
		return repositorios.Webhook{}, err
	}
	for _, evento := range eventos {
		if _, ok := EventosDeWebhook[evento]; !ok {
			return repositorios.Webhook{}, fmt.Errorf("el evento %q no existe", evento)
		}
	}
	return s.Repo.Crear(ctx, repositorios.Webhook{
		OwnerID: s.OwnerID, Nombre: nombre, URL: url,
		Secreto: secretoNuevo(), Eventos: eventos, Activo: true,
	})
}

func (s *ServicioWebhooks) Borrar(ctx context.Context, id int64) error {
	return s.Repo.Borrar(ctx, s.OwnerID, id)
}

func (s *ServicioWebhooks) CambiarActivo(ctx context.Context, id int64, activo bool) error {
	return s.Repo.CambiarActivo(ctx, s.OwnerID, id, activo)
}

func (s *ServicioWebhooks) Entregas(ctx context.Context, id int64, limite int) ([]repositorios.EntregaDeWebhook, error) {
	return s.Repo.Entregas(ctx, id, limite)
}

// Publicar anota el evento para cada webhook que lo escuche. No manda nada
// aquí: mandarlo en línea haría que un receptor lento frenara la conversación.
func (s *ServicioWebhooks) Publicar(ctx context.Context, evento string, datos map[string]any) {
	if s == nil || s.Repo == nil {
		return
	}
	cuerpo, err := json.Marshal(map[string]any{
		"evento":  evento,
		"momento": time.Now().UTC().Format(time.RFC3339),
		"ownerId": s.OwnerID,
		"datos":   datos,
	})
	if err != nil {
		slog.Error("no pude armar el cuerpo del webhook", "evento", evento, "error", err)
		return
	}
	if _, err := s.Repo.AnotarEntrega(ctx, s.OwnerID, evento, cuerpo); err != nil {
		slog.Error("no pude anotar el webhook", "evento", evento, "error", err)
	}
}

// EntregarPendientes manda lo que toca. Se llama desde un ticker.
func (s *ServicioWebhooks) EntregarPendientes(ctx context.Context) {
	if s == nil || s.Repo == nil {
		return
	}
	entregas, err := s.Repo.Pendientes(ctx, 20)
	if err != nil {
		slog.Error("no pude leer los webhooks pendientes", "error", err)
		return
	}
	for _, entrega := range entregas {
		webhook, err := s.Repo.PorID(ctx, s.OwnerID, entrega.WebhookID)
		if err != nil {
			_ = s.Repo.MarcarEntrega(ctx, entrega.ID, false, "el webhook ya no existe",
				time.Now().Add(24*time.Hour))
			continue
		}
		motivo := s.entregar(ctx, webhook, entrega)
		if motivo == "" {
			if err := s.Repo.MarcarEntrega(ctx, entrega.ID, true, "", time.Now()); err != nil {
				slog.Error("no pude marcar la entrega del webhook", "error", err)
			}
			continue
		}
		// 1, 2, 4, 8, 16 minutos: un receptor caído no se arregla insistiendo
		espera := time.Duration(1<<min(entrega.Intentos, 5)) * time.Minute
		if err := s.Repo.MarcarEntrega(ctx, entrega.ID, false, motivo,
			time.Now().Add(espera)); err != nil {
			slog.Error("no pude anotar el fallo del webhook", "error", err)
		}
	}
}

// entregar hace el POST y devuelve el motivo del fallo, o "" si salió bien.
func (s *ServicioWebhooks) entregar(ctx context.Context, webhook repositorios.Webhook,
	entrega repositorios.EntregaDeWebhook) string {

	cliente := s.HTTP
	if cliente == nil {
		cliente = &http.Client{Timeout: 15 * time.Second}
	}
	peticion, err := http.NewRequestWithContext(ctx, http.MethodPost, webhook.URL,
		bytes.NewReader(entrega.Cuerpo))
	if err != nil {
		return err.Error()
	}
	peticion.Header.Set("Content-Type", "application/json")
	peticion.Header.Set("X-Ros-Evento", entrega.Evento)
	peticion.Header.Set("X-Ros-Entrega", fmt.Sprintf("%d", entrega.ID))
	if webhook.Secreto != "" {
		peticion.Header.Set("X-Ros-Firma", FirmaDeWebhook(webhook.Secreto, entrega.Cuerpo))
	}

	respuesta, err := cliente.Do(peticion)
	if err != nil {
		return err.Error()
	}
	defer respuesta.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(respuesta.Body, 1<<16))
	if respuesta.StatusCode < 200 || respuesta.StatusCode > 299 {
		return fmt.Sprintf("el receptor respondió %d", respuesta.StatusCode)
	}
	return ""
}

// FirmaDeWebhook es el HMAC-SHA256 del cuerpo, en hexadecimal. Está en una
// función aparte porque el receptor tiene que poder reproducirla, y una firma
// que solo existe dentro del bucle de envío no se puede probar.
func FirmaDeWebhook(secreto string, cuerpo []byte) string {
	mac := hmac.New(sha256.New, []byte(secreto))
	mac.Write(cuerpo)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func secretoNuevo() string {
	datos := make([]byte, 24)
	if _, err := rand.Read(datos); err != nil {
		return ""
	}
	return hex.EncodeToString(datos)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
