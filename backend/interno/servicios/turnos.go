// turnos: la cola y el drenaje.
//
// un mensaje encola un turno; un solo trabajador lo reclama y lo ejecuta. el
// estado vive en la base, no en memoria, para que un reinicio no pierda
// trabajo pendiente (§15.7, §15.8).
package servicios

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// AvisosTope recuerda si ya se aviso hoy del tope de gasto.
//
// es una interfaz para que el servicio no dependa de como se guarda: con la
// tabla preferences basta hoy.
type AvisosTope interface {
	AvisoTopeEnviado(ctx context.Context, clave, zona string) (bool, error)
	MarcarAvisoTope(ctx context.Context, clave, zona string) error
}

// ServicioTurnos encola y ejecuta turnos.
type ServicioTurnos struct {
	Repo *repositorios.RepoAgente
	WA   canal.Transporte
	// Armar prepara el agente de un turno. es una funcion porque el agente
	// necesita el ejecutor de herramientas, que depende del turno.
	Armar func() *Agente

	// OwnerID es de quien es la memoria y el tope de gasto
	OwnerID string
	// GastoMaximoDiarioUSD corta el agente si se pasa (§15.9)
	GastoMaximoDiarioUSD float64
	// Zona decide cuando cambia el dia para el tope
	Zona string
	// Aviso recuerda si ya se aviso hoy del tope. nil = no se avisa
	Aviso AvisosTope
	// ChatAviso es a donde va el aviso. vacio = solo log
	ChatAviso string
	// Difusor avisa a la interfaz cuando hay una respuesta nueva. nil = sin SSE
	Difusor *Difusor
	// Intervalo es cada cuanto mira la cola
	Intervalo time.Duration
	// EsperaMaxima es cuanto vale una pregunta de ask_user sin respuesta.
	// 0 = 12h. mas alla se abandona y el mensaje abre un turno nuevo
	EsperaMaxima time.Duration
}

// EncolarMensaje apunta un turno por un mensaje entrante.
//
// no ejecuta: solo apunta. devuelve false si ya habia un turno para ese
// mensaje, que es lo normal cuando whatsapp reenvia al reconectar.
func (s *ServicioTurnos) EncolarMensaje(ctx context.Context, chatJID, msgID, texto string) (bool, error) {
	if s == nil || s.Repo == nil {
		return false, nil
	}
	if s.OwnerID == "" {
		s.OwnerID = "dueno"
	}

	// en un canal solo publican los administradores: el agente no debe
	// gastar un turno en algo que whatsapp rechaza al enviar
	if strings.HasSuffix(chatJID, "@newsletter") {
		return false, nil
	}

	hilo, err := s.Repo.HiloDeChat(ctx, s.OwnerID, chatJID)
	if err != nil {
		return false, err
	}
	if hilo.Pausado {
		return false, nil
	}

	// si el agente pregunto algo, este mensaje es la respuesta: se reanuda el
	// turno en vez de crear uno nuevo. sin esto el modelo recibiria un "la 2"
	// suelto, sin saber a que le estan contestando
	if esperando, ok, errEsp := s.Repo.PreguntaViva(ctx, hilo.ID); errEsp != nil {
		slog.Error("no pude mirar si el hilo esperaba respuesta", "error", errEsp)
	} else if ok {
		if s.caducada(esperando) {
			_ = s.Repo.CancelarEspera(ctx, esperando.ID, "la pregunta caduco sin respuesta")
			slog.Info("pregunta caducada, se encola un turno nuevo", "turno", esperando.ID)
		} else if err := s.Repo.Reanudar(ctx, esperando.ID, texto); err != nil {
			slog.Error("no pude reanudar el turno que esperaba", "error", err)
		} else {
			s.guardarEnElHilo(ctx, hilo.ID, texto, esperando.ID)
			slog.Info("turno reanudado con la respuesta del cliente", "turno", esperando.ID)
			return true, nil
		}
	}

	canal := hilo.Canal
	if canal == "" {
		canal = repositorios.CanalDeJID(chatJID)
	}

	id, nuevo, err := s.Repo.Encolar(ctx, modelos.Turno{
		HiloID:      hilo.ID,
		Origen:      "mensaje",
		SourceID:    msgID,
		Instruccion: texto,
		// sin esto el turno llegaba con canal vacio y send_message creia
		// que debia entregar por whatsapp: en la web fallaba con "whatsapp
		// no esta conectado" y el dueno no veia la respuesta
		Canal: canal,
	})
	if err != nil {
		return false, err
	}
	if nuevo {
		s.guardarEnElHilo(ctx, hilo.ID, texto, id)
	}
	return nuevo, nil
}

// guardarEnElHilo deja el mensaje del dueno en el hilo, ligado a su turno.
//
// es la historia que el agente lee en el proximo turno y la que pinta la
// interfaz. sin esto, por whatsapp el hilo solo tenia las respuestas del
// agente y el modelo veia una conversacion a medias.
func (s *ServicioTurnos) guardarEnElHilo(ctx context.Context, hiloID int64, texto string, turnoID int64) {
	if strings.TrimSpace(texto) == "" {
		return
	}
	turno := turnoID
	if _, err := s.Repo.AgregarMensajeAlHilo(ctx, hiloID, "", "user", texto, &turno); err != nil {
		slog.Error("no pude guardar el mensaje en el hilo", "hilo", hiloID, "error", err)
	}
}

// Correr drena la cola hasta que se cancele el contexto.
func (s *ServicioTurnos) Correr(ctx context.Context) {
	if s == nil || s.Repo == nil || s.Armar == nil {
		slog.Info("agente apagado: no hay turnos que drenar")
		return
	}

	intervalo := s.Intervalo
	if intervalo <= 0 {
		intervalo = 2 * time.Second
	}

	tick := time.NewTicker(intervalo)
	defer tick.Stop()

	slog.Info("drenaje de turnos arrancado", "cada", intervalo.String())

	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.drenar(ctx)
		}
	}
}

// drenar ejecuta los turnos pendientes que quepan en una pasada.
// Drenar procesa una pasada de la cola. Correr lo llama cada intervalo;
// exponerlo permite probar y forzar un drenaje sin esperar al ticker.
func (s *ServicioTurnos) Drenar(ctx context.Context) { s.drenar(ctx) }

func (s *ServicioTurnos) drenar(ctx context.Context) {
	// un limite por pasada: si hay cien mensajes atrasados, no se queda seis
	// horas dentro de un solo tick sin volver a mirar el contexto
	for i := 0; i < 5; i++ {
		if err := ctx.Err(); err != nil {
			return
		}

		hiloID, hay, err := s.Repo.SiguientePendiente(ctx, s.OwnerID)
		if err != nil {
			slog.Error("no pude mirar la cola", "error", err)
			return
		}
		if !hay {
			return
		}

		turnos, err := s.Repo.Reclamar(ctx, hiloID)
		if err != nil {
			slog.Error("no pude reclamar el turno", "error", err)
			return
		}
		for _, t := range turnos {
			s.ejecutar(ctx, t)
		}
	}
}

// zona es la del dueño, con Lima por defecto.
func (s *ServicioTurnos) zona() string {
	if strings.TrimSpace(s.Zona) != "" {
		return s.Zona
	}
	return "America/Lima"
}

// avisarTope manda un aviso al dueño una sola vez al dia.
//
// si avisara en cada turno rechazado, un dia ocupado serian cientos de
// mensajes iguales. se marca en preferences que ya se aviso hoy.
func (s *ServicioTurnos) avisarTope(ctx context.Context, gastado float64) {
	if s.Aviso == nil {
		return
	}
	clave := "agente.aviso_tope"

	ya, err := s.Aviso.AvisoTopeEnviado(ctx, clave, s.zona())
	if err != nil || ya {
		return
	}
	if err := s.Aviso.MarcarAvisoTope(ctx, clave, s.zona()); err != nil {
		slog.Error("no pude marcar el aviso de tope", "error", err)
		return
	}
	// el aviso sale por whatsapp si hay un chat configurado; si no, queda en
	// el log, que ya es mejor que morir en silencio
	if s.ChatAviso != "" && s.WA != nil {
		texto := fmt.Sprintf("⚠️ El agente llegó a su tope de gasto de hoy (%.2f de %.2f USD) y dejó de responder. Se reanuda solo mañana.",
			gastado, s.GastoMaximoDiarioUSD)
		if _, err := s.WA.Enviar(ctx, s.ChatAviso, texto); err != nil {
			slog.Error("no pude mandar el aviso de tope", "error", err)
		}
	}
	slog.Warn("aviso de tope enviado al dueño", "gastado", gastado,
		"tope", s.GastoMaximoDiarioUSD)
}

// avisarHiloNuevo hace que la interfaz vuelva a leer el hilo.
//
// va como `refresh` y no como `delta`: el cliente solo pinta el texto que lee
// de /api/state. un delta con done:true cierra un flujo que nunca se abrio, y
// la respuesta se quedaba invisible hasta recargar la pagina.
func (s *ServicioTurnos) avisarHiloNuevo(ctx context.Context, hiloID, turnoID int64) {
	if s.Difusor == nil {
		return
	}
	var uuid string
	if h, errHilo := s.Repo.HiloPorID(ctx, hiloID); errHilo == nil {
		uuid = h.UUID.String()
	}
	s.Difusor.Publicar(EventoDeHiloNuevo(uuid, turnoID))
}

// EventoDeHiloNuevo es el aviso al chat. se exporta para poder fijar el
// contrato en un test sin base.
func EventoDeHiloNuevo(threadUUID string, turnoID int64) Difusion {
	return Difusion{Tipo: "refresh", Dato: map[string]any{
		"type":     "refresh",
		"threadId": threadUUID,
		"turnId":   fmt.Sprintf("%d", turnoID),
	}}
}

// avisarTurnoProgramadoFallido cuenta en el chat de aviso que una
// programacion no pudo hacer su trabajo.
//
// el mensaje no culpa al agente de nada: dice que la programacion no corrio y
// deja el detalle para quien lo arregle. enviarlo al mismo chat que se queria
// vigilar seria inutil si lo que fallo es ese chat
func (s *ServicioTurnos) avisarTurnoProgramadoFallido(ctx context.Context, chatGolpeado string, err error) {
	destino := s.ChatAviso
	if destino == "" || destino == chatGolpeado || s.WA == nil {
		// sin destino no hay a quien avisar: el log ya tiene el error
		return
	}

	texto := fmt.Sprintf("⚠️ Una programación no pudo completarse.\n\nDetalle: %s\n\nPuedes revisarla o pausarla cuando quieras.",
		recortar(err.Error(), 300))
	if _, err := s.WA.Enviar(ctx, destino, texto); err != nil {
		slog.Error("no pude avisar del fallo de una programacion", "error", err)
	}
}

// textoPregunta arma el mensaje con el que se ve una pregunta de ask_user.
//
// solo lleva la pregunta: las opciones no se escriben aqui porque la interfaz
// ya las pinta como botones dentro de la tarjeta, y repetirlas las mostraria
// dos veces (una como texto y otra como opciones).
//
// el texto tiene que ser un unico bloque y terminar en '?' para que
// `splitQuestion` lo reconozca como titulo de la tarjeta; si no, el titulo
// acaba siendo el mensaje entero con formato de lista
func textoPregunta(p modelos.Pregunta) string {
	return strings.TrimSpace(p.Texto)
}

// recortar deja un texto a lo sumo en n caracteres, por runas.
func recortar(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// caducada dice si una pregunta lleva demasiado tiempo sin respuesta.
//
// reanudar un turno de hace dos dias con un "ok" suelto confunde mas que
// ayudar: el modelo cree estar en una conversacion que ya no existe.
func (s *ServicioTurnos) caducada(t modelos.Turno) bool {
	if t.EsperandoDesde == nil {
		return false
	}
	vida := s.EsperaMaxima
	if vida <= 0 {
		vida = 12 * time.Hour
	}
	return time.Since(*t.EsperandoDesde) > vida
}

// ejecutar corre un turno reclamado y lo cierra.
func (s *ServicioTurnos) ejecutar(ctx context.Context, t modelos.Turno) {
	// el "tope diario" se comprueba por turno, no por mensaje: un turno que se
	// paso del presupuesto se rechaza antes de gastar mas
	if s.GastoMaximoDiarioUSD > 0 {
		gastado, err := s.Repo.GastoDeHoy(ctx, s.OwnerID, s.zona())
		if err == nil && gastado >= s.GastoMaximoDiarioUSD {
			t.Estado = modelos.TurnoFallido
			t.Error = "tope de gasto diario alcanzado"
			_ = s.Repo.Terminar(ctx, t)
			slog.Warn("turno rechazado por tope de gasto", "gastado", gastado)

			// que el dueño se entere. sin esto el agente se apaga solo y los
			// mensajes se quedan sin contestar sin que nadie sepa por que
			s.avisarTope(ctx, gastado)
			return
		}
	}

	agente := s.Armar()
	if agente == nil {
		t.Estado = modelos.TurnoFallido
		t.Error = "no hay agente configurado"
		_ = s.Repo.Terminar(ctx, t)
		return
	}

	// el chat sale del hilo, no del mensaje: el turno puede ejecutarse mucho
	// despues de que el mensaje llegara
	chatJID, err := s.Repo.ChatDeHilo(ctx, t.HiloID)
	if err != nil {
		t.Estado = modelos.TurnoFallido
		t.Error = "no pude resolver el chat del hilo"
		_ = s.Repo.Terminar(ctx, t)
		return
	}

	canalTurno := t.Canal
	if canalTurno == "" {
		// turnos viejos sin canal: se deduce del chat, como en send_message
		canalTurno = repositorios.CanalDeJID(chatJID)
	}

	res, err := agente.Ejecutar(ctx, EntradaAgente{
		TurnoID:     t.ID,
		ChatJID:     chatJID,
		Instruccion: t.Instruccion,
		OwnerID:     s.OwnerID,
		HiloID:      t.HiloID,
		Canal:       canalTurno,
	}, s.WA)

	t.Respuesta = res.Respuesta
	t.TokensEntrada = res.TokensEntrada
	t.TokensSalida = res.TokensSalida
	t.CosteUSD = res.CosteUSD

	// pregunto algo: el turno NO se cierra, queda esperando. la respuesta del
	// cliente lo reanuda con la pregunta en contexto
	if res.Pregunta != nil && err == nil {
		ctxCierre := context.WithoutCancel(ctx)

		// la pregunta se guarda como mensaje del asistente: es lo que el dueno
		// ve y donde la interfaz cuelga la tarjeta de opciones. sin esto el
		// turno queda "waiting" y la conversacion no muestra que se pregunto
		// (en un canal el rastro lo deja el propio envio de whatsapp; en web no
		// hay envio, asi que sin escribir aqui la pregunta se pierde)
		if texto := textoPregunta(*res.Pregunta); texto != "" {
			if _, errMsg := s.Repo.AgregarMensajeAlHilo(ctxCierre, t.HiloID, "", "assistant", texto, &t.ID); errMsg != nil {
				slog.Error("no pude guardar la pregunta como mensaje", "turno", t.ID, "error", errMsg)
			}
		}

		if errEsp := s.Repo.DejarEsperando(ctxCierre, t.ID, *res.Pregunta); errEsp != nil {
			slog.Error("no pude dejar el turno esperando", "turno", t.ID, "error", errEsp)
			t.Estado = modelos.TurnoFallido
			t.Error = "no pude registrar la pregunta: " + errEsp.Error()
		} else {
			slog.Info("turno esperando respuesta", "turno", t.ID,
				"pregunta", res.Pregunta.Texto)

			// avisar a la interfaz para que la burbuja con las opciones aparezca
			// sin recargar. tiene que ser un `refresh`: el delta solo cierra un
			// flujo en curso y no pinta nada, asi que la pregunta no aparecia
			s.avisarHiloNuevo(ctxCierre, t.HiloID, t.ID)
			return
		}
	}

	if err != nil {
		t.Estado = modelos.TurnoFallido
		t.Error = err.Error()
		slog.Error("un turno fallo", "turno", t.ID, "error", err)

		// un turno que viene de una programacion tiene que avisar: nadie
		// esta mirando el chat a esa hora, y la vigilancia parece viva
		// aunque lleve dias sin ejecutarse
		if t.Origen == "programado" {
			s.avisarTurnoProgramadoFallido(context.WithoutCancel(ctx), chatJID, err)
		}
	} else {
		t.Estado = modelos.TurnoHecho
		slog.Info("turno terminado", "turno", t.ID, "vueltas", res.Vueltas,
			"tokens", res.TokensEntrada+res.TokensSalida, "coste", res.CosteUSD)
	}

	// el cierre usa un contexto sin cancelar: si el proceso esta parando, el
	// turno debe quedar cerrado y no "running" para siempre
	ctxCierre := context.WithoutCancel(ctx)
	if err := s.Repo.Terminar(ctxCierre, t); err != nil {
		slog.Error("no pude cerrar el turno", "turno", t.ID, "error", err)
	}

	// el turno ya guardo su respuesta en `turnos.respuesta`, pero la interfaz
	// pinta `mensajes_hilo`: sin esto el agente contesta y la web no lo ve.
	// se guarda despues de cerrar para que un fallo al cerrar no deje el
	// mensaje sin turno
	// un turno fallado tambien tiene que dejar rastro en el hilo. si no, la
	// interfaz no tiene nada que pintar: el dueño pidio algo, el turno murio y
	// la conversacion se queda muda (turno 125 antes de este cambio)
	if err != nil {
		if texto := textoDeFallo(err); texto != "" {
			if _, errMsg := s.Repo.AgregarMensajeAlHilo(ctxCierre, t.HiloID, "", "assistant", texto, &t.ID); errMsg != nil {
				slog.Error("no pude guardar el aviso de fallo en el hilo", "turno", t.ID, "error", errMsg)
			} else {
				s.avisarHiloNuevo(ctxCierre, t.HiloID, t.ID)
			}
		}
	}

	if err == nil && strings.TrimSpace(t.Respuesta) != "" {
		if _, errMsg := s.Repo.AgregarMensajeAlHilo(ctxCierre, t.HiloID, "", "assistant", t.Respuesta, &t.ID); errMsg != nil {
			slog.Error("no pude guardar la respuesta en el hilo", "turno", t.ID, "error", errMsg)
		} else {
			// avisar a la interfaz de que hay algo nuevo que leer.
			//
			// va como `refresh` y no como `delta`: el cliente solo pinta el
			// texto cuando lo lee de /api/state. un delta con done:true cierra
			// un flujo que nunca se abrio, y la respuesta se quedaba sin
			// aparecer hasta recargar la pagina.
			s.avisarHiloNuevo(ctxCierre, t.HiloID, t.ID)
		}
	}
}

// EncolarWeb apunta un turno que viene del chat de la interfaz.
//
// a diferencia de EncolarMensaje no comprueba pautas de canal: el dueno escribe
// en su propio hilo y siempre quiere una respuesta. pero SI mira la pregunta
// viva: si el agente pregunto con ask_user y el dueno contesta, ese mensaje es
// la respuesta y el turno se reanuda con ella. sin esto la respuesta entraba
// como turno nuevo y el modelo recibia un "Correo" suelto, sin saber a que le
// estaban contestando (y el turno original se quedaba esperando para siempre).
//
// el canal va como web para que la salida no dependa de tener whatsapp.
func (s *ServicioTurnos) EncolarWeb(ctx context.Context, hilo modelos.Hilo, instruccion string, mensajeID int64) (int64, bool, error) {
	if s == nil || s.Repo == nil {
		return 0, false, errors.New("el servicio de turnos no esta disponible")
	}

	// si hay una pregunta esperando, este mensaje la contesta
	if esperando, ok, errEsp := s.Repo.PreguntaViva(ctx, hilo.ID); errEsp != nil {
		slog.Error("no pude mirar si el hilo esperaba respuesta", "error", errEsp)
	} else if ok && !s.caducada(esperando) {
		if err := s.Repo.Reanudar(ctx, esperando.ID, instruccion); err != nil {
			slog.Error("no pude reanudar el turno que esperaba", "error", err)
		} else {
			// el mensaje del dueno es la respuesta: se liga al turno reanudado
			// para que el globo sepa que ya tiene respuesta en camino
			if mensajeID > 0 {
				if err := s.Repo.LigarMensajeATurno(ctx, mensajeID, esperando.ID); err != nil {
					slog.Error("no pude ligar la respuesta al turno", "mensaje", mensajeID,
						"turno", esperando.ID, "error", err)
				}
			}
			slog.Info("turno reanudado con la respuesta del dueno en web", "turno", esperando.ID)
			return esperando.ID, false, nil
		}
	} else if ok {
		// caduco: se abandona, para que un "ok" de hace dos dias no reanude
		// un turno que ya no tiene sentido
		_ = s.Repo.CancelarEspera(ctx, esperando.ID, "la pregunta caduco sin respuesta")
		slog.Info("pregunta caducada, se encola un turno nuevo", "turno", esperando.ID)
	}

	id, nuevo, err := s.Repo.Encolar(ctx, modelos.Turno{
		HiloID:      hilo.ID,
		Origen:      "manual",
		Instruccion: instruccion,
		Canal:       modelos.CanalWeb,
	})
	if err != nil {
		return 0, false, err
	}

	// ligar el mensaje del dueno con su turno, para que la interfaz sepa que
	// ese globo ya tiene respuesta en camino
	if nuevo && mensajeID > 0 {
		if err := s.Repo.LigarMensajeATurno(ctx, mensajeID, id); err != nil {
			slog.Error("no pude ligar el mensaje al turno", "mensaje", mensajeID, "turno", id, "error", err)
		}
	}
	return id, nuevo, nil
}

// textoDeFallo traduce el motivo interno a algo que el dueño pueda leer.
//
// los errores del bucle hablan de vueltas, turnos y modelos: sirven en un log,
// no en un chat. el motivo tecnico queda igual al final, entre parentesis,
// porque sin el no se puede rastrear despues.
func textoDeFallo(err error) string {
	if err == nil {
		return ""
	}
	motivo := err.Error()
	switch {
	case strings.Contains(motivo, "no devolvio texto"):
		return "Me quedé sin nada que decir: el modelo no devolvió respuesta. " +
			"Vuelve a pedírmelo, o pídemelo en dos pasos más pequeños."
	case strings.Contains(motivo, "sin decir nada"):
		return "Cerré el turno sin respuesta y eso no está bien. " +
			"No quedó nada a medias: vuelve a pedírmelo."
	case strings.Contains(motivo, "no termino en"):
		return "Me quedé sin vueltas antes de poder contestarte. " +
			"Lo que alcancé a hacer quedó hecho; pídemelo otra vez si falta algo."
	case strings.Contains(motivo, "tope de gasto"):
		return "Se acabó el presupuesto de este mes. Sube el tope y lo retomo."
	case strings.Contains(motivo, "no hay agente configurado"):
		return "No tengo modelo configurado ahora mismo. Revisa el panel de Ajustes."
	}
	if len(motivo) > 200 {
		motivo = motivo[:200] + "…"
	}
	return "Algo se rompió al ejecutar tu encargo. Nada se envió a medias. (" + motivo + ")"
}
