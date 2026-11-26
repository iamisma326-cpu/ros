package controladores

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

type ControladorMensajes struct {
	WA        canal.Transporte
	Mensajes  *repositorios.RepoMensajes
	Media     *repositorios.RepoMedia
	Contactos *servicios.ServicioContactos
	Difusor   *servicios.Difusor
}

func (c *ControladorMensajes) Rutas(r chi.Router) {
	r.Post("/api/mensajes", c.Enviar)
	r.Post("/api/mensajes/archivo", c.EnviarArchivo)
}

type peticionEnviar struct {
	ChatJID string `json:"chatJid"`
	Texto   string `json:"texto"`
}

func (c *ControladorMensajes) Enviar(w http.ResponseWriter, r *http.Request) {
	var p peticionEnviar
	if err := leerJSON(r, &p); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	if strings.TrimSpace(p.ChatJID) == "" || strings.TrimSpace(p.Texto) == "" {
		escribirError(w, http.StatusBadRequest, "chatJid y texto son obligatorios")
		return
	}
	if c.Contactos != nil {
		if puede, motivo := c.Contactos.PuedeEscribir(r.Context(), p.ChatJID); !puede {
			escribirError(w, http.StatusForbidden, motivo)
			return
		}
	}

	id, err := c.WA.Enviar(r.Context(), p.ChatJID, p.Texto)
	if err != nil {
		escribirError(w, http.StatusBadGateway, err.Error())
		return
	}

	if c.Mensajes != nil {
		guardado, _, err := c.Mensajes.Guardar(r.Context(), modelos.Mensaje{
			MsgID:       id,
			ChatJID:     p.ChatJID,
			AutorJID:    "",
			DesdeMi:     true,
			Momento:     timeNow(),
			Tipo:        "texto",
			Texto:       p.Texto,
			OrigenDatos: "envio",
		})
		if err != nil {
			escribirError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if c.Difusor != nil {
			c.Difusor.Publicar(servicios.Difusion{Tipo: "mensaje", Dato: map[string]any{
				"ID": guardado, "MsgID": id, "ChatJID": p.ChatJID,
				"DesdeMi": true, "Texto": p.Texto, "Tipo": "texto",
			}})
		}
	}

	escribirJSON(w, http.StatusOK, map[string]string{"id": id})
}

func (c *ControladorMensajes) EnviarArchivo(w http.ResponseWriter, r *http.Request) {
	if c.WA == nil {
		escribirError(w, http.StatusServiceUnavailable, "whatsapp no esta disponible")
		return
	}
	enviador, ok := c.WA.(canal.EnviadorDeArchivos)
	if !ok {
		escribirError(w, http.StatusNotImplemented, canal.ErrSinArchivos.Error())
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, topeAdjunto+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	chatJID := strings.TrimSpace(r.FormValue("chatJid"))
	if chatJID == "" {
		escribirError(w, http.StatusBadRequest, "chatJid es obligatorio")
		return
	}
	pie := strings.TrimSpace(r.FormValue("pie"))
	if utf8.RuneCountInString(pie) > 1024 {
		escribirError(w, http.StatusBadRequest, "el pie pasa de 1024 caracteres")
		return
	}
	if c.Contactos != nil {
		if puede, motivo := c.Contactos.PuedeEscribir(r.Context(), chatJID); !puede {
			escribirError(w, http.StatusForbidden, motivo)
			return
		}
	}

	archivo, cabecera, err := r.FormFile("archivo")
	if err != nil {
		escribirError(w, http.StatusBadRequest, "falta el archivo")
		return
	}
	defer archivo.Close()
	if cabecera.Size > topeAdjunto {
		escribirError(w, http.StatusRequestEntityTooLarge, "el archivo pasa de 25 MB")
		return
	}
	datos, err := io.ReadAll(io.LimitReader(archivo, topeAdjunto+1))
	if err != nil {
		escribirError(w, http.StatusBadRequest, "no pude leer el archivo")
		return
	}
	if len(datos) == 0 {
		escribirError(w, http.StatusBadRequest, "el archivo esta vacio")
		return
	}
	if int64(len(datos)) > topeAdjunto {
		escribirError(w, http.StatusRequestEntityTooLarge, "el archivo pasa de 25 MB")
		return
	}

	nombre := nombreSeguro(cabecera.Filename)
	mime := mimeSeguro(nombre, datos, cabecera.Header.Get("Content-Type"))
	tipo := "documento"
	switch {
	case strings.HasPrefix(mime, "image/"):
		tipo = "imagen"
	case strings.HasPrefix(mime, "audio/"):
		tipo = "audio"
	}

	id, err := enviador.EnviarArchivo(r.Context(), chatJID, nombre, mime, datos, pie)
	if err != nil {
		escribirError(w, http.StatusBadGateway, err.Error())
		return
	}

	if c.Mensajes != nil {
		guardado, _, err := c.Mensajes.Guardar(r.Context(), modelos.Mensaje{
			MsgID:       id,
			ChatJID:     chatJID,
			DesdeMi:     true,
			Momento:     timeNow(),
			Tipo:        tipo,
			Texto:       pie,
			Caption:     pie,
			OrigenDatos: "envio",
		})
		if err != nil {
			slog.Error("el archivo se envio pero no pude guardar el mensaje", "error", err, "msg", id)
			escribirError(w, http.StatusInternalServerError, "el archivo se envio, pero no pude guardarlo en el historial")
			return
		}
		if c.Media != nil {
			if err := c.Media.Guardar(r.Context(), modelos.Media{
				MsgID:   id,
				ChatJID: chatJID,
				Tipo:    tipo,
				MIME:    mime,
				Nombre:  nombre,
				Tamano:  int64(len(datos)),
			}); err != nil {
				slog.Warn("no pude guardar la ficha del archivo enviado", "error", err, "msg", id)
			} else if err := c.Media.GuardarBytes(r.Context(), chatJID, id, datos); err != nil {
				slog.Warn("no pude guardar los bytes del archivo enviado", "error", err, "msg", id)
			}
		}
		if c.Difusor != nil {
			c.Difusor.Publicar(servicios.Difusion{Tipo: "mensaje", Dato: map[string]any{
				"ID": guardado, "MsgID": id, "ChatJID": chatJID,
				"DesdeMi": true, "Texto": pie, "Tipo": tipo,
			}})
		}
	}

	escribirJSON(w, http.StatusOK, map[string]string{"id": id})
}

func timeNow() time.Time { return time.Now().UTC() }
