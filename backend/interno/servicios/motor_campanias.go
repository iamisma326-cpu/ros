package servicios

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// El motor de campanias: cada pocos segundos manda el siguiente mensaje de las
// campanias en curso, sin pasar del ritmo.
//
// Por que un ticker y no un bucle que duerme entre mensaje y mensaje: el ritmo
// es "6 por minuto", no "uno cada 10 segundos". Contar lo que salio en el ultimo
// minuto deja cambiar el ritmo, pausar y reanudar sin reiniciar ningun contador,
// y un contador que hay que reiniciar en cuatro sitios es un contador que algun
// dia se reinicia mal y manda cincuenta mensajes de golpe.
//
// Por que NO pasa por el agente: el texto lo escribio el dueno en la plantilla.
// Un modelo reescribiendolo por destinatario haria que dos clientes recibieran
// cosas distintas con el mismo nombre de campania, y que la campania no se pueda
// revisar despues.

const (
	// Cada cuanto se mira. Diez segundos es lo que hace que "6 por minuto" sean
	// seis y no tres: un minuto dividido en seis vueltas.
	IntervaloCampanias = 10 * time.Second
)

type MotorCampanias struct {
	Campanias *ServicioCampanias
	WA        EnviadorDeWhatsApp
	Mensajes  RegistroDeMensajes
	Intervalo time.Duration
	Ahora     func() time.Time
	// Webhooks avisa de que la campaña terminó. nil = sin webhooks.
	Webhooks *ServicioWebhooks
}

func (m *MotorCampanias) ahora() time.Time {
	if m.Ahora != nil {
		return m.Ahora()
	}
	return time.Now()
}

func (m *MotorCampanias) Correr(ctx context.Context) {
	if m == nil || m.Campanias == nil || m.WA == nil {
		slog.Info("motor de campanias apagado: falta el transporte")
		return
	}
	intervalo := m.Intervalo
	if intervalo <= 0 {
		intervalo = IntervaloCampanias
	}
	tick := time.NewTicker(intervalo)
	defer tick.Stop()

	slog.Info("motor de campanias arrancado", "cada", intervalo.String())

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

// Revisar arranca lo programado y manda lo que toca. Publica para poder
// llamarla desde una prueba sin arrancar el bucle.
func (m *MotorCampanias) Revisar(ctx context.Context) {
	if m == nil || m.Campanias == nil || m.WA == nil {
		return
	}
	ahora := m.ahora()

	// primero las programadas: una campania que tenia que salir a las 10:00 y
	// el proceso estaba reiniciando sale ahora, no mañana
	programadas, err := m.Campanias.Repo.CampaniasProgramadas(ctx, ahora, 20)
	if err != nil {
		slog.Error("no pude mirar las campanias programadas", "error", err)
	}
	for _, c := range programadas {
		if _, err := m.Campanias.Iniciar(ctx, c.UUID); err != nil {
			slog.Error("no pude arrancar la campania programada", "campania", c.Nombre, "error", err)
		}
	}

	enCurso, err := m.Campanias.Repo.CampaniasEnCurso(ctx)
	if err != nil {
		slog.Error("no pude mirar las campanias en curso", "error", err)
		return
	}
	for _, c := range enCurso {
		if err := m.avanzar(ctx, c, ahora); err != nil {
			slog.Error("no pude avanzar la campania", "campania", c.Nombre, "error", err)
		}
	}
}

// SinSesion dice si el transporte sabe que no hay WhatsApp conectado.
//
// Es una pregunta aparte del error de envio a proposito: una linea caida no es
// culpa de los destinatarios. Sin esta comprobacion, un numero desconectado
// marcaba a toda la lista como "fallido" en la primera pasada y la campania
// terminaba sin haber enviado nada, que es el peor de los finales: parece que se
// hizo y nadie recibio nada.
func (m *MotorCampanias) sinSesion() (bool, string) {
	conectable, ok := m.WA.(interface{ Estado() canal.Estado })
	if !ok {
		return false, ""
	}
	estado := conectable.Estado()
	if estado.Conectado {
		return false, ""
	}
	return true, estado.UltimoError
}

// motivoSinSesion es lo que lee el dueno. Los errores del transporte estan
// escritos para el log ("whatsapp no esta conectado", sin tildes); la pantalla
// lleva su propia frase porque el arreglo es uno solo: volver a vincular el
// numero.
const motivoSinSesion = "se pausó sola: no hay WhatsApp conectado"

// avanzar manda lo que el ritmo permita de una campania.
func (m *MotorCampanias) avanzar(ctx context.Context, c repositorios.Campania, ahora time.Time) error {
	if sinSesion, detalle := m.sinSesion(); sinSesion {
		if _, err := m.Campanias.Pausar(ctx, c.UUID, motivoSinSesion); err != nil {
			slog.Warn("no pude pausar la campania sin whatsapp", "campania", c.Nombre, "error", err)
		}
		slog.Warn("campania pausada: no hay whatsapp conectado",
			"campania", c.Nombre, "detalle", detalle)
		return nil
	}

	enviados, err := m.Campanias.Repo.EnviadosEnElUltimoMinuto(ctx, c.ID, ahora)
	if err != nil {
		return err
	}
	cupo := c.PorMinuto - enviados
	if cupo <= 0 {
		return nil
	}

	pendientes, err := m.Campanias.Repo.PendientesEntrega(ctx, c.ID, cupo)
	if err != nil {
		return err
	}
	nadaMas := len(pendientes) == 0

	fallos := c.FallosSeguidos
	for _, d := range pendientes {
		// el veto se vuelve a mirar AQUI, mensaje a mensaje. Entre preparar la
		// campania y mandarle a la persona 300 puede haber pasado una semana, y
		// en esa semana la persona pudo pedir la baja. Mirar solo al preparar
		// convierte una recusa en un mensaje mas.
		if motivo := MotivoDeVetoParaCampania(ContactoParaDecidir{
			JID: d.JID, Telefono: d.Numero, Bloqueado: d.Bloqueado, Recusa: d.Recusa,
		}); motivo != "" {
			if err := m.marcar(ctx, d.ID, repositorios.CambioDestinatario{
				Estado: texto(repositorios.DestinatarioExcluido),
				Motivo: texto(motivo),
			}); err != nil {
				return err
			}
			slog.Info("destinatario excluido al momento de enviar",
				"campania", c.Nombre, "contacto", d.JID, "motivo", motivo)
			continue
		}

		msgID, err := m.enviarA(ctx, c, d.ContactoDeCampania)
		if err != nil {
			fallos++
			if errMarcar := m.marcar(ctx, d.ID, repositorios.CambioDestinatario{
				Estado: texto(repositorios.DestinatarioFallido),
				Error:  texto(recortarPlano(err.Error(), 200)),
			}); errMarcar != nil {
				return errMarcar
			}
			if errGuardar := m.guardarFallos(ctx, c, fallos); errGuardar != nil {
				return errGuardar
			}
			if fallos >= MaximoFallosSeguidos {
				// cinco seguidos no son cinco clientes con un problema: es la
				// linea caida, y seguir intentando con el resto de la lista solo
				// deja mas filas en 'fallido'
				motivo := fmt.Sprintf("se pausó sola: %d envíos seguidos fallaron (%s)",
					MaximoFallosSeguidos, recortarPlano(err.Error(), 120))
				if _, errPausa := m.Campanias.Pausar(ctx, c.UUID, motivo); errPausa != nil {
					slog.Warn("no pude pausar la campania que fallaba", "campania", c.Nombre, "error", errPausa)
				}
				slog.Warn("campania pausada por fallos seguidos",
					"campania", c.Nombre, "fallos", fallos, "error", err.Error())
				return nil
			}
			continue
		}

		momento := ahora.UTC()
		if err := m.marcar(ctx, d.ID, repositorios.CambioDestinatario{
			Estado:    texto(repositorios.DestinatarioEnviado),
			MsgID:     texto(msgID),
			EnviadoEn: &momento,
		}); err != nil {
			return err
		}
		if m.Mensajes != nil {
			// el mensaje se guarda como cualquier otro: si no, la conversacion
			// no muestra lo que se le mando al cliente y el recibo de entrega no
			// encuentra la fila
			if _, _, err := m.Mensajes.Guardar(ctx, modelos.Mensaje{
				MsgID:       msgID,
				ChatJID:     d.JID,
				DesdeMi:     true,
				Momento:     momento,
				Tipo:        "texto",
				Texto:       Rellenar(c.Plantilla, d.Nombre),
				OrigenDatos: "campania",
			}); err != nil {
				slog.Warn("no pude guardar el mensaje de la campania", "msg", msgID, "error", err)
			}
		}
		if fallos != 0 {
			fallos = 0
			if err := m.guardarFallos(ctx, c, 0); err != nil {
				return err
			}
		}
	}

	if !nadaMas {
		// puede que este lote se haya quedado sin pendientes: entonces la
		// campania termino y hay que decirlo ahora, no en la proxima vuelta
		cuentas, err := m.Campanias.Repo.CuentasDe(ctx, c.ID)
		if err != nil {
			return err
		}
		nadaMas = cuentas.Pendientes == 0
	}
	if nadaMas {
		if _, err := m.Campanias.cerrarSiNoQuedaNadie(ctx, c); err != nil {
			slog.Warn("no pude cerrar la campania terminada", "campania", c.Nombre, "error", err)
			return nil
		}
		slog.Info("campania terminada", "campania", c.Nombre)
		if m.Webhooks != nil {
			cuentas, _ := m.Campanias.Repo.CuentasDe(ctx, c.ID)
			m.Webhooks.Publicar(ctx, "campania.terminada", map[string]any{
				"campaniaId": c.UUID.String(),
				"nombre":     c.Nombre,
				"enviados":   cuentas.Enviados,
				"excluidos":  cuentas.Excluidos,
				"fallidos":   cuentas.Fallidos,
			})
		}
	}
	return nil
}

func (m *MotorCampanias) marcar(ctx context.Context, destinatarioID int64, cambio repositorios.CambioDestinatario) error {
	return m.Campanias.Repo.MarcarDestinatario(ctx, destinatarioID, cambio)
}

// guardarFallos deja el contador en la cabecera. Se guarda en cada fallo y no al
// final: si el proceso se cae a mitad, el contador sobrevive y la campania se
// pausa igual.
func (m *MotorCampanias) guardarFallos(ctx context.Context, c repositorios.Campania, fallos int) error {
	_, err := m.Campanias.Repo.CambiarCampania(ctx, duenoDeCampania(m.Campanias),
		c.UUID, repositorios.CambioCampania{FallosSeguidos: &fallos})
	return err
}

func duenoDeCampania(s *ServicioCampanias) string {
	if s == nil {
		return "dueno"
	}
	return s.dueno()
}

// enviarA manda el mensaje de la campaña a un destinatario.
//
// Con plantilla aprobada se manda la plantilla, que es lo único que WhatsApp
// acepta fuera de las 24 horas. Sin plantilla se manda el texto de siempre, y
// eso solo llega a quien escribió en el último día.
func (m *MotorCampanias) enviarA(ctx context.Context, c repositorios.Campania,
	d repositorios.ContactoDeCampania) (string, error) {

	mensaje := Rellenar(c.Plantilla, d.Nombre)

	if c.PlantillaWAID == nil || *c.PlantillaWAID == 0 {
		return m.WA.Enviar(ctx, d.JID, mensaje)
	}
	enviador, ok := m.WA.(canal.EnviadorDePlantillas)
	if !ok {
		// el canal no tiene plantillas (WhatsApp por QR, Telegram): se manda el
		// texto, que es lo que el cliente puede leer
		return m.WA.Enviar(ctx, d.JID, mensaje)
	}

	// las variables admiten {{nombre}} igual que el cuerpo: el dueño escribe
	// una vez y cada cliente recibe lo suyo
	variables := make([]string, 0, len(c.VariablesWA))
	for _, variable := range c.VariablesWA {
		variables = append(variables, Rellenar(variable, d.Nombre))
	}
	return enviador.EnviarPlantilla(ctx, d.JID, c.PlantillaWANombre, c.PlantillaWAIdioma, variables)
}
