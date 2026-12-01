package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

type Programaciones interface {
	CrearProgramacion(ctx context.Context, p modelos.Programacion) (int64, error)
	ProgramacionesDeHilo(ctx context.Context, ownerID string, hiloID int64) ([]modelos.Programacion, error)
	ProgramacionPorID(ctx context.Context, id int64) (modelos.Programacion, error)
	ActualizarProgramacion(ctx context.Context, id, revisionAntigua int64, instruccion, cron, zona string, proxima time.Time) error
	PausarProgramacion(ctx context.Context, id int64, pausar bool) error
}

func RegistrarProgramaciones(r *Registro, ctx *Contexto) {
	r.Registrar(herramientaListarProgramaciones(ctx))
	r.Registrar(herramientaCrearProgramacion(ctx))
	r.Registrar(herramientaProgramarMensaje(ctx))
	r.Registrar(herramientaEditarProgramacion(ctx))
	r.Registrar(herramientaPausarProgramacion(ctx))
}

func parsearID(v any) (int64, error) {
	switch x := v.(type) {
	case float64:
		return int64(x), nil
	case string:
		if strings.TrimSpace(x) == "" {
			return 0, errors.New("falta el id")
		}
		var n int64
		if _, err := fmt.Sscanf(strings.TrimSpace(x), "%d", &n); err != nil {
			return 0, fmt.Errorf("id invalido: %q", x)
		}
		return n, nil
	}
	return 0, errors.New("falta el id")
}

func lineaProgramacion(p modelos.Programacion) string {
	estado := p.Estado
	if p.Estado == modelos.ProgramacionActiva {
		estado = fmt.Sprintf("activa, próxima %s", p.Proxima.Format("2006-01-02 15:04"))
	}
	if p.ChatJID != "" {
		cuando := p.Proxima.Format("2006-01-02 15:04")
		if p.Cron != "" {
			cuando = fmt.Sprintf("cron %q, próxima %s", p.Cron, cuando)
		}
		return fmt.Sprintf("#%d [mensaje programado] a %s: %q · %s · rev %d · %s",
			p.ID, destinoLegible(p.ChatJID), acortarTexto(p.Instruccion, 120),
			cuando, p.Revision, estado)
	}
	return fmt.Sprintf("#%d [%s] %q · cron %q (%s) · rev %d · %s",
		p.ID, p.Tipo, p.Nombre, p.Cron, p.Zona, p.Revision, estado)
}

func zonaDelTurno(ctx *Contexto) string {
	if ctx != nil && strings.TrimSpace(ctx.Zona) != "" {
		return strings.TrimSpace(ctx.Zona)
	}
	return "America/Lima"
}

// cuandoProgramado acepta una fecha escrita por el modelo ("2006-01-02 15:04")
// o una fecha RFC3339. Se interpreta siempre en la zona del dueno, no en UTC:
// "manana a las 9" en Lima no es la misma hora que en el servidor.
func cuandoProgramado(raw, zona string, ahora time.Time) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, errors.New("falta la fecha y hora")
	}
	loc, err := time.LoadLocation(zona)
	if err != nil {
		return time.Time{}, fmt.Errorf("zona invalida: %w", err)
	}
	formatos := []string{"2006-01-02 15:04", "2006-01-02T15:04", time.RFC3339, "2006-01-02 15:04:05", "01-02 15:04"}
	for _, formato := range formatos {
		var t time.Time
		if formato == time.RFC3339 {
			t, err = time.Parse(formato, raw)
		} else {
			t, err = time.ParseInLocation(formato, raw, loc)
		}
		if err == nil {
			// "08-20 09:00" no trae año: se entiende la próxima vez que caiga
			// esa fecha, que es justo lo que sirve para un cumpleaños.
			if t.Year() == 0 {
				t = time.Date(ahora.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, loc)
				if !t.After(ahora) {
					t = t.AddDate(1, 0, 0)
				}
			}
			if !t.After(ahora) {
				return time.Time{}, fmt.Errorf("esa fecha ya pasó (%s); dime una futura", t.Format("2006-01-02 15:04"))
			}
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("no entendí la fecha %q; usa por ejemplo \"2026-08-20 09:00\"", raw)
}

func acortarTexto(texto string, maximo int) string {
	texto = strings.TrimSpace(texto)
	if maximo <= 0 || len([]rune(texto)) <= maximo {
		return texto
	}
	return string([]rune(texto)[:maximo]) + "…"
}

func destinoLegible(jid string) string {
	jid = strings.TrimSpace(jid)
	for _, sufijo := range []string{"@s.whatsapp.net", "@lid", "@c.us"} {
		if strings.HasSuffix(jid, sufijo) {
			return "+" + strings.TrimSuffix(jid, sufijo)
		}
	}
	return jid
}

func herramientaListarProgramaciones(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre:      "schedule_list",
		Descripcion: "Lista las programaciones de esta conversación.",
		Esquema:     objeto(map[string]any{}),
		Ejecutar: func(c context.Context, _ json.RawMessage) (string, error) {
			if ctx.Programaciones == nil {
				return "", errors.New("no hay programaciones configuradas en este turno")
			}
			if ctx.HiloID == 0 {
				return "", errors.New("este turno no está atado a un hilo")
			}

			ps, err := ctx.Programaciones.ProgramacionesDeHilo(c, ctx.owner(), ctx.HiloID)
			if err != nil {
				return "", err
			}
			if len(ps) == 0 {
				return "no hay ninguna programación en esta conversación", nil
			}

			var b strings.Builder
			for _, p := range ps {
				b.WriteString(lineaProgramacion(p))
				b.WriteString("\n")
			}
			return strings.TrimRight(b.String(), "\n"), nil
		},
	}
}

func herramientaCrearProgramacion(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre: "schedule_create",
		Descripcion: "Crea una tarea que se repite o se hace una sola vez. " +
			"Para una sola vez usa cuando (fecha y hora) o en_minutos; para repetir usa cron de 5 campos. " +
			"Si el dueño quiere un mensaje de WhatsApp a un número, usa schedule_message. " +
			"Úsala también para citas y reservas: cuando confirmas una cita con el cliente " +
			"(médica, de servicio, de visita…), créala aquí de una vez a la hora de la cita " +
			"con nombre \"Cita de X\" e instrucción \"Recuérdale a X su cita de Y el [día] a las [hora]\". " +
			"Así la cita aparece en la agenda del dueño y el recordatorio sale solo.",

		Esquema: objeto(map[string]any{
			"nombre":      texto("nombre corto para reconocerla (ej: resumen matutino)"),
			"instruccion": texto("qué debe hacer el agente cada vez que despierte"),
			"cron":        texto("expresión cron de 5 campos, ej: \"0 8 * * *\" todos los días a las 8; vacío si es una sola vez"),
			"cuando":      texto("para una sola vez: fecha y hora local, ej: \"2026-08-20 09:00\""),
			"en_minutos":  entero("para una sola vez: dentro de cuántos minutos (2 = en 2 minutos)"),
			"zona":        texto("zona horaria IANA, ej: America/Lima; vacío = la del dueño"),
			"una_vez":     booleano("true si debe ejecutarse una sola vez"),
		}, "nombre", "instruccion"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Nombre      string `json:"nombre"`
				Instruccion string `json:"instruccion"`
				Cron        string `json:"cron"`
				Cuando      string `json:"cuando"`
				EnMinutos   int    `json:"en_minutos"`
				Zona        string `json:"zona"`
				UnaVez      bool   `json:"una_vez"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendí los argumentos: %w", err)
			}
			if strings.TrimSpace(in.Nombre) == "" {
				return "", errors.New("falta el nombre")
			}
			if strings.TrimSpace(in.Instruccion) == "" {
				return "", errors.New("falta la instrucción")
			}
			zona := strings.TrimSpace(in.Zona)
			if zona == "" {
				zona = zonaDelTurno(ctx)
			}
			if err := servicios.ValidarZona(zona); err != nil {
				return "", err
			}
			if ctx.Programaciones == nil {
				return "", errors.New("no hay programaciones configuradas en este turno")
			}
			if ctx.HiloID == 0 {
				return "", errors.New("este turno no está atado a un hilo")
			}

			ahora := time.Now().In(mustLocation(zona))
			cron := strings.TrimSpace(in.Cron)
			cuando := strings.TrimSpace(in.Cuando)
			unaVez := in.UnaVez || cron == "" || cuando != "" || in.EnMinutos > 0
			if cuando != "" && in.EnMinutos > 0 {
				return "", errors.New("elige una cosa: cuando o en_minutos")
			}

			var proxima time.Time
			var runAt *time.Time
			if unaVez {
				switch {
				case cuando != "":
					t, err := cuandoProgramado(cuando, zona, ahora)
					if err != nil {
						return "", err
					}
					proxima = t
				case in.EnMinutos > 0:
					if in.EnMinutos > 525600 {
						return "", errors.New("en_minutos es demasiado grande; usa cuando para fechas lejanas")
					}
					proxima = ahora.Add(time.Duration(in.EnMinutos) * time.Minute)
				case cron != "":
					if err := servicios.ValidarCron(cron); err != nil {
						return "", err
					}
					t, err := servicios.ProximaToca(cron, zona, ahora)
					if err != nil {
						return "", err
					}
					proxima = t
				default:
					return "", errors.New("para una sola vez indica cuando, en_minutos o un cron")
				}
				if !proxima.After(ahora) {
					return "", errors.New("esa fecha ya pasó; dime una futura")
				}
				runAt = &proxima
			} else {
				if err := servicios.ValidarCron(cron); err != nil {
					return "", err
				}
				t, err := servicios.ProximaToca(cron, zona, ahora)
				if err != nil {
					return "", err
				}
				proxima = t
			}

			tipo := modelos.TipoRepetida
			if unaVez {
				tipo = modelos.TipoUnaVez
			}

			id, err := ctx.Programaciones.CrearProgramacion(c, modelos.Programacion{
				OwnerID: ctx.owner(), HiloID: ctx.HiloID,
				Nombre: in.Nombre, Instruccion: in.Instruccion,
				Cron: cron, Zona: zona, Tipo: tipo, RunAt: runAt, Proxima: proxima,
			})
			if err != nil {
				return "", err
			}

			return fmt.Sprintf("creada #%d %q; la próxima es %s (%s)",
				id, in.Nombre, proxima.Format("2006-01-02 15:04"), zona), nil
		},
	}
}

func mustLocation(zona string) *time.Location {
	loc, err := time.LoadLocation(zona)
	if err != nil {
		return time.UTC
	}
	return loc
}

func normalizarRepeticion(valor string) string {
	valor = strings.ToLower(strings.TrimSpace(valor))
	return strings.NewReplacer(
		"í", "i", "á", "a", "é", "e", "ó", "o", "ú", "u",
		"_", "", " ", "", "-", "",
	).Replace(valor)
}

func cronDeFecha(momento time.Time, repetir string) (string, error) {
	switch normalizarRepeticion(repetir) {
	case "diaria", "diario":
		return fmt.Sprintf("%d %d * * *", momento.Minute(), momento.Hour()), nil
	case "semanal":
		return fmt.Sprintf("%d %d * * %d", momento.Minute(), momento.Hour(), int(momento.Weekday())), nil
	case "mensual":
		return fmt.Sprintf("%d %d %d * *", momento.Minute(), momento.Hour(), momento.Day()), nil
	case "anual":
		return fmt.Sprintf("%d %d %d %d *", momento.Minute(), momento.Hour(), momento.Day(), int(momento.Month())), nil
	case "", "unavez":
		return "", nil
	default:
		return "", fmt.Errorf("no entiendo la repetición %q; usa una-vez, diaria, semanal, mensual o anual", repetir)
	}
}

func herramientaProgramarMensaje(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre: "schedule_message",
		Descripcion: "Programa un mensaje de WhatsApp real a un número, una vez o repetido. " +
			"Úsala cuando el dueño diga «mándame un mensaje por WhatsApp en 2 minutos», «recuérdame su cumpleaños cada año» o «escríbele a +51…». " +
			"El mensaje se envía aunque el agente esté ocupado; no despierta al modelo. " +
			"Solo se puede programar desde el chat web del dueño.",
		Esquema: objeto(map[string]any{
			"para":       texto("número con código de país (ej: +51999888777), o \"mi\" para el WhatsApp vinculado del dueño"),
			"texto":      texto("el mensaje exacto que se enviará"),
			"cuando":     texto("fecha y hora local, ej: \"2026-08-20 09:00\"; también acepta \"08-20 09:00\" para el próximo cumpleaños"),
			"en_minutos": entero("para una sola vez: dentro de cuántos minutos (2 = en 2 minutos)"),
			"repetir":    texto("una-vez (por defecto), diaria, semanal, mensual o anual; con cuando calcula el cron"),
			"cron":       texto("alternativa avanzada para repetir: cron de 5 campos; ej: \"0 9 20 8 *\" cada 20 de agosto a las 9"),
			"zona":       texto("zona horaria IANA; vacío = la del dueño"),
			"nombre":     texto("nombre corto para la lista de programaciones; opcional"),
		}, "para", "texto"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Para      string `json:"para"`
				Texto     string `json:"texto"`
				Cuando    string `json:"cuando"`
				EnMinutos int    `json:"en_minutos"`
				Repetir   string `json:"repetir"`
				Cron      string `json:"cron"`
				Zona      string `json:"zona"`
				Nombre    string `json:"nombre"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendí los argumentos: %w", err)
			}
			if strings.TrimSpace(in.Texto) == "" {
				return "", errors.New("el mensaje está vacío")
			}
			if len([]rune(in.Texto)) > 4000 {
				return "", errors.New("el mensaje es demasiado largo (máximo 4000 caracteres)")
			}
			if ctx.Programaciones == nil {
				return "", errors.New("no hay programaciones configuradas en este turno")
			}
			if ctx.HiloID == 0 {
				return "", errors.New("este turno no está atado a un hilo")
			}
			canal := ctx.Canal
			if canal == "" {
				canal = repositorios.CanalDeJID(ctx.ChatJID)
			}
			if canal != modelos.CanalWeb {
				return "", errors.New("solo puedo programar mensajes a números desde el chat web del dueño; en WhatsApp no escribo a terceros por ti")
			}

			zona := strings.TrimSpace(in.Zona)
			if zona == "" {
				zona = zonaDelTurno(ctx)
			}
			if err := servicios.ValidarZona(zona); err != nil {
				return "", err
			}
			repetir := normalizarRepeticion(in.Repetir)
			if repetir != "" && repetir != "unavez" &&
				repetir != "diaria" && repetir != "diario" && repetir != "semanal" &&
				repetir != "mensual" && repetir != "anual" {
				return "", fmt.Errorf("no entiendo la repetición %q; usa una-vez, diaria, semanal, mensual o anual", in.Repetir)
			}

			cuando := strings.TrimSpace(in.Cuando)
			cron := strings.TrimSpace(in.Cron)
			if cuando != "" && in.EnMinutos > 0 {
				return "", errors.New("elige una cosa: cuando o en_minutos")
			}
			if cron != "" && (cuando != "" || in.EnMinutos > 0) {
				return "", errors.New("elige una cosa: cron, o cuando/en_minutos")
			}
			if cron == "" && cuando == "" && in.EnMinutos <= 0 {
				return "", errors.New("dime cuándo: cuando con fecha y hora, en_minutos, o cron para repetir")
			}
			if in.EnMinutos > 525600 {
				return "", errors.New("en_minutos es demasiado grande; usa cuando para fechas lejanas")
			}

			destino, err := destinoProgramado(ctx, in.Para)
			if err != nil {
				return "", err
			}
			ahora := time.Now().In(mustLocation(zona))

			tipo := modelos.TipoUnaVez
			var runAt *time.Time
			var proxima time.Time
			switch {
			case cron != "":
				if err := servicios.ValidarCron(cron); err != nil {
					return "", err
				}
				proxima, err = servicios.ProximaToca(cron, zona, ahora)
				if err != nil {
					return "", err
				}
				tipo = modelos.TipoRepetida
			case repetir != "" && repetir != "unavez":
				if cuando == "" {
					return "", errors.New("para repetir con una frecuencia necesito cuando, para saber a qué hora empieza")
				}
				momento, err := cuandoProgramado(cuando, zona, ahora)
				if err != nil {
					return "", err
				}
				cron, err = cronDeFecha(momento, repetir)
				if err != nil {
					return "", err
				}
				// la primera vez es la fecha que dio el dueño; después el cron
				// calcula la siguiente. así "cada año desde 2030" no se adelanta
				// a 2027 solo porque el cron también caiga antes.
				proxima = momento
				tipo = modelos.TipoRepetida
			default:
				var momento time.Time
				if cuando != "" {
					momento, err = cuandoProgramado(cuando, zona, ahora)
					if err != nil {
						return "", err
					}
				} else {
					momento = ahora.Add(time.Duration(in.EnMinutos) * time.Minute)
				}
				if !momento.After(ahora) {
					return "", errors.New("esa fecha ya pasó; dime una futura")
				}
				proxima = momento
				runAt = &momento
			}

			nombre := strings.TrimSpace(in.Nombre)
			if nombre == "" {
				nombre = "Mensaje a " + destinoLegible(destino)
			}
			nombre = acortarTexto(nombre, 120)
			id, err := ctx.Programaciones.CrearProgramacion(c, modelos.Programacion{
				OwnerID: ctx.owner(), HiloID: ctx.HiloID, ChatJID: destino,
				Nombre: nombre, Instruccion: strings.TrimSpace(in.Texto),
				Zona: zona, Tipo: tipo, Cron: cron, RunAt: runAt, Proxima: proxima,
			})
			if err != nil {
				return "", err
			}
			detalle := cuando
			if tipo == modelos.TipoRepetida && cron != "" {
				detalle = "cron " + cron
			}
			if detalle == "" {
				detalle = proxima.Format("2006-01-02 15:04")
			}
			return fmt.Sprintf("programado #%d: enviaré «%s» a %s (%s, %s)",
				id, acortarTexto(in.Texto, 80), destinoLegible(destino),
				proxima.Format("2006-01-02 15:04"), detalle), nil
		},
	}
}

func destinoProgramado(ctx *Contexto, para string) (string, error) {
	para = strings.TrimSpace(para)
	if para == "" {
		return "", errors.New("falta el número de destino")
	}
	alias := strings.ToLower(para)
	alias = strings.NewReplacer("í", "i", "ó", "o", "á", "a", "é", "e", "ú", "u").Replace(alias)
	switch alias {
	case "mi", "yo", "mi numero", "mi telefono", "mi celular", "mi whatsapp", "mi whatsapp vinculado":
		if ctx.WA == nil {
			return "", errors.New("no hay transporte de WhatsApp en este turno")
		}
		conectable, ok := ctx.WA.(interface{ Estado() canal.Estado })
		if !ok {
			return "", errors.New("este transporte no sabe cuál es tu número")
		}
		estado := conectable.Estado()
		digitos := soloDigitos(estado.Numero)
		if digitos == "" {
			return "", errors.New("todavía no tengo tu número de WhatsApp vinculado")
		}
		return digitos + "@s.whatsapp.net", nil
	}
	if strings.Contains(para, "@") {
		if !servicios.EsChatDePersona(para) {
			return "", errors.New("el destino tiene que ser un chat de una persona, no un grupo o canal")
		}
		return para, nil
	}
	digitos := soloDigitos(para)
	if strings.HasPrefix(para, "+") && len(digitos) >= 8 && len(digitos) <= 15 {
		return digitos + "@s.whatsapp.net", nil
	}
	if len(digitos) >= 10 && len(digitos) <= 15 {
		return digitos + "@s.whatsapp.net", nil
	}
	return "", fmt.Errorf("para %q necesito el número con código de país (ej: +51934707514) o para: \"mi\" para tu WhatsApp vinculado", para)
}

func soloDigitos(texto string) string {
	var b strings.Builder
	for _, r := range texto {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func herramientaEditarProgramacion(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre: "schedule_update",
		Descripcion: "Cambia la instrucción, el cron o la zona de una programación. " +
			"Pasa la revision actual que devolvió schedule_list.",
		Esquema: objeto(map[string]any{
			"id":          entero("id de la programación"),
			"revision":    entero("revisión actual; si no coincide, la edición se rechaza"),
			"instruccion": texto("instrucción nueva; vacío = no cambiar"),
			"cron":        texto("cron nuevo; vacío = no cambiar"),
			"zona":        texto("zona nueva; vacío = no cambiar"),
		}, "id", "revision"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				ID          any    `json:"id"`
				Revision    int64  `json:"revision"`
				Instruccion string `json:"instruccion"`
				Cron        string `json:"cron"`
				Zona        string `json:"zona"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendí los argumentos: %w", err)
			}
			id, err := parsearID(in.ID)
			if err != nil {
				return "", err
			}
			if in.Cron != "" {
				if err := servicios.ValidarCron(in.Cron); err != nil {
					return "", err
				}
			}
			if in.Zona != "" {
				if err := servicios.ValidarZona(in.Zona); err != nil {
					return "", err
				}
			}
			if ctx.Programaciones == nil {
				return "", errors.New("no hay programaciones configuradas en este turno")
			}

			var proxima time.Time
			if in.Cron != "" {
				p, err := ctx.Programaciones.ProgramacionPorID(c, id)
				if err != nil {
					return "", err
				}
				zona := in.Zona
				if zona == "" {
					zona = p.Zona
				}
				proxima, err = servicios.ProximaToca(in.Cron, zona, time.Now())
				if err != nil {
					return "", err
				}
			}

			err = ctx.Programaciones.ActualizarProgramacion(c, id, in.Revision,
				in.Instruccion, in.Cron, in.Zona, proxima)
			if errors.Is(err, repositorios.ErrRevisionVieja) {
				return "la programación cambió mientras la editabas; vuelve a listarla", nil
			}
			if errors.Is(err, repositorios.ErrProgramacionNoExiste) {
				return fmt.Sprintf("no existe la programación #%d", id), nil
			}
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("actualizada #%d", id), nil
		},
	}
}

func herramientaPausarProgramacion(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre:      "schedule_pause",
		Descripcion: "Pausa o reanuda una programación. Pausada no despierta hasta que se reanude.",
		Esquema: objeto(map[string]any{
			"id":       entero("id de la programación"),
			"reanudar": booleano("true para reanudar; false u omitido para pausar"),
		}, "id"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				ID       any  `json:"id"`
				Reanudar bool `json:"reanudar"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendí los argumentos: %w", err)
			}
			id, err := parsearID(in.ID)
			if err != nil {
				return "", err
			}
			if ctx.Programaciones == nil {
				return "", errors.New("no hay programaciones configuradas en este turno")
			}

			err = ctx.Programaciones.PausarProgramacion(c, id, !in.Reanudar)
			if errors.Is(err, repositorios.ErrProgramacionNoExiste) {
				return fmt.Sprintf("no existe la programación #%d", id), nil
			}
			if err != nil {
				return "", err
			}
			if in.Reanudar {
				return fmt.Sprintf("reanudada #%d", id), nil
			}
			return fmt.Sprintf("pausada #%d", id), nil
		},
	}
}
