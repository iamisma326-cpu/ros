package servicios

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"ros/backend/interno/modelos"
)

// Las acciones sobre varias conversaciones a la vez, reenviar un mensaje y
// armar el contexto que lee la sugerencia de IA.
//
// Todo esto vive aquí y no en el controlador porque cada una tiene una regla
// que hay que poder probar sin HTTP: qué se puede hacer en lote, qué mensajes
// se reenvían y qué se le enseña al modelo.

// AccionesEnLote son las que se pueden aplicar a un montón de chats de golpe.
// Asignar agente no está: un agente distinto por chat no es una acción en lote,
// es una decisión por chat, y esconderla detrás de un botón la vuelve un
// descuido.
var AccionesEnLote = map[string]string{
	"leido":     "marcar como leído",
	"pausar":    "pausar la IA",
	"reanudar":  "devolver la IA al chat",
	"archivar":  "archivar",
	"etiquetar": "añadir una etiqueta",
}

// ResultadoDeLote dice cuántos chats cambiaron y cuáles no, con su motivo. Un
// lote que falla a la mitad sin decirlo es peor que no haberlo intentado.
type ResultadoDeLote struct {
	Aplicados int           `json:"aplicados"`
	Fallos    []FalloDeLote `json:"fallos"`
}

type FalloDeLote struct {
	Chat   string `json:"chat"`
	Motivo string `json:"motivo"`
}

// EnLote aplica la misma acción a una lista de chats.
func (s *ServicioBandeja) EnLote(ctx context.Context, accion string, chats []string,
	valor string) (ResultadoDeLote, error) {

	accion = strings.ToLower(strings.TrimSpace(accion))
	if _, ok := AccionesEnLote[accion]; !ok {
		return ResultadoDeLote{}, errors.New("esa acción en lote no existe")
	}
	if len(chats) == 0 {
		return ResultadoDeLote{}, errors.New("no hay conversaciones seleccionadas")
	}
	if len(chats) > 500 {
		return ResultadoDeLote{}, errors.New("de 500 conversaciones para abajo")
	}

	var resultado ResultadoDeLote
	for _, chat := range chats {
		chat = strings.TrimSpace(chat)
		if chat == "" {
			continue
		}
		var err error
		switch accion {
		case "leido":
			err = s.MarcarLeido(ctx, chat)
		case "pausar":
			err = s.Pausar(ctx, chat, true, motivoDeLote(valor))
		case "reanudar":
			err = s.Pausar(ctx, chat, false, "")
		case "archivar":
			err = s.CambiarEstado(ctx, chat, "cerrada")
		case "etiquetar":
			if strings.TrimSpace(valor) == "" {
				return ResultadoDeLote{}, errors.New("falta la etiqueta")
			}
			// se suman a las que ya tenga, no las reemplazan: el lote no
			// puede borrar trabajo anterior.
			actuales, errEtiquetas := s.Repo.EtiquetasDe(ctx, chat)
			if errEtiquetas != nil {
				err = errEtiquetas
				break
			}
			_, err = s.GuardarEtiquetas(ctx, chat, sumaSinRepetir(actuales, valor))
		}
		if err != nil {
			resultado.Fallos = append(resultado.Fallos, FalloDeLote{Chat: chat, Motivo: err.Error()})
			continue
		}
		resultado.Aplicados++
	}
	return resultado, nil
}

func motivoDeLote(valor string) string {
	valor = strings.TrimSpace(valor)
	if valor == "" {
		return "pausada en lote"
	}
	return valor
}

// sumaSinRepetir añade una etiqueta a las existentes sin duplicarla.
func sumaSinRepetir(actuales []string, nueva string) []string {
	nueva = strings.TrimSpace(nueva)
	salida := make([]string, 0, len(actuales)+1)
	for _, etiqueta := range actuales {
		if etiqueta == nueva {
			return actuales
		}
		salida = append(salida, etiqueta)
	}
	if nueva != "" {
		salida = append(salida, nueva)
	}
	return salida
}

// ErrorDeReenvio explica por qué no se reenvió.
var ErrorDeReenvio = errors.New("solo se reenvían mensajes de texto")

// Reenviar copia un mensaje de texto de un chat a otro.
//
// Los archivos no se reenvían: el original vive en el disco del servidor con
// los datos del canal, y volver a subirlo a WhatsApp es un envío nuevo, no un
// reenvío. Decirlo es mejor que mandar un mensaje vacío.
func (s *ServicioBandeja) Reenviar(ctx context.Context, chatOrigen string, mensajeID int64,
	destino string) (string, error) {

	if s.Mensajes == nil || s.WA == nil {
		return "", errors.New("no se puede reenviar ahora mismo")
	}
	destino = strings.TrimSpace(destino)
	if destino == "" {
		return "", errors.New("falta el chat de destino")
	}

	original, err := s.Mensajes.PorID(ctx, chatOrigen, mensajeID)
	if err != nil {
		return "", fmt.Errorf("no encontré ese mensaje: %w", err)
	}
	texto := strings.TrimSpace(original.Texto)
	if texto == "" {
		texto = strings.TrimSpace(original.Caption)
	}
	if texto == "" {
		return "", ErrorDeReenvio
	}

	if s.Contactos != nil {
		if puede, motivo := s.Contactos.PuedeEscribir(ctx, destino); !puede {
			return "", errors.New(motivo)
		}
	}

	enviado, err := s.WA.Enviar(ctx, destino, texto)
	if err != nil {
		return "", err
	}
	msgID := enviado
	if msgID == "" {
		msgID = fmt.Sprintf("reenvio-%d", time.Now().UnixNano())
	}
	if _, _, errGuardar := s.Mensajes.Guardar(ctx, modelos.Mensaje{
		MsgID: msgID, ChatJID: destino, DesdeMi: true, Momento: time.Now().UTC(),
		Tipo: "texto", Texto: texto, OrigenDatos: "reenvio",
	}); errGuardar != nil {
		slog.Warn("el reenvío salió pero no pude guardarlo", "chat", destino, "error", errGuardar)
	}
	return msgID, nil
}

// TranscripcionDelChat arma el texto que lee la sugerencia: los últimos mensajes del
// chat, en orden, con quién dijo cada cosa.
//
// No se le pasa la ficha del contacto ni el historial de negocios: la
// sugerencia es «qué contesto a esto», no «qué sé de esta persona», y meter
// todo invita al modelo a inventar contexto que el dueño no ve.
func TranscripcionDelChat(mensajes []MensajeBandeja, limite int) string {
	if limite <= 0 || limite > 40 {
		limite = 15
	}
	if len(mensajes) > limite {
		mensajes = mensajes[len(mensajes)-limite:]
	}
	var lineas []string
	for _, m := range mensajes {
		texto := strings.TrimSpace(m.Texto)
		if texto == "" {
			texto = strings.TrimSpace(m.Caption)
		}
		if texto == "" {
			continue
		}
		quien := "Cliente"
		if m.DesdeMi {
			quien = "Nosotros"
		}
		lineas = append(lineas, quien+": "+texto)
	}
	return strings.Join(lineas, "\n")
}

// InstruccionDeSugerencia es el encargo que recibe el agente cuando el dueño
// pide una sugerencia. Va aquí, y no en el prompt del negocio, porque no es
// parte de la personalidad del agente: es una tarea concreta y temporal.
func InstruccionDeSugerencia(transcripcion string) string {
	return "Estas son las últimas líneas de una conversación de WhatsApp con un cliente:\n\n" +
		transcripcion + "\n\n" +
		"Escribe el próximo mensaje que mandaría el dueño del negocio. " +
		"Solo el mensaje: sin comillas, sin explicaciones y sin firmar. " +
		"Si lo que corresponde es una pregunta, hazla. Si no hay nada que contestar todavía, " +
		"escribe una sola línea con lo que falta saber."
}
