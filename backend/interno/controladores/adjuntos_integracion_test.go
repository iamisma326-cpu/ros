// el adjunto que se sube tiene que volver en el estado del hilo.
//
// la interfaz lo pintaba un segundo (la burbuja optimista) y luego
// desaparecía: el servidor devolvía el mensaje sin `attachments` porque
// buscaba los adjuntos con el id público del mensaje, que en el chat web es un
// uuid, y parsearlo como número fallaba siempre. el archivo estaba guardado y
// enlazado; simplemente no se encontraba al leerlo.
package controladores_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/controladores"
	"ros/backend/interno/repositorios"
)

func abrirPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("sin DATABASE_URL: se salta la integracion")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skipf("no pude abrir la base: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Skipf("la base no responde: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// el mensaje del chat web lleva un uuid público: es justo el caso que rompía
func TestElEstadoDevuelveLosAdjuntosDelMensaje(t *testing.T) {
	pool := abrirPool(t)
	ctx := context.Background()

	repo := repositorios.NuevoRepoAgente(pool)
	adjuntos := repositorios.NuevoRepoAdjuntos(pool)
	dueno := "dueno-adjuntos-" + time.Now().Format("150405.000000")
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `delete from hilos where owner_id = $1`, dueno)
	})

	hilo, err := repo.CrearHiloWeb(ctx, dueno, "mira la imagen")
	if err != nil {
		t.Fatal(err)
	}

	publico := uuid.New().String()
	mensaje, err := repo.AgregarMensajeAlHilo(ctx, hilo.ID, publico, "user",
		"que ves en la imagen", nil)
	if err != nil {
		t.Fatal(err)
	}

	foto, err := adjuntos.Crear(ctx, dueno, "geometric-instagram-214-portrait-1080x1350.png",
		"image/png", []byte("\x89PNG\r\n\x1a\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := adjuntos.Enlazar(ctx, dueno, mensaje.ID, []string{foto.UUID}); err != nil {
		t.Fatal(err)
	}

	// el controlador solo, sin sesión: con OwnerID puesto no la necesita
	c := &controladores.ControladorInterfaz{
		Repo: repo, Adjuntos: adjuntos, OwnerID: dueno, LLMListo: true,
	}
	peticion := httptest.NewRequest("GET", "/api/state?thread="+hilo.UUID.String(), nil)
	rec := httptest.NewRecorder()
	c.Estado(rec, peticion)

	if rec.Code != 200 {
		t.Fatalf("estado %d: %s", rec.Code, rec.Body.String())
	}
	var respuesta struct {
		Messages []struct {
			ID          string `json:"id"`
			Attachments []struct {
				ID       string `json:"id"`
				Name     string `json:"name"`
				MimeType string `json:"mimeType"`
				URL      string `json:"url"`
			} `json:"attachments"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &respuesta); err != nil {
		t.Fatal(err)
	}
	if len(respuesta.Messages) != 1 {
		t.Fatalf("esperaba 1 mensaje, hay %d", len(respuesta.Messages))
	}
	m := respuesta.Messages[0]
	if m.ID != publico {
		t.Errorf("el id público del mensaje es %q, esperaba el uuid %q", m.ID, publico)
	}
	if len(m.Attachments) != 1 {
		t.Fatalf("el mensaje vuelve con %d adjuntos: el archivo desaparece del chat",
			len(m.Attachments))
	}
	if m.Attachments[0].Name != foto.Nombre {
		t.Errorf("el adjunto se llama %q", m.Attachments[0].Name)
	}
	if m.Attachments[0].URL != "/api/artifacts/"+foto.UUID {
		t.Errorf("url=%q", m.Attachments[0].URL)
	}
}
