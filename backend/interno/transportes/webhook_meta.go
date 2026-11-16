// webhook de meta: lo que llega cuando alguien escribe al numero.
//
// la forma es siempre la misma y esta anidada tres niveles:
//
//	{object, entry:[{id, changes:[{field:"messages", value:{...}}]}]}
//
// dentro de value puede haber messages[] (alguien escribio), statuses[]
// (acuses de entrega) o errors[]. aqui solo se traducen los mensajes; los
// acuses se ignoran a proposito hasta que se guarden (§4.3).
package transportes

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"crm-wa/backend/interno/canal"
)

// envoltorioWebhook es el sobre. se declara con las claves reales de meta.
type envoltorioWebhook struct {
	Object string `json:"object"`
	Entry  []struct {
		ID      string `json:"id"`
		Changes []struct {
			Field string `json:"field"`
			Value struct {
				MessagingProduct string `json:"messaging_product"`
				Metadata         struct {
					DisplayPhoneNumber string `json:"display_phone_number"`
					PhoneNumberID      string `json:"phone_number_id"`
				} `json:"metadata"`
				Contacts []struct {
					Profile struct {
						Name string `json:"name"`
					} `json:"profile"`
					WaID string `json:"wa_id"`
				} `json:"contacts"`
				Messages []mensajeMeta `json:"messages"`
				Statuses []struct {
					ID          string `json:"id"`
					Status      string `json:"status"`
					RecipientID string `json:"recipient_id"`
				} `json:"statuses"`
			} `json:"value"`
		} `json:"changes"`
	} `json:"entry"`
}

// mensajeMeta es un mensaje entrante. solo se usan los campos de texto; el
// resto (image, audio, document...) se reconoce y se descarta con log, que es
// lo mismo que hace hoy el camino de whatsmeow sin media.
type mensajeMeta struct {
	From      string `json:"from"`
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"` // segundos unix, como string
	Type      string `json:"type"`
	Text      struct {
		Body string `json:"body"`
	} `json:"text"`
	// contexto: cuando el mensaje cita a otro
	Context struct {
		ID string `json:"id"`
	} `json:"context"`
}

// MensajesDelWebhook traduce el cuerpo crudo a eventos del canal.
//
// devuelve tambien cuantos se descartaron para poder decirlo en el log: un
// webhook que llega y no produce nada es un sintoma, no un exito silencioso.
func MensajesDelWebhook(cuerpo []byte) (eventos []canal.Evento, descartados int, err error) {
	var sobre envoltorioWebhook
	if err := json.Unmarshal(cuerpo, &sobre); err != nil {
		return nil, 0, fmt.Errorf("json del webhook ilegible: %w", err)
	}

	// meta manda otros objetos (p.ej. cuenta) al mismo endpoint si se
	// suscriben mas campos. no es un error, simplemente no es un mensaje
	if sobre.Object != "" && sobre.Object != "whatsapp_business_account" {
		return nil, 0, nil
	}

	for _, entrada := range sobre.Entry {
		for _, cambio := range entrada.Changes {
			if cambio.Field != "messages" {
				continue
			}
			for _, m := range cambio.Value.Messages {
				ev, vale := eventoDeMensaje(m)
				if !vale {
					descartados++
					continue
				}
				eventos = append(eventos, ev)
			}
			// statuses se cuentan como descartados: hoy no se guardan
			descartados += len(cambio.Value.Statuses)
		}
	}

	return eventos, descartados, nil
}

// eventoDeMensaje traduce uno. devuelve false si no hay texto que guardar.
func eventoDeMensaje(m mensajeMeta) (canal.Evento, bool) {
	if m.ID == "" || m.From == "" {
		return canal.Evento{}, false
	}

	texto := strings.TrimSpace(m.Text.Body)
	if texto == "" {
		// imagen, audio, sticker... sin pie. se descarta igual que en whatsmeow
		return canal.Evento{}, false
	}

	if m.Type != "" && m.Type != "text" {
		// un tipo con cuerpo de texto que no es "text" no deberia existir;
		// si aparece, se prefiere no inventar y no guardarlo
		return canal.Evento{}, false
	}

	return canal.Evento{
		Tipo:      canal.EventoMensaje,
		MensajeID: m.ID,
		ChatJID:   usuarioAJID(m.From),
		AutorJID:  usuarioAJID(m.From),
		DesdeMi:   false,
		Texto:     texto,
	}, true
}

// usuarioAJID convierte el wa_id de meta (solo digitos) al jid de whatsapp,
// que es lo que ya usa la base para todos los chats. sin esto los mensajes de
// meta crearian conversaciones distintas de las mismas personas.
func usuarioAJID(waID string) string {
	waID = strings.TrimSpace(waID)
	if waID == "" {
		return ""
	}
	if strings.Contains(waID, "@") {
		return waID
	}
	return waID + "@s.whatsapp.net"
}

// MomentoDeTimestamp convierte los segundos unix que manda meta. si el campo
// viene vacio o roto, se usa ahora: es mejor un mensaje con hora aproximada
// que perderlo.
func MomentoDeTimestamp(ts string) time.Time {
	if ts == "" {
		return time.Now().UTC()
	}
	var segundos int64
	if _, err := fmt.Sscanf(ts, "%d", &segundos); err != nil || segundos <= 0 {
		return time.Now().UTC()
	}
	return time.Unix(segundos, 0).UTC()
}
