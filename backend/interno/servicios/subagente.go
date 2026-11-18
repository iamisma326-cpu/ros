package servicios

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
)

const vueltasDeUnEncargo = 6

func (a *Agente) correrSubagente(
	ctx context.Context,
	wa canal.Transporte,
	in EntradaAgente,
	apps []modelos.AppDelTurno,
	encargo string,
) (string, error) {
	if a.LLM == nil {
		return "", errors.New("no hay modelo para el encargo")
	}

	var respuesta, estado string
	sub := in
	sub.EsSubagente = true
	ejecutor, err := a.ejecutorDeTurno(wa, sub, &respuesta, &estado, nil, apps)
	if err != nil {
		return "", err
	}

	a.anotar(ctx, in.TurnoID, modelos.EventoTurno{
		Tipo:        modelos.EventoHerramienta,
		Herramienta: "subagente",
		Contenido:   "encargo: " + recortar(encargo, 200),
	})

	mensajes := []MensajeLLM{
		{Rol: "system", Contenido: a.promptParaEncargo(ejecutor, in)},
		{Rol: "user", Contenido: encargoDeSubagente(encargo)},
	}

	var ultimoTexto, ultimaSalida string

	for vuelta := 0; vuelta < vueltasDeUnEncargo; vuelta++ {
		resp, err := a.LLM.Completar(ctx, mensajes, ejecutor.Definiciones())
		if err != nil {
			a.anotar(ctx, in.TurnoID, modelos.EventoTurno{
				Tipo:        modelos.EventoHerramienta,
				Herramienta: "subagente",
				Contenido:   "el encargo falló: " + recortar(err.Error(), 200),
			})
			return "", err
		}
		if len(resp.Llamadas) == 0 {
			if t := strings.TrimSpace(resp.Texto); t != "" {
				ultimoTexto = t
			}
			a.anotar(ctx, in.TurnoID, modelos.EventoTurno{
				Tipo:        modelos.EventoHerramienta,
				Herramienta: "subagente",
				Contenido:   "entregado: " + recortar(resp.Texto, 200),
			})
			return strings.TrimSpace(resp.Texto), nil
		}
		mensajes = append(mensajes, MensajeLLM{
			Rol:       "assistant",
			Contenido: resp.Texto,
			Llamadas:  resp.Llamadas,
		})
		for _, llamada := range resp.Llamadas {
			salida, errHer := a.ejecutarHerramienta(ctx, ejecutor, llamada, in.TurnoID)
			if errHer != nil {
				salida = "la herramienta falló: " + errHer.Error()
			}
			if strings.TrimSpace(salida) != "" {
				ultimaSalida = strings.TrimSpace(salida)
			}
			mensajes = append(mensajes, MensajeLLM{
				Rol:       "tool",
				Contenido: salida,
				LlamadaID: llamada.ID,
			})
		}
	}

	mensajes = append(mensajes, MensajeLLM{
		Rol:       "user",
		Contenido: "Se acabó el tiempo del encargo. Contesta ya con lo que hayas averiguado, sin llamar a nada más.",
	})
	if resp, err := a.LLM.Completar(ctx, mensajes, nil); err == nil {
		if t := strings.TrimSpace(resp.Texto); t != "" {
			return t, nil
		}
	}
	if ultimoTexto != "" {
		return ultimoTexto, nil
	}
	if ultimaSalida != "" {
		return "no me dio tiempo a resumirlo. Lo último que saqué: " + recortar(ultimaSalida, 600), nil
	}
	return "", fmt.Errorf("el encargo no terminó en %d vueltas", vueltasDeUnEncargo)
}

func encargoDeSubagente(encargo string) string {
	return "Trabajas como subagente de Rous ✨. Este es tu encargo, completo:\n\n" +
		encargo + "\n\n" +
		"No puedes hablar con el dueño ni preguntarle nada. Haz lo que puedas con " +
		"tus herramientas y devuelve en tu respuesta final los datos y enlaces que " +
		"hayas conseguido, sin adornos. Si algo falló, dilo en una línea."
}

func (a *Agente) promptParaEncargo(ejecutor EjecutorHerramientas, in EntradaAgente) string {
	ctx := ContextoPrompt{
		NombreDueno: a.NombreDueno,
		Ahora:       time.Now(),
		Zona:        a.Zona,
		Habilidades: a.catalogo(ejecutor),
		Canal:       in.Canal,
	}
	sistema := ArmarSystemPrompt(ctx)
	return sistema + "\n\n## Alcance de este encargo\n\n" +
		"Estás ejecutando un encargo concreto de Rous ✨, no una conversación. " +
		"No entregas mensajes al dueño (no tienes `send_message`), no le preguntas " +
		"nada (no tienes `ask_user`) y no repartes más encargos. Trabaja el encargo " +
		"y contesta al final con el resultado."
}

func (a *Agente) ejecutarLlamadas(
	ctx context.Context,
	ejecutor EjecutorHerramientas,
	llamadas []LlamadaHerramienta,
	turnoID int64,
) ([]string, []error) {
	salidas := make([]string, len(llamadas))
	errores := make([]error, len(llamadas))

	todasSubagente := len(llamadas) > 1
	for _, l := range llamadas {
		if l.Nombre != "subagente" {
			todasSubagente = false
			break
		}
	}

	if !todasSubagente {
		for i, l := range llamadas {
			salidas[i], errores[i] = a.ejecutarHerramienta(ctx, ejecutor, l, turnoID)
		}
		return salidas, errores
	}

	var wg sync.WaitGroup
	for i, l := range llamadas {
		wg.Add(1)
		go func(i int, l LlamadaHerramienta) {
			defer wg.Done()
			salidas[i], errores[i] = a.ejecutarHerramienta(ctx, ejecutor, l, turnoID)
		}(i, l)
	}
	wg.Wait()
	return salidas, errores
}
