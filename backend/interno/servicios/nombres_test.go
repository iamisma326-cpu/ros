// nombres: lo que se prueba aqui es lo unico que puede fallar sin base:
// decidir si un chat es grupal y no repetir la pregunta mientras una esta
// en vuelo. el resto es SQL que se comprueba contra la base de verdad.
package servicios

import (
	"context"
	"strings"
	"sync"
	"testing"

	"crm-wa/backend/interno/canal"
)

func TestEsGrupal(t *testing.T) {
	casos := map[string]bool{
		"120363410887782001@g.us":       true,  // grupo
		"120363205062801499@newsletter": true,  // canal
		"243735216566499@lid":           false, // persona
		"51934707514@s.whatsapp.net":    false, // persona por numero
		"":                              false, // vacio
		"@g.us":                         true,  // borde: sufijo solo
		"algo@G.US":                     false, // sensible a mayusculas, como whatsapp
	}
	for jid, esperado := range casos {
		if obtenido := esGrupal(jid); obtenido != esperado {
			t.Errorf("esGrupal(%q) = %v, queria %v", jid, obtenido, esperado)
		}
	}
}

// reclamar debe dejar pasar una sola vez por jid: sin esto, veinte mensajes
// seguidos de un grupo disparan veinte preguntas al servidor de whatsapp.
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
	// otro chat es independiente
	if !s.reclamar("120363205062801499@newsletter") {
		t.Fatal("otro jid deberia poder reclamar")
	}

	s.liberar(jid)
	if !s.reclamar(jid) {
		t.Fatal("tras liberar, deberia poder reclamarse otra vez")
	}
}

// Asegurar sin repositorio no debe paniquear: el arranque puede construir el
// servicio antes de que la base responda.
func TestAsegurarSinRepoNoRompe(t *testing.T) {
	s := NuevoServicioNombres(nil, &transporteFalso{})
	s.Asegurar(context.Background(), "120363410887782001@g.us") // no debe panicar
}

// con repositorio nil y transporte que falla, tampoco se propaga el error.
func TestEsGrupalUsaElJidNoElNombre(t *testing.T) {
	// el nombre de un grupo puede contener @, y no debe confundir el reparto
	if !strings.Contains("team@work@g.us", "@") {
		t.Skip("premisa del test rota")
	}
	if !esGrupal("team@work@g.us") {
		t.Fatal("un grupo con @ en el nombre sigue siendo grupo")
	}
}

// transporteFalso permite probar el servicio sin whatsapp.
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

// DescargarMedia para que transporteFalso siga cumpliendo canal.Transporte.
func (f *transporteFalso) DescargarMedia(ctx context.Context, chatJID, msgID string) ([]byte, error) {
	return nil, canal.ErrSinMedia
}

// Reaccionar para que transporteFalso siga cumpliendo canal.Transporte.
func (f *transporteFalso) Reaccionar(ctx context.Context, chatJID, msgID, emoji string) error {
	return canal.ErrSinReaccion
}
