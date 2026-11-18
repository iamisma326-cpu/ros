package controladores

import (
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
)

type Confianza struct{}

func entradaDeConfianza(t repositorios.TurnoConCosto, eventos []repositorios.EventoDeTurno, modelo, proveedor string) map[string]any {
	acciones := []any{}
	for _, e := range eventos {
		if e.Tipo != "herramienta" {
			continue
		}
		accion := map[string]any{
			"label": e.Herramienta,
			"read":  true,
		}
		if objetivo := primeraLinea(e.Contenido, 160); objetivo != "" {
			accion["target"] = objetivo
		}
		acciones = append(acciones, accion)
	}

	entrada := map[string]any{
		"id":        "t" + strconv.FormatInt(t.ID, 10),
		"messageId": nil,
		"at":        t.Creado.UTC().Format(time.RFC3339),
		"title":     tituloDeTurno(t.Instruccion),
		"source":    fuenteDeTurno(t),
		"channel":   t.Canal,
		"error":     nil,
		"costUsd":   t.CosteUSD,
		"models": []any{map[string]any{
			"provider": proveedor,
			"model":    modelo,
			"billing":  "api",
		}},
		"actions": acciones,
	}
	if t.Error != "" {
		entrada["error"] = t.Error
	}
	return entrada
}

func tituloDeTurno(instruccion string) string {
	texto := strings.Join(strings.Fields(instruccion), " ")
	if texto == "" {
		return "(turno sin instrucción)"
	}
	if utf8.RuneCountInString(texto) > 120 {
		texto = string([]rune(texto)[:120]) + "…"
	}
	return texto
}

func fuenteDeTurno(t repositorios.TurnoConCosto) string {
	switch t.Origen {
	case "programado":
		return "schedule"
	case "manual":
		return "chat"
	default:
		if t.Canal == "whatsapp" {
			return "chat"
		}
		return "chat"
	}
}

func primeraLinea(texto string, maximo int) string {
	linea := strings.Join(strings.Fields(texto), " ")
	if utf8.RuneCountInString(linea) > maximo {
		linea = string([]rune(linea)[:maximo]) + "…"
	}
	return linea
}

func (c *ControladorInterfaz) Registro(w http.ResponseWriter, r *http.Request) {
	ahora := time.Now().UTC()
	inicioMes := time.Date(ahora.Year(), ahora.Month(), 1, 0, 0, 0, 0, time.UTC)
	inicioSemana := ahora.AddDate(0, 0, -7)

	entradas, siguiente := c.paginaDeConfianza(r, 50)

	semanaTurnos, semanaAcciones, semanaGasto := 0, 0, 0.0
	mesTurnos, mesAcciones, mesGasto := 0, 0, 0.0
	dias := []any{}
	if c.Confianza != nil {
		semanaTurnos, semanaAcciones, semanaGasto, _ = c.Confianza.Resumen(r.Context(), c.dueno(), inicioSemana)
		mesTurnos, mesAcciones, mesGasto, _ = c.Confianza.Resumen(r.Context(), c.dueno(), inicioMes)
		porDia, err := c.Confianza.GastoPorDia(r.Context(), c.dueno(), inicioMes)
		if err == nil {
			for dia := 1; dia <= ahora.Day(); dia++ {
				fecha := time.Date(ahora.Year(), ahora.Month(), dia, 0, 0, 0, 0, time.UTC)
				dias = append(dias, porDia[fecha.Format("2006-01-02")])
			}
		}
	}
	_ = mesTurnos
	_ = mesAcciones

	escribirJSON(w, http.StatusOK, map[string]any{
		"entries": entradas,
		"next":    siguiente,
		"week": map[string]any{
			"things":   semanaTurnos,
			"actions":  semanaAcciones,
			"spentUsd": semanaGasto,
			"planUsd":  0,
		},
		"month": map[string]any{
			"start":         inicioMes.Format(time.RFC3339),
			"days":          ahora.Day(),
			"elapsedDays":   ahora.Day(),
			"spentUsd":      mesGasto,
			"forecastUsd":   0,
			"planUsd":       0,
			"daily":         dias,
			"unpriced":      false,
			"planUsage":     false,
			"backgroundUsd": 0,
			"outside":       []any{},
		},
		"limit":   nil,
		"taskUsd": nil,
	})
}

func (c *ControladorInterfaz) Entradas(w http.ResponseWriter, r *http.Request) {
	entradas, siguiente := c.paginaDeConfianza(r, 50)
	escribirJSON(w, http.StatusOK, map[string]any{"entries": entradas, "next": siguiente})
}

func (c *ControladorInterfaz) paginaDeConfianza(r *http.Request, limite int) ([]any, any) {
	entradas := []any{}
	if c.Confianza == nil {
		return entradas, nil
	}
	var antesDe *time.Time
	var antesID int64
	if cursor := r.URL.Query().Get("cursor"); cursor != "" {
		if corte := strings.LastIndex(cursor, "|"); corte > 0 {
			if momento, err := time.Parse(time.RFC3339Nano, cursor[:corte]); err == nil {
				antesDe = &momento
				antesID, _ = strconv.ParseInt(cursor[corte+1:], 10, 64)
			}
		}
	}
	turnos, err := c.Confianza.Turnos(r.Context(), c.dueno(), antesDe, antesID, limite)
	if err != nil {
		return entradas, nil
	}
	ids := make([]int64, 0, len(turnos))
	for _, t := range turnos {
		ids = append(ids, t.ID)
	}
	eventos, _ := c.Confianza.Eventos(r.Context(), ids)

	for _, t := range turnos {
		entradas = append(entradas, entradaDeConfianza(t, eventos[t.ID], c.Modelo, c.Proveedor))
	}

	var siguiente any
	if len(turnos) == limite {
		ultimo := turnos[len(turnos)-1]
		siguiente = map[string]any{
			"at": ultimo.Creado.UTC().Format(time.RFC3339Nano),
			"id": "t" + strconv.FormatInt(ultimo.ID, 10),
		}
	}
	return entradas, siguiente
}

func (c *ControladorInterfaz) Pasos(w http.ResponseWriter, r *http.Request) {
	pasos := []any{}
	if c.Confianza == nil {
		escribirJSON(w, http.StatusOK, pasos)
		return
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(chi.URLParam(r, "id"), "t"), 10, 64)
	if err != nil {
		escribirError(w, http.StatusBadRequest, "ese turno no existe")
		return
	}
	eventos, err := c.Confianza.Eventos(r.Context(), []int64{id})
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer el turno: "+err.Error())
		return
	}
	for _, e := range eventos[id] {
		switch e.Tipo {
		case "herramienta":
			pasos = append(pasos, map[string]any{
				"at":     e.Creado.UTC().Format(time.RFC3339Nano),
				"kind":   "action",
				"title":  e.Herramienta,
				"detail": primeraLinea(e.Contenido, 400),
			})
		case "mensaje":
			pasos = append(pasos, map[string]any{
				"at":     e.Creado.UTC().Format(time.RFC3339Nano),
				"kind":   "reply",
				"title":  "Respuesta enviada",
				"detail": primeraLinea(e.Contenido, 400),
			})
		case "error":
			pasos = append(pasos, map[string]any{
				"at":     e.Creado.UTC().Format(time.RFC3339Nano),
				"kind":   "note",
				"title":  "Error",
				"detail": primeraLinea(e.Contenido, 400),
				"failed": true,
			})
		}
	}
	escribirJSON(w, http.StatusOK, pasos)
}

func (c *ControladorInterfaz) Comando(w http.ResponseWriter, r *http.Request) {
	escribirError(w, http.StatusNotFound,
		"Rous ✨ no ejecuta comandos de terminal: este paso no existe")
}
