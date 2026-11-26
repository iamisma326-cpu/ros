package canal

import (
	"context"
	"errors"
)

// ErrTransporteSimulado = el transporte de prueba no manda nada de verdad.
var ErrTransporteSimulado = errors.New("este transporte es de prueba: no manda nada de verdad")

// TransporteSimulado es un canal que no hace nada. Lo usa el panel de prueba
// de los agentes: si una herramienta intenta mandar algo, recibe un error
// claro en vez de mandarlo de verdad.
type TransporteSimulado struct {
	Eventos_ chan Evento
}

// NuevoTransporteSimulado crea un transporte mudo.
func NuevoTransporteSimulado() *TransporteSimulado {
	return &TransporteSimulado{Eventos_: make(chan Evento)}
}

func (t *TransporteSimulado) Arrancar(ctx context.Context) error { return nil }
func (t *TransporteSimulado) Detener(ctx context.Context) error  { return nil }
func (t *TransporteSimulado) Eventos() <-chan Evento             { return t.Eventos_ }

func (t *TransporteSimulado) Enviar(ctx context.Context, chatJID, texto string) (string, error) {
	return "", ErrTransporteSimulado
}

func (t *TransporteSimulado) Estado() Estado {
	return Estado{Vinculado: false, Conectado: false, UltimoError: ErrTransporteSimulado.Error()}
}

func (t *TransporteSimulado) NombreChat(ctx context.Context, jid string) (string, error) {
	return jid, nil
}

func (t *TransporteSimulado) Reaccionar(ctx context.Context, chatJID, msgID, emoji string) error {
	return ErrTransporteSimulado
}

func (t *TransporteSimulado) DescargarMedia(ctx context.Context, chatJID, msgID string) ([]byte, error) {
	return nil, ErrTransporteSimulado
}
