package servicios

import (
	"testing"
	"time"
)

func TestEsRecusaSoloConFrasesCompletas(t *testing.T) {
	bajas := []string{
		"baja",
		"Baja.",
		"BAJA!",
		"stop",
		"no me escribas mas",
		"No me escribas más",
		"no me escribas más, por favor",
		"baja por favor",
		"no quiero recibir mas mensajes",
		"darme de baja",
		"sacame de la lista",
		"  baja  ",
	}
	for _, texto := range bajas {
		if !EsRecusa(texto) {
			t.Errorf("%q es una baja y no se detecto", texto)
		}
	}

	// los falsos positivos son peores que los falsos negativos: silenciar a un
	// cliente que solo pedia otra cosa es un error que no se nota hasta que
	// reclama.
	noSonBajas := []string{
		"",
		"no",
		"hola",
		"no me escribas mas tarde a las 5",
		"bajame el precio",
		"baja el precio por favor",
		"dale, mandame la propuesta",
		"no me escribas mas de dos veces al dia",
		"quiero darme de baja del gimnasio",
		"stop the count",
		"el precio esta muy alto",
	}
	for _, texto := range noSonBajas {
		if EsRecusa(texto) {
			t.Errorf("%q NO es una baja y se tomo como tal", texto)
		}
	}
}

func TestEsGrupoDeWhatsApp(t *testing.T) {
	grupos := []string{"120363000000000000@g.us", "120363000000000000@G.US"}
	for _, jid := range grupos {
		if !EsGrupoDeWhatsApp(jid) {
			t.Errorf("%q deberia ser un grupo", jid)
		}
	}
	noSonGrupos := []string{"51999888777@s.whatsapp.net", "120363000000000000@newsletter", ""}
	for _, jid := range noSonGrupos {
		if EsGrupoDeWhatsApp(jid) {
			t.Errorf("%q NO es un grupo", jid)
		}
	}
}

func TestPuedeResponderNoPideTelefono(t *testing.T) {
	// responder dentro de un chat abierto no necesita el numero: se escribe al
	// jid. Exigirlo dejaria a Ros mudo con todos los contactos de antes de ayer.
	puede, motivo := PuedeResponder(ContactoParaDecidir{JID: "51999888777@s.whatsapp.net"})
	if !puede {
		t.Fatalf("deberia poder responder sin telefono, dijo: %q", motivo)
	}
}

func TestPuedeRecibirExigeTelefono(t *testing.T) {
	// una campania si lo necesita: sin E.164 no hay forma de deduplicar ni de
	// auditar a quien se le mando.
	puede, motivo := PuedeRecibir(ContactoParaDecidir{JID: "51999888777@s.whatsapp.net"})
	if puede || motivo != "sin telefono en formato E.164" {
		t.Fatalf("una campania no deberia salir sin telefono; dijo puede=%v motivo=%q", puede, motivo)
	}

	puede, motivo = PuedeRecibir(ContactoParaDecidir{
		JID:      "51999888777@s.whatsapp.net",
		Telefono: "+51999888777",
	})
	if !puede {
		t.Fatalf("con telefono deberia poder, dijo: %q", motivo)
	}
}

func TestElVetoTapaBloqueoYRecusa(t *testing.T) {
	ahora := time.Now()
	casos := []struct {
		nombre   string
		contacto ContactoParaDecidir
		motivo   string
	}{
		{"sin jid", ContactoParaDecidir{}, "sin contacto"},
		{"grupo", ContactoParaDecidir{JID: "120363000000000000@g.us"}, "el chat no es de una persona"},
		{"canal", ContactoParaDecidir{JID: "120363000000000000@newsletter"}, "el chat no es de una persona"},
		{"bloqueado", ContactoParaDecidir{JID: "51999888777@s.whatsapp.net", Bloqueado: true}, "el contacto esta bloqueado"},
		{"recusa", ContactoParaDecidir{JID: "51999888777@s.whatsapp.net", Recusa: &ahora}, "el contacto pidio no recibir mensajes"},
	}
	for _, caso := range casos {
		if puede, motivo := PuedeResponder(caso.contacto); puede || motivo != caso.motivo {
			t.Errorf("%s: esperaba (false, %q), obtuve (%v, %q)", caso.nombre, caso.motivo, puede, motivo)
		}
	}
}

func TestTelefonoE164(t *testing.T) {
	validos := []string{"+51999888777", "+34600123456", "+12345678", "+123456789012345"}
	for _, numero := range validos {
		if !TelefonoE164Valido(numero) {
			t.Errorf("%q deberia ser valido", numero)
		}
	}
	invalidos := []string{"", "51999888777", "+51 999 888 777", "+51-999-888-777", "+1234567", "+1234567890123456", "+abc12345", "++51999888777"}
	for _, numero := range invalidos {
		if TelefonoE164Valido(numero) {
			t.Errorf("%q NO deberia ser valido", numero)
		}
	}
}

func TestDecidirAlta(t *testing.T) {
	ahora := time.Now()

	if d := DecidirAlta("120363000000000000@g.us", false, nil, false); d.Crear || d.Motivo != MotivoGrupo {
		t.Errorf("un grupo no abre negocio: %+v", d)
	}
	if d := DecidirAlta("51999888777@s.whatsapp.net", true, nil, false); d.Crear || d.Motivo != MotivoOptout {
		t.Errorf("un bloqueado no abre negocio: %+v", d)
	}
	if d := DecidirAlta("51999888777@s.whatsapp.net", false, &ahora, false); d.Crear || d.Motivo != MotivoOptout {
		t.Errorf("quien pidio no recibir no abre negocio: %+v", d)
	}
	if d := DecidirAlta("51999888777@s.whatsapp.net", false, nil, true); d.Crear || d.Motivo != MotivoYaAbierto {
		t.Errorf("si ya hay negocio abierto no se crea otro: %+v", d)
	}
	if d := DecidirAlta("51999888777@s.whatsapp.net", false, nil, false); !d.Crear || d.Motivo != "" {
		t.Errorf("un numero nuevo deberia abrir negocio: %+v", d)
	}
}
