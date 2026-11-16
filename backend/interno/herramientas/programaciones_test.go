// las cuatro herramientas de programacion, contra un almacen de mentira.
package herramientas

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"crm-wa/backend/interno/modelos"
	"crm-wa/backend/interno/repositorios"
)

type progFalso struct {
	porID    map[int64]modelos.Programacion
	creadas  []modelos.Programacion
	revision int64
}

func nuevoProg() *progFalso {
	return &progFalso{porID: map[int64]modelos.Programacion{}, revision: 1}
}

func (p *progFalso) CrearProgramacion(_ context.Context, pr modelos.Programacion) (int64, error) {
	id := int64(len(p.creadas) + 1)
	pr.ID = id
	pr.Revision = 1
	p.creadas = append(p.creadas, pr)
	p.porID[id] = pr
	return id, nil
}

func (p *progFalso) ProgramacionesDeHilo(_ context.Context, _ string, hiloID int64) ([]modelos.Programacion, error) {
	salida := []modelos.Programacion{}
	for _, pr := range p.porID {
		if pr.HiloID == hiloID {
			salida = append(salida, pr)
		}
	}
	return salida, nil
}

func (p *progFalso) ProgramacionPorID(_ context.Context, id int64) (modelos.Programacion, error) {
	pr, hay := p.porID[id]
	if !hay {
		return pr, repositorios.ErrProgramacionNoExiste
	}
	return pr, nil
}

func (p *progFalso) ActualizarProgramacion(_ context.Context, id, rev int64, instr, cron, zona string, _ time.Time) error {
	pr, hay := p.porID[id]
	if !hay {
		return repositorios.ErrProgramacionNoExiste
	}
	if pr.Revision != rev {
		return repositorios.ErrRevisionVieja
	}
	if instr != "" {
		pr.Instruccion = instr
	}
	if cron != "" {
		pr.Cron = cron
	}
	pr.Revision++
	p.porID[id] = pr
	return nil
}

func (p *progFalso) PausarProgramacion(_ context.Context, id int64, pausar bool) error {
	pr, hay := p.porID[id]
	if !hay {
		return repositorios.ErrProgramacionNoExiste
	}
	if pausar {
		pr.Estado = modelos.ProgramacionPausada
	} else {
		pr.Estado = modelos.ProgramacionActiva
	}
	p.porID[id] = pr
	return nil
}

func ctxProg(p *progFalso) *Contexto {
	resp, estado := "", ""
	return &Contexto{
		ChatJID: "j@s.whatsapp.net", Respuesta: &resp, Estado: &estado,
		Programaciones: p, OwnerID: "dueno", HiloID: 7,
	}
}

func TestCrearProgramacionHerramienta(t *testing.T) {
	p := nuevoProg()
	r := NuevoRegistro()
	RegistrarProgramaciones(r, ctxProg(p))

	salida, err := r.Ejecutar(context.Background(), "schedule_create", json.RawMessage(`{
		"nombre":"resumen matutino","instruccion":"resume lo que llegó anoche",
		"cron":"0 8 * * *","zona":"America/Lima"}`))
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if len(p.creadas) != 1 {
		t.Fatalf("creadas=%d", len(p.creadas))
	}
	c := p.creadas[0]
	if c.Cron != "0 8 * * *" || c.Zona != "America/Lima" {
		t.Errorf("cron=%q zona=%q", c.Cron, c.Zona)
	}
	if c.Tipo != modelos.TipoRepetida {
		t.Errorf("tipo=%q", c.Tipo)
	}
	if c.HiloID != 7 {
		t.Errorf("hilo=%d", c.HiloID)
	}
	if !strings.Contains(salida, "creada #1") {
		t.Errorf("salida=%q", salida)
	}
}

func TestCrearConCronMaloFalla(t *testing.T) {
	p := nuevoProg()
	r := NuevoRegistro()
	RegistrarProgramaciones(r, ctxProg(p))

	_, err := r.Ejecutar(context.Background(), "schedule_create", json.RawMessage(`{
		"nombre":"x","instruccion":"y","cron":"cada rato","zona":"America/Lima"}`))
	if err == nil {
		t.Fatal("deberia rechazar el cron")
	}
	// y no debe haber guardado nada
	if len(p.creadas) != 0 {
		t.Error("guardo una programacion con cron invalido")
	}
}

func TestCrearConZonaMalaFalla(t *testing.T) {
	p := nuevoProg()
	r := NuevoRegistro()
	RegistrarProgramaciones(r, ctxProg(p))

	_, err := r.Ejecutar(context.Background(), "schedule_create", json.RawMessage(`{
		"nombre":"x","instruccion":"y","cron":"0 8 * * *","zona":"Marte/Olympus"}`))
	if err == nil {
		t.Fatal("deberia rechazar la zona")
	}
}

func TestCrearUnaVez(t *testing.T) {
	p := nuevoProg()
	r := NuevoRegistro()
	RegistrarProgramaciones(r, ctxProg(p))

	if _, err := r.Ejecutar(context.Background(), "schedule_create", json.RawMessage(`{
		"nombre":"recordatorio","instruccion":"avisa","cron":"0 8 * * *",
		"zona":"America/Lima","una_vez":true}`)); err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if p.creadas[0].Tipo != modelos.TipoUnaVez {
		t.Errorf("tipo=%q", p.creadas[0].Tipo)
	}
}

func TestListarSinNadaEsHonesto(t *testing.T) {
	p := nuevoProg()
	r := NuevoRegistro()
	RegistrarProgramaciones(r, ctxProg(p))

	salida, err := r.Ejecutar(context.Background(), "schedule_list", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if !strings.Contains(salida, "no hay ninguna") {
		t.Errorf("salida=%q", salida)
	}
}

func TestListarMuestraRevision(t *testing.T) {
	p := nuevoProg()
	p.porID[1] = modelos.Programacion{
		ID: 1, HiloID: 7, Nombre: "x", Cron: "0 8 * * *", Zona: "America/Lima",
		Tipo: modelos.TipoRepetida, Estado: modelos.ProgramacionActiva, Revision: 3,
	}
	r := NuevoRegistro()
	RegistrarProgramaciones(r, ctxProg(p))

	salida, err := r.Ejecutar(context.Background(), "schedule_list", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	// sin la revision el modelo no puede editar sin pisar
	if !strings.Contains(salida, "rev 3") {
		t.Errorf("la salida no trae la revision: %q", salida)
	}
}

func TestEditarConRevisionCorrecta(t *testing.T) {
	p := nuevoProg()
	p.porID[1] = modelos.Programacion{
		ID: 1, HiloID: 7, Nombre: "x", Instruccion: "vieja",
		Cron: "0 8 * * *", Zona: "America/Lima", Revision: 1,
	}
	r := NuevoRegistro()
	RegistrarProgramaciones(r, ctxProg(p))

	if _, err := r.Ejecutar(context.Background(), "schedule_update",
		json.RawMessage(`{"id":1,"revision":1,"instruccion":"nueva"}`)); err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if p.porID[1].Instruccion != "nueva" {
		t.Error("no se actualizo")
	}
}

// con una revision vieja no se pisa el cambio de otro.
func TestEditarConRevisionViejaNoPisa(t *testing.T) {
	p := nuevoProg()
	p.porID[1] = modelos.Programacion{
		ID: 1, HiloID: 7, Instruccion: "original", Cron: "0 8 * * *",
		Zona: "America/Lima", Revision: 5,
	}
	r := NuevoRegistro()
	RegistrarProgramaciones(r, ctxProg(p))

	salida, err := r.Ejecutar(context.Background(), "schedule_update",
		json.RawMessage(`{"id":1,"revision":2,"instruccion":"pisada"}`))
	if err != nil {
		t.Fatalf("no deberia fallar: %v", err)
	}
	if p.porID[1].Instruccion != "original" {
		t.Error("se pisó un cambio mas nuevo")
	}
	if !strings.Contains(salida, "cambió") {
		t.Errorf("salida=%q", salida)
	}
}

func TestPausarYReanudar(t *testing.T) {
	p := nuevoProg()
	p.porID[1] = modelos.Programacion{ID: 1, HiloID: 7, Estado: modelos.ProgramacionActiva}
	r := NuevoRegistro()
	RegistrarProgramaciones(r, ctxProg(p))

	if _, err := r.Ejecutar(context.Background(), "schedule_pause",
		json.RawMessage(`{"id":1}`)); err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if p.porID[1].Estado != modelos.ProgramacionPausada {
		t.Errorf("estado=%q", p.porID[1].Estado)
	}

	if _, err := r.Ejecutar(context.Background(), "schedule_pause",
		json.RawMessage(`{"id":1,"reanudar":true}`)); err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if p.porID[1].Estado != modelos.ProgramacionActiva {
		t.Errorf("estado=%q", p.porID[1].Estado)
	}
}

// el id puede llegar como numero o como texto.
func TestIdComoTexto(t *testing.T) {
	p := nuevoProg()
	p.porID[3] = modelos.Programacion{ID: 3, HiloID: 7, Estado: modelos.ProgramacionActiva}
	r := NuevoRegistro()
	RegistrarProgramaciones(r, ctxProg(p))

	if _, err := r.Ejecutar(context.Background(), "schedule_pause",
		json.RawMessage(`{"id":"3"}`)); err != nil {
		t.Fatalf("deberia aceptar el id como texto: %v", err)
	}
	if p.porID[3].Estado != modelos.ProgramacionPausada {
		t.Error("no se pauso")
	}
}

// sin hilo no se puede programar: una programacion sin chat no tiene a quien
// hablarle.
func TestSinHiloNoPrograma(t *testing.T) {
	p := nuevoProg()
	ctx := ctxProg(p)
	ctx.HiloID = 0
	r := NuevoRegistro()
	RegistrarProgramaciones(r, ctx)

	_, err := r.Ejecutar(context.Background(), "schedule_create", json.RawMessage(`{
		"nombre":"x","instruccion":"y","cron":"0 8 * * *","zona":"America/Lima"}`))
	if err == nil {
		t.Fatal("deberia fallar sin hilo")
	}
}

// el registro de fase 6 tiene las catorce herramientas.
func TestRegistroFase6Completo(t *testing.T) {
	r := NuevoRegistro()
	ctx := ctxProg(nuevoProg())
	ctx.Memoria = nuevoAlmacen()
	RegistrarPrioritarias(r, ctx)
	RegistrarMemoria(r, ctx)
	RegistrarProgramaciones(r, ctx)

	queridas := []string{
		"send_message", "ask_user", "react_to_message", "set_status", "skills",
		"memory_learn", "memory_find", "memory_forget", "memory_control", "memory_read",
		"schedule_list", "schedule_create", "schedule_update", "schedule_pause",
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
	if len(queridas) != 14 {
		t.Errorf("esperaba 14 herramientas, la lista tiene %d", len(queridas))
	}
}
