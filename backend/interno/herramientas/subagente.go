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

// CorredorSubagente corre un encargo aislado y devuelve su respuesta final.
// lo cumple servicios.Agente.
type CorredorSubagente func(ctx context.Context, encargo string) (string, error)

// contadorSubagentes cuenta los que lleva el turno, para no pasar del tope.
type contadorSubagentes struct {
	mu    sync.Mutex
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
		Descripcion: "Encarga un trabajo independiente a un subagente y recibe su respuesta. " +
			"Llamala varias veces en la misma vuelta para hacer cosas independientes a la vez " +
			"(mirar tres tiendas, leer tres documentos) y luego comparar tú. " +
			"El encargo tiene que explicarse solo: el subagente no ve esta conversación.",
		Esquema: objeto(map[string]any{
			"encargo": texto("qué tiene que hacer, completo y sin «como te decía»"),
			"nombre":  texto("opcional: para distinguirlo en el registro, ej: «tienda A»"),
		}, "encargo"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Encargo string `json:"encargo"`
				Nombre  string `json:"nombre"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendi los argumentos: %w", err)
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
