package servicios

import (
	"context"
	"os"
	"testing"

	"ros/backend/interno/repositorios"
)

// La importación de CSV contra la base de verdad: esto es lo que decide si un
// contacto se importa o no, y qué pasa con los que ya existen.
//
// La prueba necesita la base: si no está, se salta sin fallar.

func TestImportacionCSVEnBase(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("sin DATABASE_URL no hay base contra la que probar")
	}
	pool, err := repositorios.AbrirPool(context.Background(), url)
	if err != nil {
		t.Skipf("no pude abrir la base: %v", err)
	}
	defer pool.Close()

	ctx := context.Background()
	repo := repositorios.NuevoRepoContactos(pool)
	importador := &ImportadorCSV{Repo: repo}

	// Un contacto que ya existe, con teléfono conocido.
	existente := "+5190000000"
	nombreExistente := "Contacto Que Ya Existe"
	if _, err := repo.Asegurar(ctx, existente+"@s.whatsapp.net"); err != nil {
		t.Fatalf("no pude asegurar el contacto: %v", err)
	}
	if _, err := repo.Actualizar(ctx, existente+"@s.whatsapp.net", repositorios.CambioContacto{
		Nombre: &nombreExistente,
		Numero: &existente,
	}); err != nil {
		t.Fatalf("no pude nombrar el contacto: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, `delete from contacts where num = $1`, existente)
	}()

	csv := "nombre,telefono\n" +
		"Nuevo Uno,+5190000001\n" +
		"Repetido,+5190000000\n" +
		"Sin Telefono,\n" +
		"Nuevo Dos,+51 900 000 002\n"

	vista, err := importador.Vista(ctx, []byte(csv))
	if err != nil {
		t.Fatalf("no pude hacer la vista previa: %v", err)
	}
	if vista.Nuevas != 2 {
		t.Fatalf("hay que ver 2 nuevos: %d (%+v)", vista.Nuevas, vista.Filas)
	}
	if vista.Repetidas != 1 {
		t.Fatalf("hay que ver 1 repetido: %d (%+v)", vista.Repetidas, vista.Filas)
	}
	if vista.ConError != 1 {
		t.Fatalf("hay que ver 1 fila con problema: %d (%+v)", vista.ConError, vista.Filas)
	}

	resultado, err := importador.Importar(ctx, []byte(csv))
	if err != nil {
		t.Fatalf("no pude importar: %v", err)
	}
	if resultado.Total != 2 {
		t.Fatalf("hay que importar 2 contactos: %d (%+v)", resultado.Total, resultado.Importados)
	}
	if len(resultado.Saltados) != 2 {
		t.Fatalf("hay que saltar 2 filas: %+v", resultado.Saltados)
	}

	// Los importados tienen que existir y con el teléfono normalizado.
	for _, telefono := range []string{"+5190000001", "+51900000002"} {
		contacto, hay, err := repo.PorTelefono(ctx, telefono)
		if err != nil || !hay {
			t.Fatalf("no se importó %s: %v", telefono, err)
		}
		if contacto.Nombre == "" {
			t.Fatalf("el contacto %s quedó sin nombre", telefono)
		}
		_, _ = pool.Exec(ctx, `delete from contacts where jid = $1`, contacto.JID)
	}
}
