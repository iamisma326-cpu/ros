package herramientas

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"ros/backend/interno/modelos"
	"ros/backend/interno/servicios"
)

// registroFalso guarda lo que le pasan y puede fallar a proposito.
type registroFalso struct {
	guardados []modelos.Mensaje
	err       error
}

func (r *registroFalso) Guardar(_ context.Context, m modelos.Mensaje) (int64, bool, error) {
	if r.err != nil {
		return 0, false, r.err
	}
	r.guardados = append(r.guardados, m)
	return int64(len(r.guardados)), true, nil
}

// Sin guardar el mensaje, la conversacion muestra al cliente hablandole a la
// pared: sus mensajes y ninguna de las respuestas del agente.
func TestEnviarDejaElMensajeEnLaConversacion(t *testing.T) {
	registro := &registroFalso{}
	ctx, _, _ := nuevoCtx(&envios{})
	ctx.Mensajes = registro
	r := NuevoRegistro()
	RegistrarPrioritarias(r, ctx)

	if _, err := r.Ejecutar(context.Background(), "send_message",
		json.RawMessage(`{"texto":"te paso el catalogo"}`)); err != nil {
		t.Fatalf("fallo el envio: %v", err)
	}

	if len(registro.guardados) != 1 {
		t.Fatalf("guardo %d mensajes, esperaba 1", len(registro.guardados))
	}
	m := registro.guardados[0]
	if m.MsgID != "wamid.ok" || m.ChatJID != ctx.ChatJID {
		t.Errorf("el mensaje apunta a otro sitio: %+v", m)
	}
	if !m.DesdeMi || m.Texto != "te paso el catalogo" || m.Tipo != "texto" {
		t.Errorf("el mensaje guardado no es el que salio: %+v", m)
	}
	// el origen importa: separa lo que dijo el agente de lo que dijo el dueno,
	// del seguimiento y de una campania
	if m.OrigenDatos != "agente" {
		t.Errorf("origen = %q", m.OrigenDatos)
	}
	if m.Momento.IsZero() {
		t.Error("el mensaje se guardo sin fecha: no se puede ordenar la conversacion")
	}
}

// La interfaz tiene que enterarse al momento: el dueno puede estar mirando la
// conversacion web mientras el agente le contesta por WhatsApp.
func TestEnviarAvisaALaInterfaz(t *testing.T) {
	difusor := servicios.NuevoDifusor()
	eventos, baja := difusor.Suscribir()
	defer baja()

	ctx, _, _ := nuevoCtx(&envios{})
	ctx.Mensajes = &registroFalso{}
	ctx.Difusor = difusor

	r := NuevoRegistro()
	RegistrarPrioritarias(r, ctx)
	if _, err := r.Ejecutar(context.Background(), "send_message",
		json.RawMessage(`{"texto":"hola"}`)); err != nil {
		t.Fatalf("fallo el envio: %v", err)
	}

	select {
	case cuerpo := <-eventos:
		if len(cuerpo) == 0 {
			t.Fatal("la difusion vino vacia")
		}
	default:
		t.Fatal("el mensaje salio y la interfaz no se entero")
	}
}

// Un fallo guardando no puede convertir un envio hecho en un error: el modelo
// lo leeria como "no salio" y mandaria otra vez el mismo texto.
func TestSiNoSePuedeGuardarElEnvioSigueSiendoUnEnvio(t *testing.T) {
	ctx, _, _ := nuevoCtx(&envios{})
	ctx.Mensajes = &registroFalso{err: errors.New("la base esta caida")}
	r := NuevoRegistro()
	RegistrarPrioritarias(r, ctx)

	salida, err := r.Ejecutar(context.Background(), "send_message",
		json.RawMessage(`{"texto":"hola"}`))
	if err != nil {
		t.Fatalf("el mensaje salio pero el agente recibio un error: %v", err)
	}
	if salida == "" {
		t.Fatal("la salida quedo vacia")
	}
}

// Con id vacio, la clave (msg_id, chat_jid) haria que el segundo mensaje del
// dia se tomara por repetido y desapareciera de la conversacion.
func TestUnEnvioSinIDIgualSeGuarda(t *testing.T) {
	registro := &registroFalso{}
	ctx, _, _ := nuevoCtx(&envios{sinID: true})
	ctx.Mensajes = registro
	r := NuevoRegistro()
	RegistrarPrioritarias(r, ctx)

	for _, texto := range []string{"uno", "dos"} {
		if _, err := r.Ejecutar(context.Background(), "send_message",
			json.RawMessage(`{"texto":"`+texto+`"}`)); err != nil {
			t.Fatalf("fallo: %v", err)
		}
	}
	if len(registro.guardados) != 2 {
		t.Fatalf("guardo %d de 2 mensajes", len(registro.guardados))
	}
	if registro.guardados[0].MsgID == "" || registro.guardados[0].MsgID == registro.guardados[1].MsgID {
		t.Errorf("los dos mensajes quedaron con el mismo id: %q y %q",
			registro.guardados[0].MsgID, registro.guardados[1].MsgID)
	}
}

// En el chat web la respuesta va al hilo del dueño, no a un chat de WhatsApp:
// guardarla en `messages` seria inventar una conversacion con un cliente que no
// existe.
func TestElChatWebNoSeGuardaComoConversacionDeWhatsApp(t *testing.T) {
	registro := &registroFalso{}
	ctx, _, _ := nuevoCtx(&envios{})
	ctx.Canal = modelos.CanalWeb
	ctx.Mensajes = registro
	r := NuevoRegistro()
	RegistrarPrioritarias(r, ctx)

	if _, err := r.Ejecutar(context.Background(), "send_message",
		json.RawMessage(`{"texto":"hola dueño"}`)); err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if len(registro.guardados) != 0 {
		t.Fatalf("guardo %d mensajes de un chat web", len(registro.guardados))
	}
}
