package servicios_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// La prueba de punta a punta del embudo: sembrar, crear, mover, cerrar, y que
// la linea de tiempo cuente lo que paso. Corre contra Postgres de verdad
// (DATABASE_URL) y se salta sin base, como el resto de integraciones.

func limpiarVentas(t *testing.T, pool *pgxpool.Pool, owner string) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `delete from negocios where owner_id = $1`, owner); err != nil {
		t.Logf("no pude limpiar los negocios: %v", err)
	}
	if _, err := pool.Exec(ctx, `delete from embudos where owner_id = $1`, owner); err != nil {
		t.Logf("no pude limpiar los embudos: %v", err)
	}
}

var (
	migracionesUnaVez sync.Once
	errorMigraciones  error
)

// El esquema se asegura desde el test: Aplicar es idempotente y deja el archivo
// de migraciones como unica verdad, sin depender de que alguien las corra antes.
func asegurarEsquema(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	migracionesUnaVez.Do(func() {
		errorMigraciones = repositorios.Aplicar(context.Background(), pool)
	})
	if errorMigraciones != nil {
		t.Fatalf("no pude aplicar las migraciones: %v", errorMigraciones)
	}
}

// poolDeProduccion abre la base con AbrirPool, no con pgxpool.New: AbrirPool usa
// el protocolo simple de Postgres y ahi un map sin cast a ::jsonb falla. Probar
// con otro modo dejaria ese fallo invisible hasta produccion, que es justo lo
// que paso una vez.
func poolDeProduccion(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("sin DATABASE_URL: se salta la integracion")
	}
	pool, err := repositorios.AbrirPool(context.Background(), url)
	if err != nil {
		t.Skipf("no pude abrir la base: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func servicioDeVentasDePrueba(t *testing.T) (*servicios.ServicioVentas, string, func()) {
	t.Helper()
	pool := poolDeProduccion(t)
	asegurarEsquema(t, pool)
	owner := "prueba-ventas-" + uuid.NewString()
	servicio := servicios.NuevoServicioVentas(repositorios.NuevoRepoVentas(pool), owner)
	return servicio, owner, func() { limpiarVentas(t, pool, owner) }
}

func etapaLlamada(t *testing.T, columnas []servicios.Columna, nombre string) int64 {
	t.Helper()
	for _, columna := range columnas {
		if columna.Etapa.Nombre == nombre {
			return columna.Etapa.ID
		}
	}
	t.Fatalf("no hay etapa llamada %q en el tablero", nombre)
	return 0
}

func TestEmbudoSembradoTieneEntradaYCierres(t *testing.T) {
	servicio, _, limpiar := servicioDeVentasDePrueba(t)
	defer limpiar()
	ctx := context.Background()

	creado, err := servicio.Sembrar(ctx)
	if err != nil {
		t.Fatalf("sembrar: %v", err)
	}
	if !creado {
		t.Fatal("el primer sembrado tenia que crear el embudo")
	}

	// idempotente: arrancar dos veces no duplica el embudo.
	otraVez, err := servicio.Sembrar(ctx)
	if err != nil {
		t.Fatalf("segundo sembrado: %v", err)
	}
	if otraVez {
		t.Fatal("el segundo sembrado no tenia que crear nada")
	}

	tablero, err := servicio.Tablero(ctx, 0)
	if err != nil {
		t.Fatalf("tablero: %v", err)
	}
	if len(tablero.Columnas) != 5 {
		t.Fatalf("el embudo inicial tiene %d etapas, esperaba 5", len(tablero.Columnas))
	}
	if tablero.Columnas[0].Etapa.Nombre != "Nuevo" {
		t.Fatalf("la etapa de entrada es %q, esperaba Nuevo", tablero.Columnas[0].Etapa.Nombre)
	}

	entrada, ok := tablero.Embudo.EtapaDeEntrada()
	if !ok || entrada.Nombre != "Nuevo" {
		t.Fatalf("EtapaDeEntrada devolvio %q", entrada.Nombre)
	}
	if _, ok := tablero.Embudo.EtapaDeCierre("ganado"); !ok {
		t.Fatal("el embudo no tiene etapa de ganado")
	}
	if _, ok := tablero.Embudo.EtapaDeCierre("perdido"); !ok {
		t.Fatal("el embudo no tiene etapa de perdido")
	}
	if tablero.Embudo.Moneda != "PEN" {
		t.Fatalf("la moneda del embudo es %q, esperaba PEN", tablero.Embudo.Moneda)
	}
}

func TestNegocioNaceArribaYDejaRastro(t *testing.T) {
	servicio, _, limpiar := servicioDeVentasDePrueba(t)
	defer limpiar()
	ctx := context.Background()
	if _, err := servicio.Sembrar(ctx); err != nil {
		t.Fatalf("sembrar: %v", err)
	}

	primero, err := servicio.Crear(ctx, servicios.EntradaNegocio{Titulo: "Primero"})
	if err != nil {
		t.Fatalf("crear el primero: %v", err)
	}
	segundo, err := servicio.Crear(ctx, servicios.EntradaNegocio{Titulo: "Segundo"})
	if err != nil {
		t.Fatalf("crear el segundo: %v", err)
	}
	if !(segundo.Posicion < primero.Posicion) {
		t.Fatalf("el recien llegado tiene que quedar arriba: %v no es menor que %v",
			segundo.Posicion, primero.Posicion)
	}
	if primero.Estado != "abierto" {
		t.Fatalf("un negocio nuevo nace abierto, nacio %q", primero.Estado)
	}

	ficha, err := servicio.Ficha(ctx, primero.UUID)
	if err != nil {
		t.Fatalf("ficha: %v", err)
	}
	if len(ficha.Actividades) != 1 || ficha.Actividades[0].Tipo != "negocio_creado" {
		t.Fatalf("la linea de tiempo tiene que arrancar con negocio_creado, tiene %d lineas", len(ficha.Actividades))
	}
	if ficha.Etapa.Nombre != "Nuevo" {
		t.Fatalf("nacio en %q, esperaba Nuevo", ficha.Etapa.Nombre)
	}
}

func TestMoverYCerrar(t *testing.T) {
	servicio, _, limpiar := servicioDeVentasDePrueba(t)
	defer limpiar()
	ctx := context.Background()
	if _, err := servicio.Sembrar(ctx); err != nil {
		t.Fatalf("sembrar: %v", err)
	}

	negocio, err := servicio.Crear(ctx, servicios.EntradaNegocio{Titulo: "Clinica"})
	if err != nil {
		t.Fatalf("crear: %v", err)
	}
	tablero, err := servicio.Tablero(ctx, 0)
	if err != nil {
		t.Fatalf("tablero: %v", err)
	}
	propuesta := etapaLlamada(t, tablero.Columnas, "Propuesta")

	movido, err := servicio.Mover(ctx, negocio.UUID, propuesta, "", "dueno")
	if err != nil {
		t.Fatalf("mover: %v", err)
	}
	if movido.EtapaID != propuesta {
		t.Fatalf("quedo en la etapa %d, esperaba %d", movido.EtapaID, propuesta)
	}

	// soltar la tarjeta en la misma columna no ensucia la timeline
	if _, err := servicio.Mover(ctx, negocio.UUID, propuesta, "", "dueno"); err != nil {
		t.Fatalf("mover a la misma etapa: %v", err)
	}

	ficha, err := servicio.Ficha(ctx, negocio.UUID)
	if err != nil {
		t.Fatalf("ficha: %v", err)
	}
	// negocio_creado + 1 etapa_cambiada; el mover a la misma etapa no suma
	if len(ficha.Actividades) != 2 {
		t.Fatalf("la timeline tiene %d lineas, esperaba 2", len(ficha.Actividades))
	}
	if ficha.Actividades[0].Tipo != "etapa_cambiada" {
		t.Fatalf("la ultima linea es %q, esperaba etapa_cambiada", ficha.Actividades[0].Tipo)
	}
	if _, ok := ficha.Actividades[0].Payload["de_etapa_id"]; !ok {
		t.Fatal("la actividad etapa_cambiada tiene que decir de donde salio")
	}

	ganado, err := servicio.Cerrar(ctx, negocio.UUID, "ganado", "", "dueno")
	if err != nil {
		t.Fatalf("cerrar ganado: %v", err)
	}
	if ganado.Estado != "ganado" || ganado.CerradoEn == nil {
		t.Fatalf("cerrar ganado dejo estado %q y cerradoEn %v", ganado.Estado, ganado.CerradoEn)
	}

	if _, err := servicio.Cerrar(ctx, negocio.UUID, "ganado", "", "dueno"); !errors.Is(err, servicios.ErrNegocioYaCerrado) {
		t.Fatalf("cerrar dos veces tenia que dar ErrNegocioYaCerrado, dio %v", err)
	}
}

func TestPerderExigeMotivo(t *testing.T) {
	servicio, _, limpiar := servicioDeVentasDePrueba(t)
	defer limpiar()
	ctx := context.Background()
	if _, err := servicio.Sembrar(ctx); err != nil {
		t.Fatalf("sembrar: %v", err)
	}
	negocio, err := servicio.Crear(ctx, servicios.EntradaNegocio{Titulo: "Ferreteria"})
	if err != nil {
		t.Fatalf("crear: %v", err)
	}

	if _, err := servicio.Cerrar(ctx, negocio.UUID, "perdido", "", "dueno"); !errors.Is(err, servicios.ErrMotivoObligatorio) {
		t.Fatalf("perder sin motivo tenia que fallar, dio %v", err)
	}

	perdido, err := servicio.Cerrar(ctx, negocio.UUID, "perdido", "  se fue con la competencia  ", "dueno")
	if err != nil {
		t.Fatalf("cerrar perdido: %v", err)
	}
	if perdido.Estado != "perdido" {
		t.Fatalf("el estado quedo en %q", perdido.Estado)
	}
	if perdido.MotivoPerdida != "se fue con la competencia" {
		t.Fatalf("el motivo quedo en %q: hay que recortar los espacios", perdido.MotivoPerdida)
	}
}

func TestMoverANoMueveEnOtroEmbudo(t *testing.T) {
	servicio, _, limpiar := servicioDeVentasDePrueba(t)
	defer limpiar()
	ctx := context.Background()
	if _, err := servicio.Sembrar(ctx); err != nil {
		t.Fatalf("sembrar: %v", err)
	}
	negocio, err := servicio.Crear(ctx, servicios.EntradaNegocio{Titulo: "Del primero"})
	if err != nil {
		t.Fatalf("crear: %v", err)
	}

	otro, err := servicio.CrearEmbudo(ctx, "Mayoristas", "PEN")
	if err != nil {
		t.Fatalf("crear el segundo embudo: %v", err)
	}
	etapaAjena, err := servicio.CrearEtapa(ctx, otro.ID, "Contactado", "normal")
	if err != nil {
		t.Fatalf("crear etapa ajena: %v", err)
	}

	if _, err := servicio.Mover(ctx, negocio.UUID, etapaAjena.ID, "", "dueno"); !errors.Is(err, servicios.ErrEtapaDeOtroEmbudo) {
		t.Fatalf("mover a una etapa de otro embudo tenia que fallar, dio %v", err)
	}
}

func TestElValorNuloNoEsCero(t *testing.T) {
	servicio, _, limpiar := servicioDeVentasDePrueba(t)
	defer limpiar()
	ctx := context.Background()
	if _, err := servicio.Sembrar(ctx); err != nil {
		t.Fatalf("sembrar: %v", err)
	}

	sinValor, err := servicio.Crear(ctx, servicios.EntradaNegocio{Titulo: "Sin precio"})
	if err != nil {
		t.Fatalf("crear: %v", err)
	}
	if sinValor.ValorCentavos != nil {
		t.Fatalf("un negocio sin valor tiene que quedar en null, quedo en %d", *sinValor.ValorCentavos)
	}
	if sinValor.Moneda != "PEN" {
		t.Fatalf("la moneda por defecto es %q, esperaba PEN", sinValor.Moneda)
	}

	cero := int64(0)
	conCero, err := servicio.Crear(ctx, servicios.EntradaNegocio{Titulo: "Cero", ValorCentavos: &cero})
	if err != nil {
		t.Fatalf("crear con valor cero: %v", err)
	}
	if conCero.ValorCentavos == nil || *conCero.ValorCentavos != 0 {
		t.Fatal("un valor de cero tiene que guardarse como cero, no como null")
	}

	tablero, err := servicio.Tablero(ctx, 0)
	if err != nil {
		t.Fatalf("tablero: %v", err)
	}
	primera := tablero.Columnas[0]
	if primera.SinValor != 1 {
		t.Fatalf("sinValor = %d, esperaba 1", primera.SinValor)
	}
	if primera.Totales["PEN"] != 0 {
		t.Fatalf("los totales de PEN suman %d, esperaba 0", primera.Totales["PEN"])
	}
}

// Abrir un negocio desde una conversacion: quien llama no sabe de embudos ni
// de etapas, y el negocio tiene que salir en la primera etapa, abierto y con el
// contacto pegado.
func TestNegocioDesdeConversacionEntraEnLaPrimeraEtapa(t *testing.T) {
	servicio, owner, limpiar := servicioDeVentasDePrueba(t)
	defer limpiar()
	ctx := context.Background()

	if _, err := servicio.Sembrar(ctx); err != nil {
		t.Fatalf("sembrar: %v", err)
	}
	contacto := "51999998877@s.whatsapp.net"

	negocio, err := servicio.CrearDesdeConversacion(ctx, contacto, "Venta desde el chat", nil)
	if err != nil {
		t.Fatalf("no pude abrir el negocio: %v", err)
	}
	if negocio.ContactoJID != contacto {
		t.Errorf("el negocio quedo con otro contacto: %q", negocio.ContactoJID)
	}
	if negocio.Titulo != "Venta desde el chat" {
		t.Errorf("el titulo quedo %q", negocio.Titulo)
	}
	if negocio.Estado != "abierto" {
		t.Errorf("el negocio quedo %q, deberia estar abierto", negocio.Estado)
	}
	if negocio.Origen != "bandeja" {
		t.Errorf("el origen quedo %q", negocio.Origen)
	}

	tablero, err := servicio.Tablero(ctx, 0)
	if err != nil {
		t.Fatalf("tablero: %v", err)
	}
	primera := tablero.Columnas[0]
	if primera.Etapa.Nombre == "" {
		t.Fatal("el embudo no tiene columnas")
	}
	if negocio.EtapaID != primera.Etapa.ID {
		t.Errorf("el negocio entro en la etapa %d y la primera es %d", negocio.EtapaID, primera.Etapa.ID)
	}
	if len(primera.Negocios) != 1 {
		t.Errorf("la primera etapa tiene %d negocios, deberia tener 1", len(primera.Negocios))
	}

	// Sin titulo, el negocio se llama como el contacto: siempre hay algo que
	// leer en el tablero.
	sinTitulo, err := servicio.CrearDesdeConversacion(ctx, contacto, "  ", nil)
	if err != nil {
		t.Fatalf("no pude abrir el negocio sin titulo: %v", err)
	}
	if sinTitulo.Titulo == "" {
		t.Error("el negocio sin titulo quedo sin nombre")
	}
	_ = owner
}
