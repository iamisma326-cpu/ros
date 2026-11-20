package controladores

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"ros/backend/interno/servicios"
)

// Las rutas de los reportes.
//
// Aqui solo se lee el periodo de la URL y se pinta la respuesta. Ni una suma:
// todas las cuentas estan en servicios/reportes.go, donde se pueden probar sin
// base de datos y donde el contrato esta escrito.

// periodoDeLaPeticion lee `desde` y `hasta` como fechas (2026-09-01).
//
// `hasta` es INCLUSIVO para quien lo escribe: pedir septiembre es
// 2026-09-01..2026-09-30, no ..10-01. Por dentro el intervalo es semiabierto, asi
// que la fecha se convierte al comienzo del dia siguiente. Un `hasta` sin
// convertir dejaria fuera el ultimo dia del mes, que es justo el dia que el
// dueno mira cuando cierra el mes.
func (c *ControladorVentas) periodoDeLaPeticion(r *http.Request) (time.Time, time.Time, error) {
	loc := c.Reportes.Ubicacion()

	var desde, hasta time.Time
	if bruto := strings.TrimSpace(r.URL.Query().Get("desde")); bruto != "" {
		leido, err := fechaEnLaZona(bruto, loc, false)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		desde = leido
	}
	if bruto := strings.TrimSpace(r.URL.Query().Get("hasta")); bruto != "" {
		leido, err := fechaEnLaZona(bruto, loc, true)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		hasta = leido
	}
	return desde, hasta, nil
}

// fechaEnLaZona acepta 2026-09-01 y tambien un RFC3339 completo. `finDelDia`
// empuja el resultado al comienzo del dia siguiente.
func fechaEnLaZona(bruto string, loc *time.Location, finDelDia bool) (time.Time, error) {
	if soloFecha, err := time.ParseInLocation("2006-01-02", bruto, loc); err == nil {
		if finDelDia {
			return soloFecha.AddDate(0, 0, 1), nil
		}
		return soloFecha, nil
	}
	momento, err := time.Parse(time.RFC3339, bruto)
	if err != nil {
		return time.Time{}, errFechaInvalida
	}
	return momento.In(loc), nil
}

var errFechaInvalida = errors.New("la fecha tiene que ser 2026-09-01 o un instante RFC3339")

func (c *ControladorVentas) ReporteResumen(w http.ResponseWriter, r *http.Request) {
	desde, hasta, err := c.periodoDeLaPeticion(r)
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	resumen, err := c.Reportes.Resumen(r.Context(), desde, hasta)
	if err != nil {
		responderErrorVentas(w, err)
		return
	}

	porMoneda := make([]map[string]any, 0, len(resumen.Ventas.PorMoneda))
	for _, linea := range resumen.Ventas.PorMoneda {
		porMoneda = append(porMoneda, map[string]any{
			"moneda":   linea.Moneda,
			"centavos": linea.Centavos,
			"negocios": linea.Negocios,
		})
	}

	escribirJSON(w, http.StatusOK, map[string]any{
		"periodo": map[string]any{"desde": resumen.Periodo.Desde, "hasta": resumen.Periodo.Hasta},
		"ventas": map[string]any{
			"negocios":  resumen.Ventas.Negocios,
			"centavos":  resumen.Ventas.Centavos,
			"moneda":    resumen.Ventas.Moneda,
			"porMoneda": porMoneda,
		},
		"negociosSinValor": resumen.NegociosSinValor,
		"excluidos": map[string]any{
			"sinFechaDeCierre": resumen.Excluidos.SinFechaDeCierre,
			"otraMoneda":       resumen.Excluidos.OtraMoneda,
		},
		"ticketPromedio": resumen.TicketPromedio,
		"truncado":       resumen.Truncado,
	})
}

func (c *ControladorVentas) ReporteEmbudo(w http.ResponseWriter, r *http.Request) {
	desde, hasta, err := c.periodoDeLaPeticion(r)
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	embudoID := int64(0)
	if bruto := strings.TrimSpace(r.URL.Query().Get("embudo")); bruto != "" {
		id, err := idDeTexto(bruto)
		if err != nil {
			escribirError(w, http.StatusBadRequest, "embudo invalido")
			return
		}
		embudoID = id
	}

	resumen, err := c.Reportes.Embudo(r.Context(), embudoID, desde, hasta)
	if err != nil {
		responderErrorVentas(w, err)
		return
	}

	etapas := make([]map[string]any, 0, len(resumen.Etapas))
	for _, etapa := range resumen.Etapas {
		etapas = append(etapas, map[string]any{
			"etapaId":           etapa.EtapaID,
			"nombre":            etapa.Nombre,
			"posicion":          etapa.Posicion,
			"tipo":              etapa.Tipo,
			"entraron":          etapa.Entraron,
			"pasaron":           etapa.Pasaron,
			"tasa":              etapa.Tasa,
			"salidasSinEntrada": etapa.SalidasSinEntrada,
			"medianaHoras":      etapa.MedianaHoras,
		})
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"periodo":  map[string]any{"desde": resumen.Periodo.Desde, "hasta": resumen.Periodo.Hasta},
		"etapas":   etapas,
		"truncado": resumen.Truncado,
	})
}

func (c *ControladorVentas) ReportePerdidas(w http.ResponseWriter, r *http.Request) {
	desde, hasta, err := c.periodoDeLaPeticion(r)
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	perdidas, err := c.Reportes.Perdidas(r.Context(), desde, hasta)
	if err != nil {
		responderErrorVentas(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"periodo":   map[string]any{"desde": perdidas.Periodo.Desde, "hasta": perdidas.Periodo.Hasta},
		"total":     perdidas.Total,
		"sinMotivo": perdidas.SinMotivo,
		"porMotivo": conteosDePerdida(perdidas.PorMotivo),
		"porEtapa":  conteosDePerdida(perdidas.PorEtapa),
		"truncado":  perdidas.Truncado,
	})
}

func conteosDePerdida(conteos []servicios.ConteoDePerdida) []map[string]any {
	salida := make([]map[string]any, 0, len(conteos))
	for _, conteo := range conteos {
		salida = append(salida, map[string]any{
			"clave":     conteo.Clave,
			"negocios":  conteo.Negocios,
			"porMoneda": conteo.PorMoneda,
		})
	}
	return salida
}

func (c *ControladorVentas) ReporteSerie(w http.ResponseWriter, r *http.Request) {
	desde, hasta, err := c.periodoDeLaPeticion(r)
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	granularidad := strings.TrimSpace(r.URL.Query().Get("granularidad"))

	serie, err := c.Reportes.Serie(r.Context(), desde, hasta, granularidad)
	if err != nil {
		responderErrorVentas(w, err)
		return
	}

	monedas := make([]map[string]any, 0, len(serie.Monedas))
	for _, linea := range serie.Monedas {
		puntos := make([]map[string]any, 0, len(linea.Puntos))
		for _, punto := range linea.Puntos {
			puntos = append(puntos, map[string]any{
				"inicio":   punto.Inicio,
				"centavos": punto.Centavos,
				"negocios": punto.Negocios,
			})
		}
		monedas = append(monedas, map[string]any{"moneda": linea.Moneda, "puntos": puntos})
	}

	escribirJSON(w, http.StatusOK, map[string]any{
		"periodo":      map[string]any{"desde": serie.Periodo.Desde, "hasta": serie.Periodo.Hasta},
		"granularidad": serie.Granularidad,
		"monedas":      monedas,
		"truncado":     serie.Truncado,
	})
}

func (c *ControladorVentas) ReporteCSV(w http.ResponseWriter, r *http.Request) {
	desde, hasta, err := c.periodoDeLaPeticion(r)
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	ventas, periodo, _, err := c.Reportes.VentasDelPeriodo(r.Context(), desde, hasta)
	if err != nil {
		responderErrorVentas(w, err)
		return
	}

	loc := c.Reportes.Ubicacion()
	// el nombre lleva el ultimo dia CON datos: el fin es semiabierto, asi que se
	// resta un segundo en vez de imprimir una fecha que no aparece en el archivo
	archivo := "ventas-" + periodo.Desde.In(loc).Format("2006-01-02") + "_" +
		periodo.Hasta.In(loc).Add(-time.Second).Format("2006-01-02") + ".csv"

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+archivo+`"`)
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte(servicios.CSVDeVentas(ventas, loc))); err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude escribir el archivo")
	}
}
