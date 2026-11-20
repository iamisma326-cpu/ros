package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// El seguimiento visto por el agente.
//
// El agente puede VER que secuencias hay, quien esta dentro y cuando le toca a
// cada uno, y puede meter un negocio en una secuencia que el dueno ya encendio.
// Lo que no puede es encender una: una secuencia apagada es una decision
// pendiente del dueno, y un asistente que enciende campanas de mensajes por su
// cuenta es la clase de ayuda que cuesta un numero de WhatsApp.
//
// Tampoco puede tocar los textos de los pasos. Escribirlos es del dueno; el
// agente los lee para saber que se le va a decir al cliente.

func registrarSeguimientoDeVentas(r *Registro, ctx *Contexto) {
	r.Registrar(Herramienta{
		Nombre: "followup_schedule",
		Descripcion: "Muestra los seguimientos automaticos (que pasos tienen y a quien le toca) y " +
			"mete un negocio en uno. Sirve para responder \"este cliente esta en seguimiento?\", " +
			"\"que le vamos a decir?\" y \"metelo al seguimiento de 3 dias\". " +
			"No puedes encender ni apagar secuencias: eso lo decide el dueno.",
		Esquema: objeto(map[string]any{
			"accion": enum([]string{"listar", "inscribir"},
				"listar = ver secuencias y quien esta dentro; inscribir = meter un negocio en una"),
			"negocio":   texto("id del negocio, tal como lo devuelve deal_list. solo para inscribir"),
			"secuencia": texto("nombre o numero de la secuencia. solo para inscribir"),
		}, "accion"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			if ctx.Secuencias == nil {
				return "", errors.New("el seguimiento no esta configurado")
			}
			var pedido struct {
				Accion    string `json:"accion"`
				Negocio   string `json:"negocio"`
				Secuencia string `json:"secuencia"`
			}
			if err := json.Unmarshal(args, &pedido); err != nil {
				return "", fmt.Errorf("argumentos invalidos: %w", err)
			}

			switch strings.ToLower(strings.TrimSpace(pedido.Accion)) {
			case "listar", "":
				return listarSeguimientos(c, ctx)
			case "inscribir":
				return inscribirEnSeguimiento(c, ctx, pedido.Negocio, pedido.Secuencia)
			default:
				return "", fmt.Errorf("accion %q desconocida: usa listar o inscribir", pedido.Accion)
			}
		},
	})
}

func listarSeguimientos(c context.Context, ctx *Contexto) (string, error) {
	secuencias, err := ctx.Secuencias.Listar(c)
	if err != nil {
		return "", explicarErrorDeSeguimiento(err)
	}
	inscripciones, err := ctx.Secuencias.Inscripciones(c, 0, "")
	if err != nil {
		return "", explicarErrorDeSeguimiento(err)
	}
	return textoDeLosSeguimientos(secuencias, inscripciones, ctx.Secuencias.UbicacionDelDueno()), nil
}

func textoDeLosSeguimientos(secuencias []repositorios.Secuencia,
	inscripciones []repositorios.InscripcionEnCurso, loc *time.Location) string {
	var b strings.Builder

	if len(secuencias) == 0 {
		b.WriteString("No hay ninguna secuencia de seguimiento creada. El dueño tiene que crearla en Ventas → Secuencias.\n")
	} else {
		b.WriteString("Secuencias:\n")
		for _, s := range secuencias {
			estado := "apagada"
			if s.Activa {
				estado = "encendida"
			}
			fmt.Fprintf(&b, "- #%d «%s» (%s), %d pasos, %s de %s a %s\n",
				s.ID, s.Nombre, estado, len(s.Pasos), diasLegibles(s.Dias), s.HoraInicio, s.HoraFin)
			for _, p := range s.PasosOrdenados() {
				cuando := "sale al inscribir"
				if p.Orden > 1 {
					cuando = fmt.Sprintf("a las %s de la anterior", horasLegibles(p.EsperaHoras))
				}
				fmt.Fprintf(&b, "    paso %d (%s): %s\n", p.Orden, cuando, recortarUnaLinea(p.Texto, 90))
			}
		}
	}

	b.WriteString("\nSeguimientos en curso:\n")
	if len(inscripciones) == 0 {
		b.WriteString("  ninguno\n")
		return b.String()
	}
	for _, i := range inscripciones {
		fmt.Fprintf(&b, "  %s — «%s», paso %d de %d, %s",
			i.NegocioTitulo, i.SecuenciaNombre, i.PasoActual, i.PasosTotal, estadoDeInscripcion(i))
		if i.ProximoEnvio != nil {
			fmt.Fprintf(&b, ", proximo el %s", i.ProximoEnvio.In(loc).Format("2/1 15:04"))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// textoDelSeguimientoDeUnNegocio es el bloque que se pega debajo de la ficha de
// un negocio. Dice cual esta en curso y cuando, o que no hay ninguno.
func textoDelSeguimientoDeUnNegocio(inscripciones []repositorios.InscripcionEnCurso, loc *time.Location) string {
	if len(inscripciones) == 0 {
		return "\nSeguimiento: ninguno en curso.\n"
	}
	var b strings.Builder
	b.WriteString("\nSeguimiento automático:\n")
	for _, i := range inscripciones {
		fmt.Fprintf(&b, "  «%s» paso %d de %d, %s", i.SecuenciaNombre, i.PasoActual, i.PasosTotal,
			estadoDeInscripcion(i))
		if i.ProximoEnvio != nil {
			fmt.Fprintf(&b, ", proximo el %s", i.ProximoEnvio.In(loc).Format("2/1 15:04"))
		}
		if i.UltimoError != "" {
			fmt.Fprintf(&b, " (ultimo error: %s)", i.UltimoError)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func estadoDeInscripcion(i repositorios.InscripcionEnCurso) string {
	switch i.Estado {
	case repositorios.InscripcionPausada:
		return "pausado"
	case repositorios.InscripcionTerminada:
		if i.MotivoFin != "" {
			return "terminado (" + i.MotivoFin + ")"
		}
		return "terminado"
	case repositorios.InscripcionCancelada:
		return "cancelado"
	default:
		return "en curso"
	}
}

func inscribirEnSeguimiento(c context.Context, ctx *Contexto, negocio, referencia string) (string, error) {
	if strings.TrimSpace(negocio) == "" {
		return "", errors.New("falta el negocio: usa el id que devuelve deal_list")
	}
	if strings.TrimSpace(referencia) == "" {
		return "", errors.New("falta la secuencia: usa followup_schedule con accion listar para ver cuales hay")
	}

	secuencias, err := ctx.Secuencias.Listar(c)
	if err != nil {
		return "", explicarErrorDeSeguimiento(err)
	}
	secuencia, err := resolverSecuencia(secuencias, referencia)
	if err != nil {
		return "", err
	}

	inscripcion, err := ctx.Secuencias.Inscribir(c, negocio, secuencia.ID)
	if err != nil {
		return "", explicarErrorDeSeguimiento(err)
	}

	loc := ctx.Secuencias.UbicacionDelDueno()
	var b strings.Builder
	fmt.Fprintf(&b, "Listo: el negocio entro en «%s».\n", secuencia.Nombre)
	if inscripcion.ProximoEnvio != nil {
		fmt.Fprintf(&b, "Primer paso: %s.\n", inscripcion.ProximoEnvio.In(loc).Format("2/1 a las 15:04"))
	}
	b.WriteString("Se detiene solo si el cliente contesta. Dilo asi si te preguntan: no hace falta " +
		"avisar de que \"se le va a escribir\".")
	return b.String(), nil
}

// resolverSecuencia acepta el numero o el nombre. El nombre se compara sin
// mayusculas ni acentos y admite que este contenido: el agente escribe "3 dias"
// y la secuencia se llama "Seguimiento de 3 dias".
func resolverSecuencia(secuencias []repositorios.Secuencia, referencia string) (repositorios.Secuencia, error) {
	referencia = strings.TrimSpace(referencia)
	if numero, err := strconv.ParseInt(referencia, 10, 64); err == nil {
		for _, s := range secuencias {
			if s.ID == numero {
				return s, nil
			}
		}
		return repositorios.Secuencia{}, fmt.Errorf("no hay ninguna secuencia con el numero %d", numero)
	}

	buscado := sinAcentos(strings.ToLower(referencia))
	var exacta *repositorios.Secuencia
	var parciales []repositorios.Secuencia
	for i := range secuencias {
		nombre := sinAcentos(strings.ToLower(secuencias[i].Nombre))
		if nombre == buscado {
			exacta = &secuencias[i]
			break
		}
		if strings.Contains(nombre, buscado) {
			parciales = append(parciales, secuencias[i])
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
		for _, s := range parciales {
			nombres = append(nombres, fmt.Sprintf("#%d «%s»", s.ID, s.Nombre))
		}
		return repositorios.Secuencia{}, fmt.Errorf("hay varias secuencias que coinciden con %q: %s. Dime el numero",
			referencia, strings.Join(nombres, ", "))
	}
	return repositorios.Secuencia{}, fmt.Errorf("no hay ninguna secuencia que se llama %q", referencia)
}

func sinAcentos(texto string) string {
	reemplazos := strings.NewReplacer(
		"á", "a", "à", "a", "ä", "a", "â", "a",
		"é", "e", "è", "e", "ë", "e", "ê", "e",
		"í", "i", "ì", "i", "ï", "i", "î", "i",
		"ó", "o", "ò", "o", "ö", "o", "ô", "o",
		"ú", "u", "ù", "u", "ü", "u", "û", "u",
		"ñ", "n",
	)
	return reemplazos.Replace(texto)
}

func diasLegibles(dias []string) string {
	if len(dias) == 0 {
		return "ningun dia"
	}
	if len(dias) == 5 && contieneTodos(dias, "lun", "mar", "mie", "jue", "vie") {
		return "de lunes a viernes"
	}
	if len(dias) == 7 {
		return "todos los dias"
	}
	return strings.Join(dias, ", ")
}

func contieneTodos(lista []string, valores ...string) bool {
	for _, valor := range valores {
		encontrado := false
		for _, item := range lista {
			if item == valor {
				encontrado = true
				break
			}
		}
		if !encontrado {
			return false
		}
	}
	return true
}

func horasLegibles(horas int) string {
	switch {
	case horas == 1:
		return "1 hora"
	case horas < 24:
		return fmt.Sprintf("%d horas", horas)
	case horas == 24:
		return "24 horas"
	case horas%24 == 0:
		return fmt.Sprintf("%d dias", horas/24)
	default:
		return fmt.Sprintf("%d dias y %d h", horas/24, horas%24)
	}
}

func recortarUnaLinea(texto string, max int) string {
	plano := strings.Join(strings.Fields(texto), " ")
	if len(plano) <= max {
		return plano
	}
	cortado := []rune(plano)
	if len(cortado) <= max {
		return plano
	}
	return strings.TrimSpace(string(cortado[:max])) + "…"
}

// explicarErrorDeSeguimiento traduce el error a algo que el agente pueda
// contarle al dueno, y que le diga que hacer en vez de solo que fallo.
func explicarErrorDeSeguimiento(err error) error {
	switch {
	case errors.Is(err, servicios.ErrSecuenciaInactiva):
		return errors.New("esa secuencia esta apagada: no manda nada hasta que el dueño la encienda " +
			"en Ventas → Secuencias. Dile eso, no la inscribas en otra por tu cuenta")
	case errors.Is(err, servicios.ErrSecuenciaEnUso):
		return errors.New("esa secuencia tiene seguimientos en curso, asi que no se pueden cambiar sus " +
			"pasos sin cambiarle el guion a quien va a mitad de camino. Se puede crear otra")
	case errors.Is(err, servicios.ErrYaEnSeguimiento):
		return errors.New("ese negocio ya esta en esa secuencia")
	case errors.Is(err, servicios.ErrNegocioCerrado):
		return errors.New("ese negocio ya esta cerrado: el seguimiento se detuvo solo")
	case errors.Is(err, servicios.ErrNegocioSinContacto):
		return errors.New("ese negocio no tiene contacto vinculado: sin numero al que escribir no hay " +
			"seguimiento. Vinculale un contacto primero")
	case errors.Is(err, servicios.ErrContactoVetado):
		return fmt.Errorf("no se puede inscribir: %w. El veto lo levanta el dueño desde la ficha del "+
			"contacto, no se salta desde aqui", err)
	case errors.Is(err, servicios.ErrInscripcionCerrada):
		return errors.New("ese seguimiento ya termino")
	case errors.Is(err, servicios.ErrEmbudoDistinto):
		return errors.New("ese negocio es de otro embudo y esa secuencia no le corresponde")
	case errors.Is(err, servicios.ErrSecuenciaSinPasos):
		return errors.New("esa secuencia no tiene pasos todavia")
	default:
		return err
	}
}
