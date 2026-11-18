// varios hilos web por dueño: nombre, orden y "sin leer".
//
// estos tests necesitan base (DATABASE_URL). sin ella se saltan, como el
// resto de la integración: la lógica de titulos y recortes se prueba sin base
// en hilos_web_test.go.
package repositorios_test

import (
	"context"
	"testing"
	"time"

	"ros/backend/interno/repositorios"
)

func TestConversacionesWebDelDueno(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()
	repo := repositorios.NuevoRepoAgente(pool)

	dueno := "dueno-hilos-" + time.Now().Format("150405.000000")
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where owner_id = $1`, dueno)
	})

	primera, err := repo.CrearHiloWeb(ctx, dueno, "")
	if err != nil {
		t.Fatal(err)
	}
	// sin titulo no hay nombre que enseñar: la lista diria "Conversacion nueva"
	if primera.Titulo != "" {
		t.Fatalf("un hilo nuevo no deberia tener titulo, tiene %q", primera.Titulo)
	}

	// el primer mensaje del dueño bautiza la conversacion
	if _, err := repo.AgregarMensajeAlHilo(ctx, primera.ID, "", "user",
		"Pásame el resumen del trimestre en una hoja", nil); err != nil {
		t.Fatal(err)
	}
	if err := repo.TitularSiFalta(ctx, primera.ID, "Pásame el resumen del trimestre en una hoja"); err != nil {
		t.Fatal(err)
	}

	segunda, err := repo.CrearHiloWeb(ctx, dueno, "Otra cosa")
	if err != nil {
		t.Fatal(err)
	}

	lista, err := repo.HilosWeb(ctx, dueno, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(lista) != 2 {
		t.Fatalf("esperaba 2 conversaciones, hay %d", len(lista))
	}
	// la mas reciente primero: la segunda se acaba de crear
	if lista[0].UUID != segunda.UUID {
		t.Fatalf("la lista tiene que empezar por la mas reciente")
	}

	// renombrar a mano manda sobre el titulo automatico
	if ok, err := repo.RenombrarHilo(ctx, dueno, primera.UUID.String(), "Trimestre Q4"); err != nil || !ok {
		t.Fatalf("no pude renombrar: ok=%v err=%v", ok, err)
	}
	if err := repo.TitularSiFalta(ctx, primera.ID, "otra cosa"); err != nil {
		t.Fatal(err)
	}
	deNuevo, ok, err := repo.HiloWebPorUUID(ctx, dueno, primera.UUID.String())
	if err != nil || !ok {
		t.Fatalf("no encontre el hilo: ok=%v err=%v", ok, err)
	}
	if deNuevo.Titulo != "Trimestre Q4" {
		t.Fatalf("el titulo manual se perdio: %q", deNuevo.Titulo)
	}

	// un hilo de otro dueño no se puede tocar por uuid
	if _, ok, _ := repo.HiloWebPorUUID(ctx, dueno+"-otro", primera.UUID.String()); ok {
		t.Fatalf("el uuid de un hilo no puede abrirse desde otro dueño")
	}

	// borrar se lleva los mensajes por cascada
	if ok, err := repo.BorrarHilo(ctx, dueno, segunda.UUID.String()); err != nil || !ok {
		t.Fatalf("no pude borrar: ok=%v err=%v", ok, err)
	}
	restantes, err := repo.HilosWeb(ctx, dueno, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(restantes) != 1 || restantes[0].UUID != primera.UUID {
		t.Fatalf("tras borrar queda la que no era: %d", len(restantes))
	}
}

func TestSinLeerSoloCuentaLoQueLlegoDespuesDeLeer(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()
	repo := repositorios.NuevoRepoAgente(pool)

	dueno := "dueno-leido-" + time.Now().Format("150405.000000")
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where owner_id = $1`, dueno)
	})

	hilo, err := repo.CrearHiloWeb(ctx, dueno, "Prueba de sin leer")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.AgregarMensajeAlHilo(ctx, hilo.ID, "", "user", "hola", nil); err != nil {
		t.Fatal(err)
	}
	// lo que escribe el dueño no cuenta: ya lo sabe
	if _, err := repo.AgregarMensajeAlHilo(ctx, hilo.ID, "", "assistant", "buenas", nil); err != nil {
		t.Fatal(err)
	}

	lista, err := repo.HilosWeb(ctx, dueno, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(lista) != 1 || lista[0].SinLeer != 1 {
		t.Fatalf("esperaba 1 sin leer, hay %d", lista[0].SinLeer)
	}

	// al abrirla se pone el cursor: lo anterior deja de estar sin leer
	if ok, err := repo.MarcarHiloLeido(ctx, dueno, hilo.UUID.String()); err != nil || !ok {
		t.Fatalf("no pude marcar leido: ok=%v err=%v", ok, err)
	}
	lista, err = repo.HilosWeb(ctx, dueno, 5)
	if err != nil {
		t.Fatal(err)
	}
	if lista[0].SinLeer != 0 {
		t.Fatalf("despues de leer quedan %d sin leer", lista[0].SinLeer)
	}

	// y lo que llega despues vuelve a contar. el mensaje necesita ser
	// posterior al cursor, que es now() con precision de microsegundos
	time.Sleep(10 * time.Millisecond)
	if _, err := repo.AgregarMensajeAlHilo(ctx, hilo.ID, "", "assistant", "otra", nil); err != nil {
		t.Fatal(err)
	}
	lista, err = repo.HilosWeb(ctx, dueno, 5)
	if err != nil {
		t.Fatal(err)
	}
	if lista[0].SinLeer != 1 {
		t.Fatalf("una respuesta nueva deberia quedar sin leer, hay %d", lista[0].SinLeer)
	}
}

// el agente necesita dos datos del cuaderno: cuantas conversaciones hay y como
// se llama la que esta leyendo. sin esto contestaba que no tenia acceso
func TestResumenConversacionesDelDueno(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()
	repo := repositorios.NuevoRepoAgente(pool)

	dueno := "dueno-resumen-" + time.Now().Format("150405.000000")
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where owner_id = $1`, dueno)
	})

	// sin nada guardado no hay numero ni titulo, y no es un error
	total, titulo, err := repo.ResumenConversaciones(ctx, dueno, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != 0 || titulo != "" {
		t.Fatalf("con la lista vacia esperaba 0 y sin titulo, hay %d %q", total, titulo)
	}

	primera, err := repo.CrearHiloWeb(ctx, dueno, "El 503 y la cuenta")
	if err != nil {
		t.Fatal(err)
	}
	segunda, err := repo.CrearHiloWeb(ctx, dueno, "Cena del equipo")
	if err != nil {
		t.Fatal(err)
	}

	total, titulo, err = repo.ResumenConversaciones(ctx, dueno, segunda.ID)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 {
		t.Errorf("esperaba 2 conversaciones, hay %d", total)
	}
	if titulo != "Cena del equipo" {
		t.Errorf("el titulo del hilo abierto es %q, esperaba el de la segunda", titulo)
	}

	// el otro dueno no ve estas: contar de mas es tan malo como no contar
	total, _, err = repo.ResumenConversaciones(ctx, dueno+"-otro", primera.ID)
	if err != nil {
		t.Fatal(err)
	}
	if total != 0 {
		t.Errorf("otro dueno ve %d conversaciones ajenas", total)
	}
}
