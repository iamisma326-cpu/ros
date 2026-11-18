// conversation_list: el indice de conversaciones del dueno.
//
// existe porque «¿cuantos chats tengo en Rous?» es una pregunta que el agente
// puede contestar mirando, y contestaba «no tengo acceso a la bandeja del CRM»:
// se inventaba un sistema que no existe en vez de decir que no sabia. contar
// conversaciones es justo lo que si puede hacer.
package herramientas

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"ros/backend/interno/repositorios"
)

// maximoConversacionesEnLaLista acota la respuesta: el indice entero puede
// tener decenas y esto se lo come el modelo en cada vuelta
const maximoConversacionesEnLaLista = 30

// RegistrarConversaciones añade el indice de conversaciones del dueno.
func RegistrarConversaciones(r *Registro, ctx *Contexto) {
	r.Registrar(Herramienta{
		Nombre: "conversation_list",
		Descripcion: "Lista las conversaciones (chats) del dueño en Rous, de la más reciente a la más " +
			"antigua, con título, fecha del último mensaje, cuántos mensajes tiene y si tiene algo sin " +
			"leer. Úsala para contar cuántas conversaciones hay o para decir cuáles son.",
		Esquema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"limite": map[string]any{
					"type":        "number",
					"description": "cuántas conversaciones devolver como máximo. por defecto 30",
				},
			},
		},
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			if ctx.Conversaciones == nil {
				return "", fmt.Errorf("no puedo leer las conversaciones ahora mismo")
			}
			var pedido struct {
				Limite float64 `json:"limite"`
			}
			if len(args) > 0 && string(args) != "null" {
				// un limite mal escrito no puede tumbar la herramienta: se
				// contesta con el de por defecto
				_ = json.Unmarshal(args, &pedido)
			}
			limite := int(pedido.Limite)
			if limite <= 0 || limite > maximoConversacionesEnLaLista {
				limite = maximoConversacionesEnLaLista
			}
			dueno := ctx.OwnerID
			if dueno == "" {
				dueno = "dueno"
			}
			nota := ""
			if ctx.Canal == "whatsapp" {
				nota = " (las conversaciones son las del chat web de Rous; este chat de WhatsApp no se lista)"
			}
			hilos, err := ctx.Conversaciones.HilosWeb(c, dueno, limite)
			if err != nil {
				return "", fmt.Errorf("no pude leer las conversaciones: %w", err)
			}
			return lineasConversaciones(hilos, ctx.HiloID, limite, nota), nil
		},
	})
}

// lineasConversaciones formatea el indice. la primera linea dice el total para
// que contar no dependa de cuantas quepan en la respuesta.
func lineasConversaciones(hilos []repositorios.HiloWeb, hiloActual int64, limite int, nota string) string {
	if len(hilos) == 0 {
		return "No hay ninguna conversación guardada en Rous todavía."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "El dueño tiene %d conversaciones en Rous%s:\n\n", len(hilos), nota)
	for i, h := range hilos {
		if i >= limite {
			fmt.Fprintf(&b, "… y %d más.\n", len(hilos)-limite)
			break
		}
		titulo := strings.TrimSpace(h.Titulo)
		if titulo == "" {
			titulo = "sin título"
		}
		marca := ""
		if h.ID == hiloActual {
			marca = " · es la que está abierta ahora"
		}
		var extras []string
		extras = append(extras, pluralMensajes(h.Mensajes), "último "+fechaCorta(h.Actualizado))
		if h.SinLeer > 0 {
			extras = append(extras, fmt.Sprintf("%d sin leer", h.SinLeer))
		}
		if h.Esperando {
			extras = append(extras, "te espera una respuesta")
		}
		fmt.Fprintf(&b, "%d. «%s» · %s%s\n", i+1, titulo, strings.Join(extras, " · "), marca)
	}
	return b.String()
}

func pluralMensajes(n int) string {
	if n == 1 {
		return "1 mensaje"
	}
	return fmt.Sprintf("%d mensajes", n)
}

// fechaCorta dice el dia y la hora sin zona: el dueno lee en su hora, y la
// zona ya viaja en el prompt del turno
func fechaCorta(t time.Time) string {
	if t.IsZero() {
		return "sin fecha"
	}
	return t.Local().Format("2006-01-02 15:04")
}
