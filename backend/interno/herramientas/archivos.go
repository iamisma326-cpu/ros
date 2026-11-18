package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"

	"ros/backend/interno/canal"
)

const (
	topeArchivo = 25 << 20
)

func RegistrarArchivos(r *Registro, ctx *Contexto) {
	if ctx.WA == nil {
		return
	}
	if _, ok := ctx.WA.(canal.EnviadorDeArchivos); !ok {
		return
	}
	r.Registrar(herramientaCompartir(ctx))
}

func herramientaCompartir(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre: "share_file",
		Descripcion: "Envía un archivo por WhatsApp, con el contenido que escribas tú. " +
			"Úsala cuando el dueño pida algo para descargar o abrir fuera del chat (CSV, TXT, JSON).",
		Esquema: objeto(map[string]any{
			"nombre":    texto("nombre del archivo con extensión (ej: gastos.csv)"),
			"contenido": texto("el contenido completo del archivo, tal cual debe quedar"),
			"mime": enum([]string{
				"text/plain", "text/csv", "application/json", "text/markdown",
			}, "tipo del archivo; por defecto se deduce de la extensión"),
			"pie": texto("opcional: un mensaje corto que acompañe al archivo"),
		}, "nombre", "contenido"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Nombre    string `json:"nombre"`
				Contenido string `json:"contenido"`
				Mime      string `json:"mime"`
				Pie       string `json:"pie"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendi los argumentos: %w", err)
			}
			nombre := strings.TrimSpace(in.Nombre)
			if nombre == "" {
				return "", errors.New("falta el nombre del archivo")
			}
			if strings.ContainsAny(nombre, `/\`) || nombre == "." || nombre == ".." {
				return "", errors.New("el nombre no puede llevar barras")
			}
			if base := path.Base(nombre); base != nombre {
				nombre = base
			}
			datos := []byte(in.Contenido)
			if len(datos) == 0 {
				return "", errors.New("el archivo esta vacio")
			}
			if len(datos) > topeArchivo {
				return "", fmt.Errorf("el archivo pasa de %d MB", topeArchivo>>20)
			}

			canalTurno := ctx.Canal
			if canalTurno == "" {
				canalTurno = "web"
			}
			if canalTurno == "web" {
				return "", errors.New("en el chat web el archivo no tiene a donde entregarse")
			}

			mime := in.Mime
			if mime == "" {
				mime = mimeDeNombre(nombre)
			}

			enviador, ok := ctx.WA.(canal.EnviadorDeArchivos)
			if !ok {
				return "", canal.ErrSinArchivos
			}
			id, err := enviador.EnviarArchivo(c, ctx.ChatJID, nombre, mime, datos, strings.TrimSpace(in.Pie))
			if err != nil {
				return "", fmt.Errorf("no pude enviar el archivo: %w", err)
			}
			return fmt.Sprintf("enviado %s (%d bytes, id %s)", nombre, len(datos), id), nil
		},
	}
}

func mimeDeNombre(nombre string) string {
	switch strings.ToLower(path.Ext(nombre)) {
	case ".csv":
		return "text/csv"
	case ".json":
		return "application/json"
	case ".md":
		return "text/markdown"
	case ".html", ".htm":
		return "text/html"
	case ".pdf":
		return "application/pdf"
	default:
		return "text/plain"
	}
}
