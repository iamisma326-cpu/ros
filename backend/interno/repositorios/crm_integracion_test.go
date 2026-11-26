package repositorios_test

import (
	"context"
	"testing"

	"ros/backend/interno/repositorios"
)

// El CRM lista contactos con su empresa y sus etiquetas, y deja asignar una
// empresa a un contacto sin romper el resto.

func TestElCrmListaContactosYEmpresas(t *testing.T) {
	pool := abrirPool(t)
	repo := repositorios.NuevoRepoCRM(pool)
	ctx := context.Background()
	jid := "51900000999@s.whatsapp.net"
	limpiar := func() {
		_, _ = pool.Exec(context.Background(), `delete from contactos where jid = $1`, jid)
		_, _ = pool.Exec(context.Background(), `delete from businesses where contacto_jid = $1`, jid)
	}
	limpiar()
	t.Cleanup(limpiar)

	if _, err := pool.Exec(ctx, `
		insert into contacts (jid, num, nombre, alias)
		values ($1, '+51900000999', 'Cliente Del CRM', 'Cliente')
		on conflict (jid) do update set nombre = excluded.nombre`, jid); err != nil {
		t.Fatalf("no pude guardar el contacto: %v", err)
	}

	empresa, err := repo.CrearEmpresa(ctx, "dueno", "Empresa Del CRM "+jid, "20500000999", "Prueba", "", "", nil)
	if err != nil {
		t.Fatalf("no pude crear la empresa: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from empresas where id = $1`, empresa.ID)
	})

	if err := repo.AsignarEmpresa(ctx, jid, empresa.ID); err != nil {
		t.Fatalf("no pude asignar la empresa: %v", err)
	}

	listado, total, err := repo.ListarContactos(ctx, repositorios.FiltroContactos{Busqueda: "Cliente Del CRM"})
	if err != nil {
		t.Fatalf("no pude listar: %v", err)
	}
	if total < 1 || len(listado) < 1 {
		t.Fatalf("el contacto no aparece: total %d, filas %d", total, len(listado))
	}
	found := false
	for _, contacto := range listado {
		if contacto.JID != jid {
			continue
		}
		found = true
		if contacto.EmpresaNombre != empresa.Nombre {
			t.Fatalf("la empresa no se leyo: %q", contacto.EmpresaNombre)
		}
		if contacto.EmpresaID == nil || *contacto.EmpresaID != empresa.ID {
			t.Fatalf("el id de la empresa no se leyo: %+v", contacto.EmpresaID)
		}
	}
	if !found {
		t.Fatalf("el contacto no esta en la lista: %+v", listado)
	}

	// Filtrar por empresa devuelve solo los contactos de esa empresa.
	porEmpresa, _, err := repo.ListarContactos(ctx, repositorios.FiltroContactos{Empresa: empresa.ID})
	if err != nil {
		t.Fatalf("no pude filtrar por empresa: %v", err)
	}
	if len(porEmpresa) != 1 || porEmpresa[0].JID != jid {
		t.Fatalf("el filtro por empresa fallo: %+v", porEmpresa)
	}

	// Quitar la empresa deja al contacto sin ella.
	if err := repo.AsignarEmpresa(ctx, jid, ""); err != nil {
		t.Fatalf("no pude quitar la empresa: %v", err)
	}
	sinEmpresa, _, err := repo.ListarContactos(ctx, repositorios.FiltroContactos{Busqueda: "Cliente Del CRM"})
	if err != nil {
		t.Fatalf("no pude listar sin empresa: %v", err)
	}
	for _, contacto := range sinEmpresa {
		if contacto.JID == jid && contacto.EmpresaID != nil {
			t.Fatalf("la empresa no se quito: %+v", contacto.EmpresaID)
		}
	}

	// La empresa repetida no se crea dos veces.
	if _, err := repo.CrearEmpresa(ctx, "dueno", empresa.Nombre, "", "", "", "", nil); err == nil {
		t.Fatal("crear una empresa con el mismo nombre tiene que fallar")
	}
}
