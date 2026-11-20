package herramientas_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"time"

	"ros/backend/interno/canal"
	"ros/backend/interno/herramientas"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// El envio del agente contra la base de verdad: la fila tiene que quedar en
// `messages` como cualquier otro mensaje y el eco del propio envio no puede
// duplicarla.

type transporteDePrueba struct {
	id string
}

func (t *transporteDePrueba) Arrancar(context.Context) error { return nil }
func (t *transporteDePrueba) Detener(context.Context) error  { return nil }
func (t *transporteDePrueba) Eventos() <-chan canal.Evento   { return nil }
func (t *transporteDePrueba) Estado() canal.Estado           { return canal.Estado{} }
func (t *transporteDePrueba) NombreChat(context.Context, string) (string, error) {
	return "", nil
}
func (t *transporteDePrueba) DescargarMedia(context.Context, string, string) ([]byte, error) {
	return nil, canal.ErrSinMedia
}
func (t *transporteDePrueba) Enviar(context.Context, string, string) (string, error) {
	return t.id, nil
}
func (t *transporteDePrueba) Reaccionar(context.Context, string, string, string) error { return nil }

func TestElEnvioDelAgenteQuedaEnLaConversacion(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("sin DATABASE_URL: se salta la integracion")
	}
	ctx := context.Background()
	pool, err := repositorios.AbrirPool(ctx, url)
	if err != nil {
		t.Fatalf("no pude abrir la base: %v", err)
	}
	defer pool.Close()
	if err := repositorios.Aplicar(ctx, pool); err != nil {
		t.Fatalf("no pude aplicar las migraciones: %v", err)
	}

	chat := "51999000111@s.whatsapp.net"
	limpiar := func() {
		if _, err := pool.Exec(ctx, `delete from messages where chat_jid = $1`, chat); err != nil {
			t.Logf("no pude limpiar: %v", err)
		}
	}
	limpiar()
	defer limpiar()

	mensajes := repositorios.NuevoRepoMensajes(pool)
	respuesta := ""
	ejecutor := herramientas.RegistrarParaTurno("")(servicios.ContextoHerramientas{
		ChatJID:   chat,
		MsgID:     "wamid.original",
		WA:        &transporteDePrueba{id: "wamid.agente"},
		Respuesta: &respuesta,
		Mensajes:  mensajes,
		OwnerID:   "dueno",
	})

	if _, err := ejecutor.Ejecutar(ctx, "send_message",
		json.RawMessage(`{"texto":"ya te paso el catalogo"}`)); err != nil {
		t.Fatalf("fallo el envio: %v", err)
	}

	var origen, texto string
	var desdeMi bool
	err = pool.QueryRow(ctx, `select ingest_source, texto, from_me from messages
		where chat_jid = $1 and msg_id = 'wamid.agente'`, chat).Scan(&origen, &texto, &desdeMi)
	if err != nil {
		t.Fatalf("el mensaje no quedo en la conversacion: %v", err)
	}
	if !desdeMi || texto != "ya te paso el catalogo" || origen != "agente" {
		t.Fatalf("guardo origen=%q texto=%q desdeMi=%v", origen, texto, desdeMi)
	}

	// el eco del propio envio llega despues por la ingesta, con el mismo id: no
	// puede aparecer dos veces en la conversacion
	if _, _, err := mensajes.Guardar(ctx, modelos.Mensaje{
		MsgID:       "wamid.agente",
		ChatJID:     chat,
		DesdeMi:     true,
		Momento:     time.Now().UTC(),
		Tipo:        "texto",
		Texto:       "ya te paso el catalogo",
		OrigenDatos: "live",
	}); err != nil {
		t.Fatalf("el eco fallo: %v", err)
	}
	var cuantos int
	if err := pool.QueryRow(ctx, `select count(*) from messages where chat_jid = $1`, chat).Scan(&cuantos); err != nil {
		t.Fatalf("no pude contar: %v", err)
	}
	if cuantos != 1 {
		t.Fatalf("la conversacion tiene %d filas del mismo mensaje", cuantos)
	}
}
