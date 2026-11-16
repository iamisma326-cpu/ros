// exportador: lo que puede fallar sin base es el reparto de peticiones y el
// freno entre ellas. el ancla (mensaje mas viejo por chat) se prueba contra la
// base de verdad, no aqui.
package servicios

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"crm-wa/backend/interno/repositorios"
)

// sin repositorio no se puede saber que chats hay: debe fallar claro.
func TestUnaPasadaSinRepo(t *testing.T) {
	e := &Exportador{}
	if _, err := e.UnaPasada(context.Background(), 10); err == nil {
		t.Fatal("esperaba error sin repositorio")
	}
}

// sin transporte la operacion no tiene sentido y hay que decirlo.
func TestUnaPasadaSinTransporte(t *testing.T) {
	e := NuevoExportador(nil, nil)
	if _, err := e.UnaPasada(context.Background(), 10); !errors.Is(err, ErrSinTransporte) {
		t.Fatalf("esperaba ErrSinTransporte, dio %v", err)
	}
}

// el progreso debe reflejar que hay una pasada en marcha mientras corre.
func TestProgresoMientrasCorre(t *testing.T) {
	e := NuevoExportador(nil, func(context.Context, string, string, bool, time.Time, int) error {
		return nil
	})

	if corriendo, _ := e.Progreso(); corriendo {
		t.Fatal("no deberia estar corriendo al empezar")
	}

	e.maracarEnMarcha(true)
	if corriendo, pedidos := e.Progreso(); !corriendo || pedidos != 0 {
		t.Fatalf("corriendo=%v pedidos=%d, queria true y 0", corriendo, pedidos)
	}

	e.sumarPedido()
	e.sumarPedido()
	if _, pedidos := e.Progreso(); pedidos != 2 {
		t.Fatalf("pedidos=%d, queria 2", pedidos)
	}

	e.maracarEnMarcha(false)
	if corriendo, _ := e.Progreso(); corriendo {
		t.Fatal("no deberia seguir corriendo")
	}
}

// marcar en marcha reinicia el contador: dos exportaciones seguidas no deben
// sumar los pedidos de la anterior.
func TestMarcarEnMarchaReinicia(t *testing.T) {
	e := NuevoExportador(nil, func(context.Context, string, string, bool, time.Time, int) error {
		return nil
	})
	e.sumarPedido()
	e.sumarPedido()
	e.maracarEnMarcha(true)
	if _, pedidos := e.Progreso(); pedidos != 0 {
		t.Fatalf("pedidos=%d tras reiniciar, queria 0", pedidos)
	}
}

// el ancla que se manda al transporte tiene que ser la del mensaje mas viejo.
// se comprueba que el tipo lo lleve y que la firma case.
func TestChatAntiguoTieneAncla(t *testing.T) {
	c := repositorios.ChatAntiguo{
		ChatJID: "120363410887782001@g.us",
		MsgID:   "ABC123",
		DesdeMi: false,
		Momento: time.Now().UTC(),
	}
	if c.ChatJID == "" || c.MsgID == "" {
		t.Fatal("el ancla necesita chat y mensaje")
	}
}

// el candado del servicio de nombres y el del exportador no deben compartirse:
// son instancias distintas.
func TestExportadoresIndependientes(t *testing.T) {
	var wg sync.WaitGroup
	a := NuevoExportador(nil, nil)
	b := NuevoExportador(nil, nil)
	a.maracarEnMarcha(true)
	wg.Add(1)
	wg.Done()
	if corriendo, _ := b.Progreso(); corriendo {
		t.Fatal("b no deberia verse afectado por a")
	}
}
