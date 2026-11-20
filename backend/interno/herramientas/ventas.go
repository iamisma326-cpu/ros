package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// Las herramientas de ventas. El agente lee el embudo y propone; los numeros
// salen de la base, nunca del modelo.
//
// El alcance del agente es una lista explicita de etapas del dueno
// (embudos.ajustes.agente_etapas). Vacia por defecto: el agente puede CREAR y
// LEER, pero no mover nada hasta que el dueno lo habilite. Es la diferencia
// entre un asistente y un pasante con las llaves del deposito.

func RegistrarVentas(r *Registro, ctx *Contexto) {
	registrarListaDeNegocios(r, ctx)
	registrarFichaDeNegocio(r, ctx)
	registrarCrearNegocio(r, ctx)
	registrarEditarNegocio(r, ctx)
	registrarMoverNegocio(r, ctx)
	registrarNotaDeNegocio(r, ctx)
	registrarCerrarNegocio(r, ctx)
	registrarReporteDeVentas(r, ctx)
	registrarSeguimientoDeVentas(r, ctx)
	registrarCampaniasDeVentas(r, ctx)
}

func registrarListaDeNegocios(r *Registro, ctx *Contexto) {
	r.Registrar(Herramienta{
		Nombre: "deal_list",
		Descripcion: "Lista los negocios abiertos del embudo de ventas, agrupados por etapa, con " +
			"titulo, valor, contacto y cuantos dias llevan sin movimiento. Usala para responder " +
			"que hay abierto, que se enfrio o cuanto hay en una etapa. Devuelve el id de cada " +
			"negocio: es el que necesitas para deal_get, deal_move, deal_note y deal_close.",
		Esquema: objeto(map[string]any{
			"etapa":               texto("nombre de la etapa por la que filtrar. vacio = todas"),
			"dias_sin_movimiento": entero("si lo pones, solo devuelve los que llevan tantos dias o mas sin tocarse"),
			"limite":              entero("cuantos devolver como maximo. por defecto 40"),
		}),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			if ctx.Ventas == nil {
				return "", fmt.Errorf("no puedo leer el embudo ahora mismo")
			}
			var pedido struct {
				Etapa             string  `json:"etapa"`
				DiasSinMovimiento float64 `json:"dias_sin_movimiento"`
				Limite            float64 `json:"limite"`
			}
			if len(args) > 0 && string(args) != "null" {
				_ = json.Unmarshal(args, &pedido)
			}
			limite := int(pedido.Limite)
			if limite <= 0 || limite > 200 {
				limite = 40
			}
			tablero, err := ctx.Ventas.Tablero(c, 0)
			if err != nil {
				return "", fmt.Errorf("no pude leer el embudo: %w", err)
			}
			return textoDelTablero(tablero, pedido.Etapa, int(pedido.DiasSinMovimiento), limite), nil
		},
	})
}

func registrarFichaDeNegocio(r *Registro, ctx *Contexto) {
	r.Registrar(Herramienta{
		Nombre: "deal_get",
		Descripcion: "Devuelve la ficha de un negocio: etapa, valor, contacto, sus tareas pendientes y su " +
			"linea de tiempo (que paso y cuando). Usala antes de proponer un cambio, para no inventar el estado.",
		Esquema: objeto(map[string]any{
			"negocio": texto("id del negocio tal como lo devuelve deal_list"),
		}, "negocio"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			if ctx.Ventas == nil {
				return "", fmt.Errorf("no puedo leer el embudo ahora mismo")
			}
			var pedido struct {
				Negocio string `json:"negocio"`
			}
			if err := json.Unmarshal(args, &pedido); err != nil {
				return "", fmt.Errorf("argumentos invalidos: %w", err)
			}
			ficha, err := ctx.Ventas.Ficha(c, uuidDeTexto(pedido.Negocio))
			if err != nil {
				return "", explicarErrorDeNegocio(err)
			}
			salida := textoDeLaFicha(ficha)
			// el seguimiento se pega debajo porque es parte de "que pasa con
			// este negocio": sin el, el agente no sabe que manana le escribimos
			// y puede proponer el mismo mensaje otra vez.
			if ctx.Secuencias != nil {
				if seguimientos, err := ctx.Secuencias.DelNegocio(c, ficha.Negocio.ID); err == nil {
					salida += textoDelSeguimientoDeUnNegocio(seguimientos, ctx.Secuencias.UbicacionDelDueno())
				}
			}
			return salida, nil
		},
	})
}

func registrarCrearNegocio(r *Registro, ctx *Contexto) {
	r.Registrar(Herramienta{
		Nombre: "deal_create",
		Descripcion: "Abre una oportunidad en el embudo. Nace en la primera etapa salvo que pidas " +
			"otra. Si el dueño te da un nombre o un telefono en vez de un chat, no lo vincules " +
			"inventando un identificador: crea el negocio sin contacto y dile que falta vincularlo.",
		Esquema: objeto(map[string]any{
			"titulo":   texto("de que va el negocio, en una linea"),
			"contacto": texto("jid del contacto (termina en @s.whatsapp.net o @lid). opcional"),
			"etapa":    texto("nombre de la etapa donde entra. vacio = la primera"),
			"valor":    numero("valor en unidades de la moneda, no en centavos. opcional"),
			"moneda":   texto("codigo de moneda, por ejemplo PEN. vacio = la del embudo"),
		}, "titulo"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			if ctx.Ventas == nil {
				return "", fmt.Errorf("no puedo escribir en el embudo ahora mismo")
			}
			var pedido struct {
				Titulo   string `json:"titulo"`
				Contacto string `json:"contacto"`
				Etapa    string `json:"etapa"`
				Valor    *monto `json:"valor"`
				Moneda   string `json:"moneda"`
			}
			if err := json.Unmarshal(args, &pedido); err != nil {
				return "", fmt.Errorf("argumentos invalidos: %w", err)
			}
			entrada := servicios.EntradaNegocio{
				Titulo:      pedido.Titulo,
				ContactoJID: strings.TrimSpace(pedido.Contacto),
				Moneda:      pedido.Moneda,
				Origen:      "agente",
			}
			if pedido.Valor != nil {
				centavos := int64(math.Round(float64(*pedido.Valor) * 100))
				entrada.ValorCentavos = &centavos
			}
			if nombre := strings.TrimSpace(pedido.Etapa); nombre != "" {
				embudo, err := ctx.Ventas.Tablero(c, 0)
				if err != nil {
					return "", explicarErrorDeNegocio(err)
				}
				etapa, ok := etapaPorNombre(embudo.Embudo, nombre)
				if !ok {
					return "", fmt.Errorf("no hay una etapa llamada %q; las que hay son: %s",
						nombre, nombresDeEtapas(embudo.Embudo))
				}
				entrada.EtapaID = etapa.ID
			}
			negocio, err := ctx.Ventas.Crear(c, entrada)
			if err != nil {
				return "", explicarErrorDeNegocio(err)
			}
			return fmt.Sprintf("Negocio abierto: %s (id %s), en la etapa %s.",
				negocio.Titulo, negocio.UUID, nombreDeEtapaPorID(c, ctx, negocio.EtapaID)), nil
		},
	})
}

func registrarEditarNegocio(r *Registro, ctx *Contexto) {
	r.Registrar(Herramienta{
		Nombre: "deal_update",
		Descripcion: "Cambia el titulo, el valor o los campos de un negocio. No mueve de etapa: " +
			"para eso esta deal_move. Un valor sin unidad se interpreta en unidades de la moneda " +
			"(12.5 son doce con cincuenta, no doce centavos).",
		Esquema: objeto(map[string]any{
			"negocio": texto("id del negocio"),
			"titulo":  texto("nuevo titulo. opcional"),
			"valor":   numero("nuevo valor en unidades de la moneda. opcional"),
			"moneda":  texto("nueva moneda. opcional"),
			"campos": map[string]any{
				"type":                 "object",
				"description":          "campos personalizados a fusionar con los que ya tiene",
				"additionalProperties": true,
			},
		}, "negocio"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			if ctx.Ventas == nil {
				return "", fmt.Errorf("no puedo escribir en el embudo ahora mismo")
			}
			var pedido struct {
				Negocio string         `json:"negocio"`
				Titulo  *string        `json:"titulo"`
				Valor   *monto         `json:"valor"`
				Moneda  *string        `json:"moneda"`
				Campos  map[string]any `json:"campos"`
			}
			if err := json.Unmarshal(args, &pedido); err != nil {
				return "", fmt.Errorf("argumentos invalidos: %w", err)
			}
			cambio := repositorios.CambioNegocio{
				Titulo: pedido.Titulo,
				Moneda: pedido.Moneda,
				Campos: pedido.Campos,
			}
			if pedido.Valor != nil {
				centavos := int64(math.Round(float64(*pedido.Valor) * 100))
				cambio.ValorCentavos = &centavos
			}
			negocio, err := ctx.Ventas.Editar(c, uuidDeTexto(pedido.Negocio), cambio, "agente")
			if err != nil {
				return "", explicarErrorDeNegocio(err)
			}
			return fmt.Sprintf("Actualizado: %s (id %s).", negocio.Titulo, negocio.UUID), nil
		},
	})
}

func registrarMoverNegocio(r *Registro, ctx *Contexto) {
	r.Registrar(Herramienta{
		Nombre: "deal_move",
		Descripcion: "Mueve un negocio a otra etapa por su nombre. Solo funciona en las etapas " +
			"que el dueño habilito para el agente; si la etapa no esta habilitada, dilo en vez de " +
			"buscar otra salida. Para la etapa de perdido hace falta un motivo: usa deal_close.",
		Esquema: objeto(map[string]any{
			"negocio": texto("id del negocio"),
			"etapa":   texto("nombre exacto de la etapa destino"),
			"motivo":  texto("solo si la etapa es de perdida: por que se perdio"),
		}, "negocio", "etapa"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			if ctx.Ventas == nil {
				return "", fmt.Errorf("no puedo escribir en el embudo ahora mismo")
			}
			var pedido struct {
				Negocio string `json:"negocio"`
				Etapa   string `json:"etapa"`
				Motivo  string `json:"motivo"`
			}
			if err := json.Unmarshal(args, &pedido); err != nil {
				return "", fmt.Errorf("argumentos invalidos: %w", err)
			}
			id := uuidDeTexto(pedido.Negocio)
			ficha, err := ctx.Ventas.Ficha(c, id)
			if err != nil {
				return "", explicarErrorDeNegocio(err)
			}
			etapa, ok := etapaPorNombre(ficha.Embudo, pedido.Etapa)
			if !ok {
				return "", fmt.Errorf("no hay una etapa llamada %q; las que hay son: %s",
					pedido.Etapa, nombresDeEtapas(ficha.Embudo))
			}
			if !etapaHabilitadaParaElAgente(ficha.Embudo, etapa.ID) {
				return "", fmt.Errorf("el dueño no habilito la etapa %q para que yo mueva negocios. "+
					"Se lo tengo que pedir; no la muevas por otra via", etapa.Nombre)
			}
			if etapa.Tipo == "perdido" && strings.TrimSpace(pedido.Motivo) == "" {
				return "", fmt.Errorf("para mover a %q hace falta un motivo: preguntale al dueño por que se perdio", etapa.Nombre)
			}
			negocio, err := ctx.Ventas.Mover(c, id, etapa.ID, pedido.Motivo, "agente")
			if err != nil {
				return "", explicarErrorDeNegocio(err)
			}
			return fmt.Sprintf("%s paso a la etapa %s.", negocio.Titulo, etapa.Nombre), nil
		},
	})
}

func registrarNotaDeNegocio(r *Registro, ctx *Contexto) {
	r.Registrar(Herramienta{
		Nombre: "deal_note",
		Descripcion: "Deja una nota en la linea de tiempo de un negocio. La nota es para el " +
			"dueño: escribela en una o dos lineas, sin markdown.",
		Esquema: objeto(map[string]any{
			"negocio": texto("id del negocio"),
			"texto":   texto("la nota"),
		}, "negocio", "texto"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			if ctx.Ventas == nil {
				return "", fmt.Errorf("no puedo escribir en el embudo ahora mismo")
			}
			var pedido struct {
				Negocio string `json:"negocio"`
				Texto   string `json:"texto"`
			}
			if err := json.Unmarshal(args, &pedido); err != nil {
				return "", fmt.Errorf("argumentos invalidos: %w", err)
			}
			if err := ctx.Ventas.Anotar(c, uuidDeTexto(pedido.Negocio), pedido.Texto, "agente"); err != nil {
				return "", explicarErrorDeNegocio(err)
			}
			return "Nota guardada en la linea de tiempo del negocio.", nil
		},
	})
}

func registrarCerrarNegocio(r *Registro, ctx *Contexto) {
	r.Registrar(Herramienta{
		Nombre: "deal_close",
		Descripcion: "Cierra un negocio como ganado o perdido. Perder exige un motivo: sin motivo " +
			"el reporte de perdidas no sirve para nada. Cerrar lo mueve a la etapa de cierre del embudo.",
		Esquema: objeto(map[string]any{
			"negocio":   texto("id del negocio"),
			"resultado": enum([]string{"ganado", "perdido"}, "como termino"),
			"motivo":    texto("obligatorio si es perdido; opcional si es ganado"),
		}, "negocio", "resultado"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			if ctx.Ventas == nil {
				return "", fmt.Errorf("no puedo escribir en el embudo ahora mismo")
			}
			var pedido struct {
				Negocio   string `json:"negocio"`
				Resultado string `json:"resultado"`
				Motivo    string `json:"motivo"`
			}
			if err := json.Unmarshal(args, &pedido); err != nil {
				return "", fmt.Errorf("argumentos invalidos: %w", err)
			}
			negocio, err := ctx.Ventas.Cerrar(c, uuidDeTexto(pedido.Negocio), pedido.Resultado, pedido.Motivo, "agente")
			if err != nil {
				return "", explicarErrorDeNegocio(err)
			}
			return fmt.Sprintf("%s quedo como %s.", negocio.Titulo, negocio.Estado), nil
		},
	})
}

// ─── ayudas de lectura ─────────────────────────────────────────────────────

func textoDelTablero(tablero servicios.Tablero, etapaBuscada string, dias int, limite int) string {
	var b strings.Builder
	filtro := strings.TrimSpace(etapaBuscada)
	ahora := time.Now().UTC()
	mostrados := 0

	fmt.Fprintf(&b, "Embudo %q, %d negocios abiertos.\n", tablero.Embudo.Nombre, tablero.Abiertos)
	for _, columna := range tablero.Columnas {
		if filtro != "" && !strings.EqualFold(columna.Etapa.Nombre, filtro) {
			continue
		}
		fmt.Fprintf(&b, "\n%s (%d)", columna.Etapa.Nombre, columna.Abiertos)
		if len(columna.Totales) > 0 {
			fmt.Fprintf(&b, " — %s", textoDeTotales(columna.Totales))
		}
		b.WriteString("\n")
		if columna.Abiertos == 0 {
			b.WriteString("  vacia\n")
			continue
		}
		for _, n := range columna.Negocios {
			diasParado := int(ahora.Sub(n.Actualizado).Hours() / 24)
			if dias > 0 && diasParado < dias {
				continue
			}
			if mostrados >= limite {
				b.WriteString("  … y mas\n")
				return b.String()
			}
			mostrados++
			fmt.Fprintf(&b, "  · %s — id %s", n.Titulo, n.UUID)
			if n.ValorCentavos != nil {
				fmt.Fprintf(&b, " — %s", formatoDinero(*n.ValorCentavos, n.Moneda))
			} else {
				b.WriteString(" — sin valor")
			}
			if n.ContactoJID != "" {
				fmt.Fprintf(&b, " — %s", nombreDeContacto(n.ContactoJID))
			}
			if diasParado >= 7 {
				fmt.Fprintf(&b, " — %d dias sin movimiento", diasParado)
			}
			b.WriteString("\n")
		}
	}
	if mostrados == 0 {
		b.WriteString("\nNo hay ningun negocio que cumpla eso.")
	}
	return b.String()
}

// textoDeLasTareasDeUnNegocio lista lo que hay que hacer con ese negocio.
// Va aparte del timeline porque una tarea abierta no es algo que paso: es algo
// que falta, y mezclarlas haria que el agente leyera el pendiente como historia.
func textoDeLasTareasDeUnNegocio(tareas []modelos.Tarea) string {
	if len(tareas) == 0 {
		return "\nTareas: ninguna apuntada.\n"
	}
	var b strings.Builder
	b.WriteString("\nTareas (lo que falta, no lo que paso):\n")
	for _, t := range tareas {
		b.WriteString("  ")
		b.WriteString(lineaTarea(t))
		b.WriteString("\n")
	}
	return b.String()
}

func textoDeLaFicha(ficha servicios.FichaNegocio) string {
	var b strings.Builder
	n := ficha.Negocio
	fmt.Fprintf(&b, "%s\n", n.Titulo)
	fmt.Fprintf(&b, "id: %s\n", n.UUID)
	fmt.Fprintf(&b, "etapa: %s (%s)\n", ficha.Etapa.Nombre, ficha.Etapa.Tipo)
	fmt.Fprintf(&b, "estado: %s\n", n.Estado)
	if n.ValorCentavos != nil {
		fmt.Fprintf(&b, "valor: %s\n", formatoDinero(*n.ValorCentavos, n.Moneda))
	} else {
		b.WriteString("valor: sin valor\n")
	}
	if n.MotivoPerdida != "" {
		fmt.Fprintf(&b, "motivo de perdida: %s\n", n.MotivoPerdida)
	}
	if ficha.Contacto.JID != "" {
		nombre := ficha.Contacto.Nombre
		if nombre == "" {
			nombre = "sin nombre"
		}
		fmt.Fprintf(&b, "contacto: %s (%s)\n", nombre, ficha.Contacto.JID)
	} else {
		b.WriteString("contacto: sin vincular\n")
	}
	if len(n.Campos) > 0 {
		crudo, _ := json.Marshal(n.Campos)
		fmt.Fprintf(&b, "campos: %s\n", crudo)
	}

	b.WriteString("\nLinea de tiempo (lo mas reciente arriba):\n")
	if len(ficha.Actividades) == 0 {
		b.WriteString("  sin actividad registrada\n")
		return b.String()
	}
	for _, a := range ficha.Actividades {
		fmt.Fprintf(&b, "  %s — %s (%s)\n",
			a.Cuando.Format("2006-01-02 15:04"), servicios.NombreDeActividad(a.Tipo), a.Autor)
		if detalle := detalleDeActividad(a.Payload); detalle != "" {
			fmt.Fprintf(&b, "      %s\n", detalle)
		}
	}
	return b.String()
}

func detalleDeActividad(payload map[string]any) string {
	if payload == nil {
		return ""
	}
	if texto, ok := payload["texto"].(string); ok && texto != "" {
		return texto
	}
	partes := []string{}
	for _, clave := range []string{"de_etapa_id", "a_etapa_id", "motivo", "origen", "despues"} {
		if valor, ok := payload[clave]; ok && valor != nil {
			partes = append(partes, fmt.Sprintf("%s=%v", clave, valor))
		}
	}
	return strings.Join(partes, " ")
}

func textoDeTotales(totales map[string]int64) string {
	partes := make([]string, 0, len(totales))
	for moneda, centavos := range totales {
		partes = append(partes, formatoDinero(centavos, moneda))
	}
	return strings.Join(partes, " + ")
}

func formatoDinero(centavos int64, moneda string) string {
	signo := ""
	if centavos < 0 {
		signo = "-"
		centavos = -centavos
	}
	return fmt.Sprintf("%s%s %s.%02d", signo, simboloDe(moneda), miles(centavos/100), centavos%100)
}

func simboloDe(moneda string) string {
	switch strings.ToUpper(moneda) {
	case "PEN":
		return "S/"
	case "USD":
		return "$"
	case "EUR":
		return "€"
	}
	return moneda
}

func miles(n int64) string {
	texto := fmt.Sprintf("%d", n)
	if len(texto) <= 3 {
		return texto
	}
	var b strings.Builder
	inicio := len(texto) % 3
	if inicio == 0 {
		inicio = 3
	}
	b.WriteString(texto[:inicio])
	for i := inicio; i < len(texto); i += 3 {
		b.WriteString(",")
		b.WriteString(texto[i : i+3])
	}
	return b.String()
}

func etapaPorNombre(embudo repositorios.Embudo, nombre string) (repositorios.Etapa, bool) {
	nombre = strings.TrimSpace(nombre)
	for _, etapa := range embudo.Etapas {
		if etapa.Archivada {
			continue
		}
		if strings.EqualFold(etapa.Nombre, nombre) {
			return etapa, true
		}
	}
	return repositorios.Etapa{}, false
}

func nombresDeEtapas(embudo repositorios.Embudo) string {
	nombres := []string{}
	for _, etapa := range embudo.Etapas {
		if !etapa.Archivada {
			nombres = append(nombres, etapa.Nombre)
		}
	}
	return strings.Join(nombres, ", ")
}

// etapaHabilitadaParaElAgente: solo el true explicito habilita. la lista vive
// en embudos.ajustes.agente_etapas y la escribe el dueno desde la pantalla.
func etapaHabilitadaParaElAgente(embudo repositorios.Embudo, etapaID int64) bool {
	crudo, ok := embudo.Ajustes["agente_etapas"]
	if !ok {
		return false
	}
	lista, ok := crudo.([]any)
	if !ok {
		return false
	}
	for _, item := range lista {
		if numero, ok := item.(float64); ok && int64(numero) == etapaID {
			return true
		}
	}
	return false
}

func nombreDeEtapaPorID(c context.Context, ctx *Contexto, etapaID int64) string {
	tablero, err := ctx.Ventas.Tablero(c, 0)
	if err != nil {
		return "una etapa"
	}
	for _, columna := range tablero.Columnas {
		if columna.Etapa.ID == etapaID {
			return columna.Etapa.Nombre
		}
	}
	return "una etapa"
}

func nombreDeContacto(jid string) string {
	if i := strings.IndexByte(jid, '@'); i > 0 {
		return jid[:i]
	}
	return jid
}

func uuidDeTexto(crudo string) uuid.UUID {
	id, err := uuid.Parse(strings.TrimSpace(crudo))
	if err != nil {
		return uuid.Nil
	}
	return id
}

func explicarErrorDeNegocio(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, repositorios.ErrNegocioNoExiste), errors.Is(err, repositorios.ErrEtapaNoExiste):
		return fmt.Errorf("no encontre ese negocio. corre deal_list y usa el id que aparece ahi")
	case errors.Is(err, servicios.ErrSinEmbudo):
		return fmt.Errorf("todavia no hay un embudo de ventas configurado")
	case errors.Is(err, servicios.ErrMotivoObligatorio):
		return fmt.Errorf("para perder un negocio hace falta un motivo: preguntale al dueño por que se perdio")
	case errors.Is(err, servicios.ErrNegocioYaCerrado):
		return fmt.Errorf("ese negocio ya esta cerrado asi; no hay nada que cambiar")
	}
	return err
}

// monto acepta 12.5 y "12.5": los modelos mandan las dos formas y perder el
// valor por un tipo de JSON seria un error tonto que se nota tarde.
type monto float64

func (m *monto) UnmarshalJSON(datos []byte) error {
	texto := strings.TrimSpace(strings.Trim(string(datos), `"`))
	if texto == "" || texto == "null" {
		*m = 0
		return nil
	}
	valor, err := strconv.ParseFloat(strings.ReplaceAll(texto, ",", "."), 64)
	if err != nil {
		return fmt.Errorf("monto invalido: %q", texto)
	}
	*m = monto(valor)
	return nil
}

// ─── reporte ───────────────────────────────────────────────────────────────

func registrarReporteDeVentas(r *Registro, ctx *Contexto) {
	r.Registrar(Herramienta{
		Nombre: "sales_report",
		Descripcion: "Resume las ventas de un periodo: cuanto se gano, en que moneda, cuantos " +
			"negocios, el ticket promedio y por que se perdio lo perdido. Los numeros salen de la " +
			"base con la misma cuenta que la pantalla de reportes: no los estimes tu. Las fechas van " +
			"como 2026-09-01 y el final es inclusivo.",
		Esquema: objeto(map[string]any{
			"desde": texto("primer dia del periodo, 2026-09-01. vacio = hace 30 dias"),
			"hasta": texto("ultimo dia del periodo, 2026-09-30 (incluido). vacio = hoy"),
		}),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			if ctx.Reportes == nil {
				return "", fmt.Errorf("no puedo leer los reportes ahora mismo")
			}
			var pedido struct {
				Desde string `json:"desde"`
				Hasta string `json:"hasta"`
			}
			if len(args) > 0 && string(args) != "null" {
				_ = json.Unmarshal(args, &pedido)
			}

			desde, hasta, err := fechasDelPedido(pedido.Desde, pedido.Hasta, ctx.Reportes.Ubicacion())
			if err != nil {
				return "", err
			}

			resumen, err := ctx.Reportes.Resumen(c, desde, hasta)
			if err != nil {
				return "", explicarErrorDeNegocio(err)
			}
			perdidas, err := ctx.Reportes.Perdidas(c, desde, hasta)
			if err != nil {
				return "", explicarErrorDeNegocio(err)
			}
			return textoDelReporte(resumen, perdidas), nil
		},
	})
}

// fechasDelPedido traduce lo que escribe el modelo. `hasta` es inclusivo: quien
// pide 2026-09-30 quiere el dia 30 entero dentro.
func fechasDelPedido(desde, hasta string, loc *time.Location) (time.Time, time.Time, error) {
	leer := func(bruto string) (time.Time, bool, error) {
		bruto = strings.TrimSpace(bruto)
		if bruto == "" {
			return time.Time{}, false, nil
		}
		momento, err := time.ParseInLocation("2006-01-02", bruto, loc)
		if err != nil {
			return time.Time{}, false, fmt.Errorf("la fecha %q tiene que ser como 2026-09-01", bruto)
		}
		return momento, true, nil
	}

	comienzo, hayDesde, err := leer(desde)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	fin, hayHasta, err := leer(hasta)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}

	if !hayHasta {
		fin = time.Now().In(loc)
	}
	if hayHasta {
		fin = fin.AddDate(0, 0, 1)
	}
	if !hayDesde {
		comienzo = fin.AddDate(0, 0, -30)
	}
	if !comienzo.Before(fin) {
		return time.Time{}, time.Time{}, fmt.Errorf("el periodo tiene que empezar antes de terminar")
	}
	return comienzo, fin, nil
}

func textoDelReporte(resumen servicios.Resumen, perdidas servicios.Perdidas) string {
	var b strings.Builder
	desde := resumen.Periodo.Desde.Format("2006-01-02")
	hasta := resumen.Periodo.Hasta.AddDate(0, 0, -1).Format("2006-01-02")
	fmt.Fprintf(&b, "Ventas del %s al %s\n\n", desde, hasta)

	if resumen.Ventas.Negocios == 0 {
		b.WriteString("No se cerro ninguna venta en el periodo.\n")
	} else {
		fmt.Fprintf(&b, "Se cerraron %d %s.\n", resumen.Ventas.Negocios,
			plural(resumen.Ventas.Negocios, "negocio ganado", "negocios ganados"))
		for _, linea := range resumen.Ventas.PorMoneda {
			fmt.Fprintf(&b, "  %s (%d)\n", formatoDinero(linea.Centavos, linea.Moneda), linea.Negocios)
		}
		if resumen.TicketPromedio != nil {
			fmt.Fprintf(&b, "Ticket promedio: %s\n", formatoDinero(*resumen.TicketPromedio, resumen.Ventas.Moneda))
		}
	}

	if resumen.NegociosSinValor > 0 {
		fmt.Fprintf(&b, "\n%d %s sin precio puesto: cuentan como venta, no suman.\n",
			resumen.NegociosSinValor, plural(resumen.NegociosSinValor, "negocio", "negocios"))
	}
	if resumen.Excluidos.SinFechaDeCierre > 0 {
		fmt.Fprintf(&b, "%d %s ganados sin fecha de cierre: no se pueden recortar por periodo.\n",
			resumen.Excluidos.SinFechaDeCierre, plural(resumen.Excluidos.SinFechaDeCierre, "negocio", "negocios"))
	}
	if resumen.Excluidos.OtraMoneda > 0 {
		fmt.Fprintf(&b, "%d en otra moneda: van aparte, no se suman con %s.\n",
			resumen.Excluidos.OtraMoneda, resumen.Ventas.Moneda)
	}
	if resumen.Truncado {
		b.WriteString("\nOjo: hay mas negocios de los que se pudieron leer; los totales son un piso, no el total.\n")
	}

	if perdidas.Total > 0 {
		fmt.Fprintf(&b, "\nSe perdieron %d.\n", perdidas.Total)
		tope := len(perdidas.PorMotivo)
		if tope > 5 {
			tope = 5
		}
		for _, motivo := range perdidas.PorMotivo[:tope] {
			fmt.Fprintf(&b, "  %s: %d\n", motivo.Clave, motivo.Negocios)
		}
		if perdidas.SinMotivo > 0 {
			fmt.Fprintf(&b, "  (%d sin motivo anotado: el reporte de perdidas pierde sentido sin el)\n", perdidas.SinMotivo)
		}
	}
	return b.String()
}

func plural(cuantos int, singular, varios string) string {
	if cuantos == 1 {
		return singular
	}
	return varios
}
