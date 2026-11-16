// los tests del sandbox: lo que importa es que un programa honesto saca
// datos, y que uno malicioso (bucle infinito) no tumba el turno.
package herramientas

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"ros/backend/interno/repositorios"
)

// historialFalso: las tres funciones que el sandbox tiene.
type historialFalso struct {
	busquedas     []repositorios.ResultadoBusqueda
	mensajes      []repositorios.MensajeDeHilo
	falloBusqueda bool
}

func (h *historialFalso) BuscarMensajes(ctx context.Context, ownerID, consulta string, limite int) ([]repositorios.ResultadoBusqueda, error) {
	if h.falloBusqueda {
		return nil, fmt.Errorf("base caida")
	}
	return h.busquedas, nil
}

func (h *historialFalso) MensajesDelHilo(ctx context.Context, hiloID int64, limite int) ([]repositorios.MensajeDeHilo, error) {
	return h.mensajes, nil
}

func nuevoRegistroCodemode(h *historialFalso, hiloID int64) (*Registro, *Contexto) {
	ctx := &Contexto{Busqueda: h, HiloID: hiloID}
	reg := NuevoRegistro()
	RegistrarCodemode(reg, ctx)
	return reg, ctx
}

func ejecutarCodemode(t *testing.T, reg *Registro, codigo string) (string, error) {
	t.Helper()
	args, _ := json.Marshal(map[string]any{"codigo": codigo})
	return reg.Ejecutar(context.Background(), "codemode", args)
}

func TestCodemodeLastMessages(t *testing.T) {
	h := &historialFalso{mensajes: []repositorios.MensajeDeHilo{
		{Papel: "user", Texto: "hola"},
		{Papel: "assistant", Texto: "qué tal"},
	}}
	reg, _ := nuevoRegistroCodemode(h, 5)

	out, err := ejecutarCodemode(t, reg, `lastMessages(10).filter(m => m.papel == "assistant").length`)
	if err != nil {
		t.Fatalf("ejecutar: %v", err)
	}
	if out != "1" {
		t.Errorf("salida: %q", out)
	}
}

func TestCodemodeSearchHistoryJson(t *testing.T) {
	h := &historialFalso{busquedas: []repositorios.ResultadoBusqueda{
		{MensajeDeHilo: repositorios.MensajeDeHilo{Papel: "user", Texto: "compra leche"}, Snippet: "compra <leche>", HiloCanal: "web"},
	}}
	reg, _ := nuevoRegistroCodemode(h, 5)

	out, err := ejecutarCodemode(t, reg, `searchHistory('leche').map(m => m.texto).join('|')`)
	if err != nil {
		t.Fatalf("ejecutar: %v", err)
	}
	if out != "compra «leche»" {
		t.Errorf("salida: %q", out)
	}
}

func TestCodemodeBucleInfinitoSeCorta(t *testing.T) {
	// el interrupt tarda 3s: el test usa el mismo tope y no puede correrse
	// mas de ~5s o el suite entero se hace lento
	reg, _ := nuevoRegistroCodemode(&historialFalso{}, 0)

	inicio := time.Now()
	_, err := ejecutarCodemode(t, reg, `while(true){}`)
	tomado := time.Since(inicio)
	if err == nil {
		t.Fatal("el bucle infinito no se corto")
	}
	if tomado > 6*time.Second {
		t.Errorf("el corte tardó too mucho: %v", tomado)
	}
}

func TestCodemodeMemoriasSinAlmacen(t *testing.T) {
	reg, _ := nuevoRegistroCodemode(&historialFalso{}, 5)
	out, err := ejecutarCodemode(t, reg, `memories('cualquier cosa').length`)
	if err != nil {
		t.Fatalf("ejecutar: %v", err)
	}
	if out != "0" {
		t.Errorf("salida: %q (sin memoria debia ser 0)", out)
	}
}

func TestCodemodeSalidaSeRecorta(t *testing.T) {
	reg, _ := nuevoRegistroCodemode(&historialFalso{}, 0)
	out, err := ejecutarCodemode(t, reg, `"x".repeat(60000)`)
	if err != nil {
		t.Fatalf("ejecutar: %v", err)
	}
	if len(out) > maxSalidaCodemode+30 {
		t.Errorf("salida de %d caracteres no se recorto", len(out))
	}
}

func TestCodemodeNoSeRegistraSinHistorial(t *testing.T) {
	ctx := &Contexto{} // Busqueda nil
	reg := NuevoRegistro()
	RegistrarCodemode(reg, ctx)
	if len(reg.Definiciones()) != 0 {
		t.Fatalf("registro con %d definiciones; esperaba 0", len(reg.Definiciones()))
	}
}
