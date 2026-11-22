package servicios

import (
	"strings"
	"time"
)

// El veto de envío y la deteccion de "no me escribas mas".
//
// Es la parte mas delicada de la fase 2 y por eso es deterministica: un modelo
// de lenguaje puede ayudar a redactar, pero no puede decidir si alguien pidio
// que no se le escriba. Un falso positivo silencia a un cliente; un falso
// negativo le escribe a quien dijo basta. Por eso la deteccion es una lista
// cerrada de frases y el veto son tres columnas.

// ContactoParaDecidir es lo minimo que hace falta para vetar un envio. Se arma
// desde la ficha; no lleva el jid del chat para que la decision no dependa de
// donde se llama.
type ContactoParaDecidir struct {
	JID       string
	Telefono  string
	Bloqueado bool
	Recusa    *time.Time
}

// PuedeResponder es el veto minimo: contestar dentro de una conversacion que el
// contacto abrio. Exige que el chat sea de una persona y que nadie lo haya
// silenciado. No exige telefono: para responder se escribe al jid, y saber el
// numero es una comodidad, no un requisito.
func PuedeResponder(c ContactoParaDecidir) (bool, string) {
	if motivo := motivoBase(c); motivo != "" {
		return false, motivo
	}
	return true, ""
}

// PuedeRecibir es el veto completo, el que usan las campanias: ademas de lo
// anterior, sin telefono valido no se manda. Una campania sin numero E.164 no
// se puede deduplicar ni auditar, y "creo que era este" no es una audiencia.
func PuedeRecibir(c ContactoParaDecidir) (bool, string) {
	if motivo := motivoBase(c); motivo != "" {
		return false, motivo
	}
	if !TelefonoE164Valido(c.Telefono) {
		return false, "sin telefono en formato E.164"
	}
	return true, ""
}

// MotivoDeVetoParaCampania devuelve el CODIGO del veto, no la frase: es lo que
// se guarda en envio_destinatarios.motivo_exclusion y lo que suma la previa.
// Los codigos son los del check de la 0030, y un test comprueba que esta lista y
// PuedeRecibir dicen lo mismo para los cinco casos: dos formas de vetar que se
// desincronizan es como una campania le escribe a quien pidio la baja.
func MotivoDeVetoParaCampania(c ContactoParaDecidir) string {
	if !EsChatDePersona(c.JID) {
		// incluye el jid vacio: un contacto sin direccion tampoco es una persona
		return "grupo"
	}
	if c.Bloqueado {
		return "bloqueado"
	}
	if c.Recusa != nil {
		return "optout"
	}
	if !TelefonoE164Valido(c.Telefono) {
		return "sin_telefono"
	}
	return ""
}

func motivoBase(c ContactoParaDecidir) string {
	if strings.TrimSpace(c.JID) == "" {
		return "sin contacto"
	}
	if !EsChatDePersona(c.JID) {
		return "el chat no es de una persona"
	}
	if c.Bloqueado {
		return "el contacto esta bloqueado"
	}
	if c.Recusa != nil {
		return "el contacto pidio no recibir mensajes"
	}
	return ""
}

// EsGrupoDeWhatsApp reconoce solo los grupos. Se separa de EsChatDePersona
// porque apagar el agente en grupos no debe apagarlo tambien en canales o
// estados, que tienen su propio tratamiento.
func EsGrupoDeWhatsApp(jid string) bool {
	return strings.HasSuffix(strings.ToLower(strings.TrimSpace(jid)), "@g.us")
}

// EsChatDePersona distingue una conversacion de un grupo, un canal o un estado.
// Escribirle a un grupo "en nombre del negocio" es exactamente el error que
// convierte un embudo en spam.
func EsChatDePersona(jid string) bool {
	jid = strings.ToLower(strings.TrimSpace(jid))
	if jid == "" {
		return false
	}
	for _, sufijo := range []string{"@g.us", "@broadcast", "@newsletter"} {
		if strings.HasSuffix(jid, sufijo) {
			return false
		}
	}
	if jid == "status@broadcast" {
		return false
	}
	return true
}

// TelefonoE164Valido es la misma regla que el CHECK de la 0027 y que
// repositorios.telefonoE164. Tres veces la misma regla es a proposito: el CHECK
// es la red final, y estos dos avisan antes de intentarlo.
func TelefonoE164Valido(numero string) bool {
	if len(numero) < 9 || len(numero) > 16 {
		return false
	}
	if numero[0] != '+' {
		return false
	}
	for i := 1; i < len(numero); i++ {
		if numero[i] < '0' || numero[i] > '9' {
			return false
		}
	}
	return true
}

// fraseDeRecusa se compara contra el mensaje entero normalizado, o contra su
// principio seguido solo de cortesia ("baja por favor" tambien es baja).
var frasesDeRecusa = []string{
	"baja",
	"stop",
	"unsubscribe",
	"no me escribas mas",
	"no me escribas nunca mas",
	"no me escribas por favor",
	"no quiero recibir mas mensajes",
	"no quiero recibir mas",
	"no me contacten mas",
	"no me molesten mas",
	"darme de baja",
	"damelo de baja",
	"cancelar suscripcion",
	"sacame de la lista",
}

var cortesias = map[string]bool{
	"por favor":   true,
	"porfa":       true,
	"porfavor":    true,
	"gracias":     true,
	"mil gracias": true,
	"ok":          true,
	"ya":          true,
	"pues":        true,
	"nunca mas":   true,
	"y gracias":   true,
}

// EsRecusa dice si el texto es, por si solo, una peticion de baja.
//
// Deliberadamente conservador: "no me escribas mas tarde a las 5" no es una
// baja, es una preferencia horaria, y tratarla como baja perderia al cliente.
// Por eso hace falta la frase completa (o frase + cortesia) y no una busqueda de
// palabras sueltas.
func EsRecusa(texto string) bool {
	normalizado := normalizarTexto(texto)
	if normalizado == "" {
		return false
	}
	for _, frase := range frasesDeRecusa {
		if normalizado == frase {
			return true
		}
		if resto, corta := strings.CutPrefix(normalizado, frase+" "); corta {
			if cortesias[resto] {
				return true
			}
		}
	}
	return false
}

// normalizarTexto baja a minusculas, quita acentos y deja solo letras, numeros y
// espacios simples. Asi "¡Baja, por favor!" y "baja por favor" son lo mismo.
func normalizarTexto(texto string) string {
	texto = strings.ToLower(strings.TrimSpace(texto))
	var b strings.Builder
	b.Grow(len(texto))
	for _, r := range texto {
		switch r {
		case 'á', 'à', 'ä', 'â':
			b.WriteByte('a')
		case 'é', 'è', 'ë', 'ê':
			b.WriteByte('e')
		case 'í', 'ì', 'ï', 'î':
			b.WriteByte('i')
		case 'ó', 'ò', 'ö', 'ô':
			b.WriteByte('o')
		case 'ú', 'ù', 'ü', 'û':
			b.WriteByte('u')
		case 'ñ':
			b.WriteByte('n')
		case '¿', '¡', '.', ',', ';', ':', '!', '?', '"', '\'', '(', ')', '«', '»', '-', '…':
			b.WriteByte(' ')
		default:
			if r == '\n' || r == '\t' || r == '\r' {
				b.WriteByte(' ')
				continue
			}
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
