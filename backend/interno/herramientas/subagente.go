// subagente: repartir el trabajo en frentes independientes.
//
// por qué existe: un turno tiene un presupuesto de vueltas y una sola
// conversación. si el dueño pide «mira estas tres tiendas y dime cuál conviene»,
// las tres lecturas son independientes y hacerlas de una en una gasta tres
// vueltas del mismo presupuesto y llena el contexto de cosas que solo hacían
// falta para comparar al final.
//
// el modelo llama a esta herramienta varias veces en la misma vuelta; el bucle
// las corre a la vez y le devuelve un resultado por encargo. es el `subagent` de
// nod (src/runtime/tools.ts:288), sin navegador propio: aquí el subagente usa
// las mismas herramientas y los mismos datos del dueño, pero su propia
// conversación.
package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
)

// maximoSubagentes acota el reparto de un turno. cada uno es un turno propio,
// así que pasarse de aquí es gastar sin que nadie lo haya pedido.
const maximoSubagentes = 4

// encargoPedido es un encargo dentro de una lista.
type encargoPedido struct {
	Encargo string `json:"encargo"`
	Nombre  string `json:"nombre"`
}

// CorredorSubagente corre un encargo aislado y devuelve su respuesta final.
// lo cumple servicios.Agente.
type CorredorSubagente func(ctx context.Context, encargo string) (string, error)

// contadorSubagentes cuenta los que lleva el turno, para no pasar del tope.
type contadorSubagentes struct {
	mu     sync.Mutex
	hechos int
}

func (c *contadorSubagentes) llevar() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.hechos >= maximoSubagentes {
		return fmt.Errorf("este turno ya repartió %d encargos: hazlo tú o entrega lo que tengas", maximoSubagentes)
	}
	c.hechos++
	return nil
}

// RegistrarSubagente añade subagente.
//
// no se registra dentro de un subagente: un encargo no reparte encargos, o el
// turno se vuelve un árbol sin fondo.
func RegistrarSubagente(r *Registro, ctx *Contexto) {
	if ctx.CorrerSubagente == nil || ctx.EsSubagente {
		return
	}
	contador := &contadorSubagentes{}
	r.Registrar(herramientaSubagente(ctx, contador))
}

func herramientaSubagente(ctx *Contexto, contador *contadorSubagentes) Herramienta {
	return Herramienta{
		Nombre: "subagente",
		Descripcion: "Reparte trabajos independientes a subagentes y recibe sus respuestas. " +
			"Para varios a la vez, manda `encargos` con la lista: corren en paralelo. " +
			"Así es como se miran tres tiendas o se leen tres documentos sin gastar tres vueltas. " +
			"Cada encargo tiene que explicarse solo: el subagente no ve esta conversación.",
		Esquema: objeto(map[string]any{
			"encargo": texto("uno solo: qué tiene que hacer, completo y sin «como te decía»"),
			"encargos": map[string]any{
				"type": "array",
				"description": "varios a la vez: cada uno corre en paralelo. Mejor esto que " +
					"llamar a la herramienta tres veces.",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"nombre":  texto("para distinguirlo en la respuesta, ej: «tienda A»"),
						"encargo": texto("qué tiene que hacer, completo"),
					},
				},
			},
		}, ""),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Encargo  string          `json:"encargo"`
				Nombre   string          `json:"nombre"`
				Encargos []encargoPedido `json:"encargos"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendi los argumentos: %w", err)
			}

			// una lista es la forma de repartir de verdad: un modelo que solo
			// sabe mandar UNA llamada por vuelta también consigue paralelismo
			if len(in.Encargos) > 0 {
				return repartir(c, ctx, contador, in.Encargos)
			}

			encargo := strings.TrimSpace(in.Encargo)
			if len(encargo) < 8 {
				return "", errors.New("el encargo tiene que explicarse solo: no vale una palabra")
			}
			if err := contador.llevar(); err != nil {
				return "", err
			}
			respuesta, err := ctx.CorrerSubagente(c, encargo)
			if err != nil {
				return "", fmt.Errorf("el subagente no terminó: %w", err)
			}
			if strings.TrimSpace(respuesta) == "" {
				return "", errors.New("el subagente no devolvió nada")
			}
			if in.Nombre != "" {
				return fmt.Sprintf("[%s] %s", in.Nombre, respuesta), nil
			}
			return respuesta, nil
		},
	}
}

// repartir corre varios encargos a la vez y los devuelve con su nombre.
func repartir(c context.Context, ctx *Contexto, contador *contadorSubagentes, encargos []encargoPedido) (string, error) {
	salidas := make([]string, len(encargos))
	errores := make([]error, len(encargos))
	var wg sync.WaitGroup

	for i, e := range encargos {
		encargo := strings.TrimSpace(e.Encargo)
		if len(encargo) < 8 {
			errores[i] = errors.New("ese encargo no se explica solo")
			continue
		}
		if err := contador.llevar(); err != nil {
			errores[i] = err
			continue
		}
		wg.Add(1)
		go func(i int, e encargoPedido) {
			defer wg.Done()
			salidas[i], errores[i] = ctx.CorrerSubagente(c, e.Encargo)
		}(i, e)
	}
	wg.Wait()

	var b strings.Builder
	entregados := 0
	for i, e := range encargos {
		nombre := e.Nombre
		if nombre == "" {
			nombre = fmt.Sprintf("encargo %d", i+1)
		}
		fmt.Fprintf(&b, "## %s\n", nombre)
		switch {
		case errores[i] != nil:
			fmt.Fprintf(&b, "no terminó: %s\n\n", errores[i])
		case strings.TrimSpace(salidas[i]) == "":
			b.WriteString("no devolvió nada\n\n")
		default:
			fmt.Fprintf(&b, "%s\n\n", strings.TrimSpace(salidas[i]))
			entregados++
		}
	}
	if entregados == 0 {
		return "", errors.New("ninguno de los encargos terminó")
	}
	return strings.TrimSpace(b.String()), nil
}
