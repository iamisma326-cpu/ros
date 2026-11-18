package servicios

import (
	"context"
	"strings"
	"sync"
	"testing"

	"ros/backend/interno/canal"
)

func TestEsGrupal(t *testing.T) {
	casos := map[string]bool{
		"120363410887782001@g.us":       true,
		"120363205062801499@newsletter": true,
		"243735216566499@lid":           false,
		"51934707514@s.whatsapp.net":    false,
		"":                              false,
		"@g.us":                         true,
		"algo@G.US":                     false,
	}
	for jid, esperado := range casos {
		if obtenido := esGrupal(jid); obtenido != esperado {
			t.Errorf("esGrupal(%q) = %v, queria %v", jid, obtenido, esperado)
		}
	}
}

func TestReclamarNoRepite(t *testing.T) {
	wa := &transporteFalso{}
	s := NuevoServicioNombres(nil, wa)

	jid := "120363410887782001@g.us"
	if !s.reclamar(jid) {
		t.Fatal("la primera reclamacion deberia pasar")
	}
	if s.reclamar(jid) {
		t.Fatal("la segunda deberia rebotar")
	}
	if !s.reclamar("120363205062801499@newsletter") {
		t.Fatal("otro jid deberia poder reclamar")
	}

	s.liberar(jid)
	if !s.reclamar(jid) {
		t.Fatal("tras liberar, deberia poder reclamarse otra vez")
	}
}

func TestAsegurarSinRepoNoRompe(t *testing.T) {
	s := NuevoServicioNombres(nil, &transporteFalso{})
	s.Asegurar(context.Background(), "120363410887782001@g.us")
}

func TestEsGrupalUsaElJidNoElNombre(t *testing.T) {
	if !strings.Contains("team@work@g.us", "@") {
		t.Skip("premisa del test rota")
	}
	if !esGrupal("team@work@g.us") {
		t.Fatal("un grupo con @ en el nombre sigue siendo grupo")
	}
}

type transporteFalso struct {
	mu        sync.Mutex
	consultas []string
}

func (f *transporteFalso) Arrancar(context.Context) error { return nil }
func (f *transporteFalso) Detener(context.Context) error  { return nil }
func (f *transporteFalso) Eventos() <-chan canal.Evento   { return nil }
func (f *transporteFalso) Estado() canal.Estado           { return canal.Estado{} }
func (f *transporteFalso) Enviar(context.Context, string, string) (string, error) {
	return "", nil
}

func (f *transporteFalso) NombreChat(ctx context.Context, jid string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.consultas = append(f.consultas, jid)
	return "Nombre de prueba", nil
}

func (f *transporteFalso) DescargarMedia(ctx context.Context, chatJID, msgID string) ([]byte, error) {
	return nil, canal.ErrSinMedia
}

func (f *transporteFalso) Reaccionar(ctx context.Context, chatJID, msgID, emoji string) error {
	return canal.ErrSinReaccion
}
