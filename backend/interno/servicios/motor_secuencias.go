package servicios

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// El motor del seguimiento: cada pocos minutos mira que inscripcion ya toca y
// manda su paso.
//
// Por que un ticker y no un cron por inscripcion: el paso 2 tiene que salir 48
// horas despues del 1, y el 1 salio cuando salio. Un cron despertaria a una
// hora fija y el "48 horas" se convertiria en "el proximo dia a las 9". Lo que
// hay que comparar es una fecha guardada contra el reloj, y eso es una consulta,
// no una programacion.
//
// Por que NO pasa por el agente: el texto del paso lo escribio el dueno. Si el
// modelo lo reescribiera, el seguimiento dejaria de ser reproducible y dos
// clientes con la misma secuencia recibirian cosas distintas. El modelo puede
// proponer la secuencia; ejecutarla es de la base y del reloj.

const (
	// Cada cuanto se mira que toca. Cinco minutos, igual que el recordatorio de
	// tareas: un paso no pierde nada por esperar cinco minutos y mirar mas
	// seguido solo gasta consultas.
	IntervaloMotor = 5 * time.Minute

	// Cuantos intentos antes de rendirse con un envio. Tres, con media hora
	// entre uno y otro: si WhatsApp esta desconectado media hora, el paso
	// todavia tiene sentido; si lleva hora y media caido, ya no.
	MaximoIntentosDeEnvio = 3
	EsperaEntreIntentos   = 30 * time.Minute

	// Cuanto tiempo se da por muerta una inscripcion reclamada. Si el proceso
	// se cayo entre reclamar y enviar, diez minutos despues nadie la esta
	// enviando.
	MargenDeReclamo = 10 * time.Minute
)

// EnviadorDeWhatsApp es lo minimo del transporte que el motor necesita.
// Interface pequena para poder probar el motor sin WhatsApp.
type EnviadorDeWhatsApp interface {
	Enviar(ctx context.Context, chatJID, texto string) (string, error)
}

// RegistroDeMensajes guarda el mensaje que salio, para que aparezca en la
// conversacion y para que los recibos de entrega lo encuentren.
type RegistroDeMensajes interface {
	Guardar(ctx context.Context, m modelos.Mensaje) (int64, bool, error)
}

type MotorSecuencias struct {
	Secuencias *ServicioSecuencias
	WA         EnviadorDeWhatsApp
	Mensajes   RegistroDeMensajes
	Intervalo  time.Duration
	Ahora      func() time.Time
}

func (m *MotorSecuencias) ahora() time.Time {
	if m.Ahora != nil {
		return m.Ahora()
	}
	return time.Now()
}

func (m *MotorSecuencias) Correr(ctx context.Context) {
	if m == nil || m.Secuencias == nil || m.WA == nil {
		slog.Info("motor de seguimiento apagado: falta el transporte")
		return
	}
	intervalo := m.Intervalo
	if intervalo <= 0 {
		intervalo = IntervaloMotor
	}
	tick := time.NewTicker(intervalo)
	defer tick.Stop()

	slog.Info("motor de seguimiento arrancado", "cada", intervalo.String())

	// una pasada al arrancar: si el proceso estuvo caido el fin de semana, los
	// pasos del viernes ya tocan y no deben esperar cinco minutos mas
	m.Revisar(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			m.Revisar(ctx)
		}
	}
}

// Revisar manda los pasos que ya tocan. Es publica para poder llamarla desde
// una prueba sin arrancar el bucle.
func (m *MotorSecuencias) Revisar(ctx context.Context) {
	if m == nil || m.Secuencias == nil || m.WA == nil {
		return
	}
	ahora := m.ahora()

	// primero, devolver al ruedo lo que quedo reclamado por un proceso que se
	// cayo. Va antes de mirar las vencidas a proposito: si no, esas filas no
	// aparecerian nunca.
	if recuperadas, err := m.Secuencias.Repo.RecuperarReclamadas(ctx, ahora.Add(-MargenDeReclamo)); err != nil {
		slog.Warn("no pude recuperar seguimientos reclamados", "error", err)
	} else if recuperadas > 0 {
		slog.Info("seguimientos reclamados devueltos al ruedo", "cuantos", recuperadas)
	}

	vencidas, err := m.Secuencias.Repo.InscripcionesVencidas(ctx, ahora, 100)
	if err != nil {
		slog.Error("no pude mirar los seguimientos que tocan", "error", err)
		return
	}
	for _, inscripcion := range vencidas {
		if err := m.unPaso(ctx, inscripcion, ahora); err != nil {
			slog.Error("no pude dar un paso del seguimiento", "inscripcion", inscripcion.ID, "error", err)
		}
	}
}

func (m *MotorSecuencias) unPaso(ctx context.Context, insc repositorios.InscripcionEnCurso, ahora time.Time) error {
	if insc.ProximoEnvio == nil {
		// los dos campos van juntos en la consulta; si falta uno, la fila cambio
		// entre la lectura y ahora y el proximo tick la vuelve a ver
		return nil
	}
	cuando := *insc.ProximoEnvio

	// reclamar antes de decidir: una sola pasada actua sobre esta fila, elija
	// enviar o cerrar. Sin esto, dos tickers cerrarian dos veces y anotarian dos
	// veces lo mismo en la linea de tiempo.
	tomada, err := m.Secuencias.Repo.TomarInscripcion(ctx, insc.ID, cuando)
	if err != nil {
		return err
	}
	if !tomada {
		return nil
	}

	sec, err := m.Secuencias.Repo.SecuenciaPorID(ctx, insc.OwnerID, insc.SecuenciaID)
	if err != nil {
		return err
	}
	pasos := sec.PasosOrdenados()

	paso, hay := PasoQueToca(pasos, insc.PasoActual)
	if !hay {
		return m.cerrar(ctx, insc, "agotada", "La secuencia se acabo")
	}

	if vale, motivo := elegible(insc.NegocioEstado, insc.NegocioEtapaID, paso); !vale {
		if motivo == "cerrado" {
			return m.cerrar(ctx, insc, "cerrado",
				"El negocio se cerro y el seguimiento se detuvo")
		}
		return m.cerrar(ctx, insc, "sin_etapa",
			fmt.Sprintf("El negocio se movio de etapa y el paso %d no corresponde", paso.Orden))
	}

	if puede, motivo := m.Secuencias.PuedeEscribir(ctx, insc.ContactoJID); !puede {
		return m.cerrar(ctx, insc, "optout",
			fmt.Sprintf("No se puede escribir a este contacto (%s) y el seguimiento se detuvo", motivo))
	}

	ventana := m.Secuencias.VentanaDe(sec)
	loc := m.Secuencias.ubicacion(ventana.Huso)
	if !DentroDeVentana(ahora, ventana, loc) {
		// el proximo_envio ya estaba dentro de la ventana, pero esperar cinco
		// minutos de mas puede sacarlo (una ventana que cierra a las 18:00 y una
		// fila que vencia a las 17:58). Se reprograma en vez de mandar fuera de
		// hora.
		proximo, err := ProximaVentana(ahora, ventana, loc)
		if err != nil {
			return err
		}
		return m.reprogramar(ctx, insc, proximo)
	}

	msgID, err := m.WA.Enviar(ctx, insc.ContactoJID, paso.Texto)
	if err != nil {
		return m.fallar(ctx, insc, paso, err, ahora)
	}

	if m.Mensajes != nil {
		// el mensaje se guarda como cualquier otro: si no, la conversacion no
		// muestra lo que se le dijo al cliente y los recibos de entrega no
		// encuentran la fila.
		if _, _, err := m.Mensajes.Guardar(ctx, modelos.Mensaje{
			MsgID:       msgID,
			ChatJID:     insc.ContactoJID,
			DesdeMi:     true,
			Momento:     ahora.UTC(),
			Tipo:        "texto",
			Texto:       paso.Texto,
			OrigenDatos: "seguimiento",
		}); err != nil {
			slog.Warn("no pude guardar el mensaje del seguimiento", "msg", msgID, "error", err)
		}
	}

	// paso_actual es el numero del paso que acaba de salir, no un contador
	pasoActual := paso.Orden
	cambio := repositorios.CambioInscripcion{PasoActual: &pasoActual}

	siguiente, existe := PasoQueToca(pasos, pasoActual)
	if !existe {
		estado := repositorios.InscripcionTerminada
		motivo := "agotada"
		var nada *time.Time
		cambio.Estado = &estado
		cambio.MotivoFin = &motivo
		cambio.ProximoEnvio = &nada
	} else {
		// la espera del paso siguiente se cuenta desde AHORA, que es cuando salio
		// el paso anterior. Contarla desde el proximo_envio viejo haria que un
		// envio tarde acortara la espera.
		proximo, err := ProximaVentana(ahora.Add(time.Duration(siguiente.EsperaHoras)*time.Hour),
			ventana, loc)
		if err != nil {
			estado := repositorios.InscripcionTerminada
			motivo := "fallido"
			var nada *time.Time
			cambio.Estado = &estado
			cambio.MotivoFin = &motivo
			cambio.ProximoEnvio = &nada
			cambio.UltimoError = texto("no pude calcular el proximo paso")
		} else {
			cambio.ProximoEnvio = punteroA(proximo)
		}
	}

	if _, err := m.Secuencias.Repo.GuardarInscripcion(ctx, insc.ID, cambio); err != nil {
		return err
	}

	m.Secuencias.anotar(ctx, insc.NegocioID, "seguimiento_enviado", map[string]any{
		"secuencia": sec.Nombre,
		"paso":      paso.Orden,
		"texto":     fmt.Sprintf("Paso %d de %d de «%s»: %s", paso.Orden, len(pasos), sec.Nombre, recortarPlano(paso.Texto, 80)),
	})
	slog.Info("paso de seguimiento enviado", "inscripcion", insc.ID,
		"negocio", insc.NegocioUUID, "paso", paso.Orden, "msg", msgID)
	return nil
}

// fallar reintenta o se rinde, y lo deja dicho. Un envio que falla no puede
// dejar la inscripcion reclamada (proximo_envio null): se quedaria muda.
func (m *MotorSecuencias) fallar(ctx context.Context, insc repositorios.InscripcionEnCurso,
	paso repositorios.Paso, fallo error, ahora time.Time) error {
	intentos := insc.Intentos + 1
	mensaje := recortarPlano(fallo.Error(), 200)
	cambio := repositorios.CambioInscripcion{
		Intentos:    &intentos,
		UltimoError: &mensaje,
	}
	detalle := fmt.Sprintf("No pude enviar el paso %d de «%s» (%s)", paso.Orden,
		insc.SecuenciaNombre, mensaje)

	if intentos >= MaximoIntentosDeEnvio {
		estado := repositorios.InscripcionTerminada
		motivo := "fallido"
		var nada *time.Time
		cambio.Estado = &estado
		cambio.MotivoFin = &motivo
		cambio.ProximoEnvio = &nada
		m.Secuencias.anotar(ctx, insc.NegocioID, "seguimiento_terminado", map[string]any{
			"secuencia": insc.SecuenciaNombre,
			"motivo":    "fallido",
			"texto":     detalle,
		})
		slog.Warn("seguimiento abandonado tras fallar el envio", "inscripcion", insc.ID,
			"intentos", intentos, "error", mensaje)
	} else {
		proximo := ahora.Add(EsperaEntreIntentos)
		cambio.ProximoEnvio = punteroA(proximo)
		slog.Warn("envio de seguimiento fallido, se reintenta", "inscripcion", insc.ID,
			"intentos", intentos, "error", mensaje)
	}

	_, err := m.Secuencias.Repo.GuardarInscripcion(ctx, insc.ID, cambio)
	return err
}

// cerrar termina la inscripcion y lo cuenta en la linea de tiempo del negocio.
func (m *MotorSecuencias) cerrar(ctx context.Context, insc repositorios.InscripcionEnCurso,
	motivo, texto string) error {
	estado := repositorios.InscripcionTerminada
	var nada *time.Time
	if _, err := m.Secuencias.Repo.GuardarInscripcion(ctx, insc.ID, repositorios.CambioInscripcion{
		Estado: &estado, MotivoFin: &motivo, ProximoEnvio: &nada,
	}); err != nil {
		return err
	}
	// el motivo 'respondio' y 'optout' los anota el freno de la ingesta, que es
	// quien los sabe; aqui solo se anotan los que decide el motor
	if motivo == "respondio" || motivo == "optout" {
		return nil
	}
	m.Secuencias.anotar(ctx, insc.NegocioID, "seguimiento_terminado", map[string]any{
		"secuencia": insc.SecuenciaNombre,
		"motivo":    motivo,
		"texto":     texto,
	})
	slog.Info("seguimiento terminado", "inscripcion", insc.ID, "motivo", motivo)
	return nil
}

func (m *MotorSecuencias) reprogramar(ctx context.Context, insc repositorios.InscripcionEnCurso, proximo time.Time) error {
	_, err := m.Secuencias.Repo.GuardarInscripcion(ctx, insc.ID, repositorios.CambioInscripcion{
		ProximoEnvio: punteroA(proximo),
	})
	return err
}

func texto(valor string) *string { return &valor }

// recortarPlano aplana los saltos de linea y recorta. Un mensaje de tres
// parrafos metido en una linea de la timeline rompe la lista, y sin recortar
// empuja fuera todo lo demas.
func recortarPlano(valor string, max int) string {
	return recortar(strings.Join(strings.Fields(valor), " "), max)
}
