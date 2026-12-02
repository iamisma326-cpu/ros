package servicios_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"ros/backend/interno/herramientas"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// El chat del panel (canal web) siempre lo atiende Rous: los agentes de
// WhatsApp tienen su personalidad para su canal, y el dueño en la interfaz
// quiere a Rous, no a la recepcionista de ninguna conversación.
//
// Antes, el turno web caía en el agente por defecto (el primero que hubiera),
// y el dueño se encontraba que «Rous» le contestaba como Kira la veterinaria.
func TestElChatDelPanelSiempreLoAtiendeRous(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	owner := "dueno-web-" + strings.ReplaceAll(t.Name(), "/", "-")
	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `delete from turnos where hilo_id in (select id from hilos where owner_id = $1)`, owner)
		_, _ = pool.Exec(c, `delete from hilos where owner_id = $1`, owner)
		_, _ = pool.Exec(c, `delete from agentes where owner_id = $1`, owner)
	})

	// Un agente por defecto con una versión publicada bien clara: si el
	// turno web la hereda, el system prompt la va a contar.
	agentes := servicios.NuevoServicioAgentes(repositorios.NuevoRepoAgentes(pool), owner)
	kira, err := agentes.Crear(ctx, "Kira", "recepcionista de prueba", "#cc4444")
	if err != nil {
		t.Fatalf("no pude crear el agente: %v", err)
	}
	defecto := true
	if _, err := agentes.Actualizar(ctx, kira.ID, repositorios.CambioAgente{EsDefecto: &defecto}); err != nil {
		t.Fatalf("no pude marcarlo por defecto: %v", err)
	}
	if _, err := agentes.GuardarVersion(ctx, kira.ID, servicios.VersionNueva{
		Prompt:   "SOY KIRA LA RECEPCIONISTA",
		Publicar: true,
	}); err != nil {
		t.Fatalf("no pude publicar la version: %v", err)
	}

	repo := repositorios.NuevoRepoAgente(pool)
	hilo, err := repo.AsegurarHiloWeb(ctx, owner)
	if err != nil {
		t.Fatalf("no pude abrir el hilo web: %v", err)
	}

	llm := &llmGuionizado{respuestas: []servicios.RespuestaLLM{
		{Texto: "soy rous", Motivo: "stop", TokensEntrada: 10, TokensSalida: 3},
	}}
	turnos := &servicios.ServicioTurnos{
		Repo:    repo,
		WA:      &waFalso{},
		OwnerID: owner,
		Agentes: agentes,
		Armar: func() *servicios.Agente {
			return &servicios.Agente{
				LLM:           llm,
				Repo:          repo,
				Registrar:     herramientas.RegistrarParaTurno(t.TempDir()),
				LimiteVueltas: 3,
			}
		},
	}

	if _, _, err := turnos.EncolarWeb(ctx, hilo, "quien eres", 0); err != nil {
		t.Fatalf("no pude encolar el turno web: %v", err)
	}
	turnos.Drenar(ctx)

	if len(llm.prompts) == 0 {
		t.Fatal("no llego ningun turno: no se armo ningun prompt")
	}
	prompt := llm.prompts[0]
	if strings.Contains(prompt, "SOY KIRA LA RECEPCIONISTA") {
		t.Error("el chat del panel heredo el prompt del agente de WhatsApp")
	}
	if strings.Contains(prompt, "Ahora eres **Kira**") {
		t.Error("el chat del panel recibio el rol de un agente de WhatsApp")
	}

	// Y en un chat de WhatsApp sí debe heredarlo: el mismo agente por
	// defecto atiende su canal.
	llm2 := &llmGuionizado{respuestas: []servicios.RespuestaLLM{
		{Texto: "soy kira", Motivo: "stop", TokensEntrada: 10, TokensSalida: 3},
	}}
	chat := "test-web-rouse-" + time.Now().Format("150405.000000") + "@s.whatsapp.net"
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `delete from hilos where chat_jid = $1`, chat) })
	turnos2 := &servicios.ServicioTurnos{
		Repo:    repo,
		WA:      &waFalso{},
		OwnerID: owner,
		Agentes: agentes,
		Armar: func() *servicios.Agente {
			return &servicios.Agente{
				LLM:           llm2,
				Repo:          repo,
				Registrar:     herramientas.RegistrarParaTurno(t.TempDir()),
				LimiteVueltas: 3,
			}
		},
	}
	if _, err := turnos2.EncolarMensaje(ctx, chat, "wamid.web-test", "quien eres"); err != nil {
		t.Fatalf("no pude encolar el turno de whatsapp: %v", err)
	}
	turnos2.Drenar(ctx)

	if len(llm2.prompts) == 0 {
		t.Fatal("no llego ningun turno de whatsapp")
	}
	if !strings.Contains(llm2.prompts[0], "SOY KIRA LA RECEPCIONISTA") {
		t.Error("el chat de whatsapp no heredo el prompt del agente por defecto")
	}
}
