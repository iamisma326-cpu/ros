// la memoria contra la base real: el upsert, el archivar y la busqueda.
package repositorios_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"crm-wa/backend/interno/modelos"
	"crm-wa/backend/interno/repositorios"
)

// cada prueba usa su propio slug para no pisar notas reales.
// duenoDePrueba vive en agente_integracion_test.go (mismo paquete).
func slugPrueba(prefijo string) string {
	return prefijo + "-" + time.Now().Format("150405")
}

func TestGuardarMemoriaEsUpsert(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	slug := slugPrueba("test-upsert")
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from memoria where slug = $1`, slug)
	})

	id1, err := repo.GuardarMemoria(ctx, modelos.Memoria{
		OwnerID: duenoDePrueba,
		Area:    "preferencias", Slug: slug, Texto: "primera version",
	})
	if err != nil {
		t.Fatalf("no pude guardar: %v", err)
	}

	id2, err := repo.GuardarMemoria(ctx, modelos.Memoria{
		OwnerID: duenoDePrueba,
		Area:    "preferencias", Slug: slug, Texto: "segunda version",
	})
	if err != nil {
		t.Fatalf("no pude actualizar: %v", err)
	}

	// mismo (area, slug) = misma fila, no una nueva
	if id1 != id2 {
		t.Errorf("creo una fila nueva: %d != %d", id1, id2)
	}

	nota, err := repo.MemoriaNota(ctx, duenoDePrueba, "preferencias", slug)
	if err != nil {
		t.Fatalf("no pude leer: %v", err)
	}
	if nota.Texto != "segunda version" {
		t.Errorf("texto=%q", nota.Texto)
	}

	// y no hay duplicados activos
	var n int
	if err := pool.QueryRow(ctx,
		`select count(*) from memoria where slug = $1 and archivada_en is null`, slug).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("%d filas activas, queria 1", n)
	}
}

func TestArchivarMemoria(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	slug := slugPrueba("test-archivar")
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from memoria where slug = $1`, slug)
	})

	if _, err := repo.GuardarMemoria(ctx, modelos.Memoria{
		OwnerID: duenoDePrueba,
		Area:    "rutinas", Slug: slug, Texto: "va al gimnasio los lunes",
	}); err != nil {
		t.Fatalf("no pude guardar: %v", err)
	}

	if err := repo.ArchivarMemoria(ctx, duenoDePrueba, "rutinas", slug, "lo dejo", duenoDePrueba); err != nil {
		t.Fatalf("no pude archivar: %v", err)
	}

	// archivada = ya no se lee
	if _, err := repo.MemoriaNota(ctx, duenoDePrueba, "rutinas", slug); !errors.Is(err, repositorios.ErrMemoriaNoExiste) {
		t.Errorf("una nota archivada no deberia leerse: %v", err)
	}

	// pero la fila sigue: no se borro
	var motivo string
	if err := pool.QueryRow(ctx,
		`select motivo_archivo from memoria where slug = $1`, slug).Scan(&motivo); err != nil {
		t.Fatal(err)
	}
	if motivo != "lo dejo" {
		t.Errorf("motivo=%q", motivo)
	}
}

func TestArchivarLoQueNoExiste(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)

	err := repo.ArchivarMemoria(context.Background(), duenoDePrueba, "rutinas", "no-existe-"+time.Now().Format("150405"), "x", "agente")
	if !errors.Is(err, repositorios.ErrMemoriaNoExiste) {
		t.Errorf("err=%v, queria ErrMemoriaNoExiste", err)
	}
}

// archivar y volver a aprender el mismo slug debe crear una nota nueva: la
// archivada no bloquea, el indice parcial solo mira las activas.
func TestReaprenderTrasArchivar(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	slug := slugPrueba("test-reaprender")
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from memoria where slug = $1`, slug)
	})

	if _, err := repo.GuardarMemoria(ctx, modelos.Memoria{
		OwnerID: duenoDePrueba,
		Area:    "lecciones", Slug: slug, Texto: "v1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.ArchivarMemoria(ctx, duenoDePrueba, "lecciones", slug, "me equivoque", duenoDePrueba); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.GuardarMemoria(ctx, modelos.Memoria{
		OwnerID: duenoDePrueba,
		Area:    "lecciones", Slug: slug, Texto: "v2 corregida",
	}); err != nil {
		t.Fatalf("reaprender deberia funcionar: %v", err)
	}

	nota, err := repo.MemoriaNota(ctx, duenoDePrueba, "lecciones", slug)
	if err != nil {
		t.Fatalf("no pude leer: %v", err)
	}
	if nota.Texto != "v2 corregida" {
		t.Errorf("texto=%q", nota.Texto)
	}

	// y quedan dos filas: la archivada y la nueva
	var total int
	if err := pool.QueryRow(ctx,
		`select count(*) from memoria where slug = $1`, slug).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 2 {
		t.Errorf("%d filas, queria 2 (archivada + nueva)", total)
	}
}

func TestBuscarMemoriaPorTextoYArea(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoAgente(pool)
	ctx := context.Background()

	sufijo := time.Now().Format("150405")
	slugA := "test-busca-a-" + sufijo
	slugB := "test-busca-b-" + sufijo
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(),
			`delete from memoria where slug = any($1)`, []string{slugA, slugB})
	})

	if _, err := repo.GuardarMemoria(ctx, modelos.Memoria{
		OwnerID: duenoDePrueba,
		Area:    "preferencias", Slug: slugA, Texto: "zumo de naranja natural",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GuardarMemoria(ctx, modelos.Memoria{
		OwnerID: duenoDePrueba,
		Area:    "personas", Slug: slugB, Texto: "zumo de naranja para ana",
	}); err != nil {
		t.Fatal(err)
	}

	// por texto: las dos
	if n, err := repo.BuscarMemoria(ctx, duenoDePrueba, "zumo de naranja", "", 50); err != nil {
		t.Fatal(err)
	} else if hayAlguna(n, slugA) == false || hayAlguna(n, slugB) == false {
		t.Error("la busqueda por texto no encontro las dos")
	}

	// por texto + area: solo una
	if n, err := repo.BuscarMemoria(ctx, duenoDePrueba, "zumo de naranja", "personas", 50); err != nil {
		t.Fatal(err)
	} else {
		if hayAlguna(n, slugA) {
			t.Error("el filtro de area no excluyo la otra")
		}
		if !hayAlguna(n, slugB) {
			t.Error("el filtro de area excluyo la que si era")
		}
	}
}

func hayAlguna(notas []modelos.Memoria, slug string) bool {
	for _, n := range notas {
		if n.Slug == slug {
			return true
		}
	}
	return false
}
