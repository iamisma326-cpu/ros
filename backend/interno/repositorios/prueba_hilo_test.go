package repositorios_test

import (
	"context"
	"testing"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// TestHiloWebNoNecesitaWhatsApp: el chat de la interfaz abre hilo sin
// ningun chat de whatsapp vinculado, y su turno se entrega por web.
func TestHiloWebNoNecesitaWhatsApp(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()
	r := repositorios.NuevoRepoAgente(pool)

	h, err := r.HiloDeChat(ctx, "dueno-prueba-web", repositorios.ChatWeb("dueno-prueba-web"))
	if err != nil {
		t.Fatalf("no pude abrir el hilo web: %v", err)
	}
	if h.Canal != modelos.CanalWeb {
		t.Errorf("canal del hilo web = %q, esperaba %q", h.Canal, modelos.CanalWeb)
	}
	if h.UUID.String() == "" {
		t.Error("el hilo no tiene uuid publico")
	}

	id, nuevo, err := r.Encolar(ctx, modelos.Turno{
		HiloID:      h.ID,
		Origen:      "manual",
		Instruccion: "hola",
		Canal:       modelos.CanalWeb,
	})
	if err != nil || !nuevo {
		t.Fatalf("no pude encolar: %v (nuevo=%v)", err, nuevo)
	}

	var canal string
	if err := pool.QueryRow(ctx, `select canal from turnos where id=$1`, id).Scan(&canal); err != nil {
		t.Fatal(err)
	}
	if canal != modelos.CanalWeb {
		t.Errorf("canal del turno = %q, esperaba web", canal)
	}
}

// TestHiloDeWhatsAppSigueSiendoCanal: un jid real no se confunde con web.
func TestHiloDeWhatsAppSigueSiendoCanal(t *testing.T) {
	if repositorios.CanalDeJID("51999@s.whatsapp.net") != modelos.CanalWhatsApp {
		t.Error("un jid con @ debe ser whatsapp")
	}
	if repositorios.CanalDeJID("web:dueno") != modelos.CanalWeb {
		t.Error("web:<dueno> debe ser web")
	}
}
