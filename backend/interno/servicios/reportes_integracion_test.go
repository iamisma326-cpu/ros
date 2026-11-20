package servicios_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// El reporte contra la base: los numeros que calcula Go tienen que ser los
// mismos que devuelve una consulta SQL escrita a mano sobre los mismos datos.
//
// Esta es la prueba que evita el error clasico de un reporte: que la pantalla y
// la base digan cosas distintas y nadie sepa cual creer. Si las dos formas de
// contar se separan, este test falla.

func TestLosNumerosDelReporteCoincidenConLaBase(t *testing.T) {
	servicio, owner, limpiar := servicioDeVentasDePrueba(t)
	defer limpiar()
	ctx := context.Background()
	pool := poolDeProduccion(t)

	if _, err := servicio.Sembrar(ctx); err != nil {
		t.Fatalf("no pude sembrar el embudo: %v", err)
	}

	repoVentas := repositorios.NuevoRepoVentas(pool)
	reportes := servicios.NuevoServicioReportes(repoVentas, servicio, owner, "America/Lima")

	cerrar := func(id uuid.UUID, resultado, motivo string) {
		t.Helper()
		if _, err := servicio.Cerrar(ctx, id, resultado, motivo, "dueno"); err != nil {
			t.Fatalf("no pude cerrar el negocio: %v", err)
		}
	}
	abrir := func(titulo string, valor *int64, moneda string) uuid.UUID {
		t.Helper()
		negocio, err := servicio.Crear(ctx, servicios.EntradaNegocio{
			Titulo:        titulo,
			ValorCentavos: valor,
			Moneda:        moneda,
		})
		if err != nil {
			t.Fatalf("no pude crear el negocio: %v", err)
		}
		return negocio.UUID
	}
	centavos := func(v int64) *int64 { return &v }

	// dos ventas en soles, una sin valor, una en dolares, una perdida
	cerrar(abrir("camaras", centavos(250000), ""), "ganado", "")
	cerrar(abrir("pintura", centavos(100000), ""), "ganado", "")
	cerrar(abrir("sin precio", nil, ""), "ganado", "")
	cerrar(abrir("en dolares", centavos(50000), "USD"), "ganado", "")
	cerrar(abrir("perdida por precio", centavos(80000), ""), "perdido", "Precio")

	// una venta ganada hace 90 dias: queda fuera de la ventana de 30
	vieja := abrir("del trimestre pasado", centavos(900000), "")
	cerrar(vieja, "ganado", "")
	if _, err := pool.Exec(ctx, `update negocios set cerrado_en = now() - interval '90 days' where uuid = $1`, vieja); err != nil {
		t.Fatalf("no pude mover la fecha de cierre: %v", err)
	}

	resumen, err := reportes.Resumen(ctx, time.Time{}, time.Time{})
	if err != nil {
		t.Fatalf("no pude calcular el resumen: %v", err)
	}

	// ── la consulta escrita a mano ──
	var sqlNegocios int
	var sqlCentavos int64
	var sqlSinValor int
	if err := pool.QueryRow(ctx, `
		select count(*),
		       coalesce(sum(valor_centavos) filter (where moneda = 'PEN'), 0),
		       count(*) filter (where valor_centavos is null)
		from negocios
		where owner_id = $1 and estado = 'ganado'
		  and cerrado_en >= $2 and cerrado_en < $3`,
		owner, resumen.Periodo.Desde, resumen.Periodo.Hasta).
		Scan(&sqlNegocios, &sqlCentavos, &sqlSinValor); err != nil {
		t.Fatalf("no pude correr la consulta de control: %v", err)
	}

	if resumen.Ventas.Negocios != sqlNegocios {
		t.Errorf("negocios: el reporte dice %d y la base %d", resumen.Ventas.Negocios, sqlNegocios)
	}
	if resumen.Ventas.Centavos != sqlCentavos {
		t.Errorf("centavos: el reporte dice %d y la base %d", resumen.Ventas.Centavos, sqlCentavos)
	}
	if resumen.NegociosSinValor != sqlSinValor {
		t.Errorf("sin valor: el reporte dice %d y la base %d", resumen.NegociosSinValor, sqlSinValor)
	}
	if resumen.Ventas.Negocios != 4 {
		t.Errorf("esperaba 4 ventas en la ventana (la de hace 90 dias queda fuera), hay %d", resumen.Ventas.Negocios)
	}

	// dos monedas, dos lineas
	if len(resumen.Ventas.PorMoneda) != 2 {
		t.Fatalf("esperaba PEN y USD en dos lineas, hay %d", len(resumen.Ventas.PorMoneda))
	}

	// ── perdidas contra la base ──
	perdidas, err := reportes.Perdidas(ctx, time.Time{}, time.Time{})
	if err != nil {
		t.Fatalf("no pude calcular las perdidas: %v", err)
	}
	var sqlPerdidas int
	if err := pool.QueryRow(ctx, `
		select count(*) from negocios
		where owner_id = $1 and estado = 'perdido'
		  and cerrado_en >= $2 and cerrado_en < $3`,
		owner, perdidas.Periodo.Desde, perdidas.Periodo.Hasta).Scan(&sqlPerdidas); err != nil {
		t.Fatalf("no pude contar las perdidas: %v", err)
	}
	if perdidas.Total != sqlPerdidas {
		t.Errorf("perdidas: el reporte dice %d y la base %d", perdidas.Total, sqlPerdidas)
	}

	// ── embudo contra la base ──
	embudo, err := reportes.Embudo(ctx, 0, time.Time{}, time.Time{})
	if err != nil {
		t.Fatalf("no pude calcular el embudo: %v", err)
	}
	var sqlEntraron int
	if err := pool.QueryRow(ctx, `
		select count(distinct a.negocio_id)
		from negocio_actividades a
		join negocios n on n.id = a.negocio_id
		where n.owner_id = $1 and a.tipo = 'negocio_creado'
		  and a.cuando >= $2 and a.cuando < $3`,
		owner, embudo.Periodo.Desde, embudo.Periodo.Hasta).Scan(&sqlEntraron); err != nil {
		t.Fatalf("no pude contar las entradas: %v", err)
	}
	if len(embudo.Etapas) != 5 {
		t.Fatalf("el embudo trae %d etapas, esperaba 5", len(embudo.Etapas))
	}
	// la etapa de entrada es la primera por posicion
	entrada := embudo.Etapas[0]
	if entrada.Entraron != sqlEntraron {
		t.Errorf("entraron a la etapa de entrada: el reporte dice %d y la base %d", entrada.Entraron, sqlEntraron)
	}
	if entrada.Entraron != 6 {
		t.Errorf("los 6 negocios nacieron en la entrada, el reporte dice %d", entrada.Entraron)
	}

	// la ganada de hace 90 dias entro al embudo pero no es venta del periodo:
	// son dos preguntas distintas y el reporte no las mezcla
	if entrada.Entraron <= resumen.Ventas.Negocios {
		t.Errorf("entraron (%d) deberia ser mayor que las ventas del periodo (%d): el negocio viejo entro pero no vendio aqui",
			entrada.Entraron, resumen.Ventas.Negocios)
	}

	// ── el CSV tiene una linea por venta, y las cuentas cierran ──
	ventas, periodo, _, err := reportes.VentasDelPeriodo(ctx, time.Time{}, time.Time{})
	if err != nil {
		t.Fatalf("no pude leer las ventas del periodo: %v", err)
	}
	if len(ventas) != resumen.Ventas.Negocios {
		t.Errorf("el CSV trae %d filas y el resumen conto %d ventas", len(ventas), resumen.Ventas.Negocios)
	}
	csv := servicios.CSVDeVentas(ventas, reportes.Ubicacion())
	if lineas := contarLineas(csv); lineas != len(ventas)+1 {
		t.Errorf("el CSV tiene %d lineas y deberia tener %d (cabecera + ventas)", lineas, len(ventas)+1)
	}
	if periodo.Desde.IsZero() || !periodo.Desde.Before(periodo.Hasta) {
		t.Errorf("el periodo del CSV salio mal: %+v", periodo)
	}
}

func contarLineas(texto string) int {
	lineas := 0
	for _, r := range texto {
		if r == '\n' {
			lineas++
		}
	}
	return lineas
}
