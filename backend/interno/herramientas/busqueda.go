// history_search: buscar en la conversación propia.
//
// el dueno pregunta "qué te dije la semana pasada sobre X" o "en qué quedamos
// con Juan". sin esta herramienta, el agente solo ve el mensaje actual y los
// últimos del hilo: no puede acertar a recuperar algo concreto.
//
// dos consumidores comparten la misma búsqueda:
//   - el agente (history_search, aquí)
//   - la interfaz (/api/messages/search, el Ctrl+K del chat)
package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"ros/backend/interno/repositorios"
)

// Buscador es lo que history_search necesita: buscar mensajes del dueno.
// lo cumple repositorios.RepoAgente.
type Buscador interface {
	BuscarMensajes(ctx context.Context, ownerID, consulta string, limite int) ([]repositorios.ResultadoBusqueda, error)
}

// RegistrarBusqueda añade history_search.
func RegistrarBusqueda(r *Registro, ctx *Contexto) {
	r.Registrar(herramientaHistorial(ctx))
}

func herramientaHistorial(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre: "history_search",
		Descripcion: "Busca en la conversación con el dueño (sus mensajes y las respuestas pasadas). " +
			"Úsala antes de decir «no lo sé»: si el tema ya salió, está aquí.",
		Esquema: objeto(map[string]any{
			"q": texto("la consulta: una palabra, varias, o una frase exacta entre comillas"),
		}, "q"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Q string `json:"q"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendi los argumentos: %w", err)
			}
			q := strings.TrimSpace(in.Q)
			if q == "" {
				return "", errors.New("la consulta esta vacia")
			}
			if !ctx.tieneBusqueda() {
				return "", errors.New("no hay historial buscable en este turno")
			}
			res, err := ctx.Busqueda.BuscarMensajes(c, ctx.owner(), q, 20)
			if err != nil {
				return "", fmt.Errorf("la busqueda fallo: %w", err)
			}
			if len(res) == 0 {
				return "No encontré mensajes que coincidan. Prueba otra palabra.", nil
			}

			// formato compacto y legible por el modelo: fecha, quien dijo y
			// el fragmento con la coincidencia marcada
			var b strings.Builder
			dia := ""
			for _, r := range res {
				fecha := r.Creado.Format("2006-01-02 15:04")
				b.WriteString("- ")
				b.WriteString(fecha)
				b.WriteString(" ")
				if r.Papel == "user" {
					b.WriteString("[dueño]")
				} else {
					b.WriteString("[yo]")
				}
				b.WriteString(" ")
				// el headline trae el contexto del match marcado con < >
				if r.Snippet != "" {
					b.WriteString(strings.NewReplacer("<", "«", ">", "»").Replace(r.Snippet))
				} else {
					texto := r.Texto
					if len([]rune(texto)) > 300 {
						texto = string([]rune(texto)[:300]) + "…"
					}
					b.WriteString(texto)
				}
				b.WriteString("\n")
			}
			_ = dia
			return b.String(), nil
		},
	}
}

func (c *Contexto) tieneBusqueda() bool {
	if c.Busqueda == nil {
		return false
	}
	v := reflect.ValueOf(c.Busqueda)
	return v.Kind() != reflect.Ptr || !v.IsNil()
}
