package servicios

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"ros/backend/interno/repositorios"
)

// El contrato del §9, comprobado con filas inventadas. Sin base de datos: las
// reglas de un reporte se prueban mejor con datos que uno escribe a mano, porque
// asi se puede afirmar cual es la respuesta correcta.

var lime = mustLoad("America/Lima")

func mustLoad(nombre string) *time.Location {
	loc, err := time.LoadLocation(nombre)
	if err != nil {
		return time.UTC
	}
	return loc
}

func dia(anio int, mes time.Month, d, hora int) time.Time {
	return time.Date(anio, mes, d, hora, 0, 0, 0, lime)
}

func venta(estado string, cerrado *time.Time, centavos *int64, moneda string) repositorios.VentaCerrada {
	return repositorios.VentaCerrada{
		UUID:          uuid.New(),
		Titulo:        "negocio",
		ValorCentavos: centavos,
		Moneda:        moneda,
		Estado:        estado,
		CerradoEn:     cerrado,
	}
}

func centavos(v int64) *int64 { return &v }

func TestUnaVentaEsLaQueSeCerroEnLaVentana(t *testing.T) {
	p := Periodo{Desde: dia(2026, time.September, 1, 0), Hasta: dia(2026, time.October, 1, 0)}

	// abierto en mayo, ganado en septiembre: es venta de septiembre
	septiembre := dia(2026, time.September, 15, 12)
	agosto := dia(2026, time.August, 31, 23)
	octubre := dia(2026, time.October, 1, 0) // justo en `hasta`: fuera, el intervalo es semiabierto

	filas := []repositorios.VentaCerrada{
		venta("ganado", &septiembre, centavos(100000), "PEN"),
		venta("ganado", &agosto, centavos(500000), "PEN"),
		venta("ganado", &octubre, centavos(900000), "PEN"),
		venta("perdido", &septiembre, centavos(70000), "PEN"),
		venta("abierto", nil, centavos(80000), "PEN"),
	}

	resumen := CalcularResumen(filas, p, "PEN", false)
	if resumen.Ventas.Negocios != 1 {
		t.Fatalf("contó %d ventas, esperaba 1 (la de septiembre)", resumen.Ventas.Negocios)
	}
	if resumen.Ventas.Centavos != 100000 {
		t.Errorf("sumó %d, esperaba 100000", resumen.Ventas.Centavos)
	}
}

func TestLosExcluidosSeDeclaranYNoSonUnaParticion(t *testing.T) {
	p := Periodo{Desde: dia(2026, time.September, 1, 0), Hasta: dia(2026, time.October, 1, 0)}
	dentro := dia(2026, time.September, 10, 10)

	filas := []repositorios.VentaCerrada{
		venta("ganado", &dentro, centavos(100000), "PEN"),
		// sin fecha: no hay ventana que aplicar, se cuenta aparte
		venta("ganado", nil, centavos(100000), "PEN"),
		// otra moneda: se suma en su linea, nunca en el total del embudo
		venta("ganado", &dentro, centavos(200000), "USD"),
		// sin valor: cuenta como negocio, no suma, y se declara
		venta("ganado", &dentro, nil, "PEN"),
	}

	resumen := CalcularResumen(filas, p, "PEN", false)

	if resumen.Ventas.Negocios != 3 {
		t.Errorf("negocios = %d, esperaba 3 (los dos PEN con fecha y el USD)", resumen.Ventas.Negocios)
	}
	if resumen.Ventas.Centavos != 100000 {
		t.Errorf("el total del embudo sumó %d, esperaba solo los PEN con valor (100000)", resumen.Ventas.Centavos)
	}
	if resumen.Excluidos.SinFechaDeCierre != 1 {
		t.Errorf("sin_fecha_de_cierre = %d, esperaba 1", resumen.Excluidos.SinFechaDeCierre)
	}
	if resumen.Excluidos.OtraMoneda != 1 {
		t.Errorf("otra_moneda = %d, esperaba 1", resumen.Excluidos.OtraMoneda)
	}
	if resumen.NegociosSinValor != 1 {
		t.Errorf("negocios_sin_valor = %d, esperaba 1", resumen.NegociosSinValor)
	}

	// dos monedas, dos lineas, y ninguna suma las dos
	if len(resumen.Ventas.PorMoneda) != 2 {
		t.Fatalf("por_moneda trajo %d lineas, esperaba 2", len(resumen.Ventas.PorMoneda))
	}
	if resumen.Ventas.PorMoneda[0].Moneda != "PEN" || resumen.Ventas.PorMoneda[1].Moneda != "USD" {
		t.Errorf("las lineas no salen ordenadas por moneda: %+v", resumen.Ventas.PorMoneda)
	}
	if resumen.Ventas.PorMoneda[1].Centavos != 200000 {
		t.Errorf("la linea USD sumó %d, esperaba 200000", resumen.Ventas.PorMoneda[1].Centavos)
	}
	for _, linea := range resumen.Ventas.PorMoneda {
		if linea.Centavos == 300000 {
			t.Error("hay un total mezclado: 300000 es PEN + USD")
		}
	}
}

func TestElTicketPromedioNoCuentaLosQueNoTienenValor(t *testing.T) {
	p := Periodo{Desde: dia(2026, time.September, 1, 0), Hasta: dia(2026, time.October, 1, 0)}
	dentro := dia(2026, time.September, 10, 10)

	filas := []repositorios.VentaCerrada{
		venta("ganado", &dentro, centavos(100000), "PEN"),
		venta("ganado", &dentro, centavos(300000), "PEN"),
		venta("ganado", &dentro, nil, "PEN"), // sin valor: no entra en el promedio
	}

	resumen := CalcularResumen(filas, p, "PEN", false)
	if resumen.TicketPromedio == nil {
		t.Fatal("esperaba un ticket promedio")
	}
	// 400000 / 2, no / 3: un cero que significa "no se puso precio" no es una
	// venta de cero
	if *resumen.TicketPromedio != 200000 {
		t.Errorf("ticket = %d, esperaba 200000", *resumen.TicketPromedio)
	}

	vacio := CalcularResumen(nil, p, "PEN", false)
	if vacio.TicketPromedio != nil {
		t.Errorf("sin ventas el ticket tiene que ser nulo, no %d", *vacio.TicketPromedio)
	}
	if vacio.Ventas.Negocios != 0 || vacio.Ventas.Centavos != 0 {
		t.Errorf("un periodo vacio tiene que dar ceros, dio %+v", vacio.Ventas)
	}
}

func TestUnValorNegativoNoRestaDelTotal(t *testing.T) {
	p := Periodo{Desde: dia(2026, time.September, 1, 0), Hasta: dia(2026, time.October, 1, 0)}
	dentro := dia(2026, time.September, 10, 10)

	filas := []repositorios.VentaCerrada{
		venta("ganado", &dentro, centavos(100000), "PEN"),
		venta("ganado", &dentro, centavos(-50000), "PEN"),
	}
	resumen := CalcularResumen(filas, p, "PEN", false)
	if resumen.Ventas.Centavos != 100000 {
		t.Errorf("un valor negativo restó: total %d, esperaba 100000", resumen.Ventas.Centavos)
	}
}

func TestLasPerdidasSeAgrupanPorMotivoYPorEtapa(t *testing.T) {
	p := Periodo{Desde: dia(2026, time.September, 1, 0), Hasta: dia(2026, time.October, 1, 0)}
	dentro := dia(2026, time.September, 10, 10)

	conEtapa := func(motivo, etapa string, valor int64) repositorios.VentaCerrada {
		fila := venta("perdido", &dentro, centavos(valor), "PEN")
		fila.MotivoPerdida = motivo
		fila.EtapaNombre = etapa
		return fila
	}

	filas := []repositorios.VentaCerrada{
		conEtapa("Precio", "Propuesta", 100000),
		conEtapa("  precio  ", "Propuesta", 50000),
		conEtapa("", "Contactado", 20000),
		conEtapa("", "Contactado", 0),
		venta("ganado", &dentro, centavos(999000), "PEN"),
	}

	perdidas := CalcularPerdidas(filas, p, false)
	if perdidas.Total != 4 {
		t.Fatalf("total = %d, esperaba 4 perdidas", perdidas.Total)
	}
	if len(perdidas.PorMotivo) != 2 {
		t.Fatalf("motivos = %d, esperaba 2 (precio y sin motivo)", len(perdidas.PorMotivo))
	}
	precio, hay := conteoConClave(perdidas.PorMotivo, "precio")
	if !hay {
		t.Fatalf("el motivo normalizado no junto 'Precio' y '  precio  ' en 'precio': %+v", perdidas.PorMotivo)
	}
	if precio.Negocios != 2 {
		t.Errorf("'precio' deberia tener 2 negocios, tiene %d", precio.Negocios)
	}
	if precio.PorMoneda["PEN"] != 150000 {
		t.Errorf("el valor perdido por precio sumó %d, esperaba 150000", precio.PorMoneda["PEN"])
	}
	if _, hay := conteoConClave(perdidas.PorMotivo, "Precio"); hay {
		t.Error("'Precio' con mayuscula no deberia existir como clave aparte")
	}
	if perdidas.SinMotivo != 2 {
		t.Errorf("sin motivo = %d, esperaba 2", perdidas.SinMotivo)
	}
	if len(perdidas.PorEtapa) != 2 || perdidas.PorEtapa[0].Clave != "Contactado" {
		t.Errorf("las etapas salen mal ordenadas (mas perdidas primero): %+v", perdidas.PorEtapa)
	}
}

func conteoConClave(conteos []ConteoDePerdida, clave string) (ConteoDePerdida, bool) {
	for _, conteo := range conteos {
		if conteo.Clave == clave {
			return conteo, true
		}
	}
	return ConteoDePerdida{}, false
}

func TestElEmbudoNoPasaDeCienPorCiento(t *testing.T) {
	p := Periodo{Desde: dia(2026, time.September, 1, 0), Hasta: dia(2026, time.October, 1, 0)}

	etapas := []repositorios.Etapa{
		{ID: 1, Nombre: "Nuevo", Posicion: 1000, Tipo: "normal"},
		{ID: 2, Nombre: "Contactado", Posicion: 2000, Tipo: "normal"},
		{ID: 3, Nombre: "Propuesta", Posicion: 3000, Tipo: "normal"},
		{ID: 4, Nombre: "Ganado", Posicion: 4000, Tipo: "ganado"},
		{ID: 5, Nombre: "Perdido", Posicion: 5000, Tipo: "perdido"},
	}

	entrada := func(id int, negocio int64, cuando time.Time) repositorios.Movimiento {
		return repositorios.Movimiento{NegocioID: negocio, EtapaID: 1, Posicion: 1000, Cuando: cuando}
	}
	_ = entrada

	mov := func(negocio int64, etapa int64, posicion float64, cuando time.Time) repositorios.Movimiento {
		return repositorios.Movimiento{NegocioID: negocio, EtapaID: etapa, Posicion: posicion, Cuando: cuando}
	}

	// negocio 1: Nuevo -> Contactado -> Propuesta (sin cerrar)
	// negocio 2: Nuevo -> Perdido
	// negocio 3: entro a Nuevo ANTES de la ventana y salio dentro
	movimientos := []repositorios.Movimiento{
		mov(1, 1, 1000, dia(2026, time.September, 2, 9)),
		mov(1, 2, 2000, dia(2026, time.September, 2, 15)),
		mov(1, 3, 3000, dia(2026, time.September, 5, 9)),

		mov(2, 1, 1000, dia(2026, time.September, 3, 9)),
		mov(2, 5, 5000, dia(2026, time.September, 4, 9)),

		mov(3, 1, 1000, dia(2026, time.August, 20, 9)),
		mov(3, 2, 2000, dia(2026, time.September, 6, 9)),
	}

	resumen := CalcularEmbudo(etapas, movimientos, p, false)
	if len(resumen.Etapas) != 5 {
		t.Fatalf("trajo %d etapas, esperaba 5", len(resumen.Etapas))
	}

	nuevo := resumen.Etapas[0]
	if nuevo.Entraron != 2 {
		t.Errorf("entraron a Nuevo = %d, esperaba 2 (el negocio 3 entro en agosto)", nuevo.Entraron)
	}
	// el negocio 2 se fue a Perdido: eso no es avanzar, es morir. Solo cuenta el 1.
	if nuevo.Pasaron != 1 {
		t.Errorf("pasaron de Nuevo = %d, esperaba 1 (irse a Perdido no es avanzar)", nuevo.Pasaron)
	}
	if nuevo.SalidasSinEntrada != 1 {
		t.Errorf("salidas sin entrada de Nuevo = %d, esperaba 1 (el negocio 3)", nuevo.SalidasSinEntrada)
	}
	if nuevo.Tasa == nil || *nuevo.Tasa != 0.5 {
		t.Errorf("tasa de Nuevo = %v, esperaba 0.5 (uno de dos avanzó)", nuevo.Tasa)
	}

	propuesta := resumen.Etapas[2]
	if propuesta.Entraron != 1 || propuesta.Pasaron != 0 {
		t.Errorf("Propuesta: entraron %d, pasaron %d; esperaba 1 y 0", propuesta.Entraron, propuesta.Pasaron)
	}
	if propuesta.Tasa == nil || *propuesta.Tasa != 0 {
		t.Errorf("tasa de Propuesta = %v, esperaba 0 (uno entro y ninguno paso)", propuesta.Tasa)
	}

	// una etapa de cierre no lleva tasa: entrar en ella ya es el resultado
	perdido := resumen.Etapas[4]
	if perdido.Tasa != nil {
		t.Errorf("una etapa de cierre no deberia tener tasa, tiene %v", *perdido.Tasa)
	}
	if perdido.Entraron != 1 {
		t.Errorf("entraron a Perdido = %d, esperaba 1", perdido.Entraron)
	}

	for _, etapa := range resumen.Etapas {
		if etapa.Tasa != nil && *etapa.Tasa > 1 {
			t.Errorf("%s tiene tasa %.2f: paso de 100%%", etapa.Nombre, *etapa.Tasa)
		}
	}

	// tiempos: Nuevo del negocio 1 duro 6h, el del 2 unas 24h, el del 3 (agosto) no
	// se mide porque entro fuera de la ventana
	if nuevo.MedianaHoras == nil {
		t.Fatal("Nuevo deberia tener una mediana de permanencia")
	}
	if *nuevo.MedianaHoras < 6 || *nuevo.MedianaHoras > 24 {
		t.Errorf("mediana de Nuevo = %.1f horas, esperaba entre 6 y 24", *nuevo.MedianaHoras)
	}

	vacia := resumen.Etapas[3] // Ganado: nadie entro
	if vacia.Tasa != nil || vacia.MedianaHoras != nil {
		t.Errorf("una etapa sin datos no puede devolver 0: tasa %v, mediana %v", vacia.Tasa, vacia.MedianaHoras)
	}
}

func TestElEmbudoUsaMedianaYNoMedia(t *testing.T) {
	p := Periodo{Desde: dia(2026, time.September, 1, 0), Hasta: dia(2026, time.October, 1, 0)}
	etapas := []repositorios.Etapa{{ID: 1, Nombre: "Nuevo", Posicion: 1000, Tipo: "normal"}, {ID: 2, Nombre: "Propuesta", Posicion: 2000, Tipo: "normal"}}

	mov := func(negocio int64, etapa int64, cuando time.Time) repositorios.Movimiento {
		return repositorios.Movimiento{NegocioID: negocio, EtapaID: etapa, Posicion: 1000, Cuando: cuando}
	}

	// tres negocios que pasan 1h, 2h y 720h (un mes parado) por Nuevo
	movimientos := []repositorios.Movimiento{
		mov(1, 1, dia(2026, time.September, 2, 9)),
		mov(1, 2, dia(2026, time.September, 2, 10)),
		mov(2, 1, dia(2026, time.September, 3, 9)),
		mov(2, 2, dia(2026, time.September, 3, 11)),
		mov(3, 1, dia(2026, time.September, 4, 9)),
		mov(3, 2, dia(2026, time.October, 4, 9)),
	}
	// el tercero se sale de la ventana al moverse: sigue contando como entrada
	// de la etapa, y su duracion tambien se mide

	resumen := CalcularEmbudo(etapas, movimientos, p, false)
	nuevo := resumen.Etapas[0]
	if nuevo.MedianaHoras == nil {
		t.Fatal("esperaba mediana")
	}
	// media = (1+2+720)/3 = 241; mediana = 2
	if *nuevo.MedianaHoras != 2 {
		t.Errorf("mediana = %.1f, esperaba 2 (la media seria 241, inutil)", *nuevo.MedianaHoras)
	}
}

func TestLaSerieRellenaLosCubosVacios(t *testing.T) {
	p := Periodo{Desde: dia(2026, time.September, 1, 0), Hasta: dia(2026, time.September, 5, 0)}
	dentro := dia(2026, time.September, 3, 10)

	filas := []repositorios.VentaCerrada{
		venta("ganado", &dentro, centavos(100000), "PEN"),
	}

	serie, err := CalcularSerie(filas, p, GranularidadDia, lime, false)
	if err != nil {
		t.Fatalf("no pude calcular la serie: %v", err)
	}
	if len(serie.Monedas) != 1 {
		t.Fatalf("esperaba una serie (PEN), hay %d", len(serie.Monedas))
	}

	puntos := serie.Monedas[0].Puntos
	if len(puntos) != 4 {
		t.Fatalf("la serie tiene %d cubos, esperaba 4 (del 1 al 4)", len(puntos))
	}
	// los dias sin venta salen en cero, no desaparecen
	for i, punto := range puntos {
		esperado := int64(0)
		if i == 2 {
			esperado = 100000
		}
		if punto.Centavos != esperado {
			t.Errorf("dia %d: %d centavos, esperaba %d", i+1, punto.Centavos, esperado)
		}
	}
	if puntos[2].Negocios != 1 {
		t.Errorf("el dia 3 deberia tener 1 negocio, tiene %d", puntos[2].Negocios)
	}

	// la suma de los baldes es el total de la ventana
	var total int64
	for _, punto := range puntos {
		total += punto.Centavos
	}
	if total != 100000 {
		t.Errorf("la serie suma %d, esperaba 100000", total)
	}
}

func TestLaSerieUsaElDiaDelDuenoYNoElDeUTC(t *testing.T) {
	// 23:30 del 3 de septiembre en Lima son las 04:30 UTC del dia 4. Si el corte
	// fuera UTC, esta venta apareceria en el dia equivocado.
	tarde := time.Date(2026, time.September, 3, 23, 30, 0, 0, lime)
	p := Periodo{Desde: dia(2026, time.September, 1, 0), Hasta: dia(2026, time.September, 6, 0)}

	serie, err := CalcularSerie([]repositorios.VentaCerrada{venta("ganado", &tarde, centavos(50000), "PEN")},
		p, GranularidadDia, lime, false)
	if err != nil {
		t.Fatalf("no pude calcular la serie: %v", err)
	}

	puntos := serie.Monedas[0].Puntos
	if puntos[2].Centavos != 50000 {
		t.Errorf("la venta de las 23:30 cayo en el cubo %d, esperaba el 3 (indice 2)", indiceConValor(puntos))
	}
}

func indiceConValor(puntos []Punto) int {
	for i, punto := range puntos {
		if punto.Centavos != 0 {
			return i
		}
	}
	return -1
}

func TestLaSerieRechazaLoQueNoPuedeDibujar(t *testing.T) {
	p := Periodo{Desde: dia(2026, time.September, 1, 0), Hasta: dia(2026, time.September, 5, 0)}

	if _, err := CalcularSerie(nil, p, "quincena", lime, false); err != ErrGranularidad {
		t.Errorf("una granularidad inventada tiene que fallar, devolvio %v", err)
	}

	largo := Periodo{Desde: dia(2025, time.January, 1, 0), Hasta: dia(2026, time.September, 1, 0)}
	if _, err := CalcularSerie(nil, largo, GranularidadDia, lime, false); err != ErrRangoMuyLargo {
		t.Errorf("600 dias por dia no se pueden dibujar, devolvio %v", err)
	}
	if _, err := CalcularSerie(nil, largo, GranularidadMes, lime, false); err != nil {
		t.Errorf("el mismo rango por mes si deberia salir: %v", err)
	}
}

func TestElPeriodoPorDefectoEsElUltimoMes(t *testing.T) {
	ahora := dia(2026, time.September, 30, 12)
	p, err := PeriodoPorDefecto(time.Time{}, time.Time{}, ahora)
	if err != nil {
		t.Fatalf("no pude armar el periodo: %v", err)
	}
	if !p.Hasta.Equal(ahora) {
		t.Errorf("hasta = %v, esperaba %v", p.Hasta, ahora)
	}
	if p.Hasta.Sub(p.Desde).Hours() != 30*24 {
		t.Errorf("el periodo por defecto dura %v, esperaba 30 dias", p.Hasta.Sub(p.Desde))
	}

	if _, err := PeriodoPorDefecto(ahora, ahora.AddDate(0, 0, -1), ahora); err != ErrPeriodoInvalido {
		t.Error("un periodo al reves tiene que fallar")
	}
}

func TestElCSVDeclaraLaFechaDeCierreYEscapa(t *testing.T) {
	cierre := dia(2026, time.September, 15, 18)
	fila := venta("ganado", &cierre, centavos(250050), "PEN")
	fila.Titulo = `Camaras, "clinica"`
	fila.ContactoJID = "51999888777@s.whatsapp.net"
	fila.EtapaNombre = "Ganado"
	fila.Origen = "whatsapp"

	csv := CSVDeVentas([]repositorios.VentaCerrada{fila}, lime)
	if !strings.HasPrefix(csv, "\ufeff") {
		t.Error("el CSV tiene que empezar con BOM para que Excel no rompa los acentos")
	}
	if !strings.Contains(csv, "2026-09-15 18:00") {
		t.Errorf("no aparece la fecha de cierre:\n%s", csv)
	}
	if !strings.Contains(csv, `"Camaras, ""clinica"""`) {
		t.Errorf("no escapo la coma ni las comillas:\n%s", csv)
	}
	if !strings.Contains(csv, "2500.50") {
		t.Errorf("el valor tiene que ir en unidades, no en centavos:\n%s", csv)
	}

	vacio := CSVDeVentas(nil, lime)
	if lineas := strings.Count(vacio, "\n"); lineas != 1 {
		t.Errorf("un CSV sin ventas tiene que ser solo la cabecera, tiene %d lineas", lineas)
	}
}

func TestSinDatosNoEsCero(t *testing.T) {
	// la regla que mas se rompe: una etapa que nadie atraveso, un periodo sin
	// ventas. Devolver 0 afirma "pasaron y ninguno cerro", que es lo contrario.
	p := Periodo{Desde: dia(2026, time.September, 1, 0), Hasta: dia(2026, time.October, 1, 0)}
	resumen := CalcularEmbudo([]repositorios.Etapa{{ID: 1, Nombre: "Nuevo", Posicion: 1000, Tipo: "normal"}}, nil, p, false)
	if len(resumen.Etapas) != 1 {
		t.Fatalf("la etapa tiene que salir aunque no tenga datos")
	}
	if resumen.Etapas[0].Tasa != nil {
		t.Errorf("sin datos la tasa es nula, no %v", *resumen.Etapas[0].Tasa)
	}
	if resumen.Etapas[0].Entraron != 0 {
		t.Errorf("entraron = %d, esperaba 0", resumen.Etapas[0].Entraron)
	}
}
