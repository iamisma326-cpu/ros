package servicios

import (
	"fmt"
	"maps"
	"net/mail"
	"strings"
	"unicode/utf8"
)

// Un correo de una palabra, sin asunto o con el asunto en mayúsculas es lo que
// más empuja a Gmail a mandarlo a spam. Estas funciones normalizan lo que manda
// el modelo antes de tocar la API: asunto siempre, saludo y despedida si
// faltan, y un mínimo de cuerpo para que el correo sea un correo de verdad.

const (
	minimoCuerpoCorreo = 15
	maximoAsuntoCorreo = 120
	maximoAsuntoAuto   = 60
)

var saludosDeCorreo = []string{
	"hola", "buenos días", "buenas tardes", "buenas noches", "buenas",
	"estimado", "estimada", "estimados", "estimadas",
	"querido", "querida", "saludos", "hello", "hi", "hey",
}

var despedidasDeCorreo = []string{
	"un saludo", "saludos", "gracias", "muchas gracias", "atentamente",
	"cordialmente", "abrazos", "besos", "nos vemos", "quedo atento",
	"quedo atenta", "hasta pronto", "buen día",
}

// PrepararCorreoNuevo valida el destinatario y devuelve asunto y cuerpo listos
// para enviar. Nunca deja el asunto vacío; si el cuerpo es demasiado corto
// devuelve un error explicable para que el agente lo reescriba en vez de
// mandar un «hola» que Gmail puede tratar como spam.
func PrepararCorreoNuevo(destinatario, asunto, cuerpo string) (string, string, string, error) {
	destinatario = strings.TrimSpace(destinatario)
	if err := ValidarDestinatarios(destinatario); err != nil {
		return "", "", "", err
	}

	cuerpo = LimpiarCuerpo(cuerpo)
	if utf8.RuneCountInString(cuerpo) < minimoCuerpoCorreo {
		return "", "", "", fmt.Errorf(
			"el cuerpo del correo es demasiado corto (%d caracteres) y así cae en spam: "+
				"escribe un correo de verdad con saludo, el motivo y una despedida",
			utf8.RuneCountInString(cuerpo))
	}

	asunto = LimpiarAsunto(asunto)
	if esAsuntoGenerico(asunto) {
		asunto = AsuntoDeCorreo(cuerpo)
	}
	return destinatario, asunto, CompletarCuerpo(cuerpo), nil
}

// PrepararRespuesta deja pasar cuerpos cortos («Gracias») porque dentro de un
// hilo ya existente el riesgo de spam es mucho menor.
func PrepararRespuesta(destinatario, cuerpo string) (string, string, error) {
	destinatario = strings.TrimSpace(destinatario)
	if err := ValidarDestinatarios(destinatario); err != nil {
		return "", "", err
	}
	cuerpo = LimpiarCuerpo(cuerpo)
	if cuerpo == "" {
		return "", "", fmt.Errorf("hace falta el cuerpo de la respuesta")
	}
	return destinatario, cuerpo, nil
}

func ValidarDestinatarios(direccion string) error {
	direccion = strings.TrimSpace(direccion)
	if direccion == "" {
		return fmt.Errorf("hace falta el destinatario")
	}
	if strings.ContainsAny(direccion, "\r\n") {
		return fmt.Errorf("el destinatario tiene un salto de línea")
	}
	if _, err := mail.ParseAddressList(direccion); err != nil {
		return fmt.Errorf("la dirección %q no es válida: %w", direccion, err)
	}
	return nil
}

func ValidarListaDeDestinatarios(direcciones []string) error {
	for _, d := range direcciones {
		if err := ValidarDestinatarios(d); err != nil {
			return err
		}
	}
	return nil
}

// LimpiarCuerpo quita caracteres invisibles, normaliza saltos y espacios y
// evita cadenas de líneas en blanco que los filtros miran con lupa.
func LimpiarCuerpo(cuerpo string) string {
	cuerpo = strings.ReplaceAll(cuerpo, "\r\n", "\n")
	cuerpo = strings.ReplaceAll(cuerpo, "\r", "\n")
	cuerpo = quitarInvisibles(cuerpo)
	cuerpo = strings.ReplaceAll(cuerpo, "\x00", "")
	lineas := strings.Split(cuerpo, "\n")
	salida := make([]string, 0, len(lineas))
	blancas := 0
	for _, linea := range lineas {
		linea = strings.TrimRight(linea, " \t")
		if strings.TrimSpace(linea) == "" {
			blancas++
			if blancas > 2 {
				continue
			}
			salida = append(salida, "")
			continue
		}
		blancas = 0
		salida = append(salida, linea)
	}
	return strings.TrimSpace(strings.Join(salida, "\n"))
}

// LimpiarAsunto deja un asunto de una línea, sin gritos ni invisibles. Si viene
// vacío, el llamador decide sacarlo del cuerpo.
func LimpiarAsunto(asunto string) string {
	asunto = quitarInvisibles(asunto)
	asunto = strings.NewReplacer("\r", " ", "\n", " ", "\t", " ").Replace(asunto)
	asunto = strings.Join(strings.Fields(asunto), " ")
	asunto = strings.TrimSpace(asunto)
	asunto = strings.Trim(asunto, " ,;:-")
	if asunto == "" {
		return ""
	}
	if esTodoMayusculas(asunto) {
		asunto = fraseCapitalizada(asunto)
	}
	return recortarEnPalabra(asunto, maximoAsuntoCorreo)
}

// AsuntoDeCorreo saca un asunto corto y concreto del primer renglón útil del
// cuerpo. Es la red de seguridad para que nunca salga un correo sin asunto.
func AsuntoDeCorreo(cuerpo string) string {
	for _, linea := range strings.Split(cuerpo, "\n") {
		limpia := strings.TrimSpace(linea)
		if limpia == "" {
			continue
		}
		limpia = quitarSaludoDelPrincipio(limpia)
		if limpia == "" {
			continue
		}
		if i := strings.IndexAny(limpia, ".!?"); i > 0 {
			limpia = limpia[:i]
		}
		limpia = strings.Trim(limpia, " \t,;:-")
		if esAsuntoGenerico(limpia) {
			continue
		}
		limpia = recortarEnPalabra(limpia, maximoAsuntoAuto)
		return fraseCapitalizada(limpia)
	}
	return "Mensaje de Rous"
}

// CompletarCuerpo añade saludo y despedida solo si faltan; no toca un correo
// que ya está bien escrito.
func CompletarCuerpo(cuerpo string) string {
	cuerpo = strings.TrimSpace(cuerpo)
	if cuerpo == "" {
		return cuerpo
	}
	if !empiezaConSaludo(cuerpo) {
		cuerpo = "Hola:\n\n" + cuerpo
	}
	if !tieneDespedida(cuerpo) {
		cuerpo = strings.TrimRight(cuerpo, "\n") + "\n\nUn saludo."
	}
	return cuerpo
}

func empiezaConSaludo(cuerpo string) bool {
	inicio := strings.ToLower(strings.TrimSpace(cuerpo))
	if len(inicio) > 40 {
		inicio = inicio[:40]
	}
	for _, saludo := range saludosDeCorreo {
		if strings.HasPrefix(inicio, saludo) {
			return true
		}
	}
	return false
}

func tieneDespedida(cuerpo string) bool {
	final := strings.ToLower(cuerpo)
	if len(final) > 200 {
		final = final[len(final)-200:]
	}
	for _, despedida := range despedidasDeCorreo {
		if strings.Contains(final, despedida) {
			return true
		}
	}
	return false
}

func quitarSaludoDelPrincipio(linea string) string {
	bajo := strings.ToLower(linea)
	for _, saludo := range saludosDeCorreo {
		if !strings.HasPrefix(bajo, saludo) {
			continue
		}
		resto := linea[len(saludo):]
		resto = strings.TrimLeft(resto, " \t,;:.!-")
		return strings.TrimSpace(resto)
	}
	return linea
}

func esAsuntoGenerico(asunto string) bool {
	bajo := strings.ToLower(strings.TrimSpace(asunto))
	switch bajo {
	case "", "hola", "buenas", "buenos días", "buenas tardes", "buenas noches",
		"saludos", "hey", "test", "prueba", "mensaje":
		return true
	}
	return false
}

func esTodoMayusculas(texto string) bool {
	letras, mayusculas := 0, 0
	for _, r := range texto {
		if r >= 'a' && r <= 'z' {
			letras++
		}
		if r >= 'A' && r <= 'Z' {
			letras++
			mayusculas++
		}
	}
	return letras >= 4 && mayusculas*10 >= letras*8
}

func fraseCapitalizada(texto string) string {
	texto = strings.TrimSpace(texto)
	if texto == "" {
		return texto
	}
	primera, tamanio := utf8.DecodeRuneInString(texto)
	resto := texto[tamanio:]
	return strings.ToUpper(string(primera)) + strings.ToLower(resto)
}

func recortarEnPalabra(texto string, maximo int) string {
	texto = strings.TrimSpace(texto)
	if utf8.RuneCountInString(texto) <= maximo {
		return texto
	}
	crudo := []rune(texto)
	corte := maximo
	for corte > 0 && crudo[corte] != ' ' {
		corte--
	}
	if corte == 0 {
		corte = maximo
	}
	return strings.TrimSpace(string(crudo[:corte]))
}

func quitarInvisibles(texto string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\u200b', '\u200c', '\u200d', '\u2060', '\ufeff':
			return -1
		}
		return r
	}, texto)
}

// NormalizarArgumentosGmail aplica las mismas reglas a las acciones de Gmail de
// Composio, que son las que se usan mientras no esté conectado el Gmail propio.
func NormalizarArgumentosGmail(herramienta string, argumentos map[string]any) (map[string]any, error) {
	copia := maps.Clone(argumentos)
	if copia == nil {
		copia = map[string]any{}
	}

	switch strings.ToLower(strings.TrimSpace(herramienta)) {
	case "send_email", "create_email_draft":
		return normalizarEnvioGmail(copia)
	case "reply_to_thread":
		cuerpo := textoDeMapa(copia, "message_body")
		destino := textoDeMapa(copia, "recipient_email")
		if destino == "" {
			destino = textoDeMapa(copia, "to")
		}
		destino, limpio, err := PrepararRespuesta(destino, cuerpo)
		if err != nil {
			return nil, err
		}
		copia["recipient_email"] = destino
		copia["message_body"] = limpio
		if err := validarCopiasGmail(copia); err != nil {
			return nil, err
		}
		copia["include_signature"] = true
	}
	return copia, nil
}

func normalizarEnvioGmail(argumentos map[string]any) (map[string]any, error) {
	destino := textoDeMapa(argumentos, "recipient_email")
	if destino == "" {
		destino = textoDeMapa(argumentos, "to")
	}
	asunto := textoDeMapa(argumentos, "subject")
	cuerpo := textoDeMapa(argumentos, "body")
	esHTML, _ := argumentos["is_html"].(bool)

	if esHTML {
		if strings.TrimSpace(cuerpo) == "" {
			return nil, fmt.Errorf("hace falta el cuerpo del correo")
		}
		if err := ValidarDestinatarios(destino); err != nil {
			return nil, err
		}
		asunto = LimpiarAsunto(asunto)
		if asunto == "" {
			asunto = AsuntoDeCorreo(textoPlanoDeHTML(cuerpo))
		}
	} else {
		limpioDestino, limpioAsunto, limpioCuerpo, err := PrepararCorreoNuevo(destino, asunto, cuerpo)
		if err != nil {
			return nil, err
		}
		destino, asunto, cuerpo = limpioDestino, limpioAsunto, limpioCuerpo
	}

	if err := validarCopiasGmail(argumentos); err != nil {
		return nil, err
	}
	argumentos["recipient_email"] = destino
	argumentos["subject"] = asunto
	argumentos["body"] = cuerpo
	// La firma configurada en Gmail da señales normales de un correo humano.
	argumentos["include_signature"] = true
	return argumentos, nil
}

func validarCopiasGmail(argumentos map[string]any) error {
	for _, campo := range []string{"cc", "bcc", "extra_recipients"} {
		lista, ok := argumentos[campo].([]any)
		if !ok {
			continue
		}
		for _, v := range lista {
			if err := ValidarDestinatarios(fmt.Sprint(v)); err != nil {
				return err
			}
		}
	}
	return nil
}

func textoDeMapa(datos map[string]any, campo string) string {
	v, _ := datos[campo].(string)
	return strings.TrimSpace(v)
}
