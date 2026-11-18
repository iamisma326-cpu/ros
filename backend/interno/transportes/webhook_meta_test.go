package transportes

import (
	"testing"
)

const textoEntrante = `{
  "object": "whatsapp_business_account",
  "entry": [{
    "id": "102290129340398",
    "changes": [{
      "field": "messages",
      "value": {
        "messaging_product": "whatsapp",
        "metadata": {"display_phone_number": "15550001111", "phone_number_id": "1234"},
        "contacts": [{"profile": {"name": "Ana"}, "wa_id": "51963931779"}],
        "messages": [{
          "from": "51963931779",
          "id": "wamid.ABC123",
          "timestamp": "1763200000",
          "type": "text",
          "text": {"body": "hola desde meta"}
        }]
      }
    }]
  }]
}`

func TestMensajesDelWebhookLeeUnTexto(t *testing.T) {
	eventos, descartados, err := MensajesDelWebhook([]byte(textoEntrante))
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if len(eventos) != 1 {
		t.Fatalf("esperaba 1 evento, hubo %d", len(eventos))
	}
	if descartados != 0 {
		t.Errorf("descartados=%d, esperaba 0", descartados)
	}

	ev := eventos[0]
	if ev.MensajeID != "wamid.ABC123" {
		t.Errorf("id=%q", ev.MensajeID)
	}
	if ev.Texto != "hola desde meta" {
		t.Errorf("texto=%q", ev.Texto)
	}
	if ev.ChatJID != "51963931779@s.whatsapp.net" {
		t.Errorf("chatJID=%q, queria con sufijo", ev.ChatJID)
	}
	if ev.DesdeMi {
		t.Error("un mensaje entrante no es desdeMi")
	}
}

func TestMensajesDelWebhookDescartaSinTexto(t *testing.T) {
	cuerpo := `{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages",
	  "value":{"messages":[{"from":"51963931779","id":"wamid.X","timestamp":"1763200000","type":"image"}]}}]}]}`

	eventos, descartados, err := MensajesDelWebhook([]byte(cuerpo))
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if len(eventos) != 0 {
		t.Fatalf("esperaba 0 eventos, hubo %d", len(eventos))
	}
	if descartados != 1 {
		t.Errorf("descartados=%d, esperaba 1", descartados)
	}
}

func TestMensajesDelWebhookIgnoraStatuses(t *testing.T) {
	cuerpo := `{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages",
	  "value":{"statuses":[{"id":"wamid.A","status":"delivered","recipient_id":"51963931779"}]}}]}]}`

	eventos, descartados, err := MensajesDelWebhook([]byte(cuerpo))
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if len(eventos) != 0 {
		t.Fatalf("un acuse no debe producir eventos, hubo %d", len(eventos))
	}
	if descartados != 1 {
		t.Errorf("descartados=%d, esperaba 1", descartados)
	}
}

func TestMensajesDelWebhookIgnoraOtrosCampos(t *testing.T) {
	cuerpo := `{"object":"whatsapp_business_account","entry":[{"changes":[
	  {"field":"account_update","value":{"x":1}},
	  {"field":"messages","value":{"messages":[]}}]}]}`

	eventos, _, err := MensajesDelWebhook([]byte(cuerpo))
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if len(eventos) != 0 {
		t.Fatalf("esperaba 0, hubo %d", len(eventos))
	}
}

func TestMensajesDelWebhookJSONRoto(t *testing.T) {
	if _, _, err := MensajesDelWebhook([]byte(`{no es json`)); err == nil {
		t.Fatal("json roto deberia dar error")
	}
}

func TestMensajesDelWebhookVarios(t *testing.T) {
	cuerpo := `{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages",
	  "value":{"messages":[
	    {"from":"51963931779","id":"wamid.1","timestamp":"1763200000","type":"text","text":{"body":"uno"}},
	    {"from":"51902667971","id":"wamid.2","timestamp":"1763200001","type":"text","text":{"body":"dos"}}
	  ]}}]}]}`

	eventos, _, err := MensajesDelWebhook([]byte(cuerpo))
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if len(eventos) != 2 {
		t.Fatalf("esperaba 2 eventos, hubo %d", len(eventos))
	}
	if eventos[0].Texto != "uno" || eventos[1].Texto != "dos" {
		t.Errorf("textos mal: %q / %q", eventos[0].Texto, eventos[1].Texto)
	}
}

func TestJidAUsuarioMeta(t *testing.T) {
	casos := map[string]string{
		"51934707514@s.whatsapp.net": "51934707514",
		"51934707514":                "51934707514",
		"+51934707514":               "51934707514",
		"120363410887782001@g.us":    "120363410887782001",
		"algo@lid":                   "",
		"":                           "",
	}
	for jid, esperado := range casos {
		if got := jidAUsuarioMeta(jid); got != esperado {
			t.Errorf("jidAUsuarioMeta(%q)=%q, queria %q", jid, got, esperado)
		}
	}
}

func TestMomentoDeTimestamp(t *testing.T) {
	if m := MomentoDeTimestamp("1763200000"); m.Year() == 1 {
		t.Error("un timestamp valido deberia dar fecha")
	}
	if m := MomentoDeTimestamp(""); m.IsZero() {
		t.Error("vacio deberia dar la hora actual")
	}
	if m := MomentoDeTimestamp("no-es-numero"); m.IsZero() {
		t.Error("roto deberia dar la hora actual")
	}
}
