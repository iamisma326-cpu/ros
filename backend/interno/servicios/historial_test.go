// el agente tiene que ver la conversacion anterior. esto fija la traduccion del
// hilo al formato del modelo y, sobre todo, que el mensaje que dispara el turno
// no viaje dos veces: se guarda en el hilo al recibirlo, asi que tambien
// aparece como ultimo globo del historial.
package servicios

import (
	"testing"

	"ros/backend/interno/repositorios"
)

func hiloDePrueba() []repositorios.MensajeDeHilo {
	return []repositorios.MensajeDeHilo{
		{ID: 1, Papel: "user", Texto: "Ayúdame a crear una programación"},
		{ID: 2, Papel: "assistant", Texto: "¿Qué acción quieres programar?"},
		{ID: 3, Papel: "user", Texto: "hola"},
	}
}

func TestHistorialQuitaElMensajeQueDisparaElTurno(t *testing.T) {
	msgs := MensajesParaElModelo(hiloDePrueba(), "hola")
	if len(msgs) != 2 {
		t.Fatalf("mensajes %d, queria 2 (sin el actual)", len(msgs))
	}
	if msgs[0].Rol != "user" || msgs[1].Rol != "assistant" {
		t.Fatalf("roles %q/%q", msgs[0].Rol, msgs[1].Rol)
	}
	for _, m := range msgs {
		if m.Contenido == "hola" {
			t.Fatal("el mensaje actual se coló en el historial: viajaria dos veces")
		}
	}
}

// dos mensajes iguales seguidos: solo se quita el ultimo, el anterior es
// historia legitima
func TestHistorialConMensajesRepetidosQuitaSoloElUltimo(t *testing.T) {
	msgs := MensajesParaElModelo([]repositorios.MensajeDeHilo{
		{ID: 1, Papel: "user", Texto: "cuanto es 1+1"},
		{ID: 2, Papel: "assistant", Texto: "2"},
		{ID: 3, Papel: "user", Texto: "cuanto es 1+1"},
	}, "cuanto es 1+1")
	if len(msgs) != 2 {
		t.Fatalf("mensajes %d, queria 2", len(msgs))
	}
	if msgs[0].Contenido != "cuanto es 1+1" {
		t.Fatalf("se perdio el mensaje previo: %v", msgs)
	}
}

// si el ultimo globo es del agente (respuesta a algo que no se guardo) no se
// toca: no es el mensaje actual
func TestHistorialNoQuitaUnMensajeDelAgente(t *testing.T) {
	msgs := MensajesParaElModelo([]repositorios.MensajeDeHilo{
		{ID: 1, Papel: "assistant", Texto: "hola"},
	}, "hola")
	if len(msgs) != 1 {
		t.Fatalf("mensajes %d, queria 1", len(msgs))
	}
}

func TestHistorialVacioNoRompe(t *testing.T) {
	if msgs := MensajesParaElModelo(nil, "hola"); len(msgs) != 0 {
		t.Fatalf("mensajes %d, queria 0", len(msgs))
	}
}

// la respuesta del agente solo aparece si la interfaz relee el hilo: el aviso
// tiene que ser `refresh`. como `delta` con done:true no pintaba nada, la
// respuesta se quedaba invisible hasta recargar.
func TestElAvisoDeRespuestaEsUnRefresh(t *testing.T) {
	evento := EventoDeHiloNuevo("hilo-1", 30)
	if evento.Tipo != "refresh" {
		t.Fatalf("tipo %q, queria refresh", evento.Tipo)
	}
	dato, ok := evento.Dato.(map[string]any)
	if !ok {
		t.Fatalf("dato %T", evento.Dato)
	}
	if dato["type"] != "refresh" {
		t.Fatalf("type %v, queria refresh", dato["type"])
	}
	if dato["threadId"] != "hilo-1" || dato["turnId"] != "30" {
		t.Fatalf("aviso incompleto: %v", dato)
	}
}
