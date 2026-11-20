package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// Las campanias vistas por el agente.
//
// El agente puede mirar que campanias hay y, sobre todo, calcular la PREVIA: a
// cuantos les llega, a cuantos no y por que. Eso es exactamente lo que el dueno
// pregunta antes de mandar algo a doscientos desconocidos.
//
// Lo que no puede hacer, y no es un olvido: crear, preparar, arrancar ni
// cancelar una campania. Enviar a mucha gente es la unica operacion de Ros que
// puede perder el numero de WhatsApp, y el dueno tiene que apretar ese boton.
// No hay herramienta para eso y no la va a haber.

func registrarCampaniasDeVentas(r *Registro, ctx *Contexto) {
	r.Registrar(Herramienta{
		Nombre: "campaign_preview",
		Descripcion: "Muestra las campanias (estado y a cuantos les toca) y calcula la previa de " +
			"una: cuantos contactos entran, cuantos quedan fuera y por que, y cuanto tardaria. " +
			"No manda nada y no crea nada: enviar una campania lo decide el dueno. " +
			"Usala para responder \"a cuanta gente le llega esto?\" y \"quien queda fuera?\".",
		Esquema: objeto(map[string]any{
			"accion": enum([]string{"listar", "previa"},
				"listar = ver las campanias; previa = calcular a quien le llegaria"),
			"campania":  texto("nombre o id de una campania ya creada. si viene, la previa usa sus filtros"),
			"etapa":     texto("etapa del embudo por nombre o numero; los contactos con negocio abierto en ella"),
			"dias":      entero("solo contactos que escribieron en los ultimos N dias"),
			"contactos": texto("jid o telefono, separados por comas, para una lista a mano"),
			"porMinuto": entero("ritmo para calcular cuanto tardaria. por defecto 6"),
		}, "accion"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			if ctx.Campanias == nil {
				return "", errors.New("las campanias no estan configuradas")
			}
			var pedido struct {
				Accion    string `json:"accion"`
				Campania  string `json:"campania"`
				Etapa     string `json:"etapa"`
				Dias      int    `json:"dias"`
				Contactos string `json:"contactos"`
				PorMinuto int    `json:"porMinuto"`
			}
			if err := json.Unmarshal(args, &pedido); err != nil {
				return "", fmt.Errorf("argumentos invalidos: %w", err)
			}

			switch strings.ToLower(strings.TrimSpace(pedido.Accion)) {
			case "listar", "":
				return listarCampanias(c, ctx)
			case "previa":
				return previaDeCampania(c, ctx, pedido.Campania, pedido.Etapa,
					pedido.Dias, pedido.Contactos, pedido.PorMinuto)
			default:
				return "", fmt.Errorf("accion %q desconocida: usa listar o previa", pedido.Accion)
			}
		},
	})
}

func listarCampanias(c context.Context, ctx *Contexto) (string, error) {
	campanias, err := ctx.Campanias.Listar(c)
	if err != nil {
		return "", explicarErrorDeCampania(err)
	}
	if len(campanias) == 0 {
		return "No hay ninguna campania creada. Se crean en Ventas → Campañas, y solo el dueño puede mandarlas.", nil
	}

	var b strings.Builder
	b.WriteString("Campañas:\n")
	for _, campania := range campanias {
		fmt.Fprintf(&b, "- «%s» (%s): %d destinatarios, %d enviados, %d sin enviar, %d excluidos, %d fallidos\n",
			campania.Nombre, estadoDeCampania(campania.Estado), campania.Cuentas.Total,
			campania.Cuentas.Enviados, campania.Cuentas.Pendientes,
			campania.Cuentas.Excluidos, campania.Cuentas.Fallidos)
		if campania.MotivoPausa != "" {
			fmt.Fprintf(&b, "  en pausa: %s\n", campania.MotivoPausa)
		}
		if campania.ProgramadoPara != nil {
			fmt.Fprintf(&b, "  programada para el %s\n",
				campania.ProgramadoPara.In(ctx.Campanias.Ubicacion()).Format("02/01 15:04"))
		}
	}
	return b.String(), nil
}

func estadoDeCampania(estado string) string {
	switch estado {
	case repositorios.CampaniaBorrador:
		return "borrador"
	case repositorios.CampaniaListo:
		return "lista para arrancar"
	case repositorios.CampaniaProgramado:
		return "programada"
	case repositorios.CampaniaEnCurso:
		return "enviando"
	case repositorios.CampaniaPausado:
		return "en pausa"
	case repositorios.CampaniaTerminado:
		return "terminada"
	case repositorios.CampaniaCancelado:
		return "cancelada"
	}
	return estado
}

func previaDeCampania(c context.Context, ctx *Contexto, campania, etapa string,
	dias int, contactos string, porMinuto int) (string, error) {
	filtros := repositorios.FiltrosDeAudiencia{Dias: dias}
	if strings.TrimSpace(campania) != "" {
		todas, err := ctx.Campanias.Listar(c)
		if err != nil {
			return "", explicarErrorDeCampania(err)
		}
		encontrada, err := resolverCampania(todas, campania)
		if err != nil {
			return "", err
		}
		// los filtros de la campania mandan: si ademas piden etapa o dias, se
		// suman, igual que en la pantalla
		filtros = encontrada.Filtros
		if porMinuto <= 0 {
			porMinuto = encontrada.PorMinuto
		}
	}

	if strings.TrimSpace(etapa) != "" {
		id, err := etapaPorNombreONumero(c, ctx, etapa)
		if err != nil {
			return "", err
		}
		filtros.Etapas = []int64{id}
	}
	if strings.TrimSpace(contactos) != "" {
		filtros.Contactos = servicios.NormalizarContactosDeCampania(strings.Split(contactos, ","))
	}

	previa, err := ctx.Campanias.Previa(c, filtros, porMinuto)
	if err != nil {
		return "", explicarErrorDeCampania(err)
	}
	return textoDeLaPrevia(previa, porMinuto), nil
}

func textoDeLaPrevia(p servicios.Previa, porMinuto int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Le llegaría a %d contactos", p.Entran)
	if p.Minutos > 0 {
		fmt.Fprintf(&b, " y tardaría unos %d minutos a %d por minuto", p.Minutos, porMinuto)
	}
	b.WriteString(".\n")

	if p.Excluidos == 0 {
		b.WriteString("No queda nadie fuera.\n")
	} else {
		fmt.Fprintf(&b, "Quedan %d fuera:\n", p.Excluidos)
		// el orden de la lista es fijo para que la respuesta no cambie entre dos
		// llamadas iguales
		for _, motivo := range ordenDeMotivos {
			if cuantos := p.PorMotivo[motivo]; cuantos > 0 {
				fmt.Fprintf(&b, "- %s: %d\n", fraseDelMotivo(motivo), cuantos)
			}
		}
		if len(p.Muestra) > 0 {
			b.WriteString("Por ejemplo: ")
			partes := make([]string, 0, len(p.Muestra))
			for _, m := range p.Muestra {
				nombre := m.Nombre
				if nombre == "" {
					nombre = m.JID
				}
				partes = append(partes, fmt.Sprintf("%s (%s)", nombre, fraseDelMotivo(m.Motivo)))
			}
			b.WriteString(strings.Join(partes, ", "))
			b.WriteString(".\n")
		}
	}
	if len(p.Faltantes) > 0 {
		fmt.Fprintf(&b, "Ojo: %d de los que diste no son contactos conocidos (%s) y no entrarían.\n",
			len(p.Faltantes), strings.Join(p.Faltantes, ", "))
	}
	b.WriteString("Esto es solo la previa: no se envió nada y la campaña sigue como estaba.")
	return b.String()
}

// ordenDeMotivos fija en que orden se cuentan los motivos, para que dos previas
// iguales den el mismo texto.
var ordenDeMotivos = []string{
	repositorios.MotivoOptout,
	repositorios.MotivoBloqueado,
	repositorios.MotivoSinTelefono,
	repositorios.MotivoDuplicado,
	repositorios.MotivoGrupo,
	repositorios.MotivoCancelado,
}

func fraseDelMotivo(motivo string) string {
	switch motivo {
	case repositorios.MotivoOptout:
		return "pidieron no recibir mensajes"
	case repositorios.MotivoBloqueado:
		return "están bloqueados"
	case repositorios.MotivoSinTelefono:
		return "no tienen teléfono en formato internacional"
	case repositorios.MotivoDuplicado:
		return "su teléfono ya está en la lista con otro contacto"
	case repositorios.MotivoGrupo:
		return "no es una conversación de una persona"
	case repositorios.MotivoCancelado:
		return "quedaron sin enviar al cancelar la campaña"
	}
	return motivo
}

func resolverCampania(campanias []repositorios.Campania, referencia string) (repositorios.Campania, error) {
	referencia = strings.TrimSpace(referencia)
	buscado := sinAcentos(strings.ToLower(referencia))

	var exacta *repositorios.Campania
	var parciales []repositorios.Campania
	for i := range campanias {
		nombre := sinAcentos(strings.ToLower(campanias[i].Nombre))
		if nombre == buscado || campanias[i].UUID.String() == referencia || cortoDeUUID(campanias[i]) == buscado {
			exacta = &campanias[i]
			break
		}
		if strings.Contains(nombre, buscado) {
			parciales = append(parciales, campanias[i])
		}
	}
	if exacta != nil {
		return *exacta, nil
	}
	if len(parciales) == 1 {
		return parciales[0], nil
	}
	if len(parciales) > 1 {
		nombres := make([]string, 0, len(parciales))
		for _, c := range parciales {
			nombres = append(nombres, "«"+c.Nombre+"»")
		}
		return repositorios.Campania{}, fmt.Errorf("hay varias campañas que coinciden con %q: %s. Dime el nombre completo",
			referencia, strings.Join(nombres, ", "))
	}
	return repositorios.Campania{}, fmt.Errorf("no hay ninguna campaña que se llame %q", referencia)
}

// cortoDeUUID deja comparar por los primeros 8 caracteres, que es lo que se ve
// en las listas y lo que alguien copia.
func cortoDeUUID(c repositorios.Campania) string {
	texto := c.UUID.String()
	if len(texto) < 8 {
		return texto
	}
	return texto[:8]
}

func etapaPorNombreONumero(c context.Context, ctx *Contexto, referencia string) (int64, error) {
	if ctx.Ventas == nil {
		return 0, fmt.Errorf("no puedo leer el embudo ahora mismo")
	}
	if numero, err := strconv.ParseInt(strings.TrimSpace(referencia), 10, 64); err == nil {
		return numero, nil
	}
	tablero, err := ctx.Ventas.Tablero(c, 0)
	if err != nil {
		return 0, explicarErrorDeNegocio(err)
	}
	buscado := sinAcentos(strings.ToLower(referencia))
	for _, columna := range tablero.Columnas {
		if sinAcentos(strings.ToLower(columna.Etapa.Nombre)) == buscado {
			return columna.Etapa.ID, nil
		}
	}
	nombres := make([]string, 0, len(tablero.Columnas))
	for _, columna := range tablero.Columnas {
		nombres = append(nombres, columna.Etapa.Nombre)
	}
	return 0, fmt.Errorf("no hay ninguna etapa %q. Las etapas son: %s",
		referencia, strings.Join(nombres, ", "))
}

func explicarErrorDeCampania(err error) error {
	switch {
	case errors.Is(err, servicios.ErrSinAudiencia):
		return errors.New("esos filtros no dejan entrar a nadie: no hay a quien mandarle")
	case errors.Is(err, servicios.ErrCampaniaNoExiste):
		return errors.New("esa campania no existe")
	case errors.Is(err, servicios.ErrAudienciaDemasiadoGrande):
		return err
	}
	return err
}
