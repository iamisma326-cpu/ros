package herramientas

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"ros/backend/interno/canal"
	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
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
		ChatJID: "j@s.whatsapp.net", Canal: modelos.CanalWeb, Respuesta: &resp, Estado: &estado,
		Programaciones: p, OwnerID: "dueno", HiloID: 7, Zona: "America/Lima",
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

func TestCrearUnaVezConCuando(t *testing.T) {
	p := nuevoProg()
	r := NuevoRegistro()
	RegistrarProgramaciones(r, ctxProg(p))

	lima, _ := time.LoadLocation("America/Lima")
	cuando := time.Now().In(lima).Add(3 * time.Hour).Format("2006-01-02 15:04")
	salida, err := r.Ejecutar(context.Background(), "schedule_create", json.RawMessage(`{
		"nombre":"llamar a Ana","instruccion":"recuérdame llamar a Ana","cuando":"`+cuando+`","zona":"America/Lima"}`))
	if err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if len(p.creadas) != 1 {
		t.Fatalf("creadas=%d", len(p.creadas))
	}
	c := p.creadas[0]
	if c.Tipo != modelos.TipoUnaVez || c.Cron != "" || c.RunAt == nil {
		t.Errorf("no es una vez: tipo=%q cron=%q runAt=%v", c.Tipo, c.Cron, c.RunAt)
	}
	if !strings.Contains(salida, "llamar a Ana") {
		t.Errorf("salida=%q", salida)
	}
}

func TestCrearUnaVezEnMinutos(t *testing.T) {
	p := nuevoProg()
	r := NuevoRegistro()
	RegistrarProgramaciones(r, ctxProg(p))

	antes := time.Now()
	if _, err := r.Ejecutar(context.Background(), "schedule_create", json.RawMessage(`{
		"nombre":"aviso","instruccion":"avísame","en_minutos":2}`)); err != nil {
		t.Fatalf("fallo: %v", err)
	}
	c := p.creadas[0]
	if c.Tipo != modelos.TipoUnaVez || c.RunAt == nil {
		t.Fatalf("no es una vez: %+v", c)
	}
	if c.RunAt.Before(antes.Add(time.Minute)) || c.RunAt.After(antes.Add(3*time.Minute)) {
		t.Errorf("runAt=%s no está a 2 minutos", c.RunAt)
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
		"schedule_list", "schedule_create", "schedule_message", "schedule_update", "schedule_pause",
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
	if len(queridas) != 15 {
		t.Errorf("esperaba 15 herramientas, la lista tiene %d", len(queridas))
	}
}

type waConNumero struct {
	envios
	numero string
}

func (w *waConNumero) Estado() canal.Estado {
	return canal.Estado{Vinculado: true, Conectado: true, Numero: w.numero}
}

func TestProgramarMensajeAMiNumero(t *testing.T) {
	p := nuevoProg()
	ctx := ctxProg(p)
	ctx.WA = &waConNumero{numero: "51934707514"}
	r := NuevoRegistro()
	RegistrarProgramaciones(r, ctx)

	if _, err := r.Ejecutar(context.Background(), "schedule_message", json.RawMessage(`{
		"para":"mi","texto":"hola, es un recordatorio","en_minutos":2}`)); err != nil {
		t.Fatalf("fallo: %v", err)
	}
	if len(p.creadas) != 1 {
		t.Fatalf("creadas=%d", len(p.creadas))
	}
	c := p.creadas[0]
	if c.ChatJID != "51934707514@s.whatsapp.net" {
		t.Errorf("destino=%q", c.ChatJID)
	}
	if c.Tipo != modelos.TipoUnaVez || c.RunAt == nil || c.Instruccion != "hola, es un recordatorio" {
		t.Errorf("programacion=%+v", c)
	}
}

func TestProgramarMensajeAnualParaCumpleanos(t *testing.T) {
	p := nuevoProg()
	ctx := ctxProg(p)
	ctx.WA = &waConNumero{numero: "51934707514"}
	r := NuevoRegistro()
	RegistrarProgramaciones(r, ctx)

	if _, err := r.Ejecutar(context.Background(), "schedule_message", json.RawMessage(`{
		"para":"mi","texto":"Hoy cumple años Ana","cuando":"2030-08-20 09:00","repetir":"anual"}`)); err != nil {
		t.Fatalf("fallo: %v", err)
	}
	c := p.creadas[0]
	if c.Tipo != modelos.TipoRepetida {
		t.Errorf("tipo=%q, esperaba repetida", c.Tipo)
	}
	if c.Cron != "0 9 20 8 *" {
		t.Errorf("cron=%q, esperaba 0 9 20 8 *", c.Cron)
	}
	if c.RunAt != nil {
		t.Errorf("un mensaje anual no debe tener run_at: %v", c.RunAt)
	}
	if c.ChatJID != "51934707514@s.whatsapp.net" || c.Proxima.Year() != 2030 ||
		c.Proxima.Month() != time.August || c.Proxima.Day() != 20 {
		t.Errorf("programacion anual mal calculada: %+v", c)
	}
}

func TestProgramarMensajeConFechaSinAnio(t *testing.T) {
	p := nuevoProg()
	ctx := ctxProg(p)
	ctx.WA = &waConNumero{numero: "51934707514"}
	r := NuevoRegistro()
	RegistrarProgramaciones(r, ctx)

	if _, err := r.Ejecutar(context.Background(), "schedule_message", json.RawMessage(`{
		"para":"mi","texto":"Cumple de Ana","cuando":"08-20 09:00","repetir":"anual"}`)); err != nil {
		t.Fatalf("fallo: %v", err)
	}
	c := p.creadas[0]
	if c.Cron != "0 9 20 8 *" || c.Proxima.Month() != time.August {
		t.Errorf("cron=%q proxima=%s", c.Cron, c.Proxima)
	}
}

func TestProgramarMensajeRechazaGrupoYNumeroLocal(t *testing.T) {
	p := nuevoProg()
	ctx := ctxProg(p)
	ctx.WA = &waConNumero{numero: "51934707514"}
	r := NuevoRegistro()
	RegistrarProgramaciones(r, ctx)

	if _, err := r.Ejecutar(context.Background(), "schedule_message", json.RawMessage(`{
		"para":"120363000000000000@g.us","texto":"hola","en_minutos":1}`)); err == nil {
		t.Fatal("debería rechazar un grupo")
	}
	if _, err := r.Ejecutar(context.Background(), "schedule_message", json.RawMessage(`{
		"para":"934707514","texto":"hola","en_minutos":1}`)); err == nil ||
		!strings.Contains(err.Error(), "+51") {
		t.Fatalf("un número local debe pedir código de país; err=%v", err)
	}
}

func TestProgramarMensajeSoloDesdeLaWeb(t *testing.T) {
	p := nuevoProg()
	ctx := ctxProg(p)
	ctx.Canal = modelos.CanalWhatsApp
	ctx.ChatJID = "51999888777@s.whatsapp.net"
	r := NuevoRegistro()
	RegistrarProgramaciones(r, ctx)

	if _, err := r.Ejecutar(context.Background(), "schedule_message", json.RawMessage(`{
		"para":"+51934707514","texto":"hola","en_minutos":1}`)); err == nil {
		t.Fatal("no debería programar a terceros desde WhatsApp")
	}
}
