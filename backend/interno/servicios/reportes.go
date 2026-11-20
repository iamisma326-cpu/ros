package servicios

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"ros/backend/interno/repositorios"
)

// EL CONTRATO DE LOS REPORTES. No es un comentario: es la definicion, y los
// tests de reportes_test.go la comprueban.
//
// UNIVERSO DE UNA VENTA
//   `negocios.estado = 'ganado'` Y `cerrado_en` dentro de `[desde, hasta)`.
//   `creado` NO es la fecha de la venta: un negocio abierto en mayo y ganado en
//   septiembre es venta de septiembre.
//
// QUEDA FUERA, Y SE DICE
//   - abiertos y perdidos: la prevision es otra pregunta;
//   - ganados sin `cerrado_en`: no hay fecha para recortar
//     (`excluidos.sin_fecha_de_cierre`, y se cuentan aunque sean de otra fecha:
//     sin fecha no hay ventana que aplicar);
//   - ganados en otra moneda que la del embudo (`excluidos.otra_moneda`).
//   Los excluidos NO son una particion: un negocio sin fecha y sin valor se
//   cuenta en los dos sitios, porque las dos cosas son ciertas a la vez.
//
// VALOR
//   `valor_centavos`; nulo suma 0 y se cuenta aparte en `negocios_sin_valor`
//   ("S/ 0.00" y "no se puso precio" son hechos distintos). Un valor negativo
//   entra como 0, no como resta: una venta que resta no es una venta, es un dato
//   roto, y esconderlo dentro de un total lo vuelve indetectable.
//
// MONEDA
//   Cada moneda se suma con la suya y NUNCA se juntan. `ventas.centavos` es la
//   moneda del embudo (la que se usa para decidir); `ventas.por_moneda` trae
//   todas, una linea cada una.
//
// TIEMPOS
//   Mediana, no media: un negocio parado un año arrastra la media y la vuelve
//   inutil. Y `sin datos` no es 0: una etapa que nadie atraveso devuelve
//   `null`, no cero.
//
// CONVERSION POR ETAPA
//   Denominador = negocios que ENTRARON en la etapa dentro de la ventana
//   (`negocio_creado` para la de entrada, `etapa_cambiada` para el resto).
//   `pasaron` = de esos, los que despues entraron en una etapa de posicion
//   mayor QUE NO SEA DE PERDIDA. Irse a "Perdido" no es avanzar: es morir, y
//   contarlo como avance inflaria la conversion de todas las etapas anteriores
//   justo con los negocios que peor fueron. Por construccion
//   `pasaron <= entraron`: la tasa nunca pasa de 100%.

const (
	GranularidadDia    = "dia"
	GranularidadSemana = "semana"
	GranularidadMes    = "mes"

	// SinMotivo es la clave de las perdidas sin motivo escrito. No se inventa
	// una categoria: se dice que no hay motivo, que es informacion distinta.
	SinMotivo = "Sin motivo"
)

var (
	ErrPeriodoInvalido = errors.New("el periodo tiene que empezar antes de terminar")
	ErrGranularidad    = errors.New("la granularidad tiene que ser dia, semana o mes")
	ErrRangoMuyLargo   = errors.New("para tanto rango usa granularidad de mes")
)

type Periodo struct {
	Desde time.Time
	Hasta time.Time
}

// PeriodoPorDefecto: sin fechas, el ultimo mes. Un reporte sin periodo no
// existe, y "desde siempre" no es una respuesta util para decidir hoy.
func PeriodoPorDefecto(desde, hasta time.Time, ahora time.Time) (Periodo, error) {
	if hasta.IsZero() {
		hasta = ahora
	}
	if desde.IsZero() {
		desde = hasta.AddDate(0, 0, -30)
	}
	if !desde.Before(hasta) {
		return Periodo{}, ErrPeriodoInvalido
	}
	return Periodo{Desde: desde, Hasta: hasta}, nil
}

// ─── resumen ───────────────────────────────────────────────────────────────

type MonedaTotal struct {
	Moneda   string
	Centavos int64
	Negocios int
}

type Excluidos struct {
	SinFechaDeCierre int
	OtraMoneda       int
}

type VentasDelPeriodo struct {
	// Negocios cuenta TODOS los ganados en la ventana, con valor o sin el y en
	// cualquier moneda. Centavos solo suma la moneda del embudo.
	Negocios  int
	Centavos  int64
	Moneda    string
	PorMoneda []MonedaTotal
}

type Resumen struct {
	Periodo          Periodo
	Ventas           VentasDelPeriodo
	NegociosSinValor int
	Excluidos        Excluidos
	// TicketPromedio es una MEDIA de los que tienen valor (los que no, no
	// entran: sumar un cero que significa "no se puso precio" hundiria el
	// ticket sin motivo). nil cuando no hay ninguno con valor.
	TicketPromedio *int64
	Truncado       bool
}

func CalcularResumen(filas []repositorios.VentaCerrada, p Periodo, monedaDelEmbudo string, truncado bool) Resumen {
	resumen := Resumen{
		Periodo:  p,
		Truncado: truncado,
		Ventas:   VentasDelPeriodo{Moneda: monedaDelEmbudo},
	}

	totales := map[string]*MonedaTotal{}
	conValor := 0
	var sumaConValor int64

	for _, fila := range filas {
		if fila.Estado != "ganado" {
			continue
		}
		if fila.CerradoEn == nil {
			resumen.Excluidos.SinFechaDeCierre++
			continue
		}
		if !dentroDeLaVentana(*fila.CerradoEn, p) {
			continue
		}

		resumen.Ventas.Negocios++

		total, hay := totales[fila.Moneda]
		if !hay {
			total = &MonedaTotal{Moneda: fila.Moneda}
			totales[fila.Moneda] = total
		}
		total.Negocios++

		if fila.ValorCentavos == nil {
			resumen.NegociosSinValor++
		} else if valor := valorSano(*fila.ValorCentavos); valor > 0 {
			total.Centavos += valor
			if fila.Moneda == monedaDelEmbudo {
				resumen.Ventas.Centavos += valor
				conValor++
				sumaConValor += valor
			}
		}

		if fila.Moneda != monedaDelEmbudo {
			resumen.Excluidos.OtraMoneda++
		}
	}

	for _, total := range totales {
		resumen.Ventas.PorMoneda = append(resumen.Ventas.PorMoneda, *total)
	}
	// orden estable por moneda: el reporte no puede cambiar de orden entre dos
	// consultas iguales
	sort.Slice(resumen.Ventas.PorMoneda, func(i, j int) bool {
		return resumen.Ventas.PorMoneda[i].Moneda < resumen.Ventas.PorMoneda[j].Moneda
	})

	if conValor > 0 {
		promedio := sumaConValor / int64(conValor)
		resumen.TicketPromedio = &promedio
	}
	return resumen
}

// valorSano convierte un valor roto en 0 en vez de restarlo de un total.
func valorSano(centavos int64) int64 {
	if centavos < 0 {
		return 0
	}
	return centavos
}

// ─── embudo ────────────────────────────────────────────────────────────────

type EtapaDelEmbudo struct {
	EtapaID  int64
	Nombre   string
	Posicion float64
	Tipo     string

	Entraron int
	Pasaron  int
	// Tasa es nil cuando no entraron negocios, o cuando la etapa es de cierre
	// (en una etapa de cierre "entrar" ya es el resultado, asi que un porcentaje
	// ahi seria siempre 100% y no diria nada).
	Tasa *float64
	// SalidasSinEntrada cuenta los que salieron de la etapa en la ventana
	// habiendo entrado antes de ella. Sin este numero, la tasa se leeria como si
	// el mundo empezara en `desde`.
	SalidasSinEntrada int
	// MedianaHoras es la mediana de lo que tarda un negocio en irse de la etapa.
	// nil = no hay ni un caso medible.
	MedianaHoras *float64
}

type EmbudoResumen struct {
	Periodo  Periodo
	Etapas   []EtapaDelEmbudo
	Truncado bool
}

func CalcularEmbudo(etapas []repositorios.Etapa, movimientos []repositorios.Movimiento, p Periodo, truncado bool) EmbudoResumen {
	porEtapa := map[int64]*EtapaDelEmbudo{}
	orden := make([]int64, 0, len(etapas))
	for _, etapa := range etapas {
		porEtapa[etapa.ID] = &EtapaDelEmbudo{
			EtapaID:  etapa.ID,
			Nombre:   etapa.Nombre,
			Posicion: etapa.Posicion,
			Tipo:     etapa.Tipo,
		}
		orden = append(orden, etapa.ID)
	}
	sort.SliceStable(orden, func(i, j int) bool {
		return porEtapa[orden[i]].Posicion < porEtapa[orden[j]].Posicion
	})

	duraciones := map[int64][]float64{}
	pasaron := map[int64]int{}
	entraron := map[int64]int{}

	for _, secuencia := range agruparMovimientos(movimientos) {
		for i, mov := range secuencia {
			_, conocida := porEtapa[mov.EtapaID]
			entroEnLaVentana := dentroDeLaVentana(mov.Cuando, p)
			if conocida && entroEnLaVentana {
				entraron[mov.EtapaID]++
			}

			var siguiente *repositorios.Movimiento
			if i+1 < len(secuencia) {
				siguiente = &secuencia[i+1]
			}

			switch {
			case siguiente != nil:
				if siguiente.Posicion > mov.Posicion && !esDePerdida(porEtapa, siguiente.EtapaID) &&
					entroEnLaVentana && conocida {
					pasaron[mov.EtapaID]++
				}
				if conocida && entroEnLaVentana && siguiente.Cuando.After(mov.Cuando) {
					duraciones[mov.EtapaID] = append(duraciones[mov.EtapaID],
						siguiente.Cuando.Sub(mov.Cuando).Hours())
				}
				if conocida && !entroEnLaVentana && dentroDeLaVentana(siguiente.Cuando, p) {
					porEtapa[mov.EtapaID].SalidasSinEntrada++
				}

			case mov.CerradoEn != nil:
				// ultimo tramo: de la ultima etapa al cierre
				if conocida && entroEnLaVentana && mov.CerradoEn.After(mov.Cuando) {
					duraciones[mov.EtapaID] = append(duraciones[mov.EtapaID],
						mov.CerradoEn.Sub(mov.Cuando).Hours())
				}
			}
		}
	}

	resumen := EmbudoResumen{Periodo: p, Truncado: truncado}
	for _, id := range orden {
		fila := porEtapa[id]
		fila.Entraron = entraron[id]

		if fila.Tipo == "normal" {
			fila.Pasaron = pasaron[id]
			// la tasa se deriva de los dos numeros; nunca al reves
			if fila.Entraron > 0 {
				tasa := float64(fila.Pasaron) / float64(fila.Entraron)
				fila.Tasa = &tasa
			}
		} else {
			// etapa de cierre: entrar en ella ES el resultado
			fila.Pasaron = fila.Entraron
		}

		if horas := duraciones[id]; len(horas) > 0 {
			mediana := medianaDe(horas)
			fila.MedianaHoras = &mediana
		}
		resumen.Etapas = append(resumen.Etapas, *fila)
	}
	return resumen
}

// esDePerdida dice si la etapa destino es la de perder. Si la etapa ya no existe
// en el embudo (se archivo), no se puede afirmar que sea de perdida y se cuenta
// como avance: el movimiento ocurrio y no hay motivo para descontarlo.
func esDePerdida(etapas map[int64]*EtapaDelEmbudo, etapaID int64) bool {
	etapa, conocida := etapas[etapaID]
	return conocida && etapa.Tipo == "perdido"
}

func agruparMovimientos(movimientos []repositorios.Movimiento) [][]repositorios.Movimiento {
	salida := make([][]repositorios.Movimiento, 0, 8)
	var actual []repositorios.Movimiento
	var ultimo int64
	for _, mov := range movimientos {
		if mov.NegocioID != ultimo {
			if len(actual) > 0 {
				salida = append(salida, actual)
			}
			actual = nil
			ultimo = mov.NegocioID
		}
		actual = append(actual, mov)
	}
	if len(actual) > 0 {
		salida = append(salida, actual)
	}
	return salida
}

// medianaDe no muta la entrada y promedia los dos del centro cuando son pares.
func medianaDe(valores []float64) float64 {
	copia := make([]float64, len(valores))
	copy(copia, valores)
	sort.Float64s(copia)
	medio := len(copia) / 2
	if len(copia)%2 == 1 {
		return copia[medio]
	}
	return (copia[medio-1] + copia[medio]) / 2
}

// ─── perdidas ──────────────────────────────────────────────────────────────

type ConteoDePerdida struct {
	Clave     string
	Negocios  int
	PorMoneda map[string]int64
}

type Perdidas struct {
	Periodo   Periodo
	Total     int
	PorMotivo []ConteoDePerdida
	PorEtapa  []ConteoDePerdida
	SinMotivo int
	Truncado  bool
}

func CalcularPerdidas(filas []repositorios.VentaCerrada, p Periodo, truncado bool) Perdidas {
	porMotivo := map[string]*ConteoDePerdida{}
	porEtapa := map[string]*ConteoDePerdida{}
	perdidas := Perdidas{Periodo: p, Truncado: truncado}

	sumar := func(destino map[string]*ConteoDePerdida, clave string, fila repositorios.VentaCerrada) {
		conteo, hay := destino[clave]
		if !hay {
			conteo = &ConteoDePerdida{Clave: clave, PorMoneda: map[string]int64{}}
			destino[clave] = conteo
		}
		conteo.Negocios++
		if fila.ValorCentavos != nil {
			if valor := valorSano(*fila.ValorCentavos); valor > 0 {
				conteo.PorMoneda[fila.Moneda] += valor
			}
		}
	}

	for _, fila := range filas {
		if fila.Estado != "perdido" {
			continue
		}
		if fila.CerradoEn == nil || !dentroDeLaVentana(*fila.CerradoEn, p) {
			continue
		}
		perdidas.Total++

		motivo := motivoNormalizado(fila.MotivoPerdida)
		if motivo == SinMotivo {
			perdidas.SinMotivo++
		}
		sumar(porMotivo, motivo, fila)

		etapa := fila.EtapaNombre
		if etapa == "" {
			etapa = "Sin etapa"
		}
		sumar(porEtapa, etapa, fila)
	}

	perdidas.PorMotivo = conteosOrdenados(porMotivo)
	perdidas.PorEtapa = conteosOrdenados(porEtapa)
	return perdidas
}

// motivoNormalizado agrupa "  Precio " y "precio" en la misma fila: son la
// misma razon escrita de dos maneras, y separarlas partiria el reporte en dos.
func motivoNormalizado(motivo string) string {
	limpio := strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(motivo))), " ")
	if limpio == "" {
		return SinMotivo
	}
	return limpio
}

func conteosOrdenados(conteos map[string]*ConteoDePerdida) []ConteoDePerdida {
	salida := make([]ConteoDePerdida, 0, len(conteos))
	for _, conteo := range conteos {
		salida = append(salida, *conteo)
	}
	// mas perdidas primero; a igualdad, alfabetico por codigo (no por idioma:
	// el orden no puede depender de la configuracion del servidor)
	sort.Slice(salida, func(i, j int) bool {
		if salida[i].Negocios != salida[j].Negocios {
			return salida[i].Negocios > salida[j].Negocios
		}
		return salida[i].Clave < salida[j].Clave
	})
	return salida
}

// ─── serie temporal ────────────────────────────────────────────────────────

type Punto struct {
	Inicio   time.Time
	Centavos int64
	Negocios int
}

type SeriePorMoneda struct {
	Moneda string
	Puntos []Punto
}

type Serie struct {
	Periodo      Periodo
	Granularidad string
	Monedas      []SeriePorMoneda
	Truncado     bool
}

func CalcularSerie(filas []repositorios.VentaCerrada, p Periodo, granularidad string, loc *time.Location, truncado bool) (Serie, error) {
	if granularidad == "" {
		granularidad = GranularidadDia
	}
	if granularidad != GranularidadDia && granularidad != GranularidadSemana && granularidad != GranularidadMes {
		return Serie{}, ErrGranularidad
	}
	if loc == nil {
		loc = time.UTC
	}

	cubos := CubosDelPeriodo(p, granularidad, loc)
	if len(cubos) > 400 {
		return Serie{}, ErrRangoMuyLargo
	}

	// el cubo se busca por indice, no por tiempo: dos instantes del mismo dia
	// tienen la misma clave pero distinta hora
	indice := map[time.Time]int{}
	for i, cubo := range cubos {
		indice[cubo] = i
	}

	series := map[string]*SeriePorMoneda{}
	var orden []string

	for _, fila := range filas {
		if fila.Estado != "ganado" || fila.CerradoEn == nil {
			continue
		}
		if !dentroDeLaVentana(*fila.CerradoEn, p) {
			continue
		}
		inicio := inicioDelCubo(*fila.CerradoEn, granularidad, loc)
		posicion, hay := indice[inicio]
		if !hay {
			continue
		}

		serie, existe := series[fila.Moneda]
		if !existe {
			serie = &SeriePorMoneda{Moneda: fila.Moneda, Puntos: make([]Punto, len(cubos))}
			for i, cubo := range cubos {
				serie.Puntos[i].Inicio = cubo
			}
			series[fila.Moneda] = serie
			orden = append(orden, fila.Moneda)
		}
		serie.Puntos[posicion].Negocios++
		if fila.ValorCentavos != nil {
			serie.Puntos[posicion].Centavos += valorSano(*fila.ValorCentavos)
		}
	}

	sort.Strings(orden)
	salida := Serie{Periodo: p, Granularidad: granularidad, Truncado: truncado}
	for _, moneda := range orden {
		salida.Monedas = append(salida.Monedas, *series[moneda])
	}
	return salida, nil
}

// CubosDelPeriodo devuelve el inicio de cada balde de la ventana, incluidos los
// vacios: un grafico que salta el dia parado une dos puntos e inventa una
// continuidad que no hubo.
func CubosDelPeriodo(p Periodo, granularidad string, loc *time.Location) []time.Time {
	if loc == nil {
		loc = time.UTC
	}
	salida := make([]time.Time, 0, 32)
	if granularidad == "" {
		granularidad = GranularidadDia
	}
	for cubo := inicioDelCubo(p.Desde, granularidad, loc); cubo.Before(p.Hasta); cubo = siguienteCubo(cubo, granularidad) {
		salida = append(salida, cubo)
		if len(salida) > 5000 {
			break
		}
	}
	return salida
}

func inicioDelCubo(t time.Time, granularidad string, loc *time.Location) time.Time {
	local := t.In(loc)
	anio, mes, dia := local.Date()
	switch granularidad {
	case GranularidadMes:
		return time.Date(anio, mes, 1, 0, 0, 0, 0, loc)
	case GranularidadSemana:
		// lunes, como la semana ISO
		diaDeLaSemana := int(local.Weekday())
		if diaDeLaSemana == 0 {
			diaDeLaSemana = 7
		}
		return time.Date(anio, mes, dia, 0, 0, 0, 0, loc).AddDate(0, 0, -(diaDeLaSemana - 1))
	default:
		return time.Date(anio, mes, dia, 0, 0, 0, 0, loc)
	}
}

func siguienteCubo(cubo time.Time, granularidad string) time.Time {
	switch granularidad {
	case GranularidadMes:
		return cubo.AddDate(0, 1, 0)
	case GranularidadSemana:
		return cubo.AddDate(0, 0, 7)
	default:
		return cubo.AddDate(0, 0, 1)
	}
}

func dentroDeLaVentana(t time.Time, p Periodo) bool {
	return !t.Before(p.Desde) && t.Before(p.Hasta)
}

// ─── servicio ──────────────────────────────────────────────────────────────

type ServicioReportes struct {
	Repo    *repositorios.RepoVentas
	Ventas  *ServicioVentas
	OwnerID string
	Zona    string
}

func NuevoServicioReportes(repo *repositorios.RepoVentas, ventas *ServicioVentas, ownerID, zona string) *ServicioReportes {
	return &ServicioReportes{Repo: repo, Ventas: ventas, OwnerID: ownerID, Zona: zona}
}

func (s *ServicioReportes) dueno() string {
	if s == nil || s.OwnerID == "" {
		return "dueno"
	}
	return s.OwnerID
}

// Ubicacion cae a UTC si la zona guardada no existe: un reporte con la zona mal
// puesta es un reporte con los dias corridos, y es peor que uno en UTC.
func (s *ServicioReportes) Ubicacion() *time.Location {
	if s.Zona != "" {
		if loc, err := time.LoadLocation(s.Zona); err == nil {
			return loc
		}
	}
	return time.UTC
}

func (s *ServicioReportes) periodo(desde, hasta time.Time) (Periodo, error) {
	return PeriodoPorDefecto(desde, hasta, time.Now().In(s.Ubicacion()))
}

func (s *ServicioReportes) Resumen(ctx context.Context, desde, hasta time.Time) (Resumen, error) {
	p, err := s.periodo(desde, hasta)
	if err != nil {
		return Resumen{}, err
	}
	moneda, err := s.monedaDelEmbudo(ctx)
	if err != nil {
		return Resumen{}, err
	}
	filas, truncado, err := s.Repo.Cerrados(ctx, s.dueno(), p.Desde, p.Hasta, 5000)
	if err != nil {
		return Resumen{}, err
	}
	return CalcularResumen(filas, p, moneda, truncado), nil
}

func (s *ServicioReportes) Perdidas(ctx context.Context, desde, hasta time.Time) (Perdidas, error) {
	p, err := s.periodo(desde, hasta)
	if err != nil {
		return Perdidas{}, err
	}
	filas, truncado, err := s.Repo.Cerrados(ctx, s.dueno(), p.Desde, p.Hasta, 5000)
	if err != nil {
		return Perdidas{}, err
	}
	return CalcularPerdidas(filas, p, truncado), nil
}

func (s *ServicioReportes) Serie(ctx context.Context, desde, hasta time.Time, granularidad string) (Serie, error) {
	p, err := s.periodo(desde, hasta)
	if err != nil {
		return Serie{}, err
	}
	filas, truncado, err := s.Repo.Cerrados(ctx, s.dueno(), p.Desde, p.Hasta, 5000)
	if err != nil {
		return Serie{}, err
	}
	return CalcularSerie(filas, p, granularidad, s.Ubicacion(), truncado)
}

func (s *ServicioReportes) Embudo(ctx context.Context, embudoID int64, desde, hasta time.Time) (EmbudoResumen, error) {
	p, err := s.periodo(desde, hasta)
	if err != nil {
		return EmbudoResumen{}, err
	}
	if s.Ventas == nil {
		return EmbudoResumen{}, ErrSinEmbudo
	}

	embudo, err := s.Ventas.embudo(ctx, embudoID)
	if err != nil {
		return EmbudoResumen{}, err
	}

	movimientos, truncado, err := s.Repo.MovimientosDeLosQueSeMovieron(ctx, s.dueno(), p.Desde, p.Hasta, 8000)
	if err != nil {
		return EmbudoResumen{}, err
	}
	return CalcularEmbudo(embudo.Etapas, movimientos, p, truncado), nil
}

// VentasDelPeriodo son las filas del CSV: las ventas reales, una por linea.
func (s *ServicioReportes) VentasDelPeriodo(ctx context.Context, desde, hasta time.Time) ([]repositorios.VentaCerrada, Periodo, bool, error) {
	p, err := s.periodo(desde, hasta)
	if err != nil {
		return nil, Periodo{}, false, err
	}
	filas, truncado, err := s.Repo.Cerrados(ctx, s.dueno(), p.Desde, p.Hasta, 5000)
	if err != nil {
		return nil, Periodo{}, false, err
	}

	ventas := make([]repositorios.VentaCerrada, 0, len(filas))
	for _, fila := range filas {
		if fila.Estado != "ganado" || fila.CerradoEn == nil {
			continue
		}
		if dentroDeLaVentana(*fila.CerradoEn, p) {
			ventas = append(ventas, fila)
		}
	}
	return ventas, p, truncado, nil
}

func (s *ServicioReportes) monedaDelEmbudo(ctx context.Context) (string, error) {
	if s.Ventas == nil {
		return "", ErrSinEmbudo
	}
	embudo, err := s.Ventas.Repo.EmbudoPorDefecto(ctx, s.dueno())
	if err != nil {
		if errors.Is(err, repositorios.ErrEmbudoNoExiste) {
			return "", ErrSinEmbudo
		}
		return "", err
	}
	if embudo.Moneda == "" {
		return "PEN", nil
	}
	return embudo.Moneda, nil
}

// ─── CSV ───────────────────────────────────────────────────────────────────

// CSVDeVentas es el reporte en texto: una fila por venta ganada, con la fecha
// de CIERRE (la de la venta, no la de creacion).
//
// Lleva BOM porque Excel en español abre un CSV sin BOM como latin-1 y muestra
// "S/" como "SÃ©". Un archivo que se ve roto es un archivo que nadie revisa.
func CSVDeVentas(ventas []repositorios.VentaCerrada, loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}

	var b strings.Builder
	b.WriteString("\ufeff")
	b.WriteString("fecha_de_cierre,titulo,contacto,valor,moneda,origen,etapa\n")

	for _, venta := range ventas {
		valor := ""
		if venta.ValorCentavos != nil {
			centavos := valorSano(*venta.ValorCentavos)
			valor = fmt.Sprintf("%d.%02d", centavos/100, centavos%100)
		}
		campos := []string{
			venta.CerradoEn.In(loc).Format("2006-01-02 15:04"),
			venta.Titulo,
			venta.ContactoJID,
			valor,
			venta.Moneda,
			venta.Origen,
			venta.EtapaNombre,
		}
		for i, campo := range campos {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString(escaparCSV(campo))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func escaparCSV(campo string) string {
	if !strings.ContainsAny(campo, ",\"\n\r") {
		return campo
	}
	return `"` + strings.ReplaceAll(campo, `"`, `""`) + `"`
}
