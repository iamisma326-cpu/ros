package herramientas

import (
	"strings"
	"testing"
	"time"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// El alcance del agente es una frontera de seguridad: si esta mal, Rous mueve
// negocios del dueño sin permiso. Por eso el default es NO y se prueba.
func TestEtapaHabilitadaSoloConTrueExplicito(t *testing.T) {
	sinAjustes := repositorios.Embudo{}
	if etapaHabilitadaParaElAgente(sinAjustes, 2) {
		t.Fatal("sin lista de etapas el agente no puede mover nada")
	}

	vacia := repositorios.Embudo{Ajustes: map[string]any{"agente_etapas": []any{}}}
	if etapaHabilitadaParaElAgente(vacia, 2) {
		t.Fatal("una lista vacia no habilita ninguna etapa")
	}

	// el jsonb vuelve del driver como []any de float64, no de int
	conLista := repositorios.Embudo{Ajustes: map[string]any{"agente_etapas": []any{float64(2), float64(3)}}}
	if !etapaHabilitadaParaElAgente(conLista, 2) {
		t.Fatal("la etapa 2 esta en la lista y no se habilito")
	}
	if etapaHabilitadaParaElAgente(conLista, 1) {
		t.Fatal("la etapa 1 no esta en la lista y se habilito")
	}

	rota := repositorios.Embudo{Ajustes: map[string]any{"agente_etapas": "2,3"}}
	if etapaHabilitadaParaElAgente(rota, 2) {
		t.Fatal("un ajuste con forma invalida no puede habilitar nada")
	}
}

func TestFormatoDeDineroEnSoles(t *testing.T) {
	casos := map[int64]string{
		0:         "S/ 0.00",
		250000:    "S/ 2,500.00",
		123456789: "S/ 1,234,567.89",
	}
	for centavos, esperado := range casos {
		if obtenido := formatoDinero(centavos, "PEN"); obtenido != esperado {
			t.Errorf("formatoDinero(%d) = %q, esperaba %q", centavos, obtenido, esperado)
		}
	}
	if obtenido := formatoDinero(-150000, "PEN"); obtenido != "-S/ 1,500.00" {
		t.Errorf("un valor negativo se formatea mal: %q", obtenido)
	}
}

// El agente pide fechas como las escribe un humano: 2026-09-30 quiere decir el
// dia 30 ENTERO. Si el final no se empujara al dia siguiente, el ultimo dia del
// mes quedaria fuera y el reporte mentiria justo el dia que se cierra el mes.
func TestLasFechasDelPedidoIncluyenElUltimoDia(t *testing.T) {
	loc := time.UTC

	desde, hasta, err := fechasDelPedido("2026-09-01", "2026-09-30", loc)
	if err != nil {
		t.Fatalf("no pude leer las fechas: %v", err)
	}
	if !desde.Equal(time.Date(2026, time.September, 1, 0, 0, 0, 0, loc)) {
		t.Errorf("desde = %v", desde)
	}
	if !hasta.Equal(time.Date(2026, time.October, 1, 0, 0, 0, 0, loc)) {
		t.Errorf("hasta = %v, esperaba el 1 de octubre (30 de septiembre incluido)", hasta)
	}

	if _, _, err := fechasDelPedido("2026-09-01", "2026-09-01", loc); err != nil {
		t.Errorf("un solo dia tiene que valer: %v", err)
	}
	if _, _, err := fechasDelPedido("2026-09-30", "2026-09-01", loc); err == nil {
		t.Error("un periodo al reves tiene que fallar")
	}
	if _, _, err := fechasDelPedido("ayer", "", loc); err == nil {
		t.Error("una fecha que no es fecha tiene que fallar")
	}

	// sin fechas: los ultimos 30 dias
	inicio, fin, err := fechasDelPedido("", "", loc)
	if err != nil {
		t.Fatalf("no pude armar el periodo por defecto: %v", err)
	}
	if dias := fin.Sub(inicio).Hours() / 24; dias != 30 {
		t.Errorf("el periodo por defecto dura %v dias, esperaba 30", dias)
	}
}

func TestElReporteSinVentasLoDiceYNoInventaCeros(t *testing.T) {
	periodo := servicios.Periodo{
		Desde: time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC),
		Hasta: time.Date(2026, time.October, 1, 0, 0, 0, 0, time.UTC),
	}
	texto := textoDelReporte(
		servicios.Resumen{Periodo: periodo, Ventas: servicios.VentasDelPeriodo{Moneda: "PEN"}},
		servicios.Perdidas{Periodo: periodo},
	)
	if !strings.Contains(texto, "No se cerro ninguna venta") {
		t.Errorf("sin ventas tiene que decirlo, no mostrar un cero:\n%s", texto)
	}
	if strings.Contains(texto, "Ticket promedio") {
		t.Errorf("sin ventas no hay ticket promedio que mostrar:\n%s", texto)
	}
	if strings.Contains(texto, "Se perdieron") {
		t.Errorf("sin perdidas no hay nada que contar de perdidas:\n%s", texto)
	}
}

func TestElReporteDeclaraLoQueQuedaFuera(t *testing.T) {
	periodo := servicios.Periodo{
		Desde: time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC),
		Hasta: time.Date(2026, time.October, 1, 0, 0, 0, 0, time.UTC),
	}
	ticket := int64(250000)
	texto := textoDelReporte(servicios.Resumen{
		Periodo: periodo,
		Ventas: servicios.VentasDelPeriodo{
			Negocios: 2,
			Centavos: 500000,
			Moneda:   "PEN",
			PorMoneda: []servicios.MonedaTotal{
				{Moneda: "PEN", Centavos: 500000, Negocios: 1},
				{Moneda: "USD", Centavos: 90000, Negocios: 1},
			},
		},
		NegociosSinValor: 3,
		Excluidos:        servicios.Excluidos{SinFechaDeCierre: 1, OtraMoneda: 1},
		TicketPromedio:   &ticket,
		Truncado:         true,
	}, servicios.Perdidas{Periodo: periodo, Total: 2, SinMotivo: 1,
		PorMotivo: []servicios.ConteoDePerdida{{Clave: "precio", Negocios: 1}}})

	for _, esperado := range []string{
		"S/ 5,000.00", "S/ 2,500.00", "$ 900.00", "sin precio puesto",
		"sin fecha de cierre", "otra moneda", "un piso, no el total", "precio",
	} {
		if !strings.Contains(texto, esperado) {
			t.Errorf("al reporte le falta %q:\n%s", esperado, texto)
		}
	}
	// las dos monedas no se suman en ningun sitio
	if strings.Contains(texto, "S/ 5,900") || strings.Contains(texto, "$ 5,900") {
		t.Errorf("el reporte mezcló monedas:\n%s", texto)
	}
}

// La previa que lee el agente tiene que decir las tres cosas que el dueno
// pregunta: a cuantos les llega, cuantos quedan fuera y por que. Y tiene que
// decir que no se envio nada, porque un agente que contesta "listo, enviado" a
// una previa es peor que no tener la herramienta.
func TestElTextoDeLaPreviaDiceCuantosYPorQue(t *testing.T) {
	previa := servicios.Previa{
		Entran:    12,
		Excluidos: 3,
		PorMotivo: map[string]int{"optout": 2, "sin_telefono": 1},
		Muestra: []servicios.MuestraDeExcluido{
			{Nombre: "Marta Ruiz", JID: "51911000003@s.whatsapp.net", Motivo: "optout"},
		},
		Minutos: 2,
	}
	texto := textoDeLaPrevia(previa, 6)

	for _, esperado := range []string{"12", "3", "pidieron no recibir mensajes",
		"no tienen teléfono", "Marta Ruiz", "no se envió nada"} {
		if !strings.Contains(texto, esperado) {
			t.Errorf("la previa no menciona %q:\n%s", esperado, texto)
		}
	}
	// el orden de los motivos es fijo: dos previas iguales dan el mismo texto
	if strings.Index(texto, "pidieron") > strings.Index(texto, "no tienen teléfono") {
		t.Error("los motivos tienen que salir siempre en el mismo orden")
	}
}
