package transportes

import (
	"context"
	"errors"
	"testing"

	"ros/backend/interno/canal"
)

type transporteFalso struct {
	estado           canal.Estado
	desvinculaciones int
	detenidas        int
	errDesvincular   error
	conectar         bool
}

func (f *transporteFalso) Arrancar(context.Context) error { return nil }
func (f *transporteFalso) Detener(context.Context) error  { return nil }
func (f *transporteFalso) Eventos() <-chan canal.Evento   { return nil }
func (f *transporteFalso) Estado() canal.Estado           { return f.estado }
func (f *transporteFalso) Enviar(context.Context, string, string) (string, error) {
	return "", nil
}
func (f *transporteFalso) NombreChat(context.Context, string) (string, error) { return "", nil }
func (f *transporteFalso) Reaccionar(context.Context, string, string, string) error {
	return canal.ErrSinReaccion
}
func (f *transporteFalso) DescargarMedia(context.Context, string, string) ([]byte, error) {
	return nil, canal.ErrSinMedia
}

func (f *transporteFalso) Desvincular(context.Context) error {
	f.desvinculaciones++
	return f.errDesvincular
}
func (f *transporteFalso) DetenerVinculacion() { f.detenidas++ }

type transporteMeta struct{ transporteFalso }

func TestDesvincularCierraLaSesionAunqueElActivoSeaMeta(t *testing.T) {
	meow := &transporteFalso{estado: canal.Estado{Vinculado: true, Conectado: true}}
	meta := &transporteMeta{}
	c := NuevoConmutador("meta", map[string]canal.Transporte{
		"whatsmeow": meow,
		"meta":      meta,
	})

	if err := c.Desvincular(context.Background()); err != nil {
		t.Fatalf("desconectar no debe fallar: %v", err)
	}
	if meow.desvinculaciones != 1 {
		t.Fatalf("whatsmeow se desvinculo %d veces, queria 1", meow.desvinculaciones)
	}
}

func TestDesvincularSinNingunTransporteConSesionNoFalla(t *testing.T) {
	c := NuevoConmutador("meta", map[string]canal.Transporte{"meta": &transporteMeta{}})
	if err := c.Desvincular(context.Background()); err != nil {
		t.Fatalf("sin sesion que cerrar queria nil, hubo %v", err)
	}
}

func TestDesvincularPropagaElErrorReal(t *testing.T) {
	falla := errors.New("whatsapp no respondio")
	meow := &transporteFalso{errDesvincular: falla}
	c := NuevoConmutador("whatsmeow", map[string]canal.Transporte{"whatsmeow": meow})
	if err := c.Desvincular(context.Background()); !errors.Is(err, falla) {
		t.Fatalf("error %v, queria %v", err, falla)
	}
}

func TestDetenerVinculacionLlegaAlTransporte(t *testing.T) {
	meow := &transporteFalso{}
	c := NuevoConmutador("whatsmeow", map[string]canal.Transporte{"whatsmeow": meow})
	c.DetenerVinculacion()
	if meow.detenidas != 1 {
		t.Fatalf("detenidas %d, queria 1", meow.detenidas)
	}
}
