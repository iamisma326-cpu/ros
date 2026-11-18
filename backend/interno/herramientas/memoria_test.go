package herramientas

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

type almacenFalso struct {
	notas        map[string]modelos.Memoria
	guardado     []modelos.Memoria
	forzarUpsert bool
}

func nuevoAlmacen() *almacenFalso {
	return &almacenFalso{notas: map[string]modelos.Memoria{}}
}

func clave(area, slug string) string { return area + "/" + slug }

func (a *almacenFalso) GuardarMemoria(_ context.Context, m modelos.Memoria) (int64, error) {
	a.guardado = append(a.guardado, m)
	a.notas[clave(m.Area, m.Slug)] = m
	return int64(len(a.guardado)), nil
}

func (a *almacenFalso) BuscarMemoria(_ context.Context, _, consulta, area string, _ int) ([]modelos.Memoria, error) {
	salida := []modelos.Memoria{}
	for _, n := range a.notas {
		if area != "" && n.Area != area {
			continue
		}
		if consulta != "" && !strings.Contains(n.Texto, consulta) && !strings.Contains(n.Slug, consulta) {
			continue
		}
		salida = append(salida, n)
	}
	return salida, nil
}

func (a *almacenFalso) ArchivarMemoria(_ context.Context, _, area, slug, _, _ string) error {
	if _, hay := a.notas[clave(area, slug)]; !hay {
		return repositorios.ErrMemoriaNoExiste
	}
	delete(a.notas, clave(area, slug))
	return nil
}

func (a *almacenFalso) ContarMemoria(context.Context, string) (map[string]int, error) {
	porArea := map[string]int{}
	for _, n := range a.notas {
		porArea[n.Area]++
	}
	return porArea, nil
}

func ctxMemoria(alm *almacenFalso) *Contexto {
	resp, estado := "", ""
	return &Contexto{
		ChatJID: "j@s.whatsapp.net", Respuesta: &resp, Estado: &estado,
		Memoria: alm, OwnerID: "dueno",
	}
}

func TestAprenderGuarda(t *testing.T) {
	alm := nuevoAlmacen()
	r := NuevoRegistro()
	RegistrarMemoria(r, ctxMemoria(alm))

	if _, err := r.Ejecutar(context.Background(), "memory_learn",
		json.RawMessage(`{"area":"preferencias","slug":"cafe","texto":"le gusta el cafe sin azucar"}`)); err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if len(alm.guardado) != 1 {
		t.Fatalf("guardado=%d", len(alm.guardado))
	}
	if alm.guardado[0].Texto != "le gusta el cafe sin azucar" {
		t.Errorf("texto=%q", alm.guardado[0].Texto)
	}
	if alm.guardado[0].Estado != modelos.MemoriaObservada {
		t.Errorf("estado=%q", alm.guardado[0].Estado)
	}
}

func TestAprenderDosVecesActualiza(t *testing.T) {
	alm := nuevoAlmacen()
	r := NuevoRegistro()
	RegistrarMemoria(r, ctxMemoria(alm))

	for _, texto := range []string{"le gusta el cafe", "prefiere el te"} {
		args := `{"area":"preferencias","slug":"bebida","texto":"` + texto + `"}`
		if _, err := r.Ejecutar(context.Background(), "memory_learn", json.RawMessage(args)); err != nil {
			t.Fatalf("fallo: %v", err)
		}
	}
	if len(alm.notas) != 1 {
		t.Errorf("hay %d notas, queria 1", len(alm.notas))
	}
	if alm.notas[clave("preferencias", "bebida")].Texto != "prefiere el te" {
		t.Error("no se actualizo con el texto nuevo")
	}
}

func TestAprenderRechazaAreaInvalida(t *testing.T) {
	alm := nuevoAlmacen()
	r := NuevoRegistro()
	RegistrarMemoria(r, ctxMemoria(alm))

	_, err := r.Ejecutar(context.Background(), "memory_learn",
		json.RawMessage(`{"area":"inventada","slug":"x","texto":"y"}`))
	if err == nil {
		t.Fatal("deberia rechazar el area")
	}
	if len(alm.guardado) != 0 {
		t.Error("no deberia haber escrito nada")
	}
}

func TestAprenderRechazaSlugInvalido(t *testing.T) {
	alm := nuevoAlmacen()
	r := NuevoRegistro()
	RegistrarMemoria(r, ctxMemoria(alm))

	for _, slug := range []string{"Con Mayusculas", "con_guion_bajo", "con espacios", "--", "", "a/../b"} {
		args, _ := json.Marshal(map[string]string{"area": "preferencias", "slug": slug, "texto": "y"})
		if _, err := r.Ejecutar(context.Background(), "memory_learn", args); err == nil {
			t.Errorf("slug %q deberia rechazarse", slug)
		}
	}
}

func TestAprenderRechazaTextoVacio(t *testing.T) {
	alm := nuevoAlmacen()
	r := NuevoRegistro()
	RegistrarMemoria(r, ctxMemoria(alm))

	if _, err := r.Ejecutar(context.Background(), "memory_learn",
		json.RawMessage(`{"area":"preferencias","slug":"x","texto":"   "}`)); err == nil {
		t.Fatal("deberia rechazar un texto vacio")
	}
}

func TestBuscarSinNadaEsHonesto(t *testing.T) {
	alm := nuevoAlmacen()
	r := NuevoRegistro()
	RegistrarMemoria(r, ctxMemoria(alm))

	salida, err := r.Ejecutar(context.Background(), "memory_find", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if !strings.Contains(salida, "no encontré") {
		t.Errorf("salida=%q", salida)
	}
}

func TestBuscarEncuentra(t *testing.T) {
	alm := nuevoAlmacen()
	alm.notas[clave("preferencias", "cafe")] = modelos.Memoria{
		Area: "preferencias", Slug: "cafe", Texto: "sin azucar", Estado: modelos.MemoriaDicha,
	}
	r := NuevoRegistro()
	RegistrarMemoria(r, ctxMemoria(alm))

	salida, err := r.Ejecutar(context.Background(), "memory_find",
		json.RawMessage(`{"consulta":"azucar"}`))
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	for _, esperado := range []string{"preferencias/cafe", "sin azucar"} {
		if !strings.Contains(salida, esperado) {
			t.Errorf("falta %q en %q", esperado, salida)
		}
	}
}

func TestCorregirNotaExistente(t *testing.T) {
	alm := nuevoAlmacen()
	alm.notas[clave("preferencias", "cafe")] = modelos.Memoria{
		Area: "preferencias", Slug: "cafe", Texto: "con azucar", Estado: modelos.MemoriaDicha,
	}
	r := NuevoRegistro()
	RegistrarMemoria(r, ctxMemoria(alm))

	if _, err := r.Ejecutar(context.Background(), "memory_control",
		json.RawMessage(`{"area":"preferencias","slug":"cafe","texto":"sin azucar"}`)); err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if alm.notas[clave("preferencias", "cafe")].Texto != "sin azucar" {
		t.Error("no se corrigio")
	}
}

func TestCorregirInexistenteNoCrea(t *testing.T) {
	alm := nuevoAlmacen()
	r := NuevoRegistro()
	RegistrarMemoria(r, ctxMemoria(alm))

	salida, err := r.Ejecutar(context.Background(), "memory_control",
		json.RawMessage(`{"area":"preferencias","slug":"fantasma","texto":"x"}`))
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if len(alm.guardado) != 0 {
		t.Error("creo una nota nueva al corregir")
	}
	if !strings.Contains(salida, "no existe") {
		t.Errorf("salida=%q", salida)
	}
}

func TestOlvidarArchiva(t *testing.T) {
	alm := nuevoAlmacen()
	alm.notas[clave("rutinas", "gimnasio")] = modelos.Memoria{Area: "rutinas", Slug: "gimnasio"}
	r := NuevoRegistro()
	RegistrarMemoria(r, ctxMemoria(alm))

	if _, err := r.Ejecutar(context.Background(), "memory_forget",
		json.RawMessage(`{"area":"rutinas","slug":"gimnasio","motivo":"lo dejo"}`)); err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if _, hay := alm.notas[clave("rutinas", "gimnasio")]; hay {
		t.Error("no se archivo")
	}
}

func TestOlvidarAlgoQueNoExisteNoFalla(t *testing.T) {
	alm := nuevoAlmacen()
	r := NuevoRegistro()
	RegistrarMemoria(r, ctxMemoria(alm))

	salida, err := r.Ejecutar(context.Background(), "memory_forget",
		json.RawMessage(`{"area":"rutinas","slug":"nada"}`))
	if err != nil {
		t.Fatalf("olvidar algo inexistente no es un error: %v", err)
	}
	if !strings.Contains(salida, "no habia") {
		t.Errorf("salida=%q", salida)
	}
}

func TestResumenPorArea(t *testing.T) {
	alm := nuevoAlmacen()
	alm.notas[clave("preferencias", "a")] = modelos.Memoria{Area: "preferencias"}
	alm.notas[clave("preferencias", "b")] = modelos.Memoria{Area: "preferencias"}
	alm.notas[clave("rutinas", "c")] = modelos.Memoria{Area: "rutinas"}
	r := NuevoRegistro()
	RegistrarMemoria(r, ctxMemoria(alm))

	salida, err := r.Ejecutar(context.Background(), "memory_read", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	for _, esperado := range []string{"preferencias: 2", "rutinas: 1", "total: 3"} {
		if !strings.Contains(salida, esperado) {
			t.Errorf("falta %q en %q", esperado, salida)
		}
	}
}

func TestResumenVacioEsHonesto(t *testing.T) {
	alm := nuevoAlmacen()
	r := NuevoRegistro()
	RegistrarMemoria(r, ctxMemoria(alm))

	salida, _ := r.Ejecutar(context.Background(), "memory_read", json.RawMessage(`{}`))
	if !strings.Contains(salida, "todavía no sé nada") {
		t.Errorf("salida=%q", salida)
	}
}

func TestSinMemoriaFallaClaro(t *testing.T) {
	ctx := ctxMemoria(nil)
	r := NuevoRegistro()
	RegistrarMemoria(r, ctx)

	for _, nombre := range []string{"memory_learn", "memory_find", "memory_forget",
		"memory_control", "memory_read"} {
		args := json.RawMessage(`{"area":"preferencias","slug":"x","texto":"y"}`)
		_, err := r.Ejecutar(context.Background(), nombre, args)
		if err == nil {
			t.Errorf("%s deberia fallar sin memoria", nombre)
		}
	}
}

func TestRegistroCompleto(t *testing.T) {
	r := NuevoRegistro()
	ctx := ctxMemoria(nuevoAlmacen())
	RegistrarPrioritarias(r, ctx)
	RegistrarMemoria(r, ctx)

	queridas := []string{
		"send_message", "ask_user", "react_to_message", "set_status", "skills",
		"memory_learn", "memory_find", "memory_forget", "memory_control", "memory_read",
	}
	tiene := map[string]bool{}
	for _, n := range r.Nombres() {
		tiene[n] = true
	}
	for _, q := range queridas {
		if !tiene[q] {
			t.Errorf("falta %s", q)
		}
	}

	for _, d := range r.Definiciones() {
		if d.Esquema == nil {
			t.Errorf("%s no tiene esquema", d.Nombre)
		}
	}
}

func TestLeerNotaConcreta(t *testing.T) {
	alm := nuevoAlmacen()
	alm.notas[clave("preferencias", "cafe")] = modelos.Memoria{
		Area: "preferencias", Slug: "cafe", Texto: "lo toma sin azucar", Estado: modelos.MemoriaDicha,
	}
	r := NuevoRegistro()
	RegistrarMemoria(r, ctxMemoria(alm))

	salida, err := r.Ejecutar(context.Background(), "memory_read",
		json.RawMessage(`{"area":"preferencias","slug":"cafe"}`))
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if !strings.Contains(salida, "lo toma sin azucar") {
		t.Errorf("salida=%q", salida)
	}
}

func TestLeerNotaInexistente(t *testing.T) {
	alm := nuevoAlmacen()
	r := NuevoRegistro()
	RegistrarMemoria(r, ctxMemoria(alm))

	salida, err := r.Ejecutar(context.Background(), "memory_read",
		json.RawMessage(`{"area":"preferencias","slug":"fantasma"}`))
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if !strings.Contains(salida, "no hay ninguna nota") {
		t.Errorf("salida=%q", salida)
	}
}
