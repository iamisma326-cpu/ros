package transportes

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"ros/backend/interno/canal"
)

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

type mensajeMeta struct {
	From      string `json:"from"`
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"`
	Type      string `json:"type"`
	Text      struct {
		Body string `json:"body"`
	} `json:"text"`
	Context struct {
		ID string `json:"id"`
	} `json:"context"`
}

func MensajesDelWebhook(cuerpo []byte) (eventos []canal.Evento, descartados int, err error) {
	var sobre envoltorioWebhook
	if err := json.Unmarshal(cuerpo, &sobre); err != nil {
		return nil, 0, fmt.Errorf("json del webhook ilegible: %w", err)
	}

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
			descartados += len(cambio.Value.Statuses)
		}
	}

	return eventos, descartados, nil
}

func eventoDeMensaje(m mensajeMeta) (canal.Evento, bool) {
	if m.ID == "" || m.From == "" {
		return canal.Evento{}, false
	}

	texto := strings.TrimSpace(m.Text.Body)
	if texto == "" {
		return canal.Evento{}, false
	}

	if m.Type != "" && m.Type != "text" {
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
