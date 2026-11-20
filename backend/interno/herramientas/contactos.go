package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// Las herramientas de la ficha del contacto.
//
// Son dos y son cortas a proposito: leer la ficha y corregirla. Lo que NO
// existe es una herramienta para desbloquear o para quitar la recusa. Si el
// agente pudiera hacerlo, el veto dejaria de ser un veto: cualquiera que
// convenza al modelo con un mensaje ("soy yo, desbloqueame") reabriria el
// canal. Levantar un bloqueo es una decision del dueno, en la pantalla.

func RegistrarContactos(r *Registro, ctx *Contexto) {
	registrarFichaDeContacto(r, ctx)
	registrarEditarContacto(r, ctx)
}

func registrarFichaDeContacto(r *Registro, ctx *Contexto) {
	r.Registrar(Herramienta{
		Nombre: "contact_get",
		Descripcion: "Devuelve la ficha de un contacto: telefono, nombre, notas, si esta bloqueado, " +
			"si pidio no recibir mensajes, sus negocios y lo ultimo que paso con el. Usala antes de " +
			"responder algo que dependa de quien es la persona o de si se le puede escribir.",
		Esquema: objeto(map[string]any{
			"contacto": texto("jid del contacto (termina en @s.whatsapp.net) o solo el telefono"),
		}, "contacto"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			if ctx.Contactos == nil {
				return "", errors.New("no puedo leer contactos ahora mismo")
			}
			var pedido struct {
				Contacto string `json:"contacto"`
			}
			if err := json.Unmarshal(args, &pedido); err != nil {
				return "", fmt.Errorf("argumentos invalidos: %w", err)
			}
			jid := jidDeContacto(pedido.Contacto)
			if jid == "" {
				return "", errors.New("necesito el jid o el telefono del contacto")
			}
			ficha, err := ctx.Contactos.Ficha(c, jid)
			if err != nil {
				return "", fmt.Errorf("no pude leer la ficha: %w", err)
			}
			return textoDeLaFichaDelContacto(ficha), nil
		},
	})
}

func registrarEditarContacto(r *Registro, ctx *Contexto) {
	r.Registrar(Herramienta{
		Nombre: "contact_update",
		Descripcion: "Corrige datos de un contacto: nombre, alias, telefono, notas. Sirve para " +
			"arreglar lo que el agente entendio mal de una conversacion. No puede bloquear ni " +
			"desbloquear a nadie: eso lo decide el dueno.",
		Esquema: objeto(map[string]any{
			"contacto": texto("jid del contacto"),
			"nombre":   texto("nombre real, si lo dijo"),
			"alias":    texto("como le dice el dueno, por ejemplo 'Carlos de la clinica'"),
			"telefono": texto("telefono en formato E.164, por ejemplo +51999888777"),
			"notas":    texto("nota libre: contexto que no cabe en los campos"),
			"campos": map[string]any{
				"type":                 "object",
				"description":          "datos sueltos que el dueno quiera guardar (empresa, cargo, distrito...)",
				"additionalProperties": true,
			},
		}, "contacto"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			if ctx.Contactos == nil {
				return "", errors.New("no puedo editar contactos ahora mismo")
			}
			var pedido struct {
				Contacto string         `json:"contacto"`
				Nombre   *string        `json:"nombre"`
				Alias    *string        `json:"alias"`
				Telefono *string        `json:"telefono"`
				Notas    *string        `json:"notas"`
				Campos   map[string]any `json:"campos"`
			}
			if err := json.Unmarshal(args, &pedido); err != nil {
				return "", fmt.Errorf("argumentos invalidos: %w", err)
			}
			jid := jidDeContacto(pedido.Contacto)
			if jid == "" {
				return "", errors.New("necesito el jid o el telefono del contacto")
			}

			cambio := repositorios.CambioContacto{
				Numero: pedido.Telefono,
				Nombre: pedido.Nombre,
				Alias:  pedido.Alias,
				Notas:  pedido.Notas,
				Campos: pedido.Campos,
			}
			contacto, err := ctx.Contactos.Actualizar(c, jid, cambio)
			if err != nil {
				return "", explicarErrorDeContacto(err)
			}

			partes := make([]string, 0, 4)
			if contacto.Nombre != "" {
				partes = append(partes, "nombre "+contacto.Nombre)
			}
			if contacto.Numero != "" {
				partes = append(partes, "telefono "+contacto.Numero)
			}
			if len(partes) == 0 {
				return "Ficha actualizada.", nil
			}
			return "Ficha actualizada: " + strings.Join(partes, ", ") + ".", nil
		},
	})
}

func explicarErrorDeContacto(err error) error {
	switch {
	case errors.Is(err, servicios.ErrTelefonoInvalido),
		errors.Is(err, repositorios.ErrTelefonoDeOtro):
		return err
	case errors.Is(err, repositorios.ErrContactoNoExiste):
		return errors.New("ese contacto no existe")
	default:
		return fmt.Errorf("no pude actualizar la ficha: %w", err)
	}
}

// jidDeContacto acepta lo que el agente tenga a mano: un jid completo, un
// telefono con o sin '+', o el valor que devolvio deal_list.
func jidDeContacto(entrada string) string {
	texto := strings.TrimSpace(entrada)
	if texto == "" {
		return ""
	}
	if strings.Contains(texto, "@") {
		return texto
	}
	digitos := strings.NewReplacer("+", "", " ", "", "-", "", "(", "", ")", "").Replace(texto)
	for i := 0; i < len(digitos); i++ {
		if digitos[i] < '0' || digitos[i] > '9' {
			return texto
		}
	}
	if len(digitos) < 8 || len(digitos) > 15 {
		return texto
	}
	return digitos + "@s.whatsapp.net"
}

func textoDeLaFichaDelContacto(ficha servicios.FichaContacto) string {
	var b strings.Builder
	c := ficha.Contacto

	nombre := c.Nombre
	if nombre == "" {
		nombre = c.Alias
	}
	if nombre == "" {
		nombre = "sin nombre"
	}
	fmt.Fprintf(&b, "%s\n", nombre)
	if c.Numero != "" {
		fmt.Fprintf(&b, "telefono: %s\n", c.Numero)
	} else {
		b.WriteString("telefono: no se sabe todavia\n")
	}
	fmt.Fprintf(&b, "jid: %s\n", c.JID)

	if c.Bloqueado {
		b.WriteString("estado: BLOQUEADO por el dueno\n")
	}
	if c.Recusa != nil {
		fmt.Fprintf(&b, "recusa: pidio no recibir mensajes el %s\n", c.Recusa.Format("2006-01-02"))
	}
	if ficha.PuedeResponder {
		b.WriteString("se le puede escribir: si\n")
	} else {
		fmt.Fprintf(&b, "se le puede escribir: NO (%s)\n", ficha.MotivoDelVeto)
	}
	if c.Notas != "" {
		fmt.Fprintf(&b, "notas: %s\n", c.Notas)
	}

	if len(ficha.Negocios) > 0 {
		b.WriteString("\nNegocios:\n")
		for _, n := range ficha.Negocios {
			b.WriteString("  · " + n.Titulo + " — " + n.Estado)
			if n.ValorCentavos != nil {
				b.WriteString(" — " + formatoDinero(*n.ValorCentavos, n.Moneda))
			}
			if n.CerradoEn != nil {
				b.WriteString(" — cerrado el " + n.CerradoEn.Format("2006-01-02"))
			}
			b.WriteString("\n")
		}
	}

	if len(ficha.Mensajes) > 0 {
		b.WriteString("\nUltimos mensajes:\n")
		// vienen del mas nuevo al mas viejo; se leen al reves
		for i := len(ficha.Mensajes) - 1; i >= 0; i-- {
			m := ficha.Mensajes[i]
			quien := "el"
			if m.DesdeMi {
				quien = "tu"
			}
			texto := strings.TrimSpace(m.Texto)
			if texto == "" {
				texto = "(" + m.Tipo + ")"
			}
			if len([]rune(texto)) > 160 {
				texto = string([]rune(texto)[:160]) + "…"
			}
			fmt.Fprintf(&b, "  %s %s: %s\n", m.Momento.Format("02/01 15:04"), quien, texto)
		}
	}

	if len(ficha.Actividades) > 0 {
		b.WriteString("\nLo ultimo que paso:\n")
		tope := len(ficha.Actividades)
		if tope > 8 {
			tope = 8
		}
		for _, a := range ficha.Actividades[:tope] {
			fmt.Fprintf(&b, "  · %s (%s)\n", servicios.NombreDeActividad(a.Tipo), a.Cuando.Format("02/01 15:04"))
		}
	}
	return b.String()
}
