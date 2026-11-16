// codemode: deja que el modelo resuelva con un pedacito de javascript lo que
// necesitaría veinte llamadas a herramientas.
//
// el caso típico: "de los últimos mensajes, ¿cuáles respondí yo?". con
// history_search el modelo haría pedir, leer, pedir otra vez. con codemode
// manda un programa que ya trae los datos y contesta en una llamada.
//
// límites, porque un sandbox que puede hacer cualquier cosa no es sandbox:
//   - sin red, sin archivos, sin reloj real: solo las tres funciones host
//   - tope de ejecución por tiempo (interrupt de goja)
//   - tope de tamaño de salida
package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dop251/goja"

	"ros/backend/interno/repositorios"
)

const (
	// el javascript sencillo no llega nunca a esto; un bucle roto sí
	segundosCodemode = 3
	// tope de salida en caracteres: 15k es legible por el modelo entero
	maxSalidaCodemode = 15000
)

// RegistrarCodemode añade codemode. solo si hay historial: un codemode sin
// datos no sirve de nada y estorba en el prompt.
func RegistrarCodemode(r *Registro, ctx *Contexto) {
	if ctx.Busqueda == nil {
		return
	}
	r.Registrar(herramientaCodemode(ctx))
}

type historialCodemode interface {
	MensajesDelHilo(ctx context.Context, hiloID int64, limite int) ([]repositorios.MensajeDeHilo, error)
}

func herramientaCodemode(ctx *Contexto) Herramienta {
	return Herramienta{
		Nombre: "codemode",
		Descripcion: "Ejecuta un programita javascript para analizar la conversación sin gastar llamadas. " +
			"Funciones: searchHistory(q) busca mensajes; lastMessages(n) trae los últimos n; " +
			"memories(q) busca notas guardadas. El valor de la última expresión es la respuesta.",
		Esquema: objeto(map[string]any{
			"codigo": texto("el programa. ej: searchHistory('reunion').map(m=>m.texto).join('\\n')"),
		}, "codigo"),
		Ejecutar: func(c context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Codigo string `json:"codigo"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", fmt.Errorf("no entendi los argumentos: %w", err)
			}
			codigo := strings.TrimSpace(in.Codigo)
			if codigo == "" {
				return "", errors.New("el codigo esta vacio")
			}
			if !ctx.tieneBusqueda() {
				return "", errors.New("no hay historial buscable en este turno")
			}

			vm := goja.New()
			armarSandbox(vm, ctx, c)

			// interrupt: corta un while(true) al tope de tiempo. el lector
			// de corte.C en un go cerrado con context.Done evita fugas
			corte := time.NewTimer(segundosCodemode * time.Second)
			defer corte.Stop()
			go func() {
				select {
				case <-corte.C:
					vm.Interrupt("se agotó el tiempo (" + fmt.Sprintf("%ds", segundosCodemode) + ")")
				case <-c.Done():
					vm.Interrupt("turno cancelado")
				}
			}()

			valor, err := vm.RunString(codigo)
			if err != nil {
				return "", fmt.Errorf("el programa fallo: %s", err.Error())
			}
			salida := plano(valor)
			if len([]rune(salida)) > maxSalidaCodemode {
				salida = string([]rune(salida)[:maxSalidaCodemode]) + "… [recortado]"
			}
			return salida, nil
		},
	}
}

// armarSandbox conecta las tres funciones host. si una falla corta con un
// error legible, no con un panic de goja.
func armarSandbox(vm *goja.Runtime, ctx *Contexto, c context.Context) {
	vm.Set("searchHistory", func(call goja.FunctionCall) goja.Value {
		q := strings.TrimSpace(plano(call.Argument(0)))
		if q == "" {
			return vm.ToValue([]any{})
		}
		res, err := ctx.Busqueda.BuscarMensajes(c, ctx.owner(), q, 50)
		if err != nil {
			panicVM(vm, "searchHistory: "+err.Error())
		}
		filas := make([]any, 0, len(res))
		for _, r := range res {
			filas = append(filas, map[string]any{
				"papel":   r.Papel,
				"texto":   snippetOTexto(r.Snippet, r.Texto),
				"creado":  r.Creado.Format(time.RFC3339),
				"canal":   r.HiloCanal,
				"turnoId": r.TurnoID,
			})
		}
		return vm.ToValue(filas)
	})

	vm.Set("lastMessages", func(call goja.FunctionCall) goja.Value {
		limite := asInt(call.Argument(0))
		if limite <= 0 || limite > 200 {
			limite = 50
		}
		// el repositorio devuelve solo si el turno tiene hilo; si no, vacío
		// es la respuesta honesta
		if lector, ok := ctx.Busqueda.(historialCodemode); ok && ctx.HiloID > 0 {
			lista, err := lector.MensajesDelHilo(c, ctx.HiloID, limite)
			if err != nil {
				panicVM(vm, "lastMessages: "+err.Error())
			}
			vm := vm
			_ = vm
			filas := make([]any, 0, len(lista))
			for _, m := range lista {
				filas = append(filas, map[string]any{
					"papel":   m.Papel,
					"texto":   m.Texto,
					"creado":  m.Creado.Format(time.RFC3339),
					"turnoId": m.TurnoID,
				})
			}
			return vm.ToValue(filas)
		}
		return vm.ToValue([]any{})
	})

	vm.Set("memories", func(call goja.FunctionCall) goja.Value {
		if !ctx.tieneMemoria() {
			return vm.ToValue([]any{})
		}
		q := strings.TrimSpace(plano(call.Argument(0)))
		res, err := ctx.Memoria.BuscarMemoria(c, ctx.owner(), q, "", 50)
		if err != nil {
			panicVM(vm, "memories: "+err.Error())
		}
		filas := make([]any, 0, len(res))
		for _, m := range res {
			filas = append(filas, map[string]any{
				"area":    m.Area,
				"slug":    m.Slug,
				"texto":   m.Texto,
				"estado":  m.Estado,
				"creada":  m.Creada.Format(time.RFC3339),
				"archiva": m.ArchivadaEn,
			})
		}
		return vm.ToValue(filas)
	})
}

// snippetOTexto prefiere el headline del match; si no lo hay, el texto entero.
func snippetOTexto(snippet, texto string) string {
	if strings.TrimSpace(snippet) != "" {
		return strings.NewReplacer("<", "«", ">", "»").Replace(snippet)
	}
	return texto
}

// plano convierte el resultado en texto: strings tal cual, undefined vacío y
// el resto como json para que sea legible.
func plano(v goja.Value) string {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return ""
	}
	if s, ok := v.(goja.String); ok {
		return s.ToString().String()
	}
	str := v.ToString().String()
	// los objetos/complejos salen en json; el modelo lo lee mejor
	if str == "[object Object]" {
		export := v.Export()
		if datos, err := json.Marshal(export); err == nil {
			return string(datos)
		}
		return fmt.Sprintf("%v", export)
	}
	return str
}

// asInt saca un entero de un argumento, defensivo.
func asInt(v goja.Value) int {
	if v == nil {
		return 0
	}
	n, ok := v.Export().(int64)
	if !ok {
		if f, ok2 := v.Export().(float64); ok2 {
			n = int64(f)
		} else {
			return 0
		}
	}
	if n > 1<<30 {
		return 1 << 30
	}
	if n < -(1 << 30) {
		return -(1 << 30)
	}
	return int(n)
}

// panicVM corta el sandbox con un error que dice qué falló (el panic de goja
// lo convierte en error de RunString).
func panicVM(vm *goja.Runtime, motivo string) {
	panic(vm.NewGoError(errors.New(motivo)))
}
