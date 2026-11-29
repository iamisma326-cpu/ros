package servicios

import (
	"context"
	"strings"
	"time"
	"unicode"

	"ros/backend/interno/modelos"
)

// Las reglas de los agentes: quién atiende una conversación que acaba de
// empezar, y cuándo hay que pasar el turno a una persona.
//
// Son reglas deterministas, no del modelo: se evalúan siempre igual, con el
// mismo texto, y no gastan un token. Es lo que el plan llama «determinismo
// antes que modelo».

// Traspaso es el paso de una conversación de la IA a una persona.
type Traspaso struct {
	// Mensaje es lo que se le dice al cliente al pasar el turno.
	Mensaje string
	// PausarIA deja la conversación con el agente callado hasta que el dueño
	// la reactive a mano.
	PausarIA bool
	// AgenteID es el agente que se estaba callando, para poder anotarlo.
	AgenteID int64
	// Palabra es la que disparó el traspaso. Se guarda como motivo: sin ella,
	// «la IA dejó de contestar» no se puede explicar después.
	Palabra string
}

// EntradaEvaluada es lo que las reglas decidieron para un mensaje recién
// llegado.
type EntradaEvaluada struct {
	// AgenteAsignado es el agente que se asignó por los enrutadores o por sus
	// disparadores. 0 = la conversación ya tenía agente o ninguno coincidió.
	AgenteAsignado int64
	AgenteNombre   string
	// PausarConMotivo deja la conversación en la bandeja sin que conteste la
	// IA. Lo pide una regla de enrutador que manda el chat a una persona.
	PausarConMotivo string
	// Traspaso viene con valor cuando el texto pide una persona.
	Traspaso *Traspaso
	// Automatizaciones es lo que hicieron las reglas del dueño, en frases, para
	// poder anotarlo en la traza del turno.
	Automatizaciones []string
	// MensajeFueraDeHorario es lo que hay que contestarle al cliente cuando el
	// negocio está cerrado. Se manda una vez al día por chat, no en cada
	// mensaje: si no, el cliente recibe el mismo aviso seis veces seguidas.
	MensajeFueraDeHorario string
}

// HorarioDeAtencionRepo lee el horario configurado por el dueño.
type HorarioDeAtencionRepo interface {
	Leer(ctx context.Context, ownerID string) (modelos.HorarioDeAtencion, error)
}

// EnrutadorDeConversaciones decide, al entrar un mensaje, qué agente atiende
// el chat y si hay que pasar el turno a una persona. Lo cumple el servicio de
// agentes; nil = no hay reglas y todo funciona como antes.
type EnrutadorDeConversaciones interface {
	EvaluarEntrada(ctx context.Context, chatJID, texto string) (EntradaEvaluada, error)
}

// EvaluarEntrada aplica los disparadores y el handoff a un mensaje entrante.
//
// El orden importa: primero se decide quién atiende (si no hay nadie), y solo
// después se pregunta si ese agente quiere pasar el turno. Al revés, un chat
// nuevo evaluaría el handoff del agente por defecto y no del que acaba de
// activarse.
func (s *ServicioAgentes) EvaluarEntrada(ctx context.Context, chatJID, texto string) (EntradaEvaluada, error) {
	var salida EntradaEvaluada
	if s.Repo == nil || strings.TrimSpace(texto) == "" {
		return salida, nil
	}

	// 0. El horario. Se mira antes que nada: cerrado, el agente no opina.
	if s.Horarios != nil {
		horario, err := s.Horarios.Leer(ctx, s.OwnerID)
		if err == nil {
			if cerrado, motivo := CerradoAhora(horario, time.Now()); cerrado {
				salida.PausarConMotivo = motivo
				salida.MensajeFueraDeHorario = horario.Mensaje
				return salida, nil
			}
		}
	}

	// 0.5. Las automatizaciones del dueño. Van antes que los enrutadores
	// porque etiquetar puede ser justo lo que una regla necesita para decidir.
	// Y desde que absorbieron el reparto, una regla también puede elegir qué
	// agente contesta: la primera que lo decida gana.
	if s.Automatizaciones != nil {
		hechas, agenteDeRegla := s.Automatizaciones.Evaluar(ctx, chatJID, texto, estado.Etiquetas, time.Now())
		salida.Automatizaciones = hechas
		if agenteDeRegla != 0 && estado.AgenteID == nil {
			if err := s.Repo.Asignar(ctx, s.OwnerID, chatJID, agenteDeRegla); err != nil {
				return salida, err
			}
			estado.AgenteID = &agenteDeRegla
			salida.AgenteAsignado = agenteDeRegla
		}
	}

	estado, err := s.Repo.ConversacionParaEnrutar(ctx, chatJID)
	if err != nil {
		return salida, err
	}

	// 1. Las reglas del dueño. Mandan sobre todo lo demás, y una regla de
	// «a una persona» se aplica aunque el chat ya tenga agente: si no, un
	// chat escalado nunca podría volver a la bandeja.
	agenteDeRegla, pausar, aplicada, err := s.evaluarReglas(ctx, texto, estado.Etiquetas, time.Now())
	if err != nil {
		return salida, err
	}
	if pausar {
		salida.PausarConMotivo = "una regla pidió que atienda una persona"
		return salida, nil
	}
	if aplicada && estado.AgenteID == nil && agenteDeRegla != 0 {
		if err := s.Repo.Asignar(ctx, s.OwnerID, chatJID, agenteDeRegla); err != nil {
			return salida, err
		}
		estado.AgenteID = &agenteDeRegla
		salida.AgenteAsignado = agenteDeRegla
	}

	candidatos := 0
	// Un agente asignado a mano manda sobre las reglas: si no, el dueño no
	// podría corregir nunca una decisión de la automatización.
	if estado.AgenteID == nil {
		lista, err := s.Repo.CandidatosParaEnrutar(ctx, s.OwnerID)
		if err != nil {
			return salida, err
		}
		candidatos = len(lista)
		for _, a := range lista {
			if a.VersionPublicada == nil {
				continue
			}
			if !disparado(a.VersionPublicada.Disparadores, texto, estado.Etiquetas) {
				continue
			}
			if err := s.Repo.Asignar(ctx, s.OwnerID, chatJID, a.ID); err != nil {
				return salida, err
			}
			asignado := a.ID
			estado.AgenteID = &asignado
			salida.AgenteAsignado = a.ID
			salida.AgenteNombre = a.Nombre
			break
		}
	}

	// 2. El agente de caída del enrutador: lo que no encaja en ninguna regla
	// ni en ningún disparador.
	if estado.AgenteID == nil {
		caida, err := s.Repo.FallbackDe(ctx, s.OwnerID)
		if err != nil {
			return salida, err
		}
		if caida != nil {
			if err := s.Repo.Asignar(ctx, s.OwnerID, chatJID, *caida); err != nil {
				return salida, err
			}
			estado.AgenteID = caida
			salida.AgenteAsignado = *caida
		}
	}

	// Sin agente asignado y sin candidatos no hay handoff posible: no existe
	// ninguna versión publicada que lo declare. Ahorrarse la consulta importa
	// porque esto corre en cada mensaje que entra.
	if estado.AgenteID == nil && salida.AgenteAsignado == 0 && candidatos == 0 {
		return salida, nil
	}

	perfil, err := s.PerfilDeConversacion(ctx, chatJID)
	if err != nil {
		return salida, err
	}
	if perfil == nil || perfil.Detenido {
		return salida, nil
	}
	if t, hay := traspasoDe(perfil.Version.Handoff, texto); hay {
		t.AgenteID = perfil.AgenteID
		salida.Traspaso = &t
	}
	return salida, nil
}

// disparado dice si algún disparador de la versión coincide con el mensaje.
func disparado(disparadores map[string]any, texto string, etiquetas []string) bool {
	if len(disparadores) == 0 {
		return false
	}
	for _, clave := range listaDe(disparadores, "palabrasClave") {
		if contienePalabra(texto, clave) {
			return true
		}
	}
	// Las etiquetas se comparan enteras: «mayorista» no se activa con
	// «mayorista-premium». Una etiqueta es un estado del contacto, no una
	// palabra suelta en una frase.
	for _, buscada := range listaDe(disparadores, "etiquetas") {
		objetivo := normalizar(buscada)
		for _, tiene := range etiquetas {
			if normalizar(tiene) == objetivo {
				return true
			}
		}
	}
	return false
}

// traspasoDe dice si el handoff de una versión se activa con este texto.
func traspasoDe(handoff map[string]any, texto string) (Traspaso, bool) {
	if len(handoff) == 0 {
		return Traspaso{}, false
	}
	for _, clave := range listaDe(handoff, "palabrasClave") {
		if !contienePalabra(texto, clave) {
			continue
		}
		t := Traspaso{
			Mensaje:  cadenaDelMapa(handoff, "mensaje"),
			PausarIA: booleanoDelMapa(handoff, "pausarIA"),
			Palabra:  clave,
		}
		return t, true
	}
	return Traspaso{}, false
}

// listaDe saca una lista de strings de un mapa que vino de JSON. Los valores
// pueden llegar como []any (JSON), []string (si se armó en Go) o como una
// cadena separada por comas (lo que escribe la interfaz).
func listaDe(m map[string]any, clave string) []string {
	v, hay := m[clave]
	if !hay || v == nil {
		return nil
	}
	switch t := v.(type) {
	case []string:
		return limpiaLista(t)
	case []any:
		salida := make([]string, 0, len(t))
		for _, x := range t {
			if s, ok := x.(string); ok {
				salida = append(salida, s)
			}
		}
		return limpiaLista(salida)
	case string:
		return limpiaLista(strings.Split(t, ","))
	}
	return nil
}

func limpiaLista(lista []string) []string {
	salida := make([]string, 0, len(lista))
	for _, s := range lista {
		if s = strings.TrimSpace(s); s != "" {
			salida = append(salida, s)
		}
	}
	return salida
}

func cadenaDelMapa(m map[string]any, clave string) string {
	if s, ok := m[clave].(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func booleanoDelMapa(m map[string]any, clave string) bool {
	if b, ok := m[clave].(bool); ok {
		return b
	}
	return false
}

// contienePalabra busca una palabra o frase como palabra completa. Sin los
// límites, «precio» se activaría con «apreciado» y «hola» con «holanda».
func contienePalabra(texto, clave string) bool {
	hay := []rune(normalizar(texto))
	busca := []rune(normalizar(clave))
	if len(busca) == 0 || len(busca) > len(hay) {
		return false
	}
	for i := 0; i+len(busca) <= len(hay); i++ {
		if string(hay[i:i+len(busca)]) != string(busca) {
			continue
		}
		empieza := i == 0 || !letraONumero(hay[i-1])
		fin := i+len(busca) == len(hay) || !letraONumero(hay[i+len(busca)])
		if empieza && fin {
			return true
		}
	}
	return false
}

func letraONumero(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// normalizar deja el texto en minúsculas y sin tildes. Las reglas se escriben
// como las escribiría el dueño («¿precio?», «Precio») y así todas coinciden.
func normalizar(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case 'á', 'à', 'ä', 'â', 'ã':
			b.WriteRune('a')
		case 'é', 'è', 'ë', 'ê':
			b.WriteRune('e')
		case 'í', 'ì', 'ï', 'î':
			b.WriteRune('i')
		case 'ó', 'ò', 'ö', 'ô', 'õ':
			b.WriteRune('o')
		case 'ú', 'ù', 'ü', 'û':
			b.WriteRune('u')
		case 'ñ':
			b.WriteRune('n')
		case 'ç':
			b.WriteRune('c')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
