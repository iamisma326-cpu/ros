package herramientas

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ros/backend/interno/modelos"
	"ros/backend/interno/servicios"
)

// tareasFalsas imita al servicio, no al repositorio: es lo que la herramienta
// ve. Guarda el uuid del negocio aparte porque el id interno es cosa del repo.
type tareasFalsas struct {
	tareas    []modelos.Tarea
	negocios  map[int64]string
	siguiente int64
}

func nuevasTareas() *tareasFalsas {
	return &tareasFalsas{siguiente: 1, negocios: map[int64]string{}}
}

func (t *tareasFalsas) Crear(_ context.Context, entrada servicios.NuevaTarea) (modelos.Tarea, error) {
	if entrada.Titulo == "" {
		return modelos.Tarea{}, servicios.ErrTareaSinTitulo
	}
	ta := modelos.Tarea{
		ID:          t.siguiente,
		Titulo:      entrada.Titulo,
		Detalle:     entrada.Detalle,
		Estado:      modelos.TareaPendiente,
		Origen:      entrada.Origen,
		Vence:       entrada.Vence,
		Recurrencia: entrada.Recurrencia,
	}
	if ta.Recurrencia == "" {
		ta.Recurrencia = modelos.RecurrenciaNinguna
	}
	if entrada.NegocioUUID != "" {
		id := t.siguiente
		ta.NegocioID = &id
		t.negocios[id] = entrada.NegocioUUID
	}
	t.siguiente++
	t.tareas = append(t.tareas, ta)
	return ta, nil
}

func (t *tareasFalsas) Listar(_ context.Context, soloAbiertas bool, _ int) ([]modelos.Tarea, error) {
	salida := []modelos.Tarea{}
	for _, ta := range t.tareas {
		if soloAbiertas && ta.Estado != modelos.TareaPendiente && ta.Estado != modelos.TareaEnCurso {
			continue
		}
		salida = append(salida, ta)
	}
	return salida, nil
}

func (t *tareasFalsas) DelNegocio(_ context.Context, negocio string, soloAbiertas bool, _ int) ([]modelos.Tarea, error) {
	salida := []modelos.Tarea{}
	for _, ta := range t.tareas {
		if ta.NegocioID == nil || t.negocios[*ta.NegocioID] != negocio {
			continue
		}
		if soloAbiertas && ta.Estado != modelos.TareaPendiente && ta.Estado != modelos.TareaEnCurso {
			continue
		}
		salida = append(salida, ta)
	}
	return salida, nil
}

func (t *tareasFalsas) Terminar(_ context.Context, id int64, _ string) (modelos.Tarea, error) {
	for i := range t.tareas {
		if t.tareas[i].ID != id {
			continue
		}
		if t.tareas[i].Estado == modelos.TareaHecha || t.tareas[i].Estado == modelos.TareaCancelada {
			return modelos.Tarea{}, servicios.ErrTareaCerrada
		}
		// una recurrente sigue abierta, como en el servicio de verdad
		if t.tareas[i].Recurrencia != modelos.RecurrenciaNinguna {
			t.tareas[i].Estado = modelos.TareaPendiente
			return t.tareas[i], nil
		}
		t.tareas[i].Estado = modelos.TareaHecha
		return t.tareas[i], nil
	}
	return modelos.Tarea{}, servicios.ErrTareaNoExiste
}

func (t *tareasFalsas) Cancelar(_ context.Context, id int64) (modelos.Tarea, error) {
	for i := range t.tareas {
		if t.tareas[i].ID == id {
			t.tareas[i].Estado = modelos.TareaCancelada
			return t.tareas[i], nil
		}
	}
	return modelos.Tarea{}, servicios.ErrTareaNoExiste
}

func (t *tareasFalsas) TareaPorID(_ context.Context, _ string, id int64) (modelos.Tarea, error) {
	for _, ta := range t.tareas {
		if ta.ID == id {
			return ta, nil
		}
	}
	return modelos.Tarea{}, os.ErrNotExist
}

type observacionesFalsas struct {
	guardadas []modelos.ObservacionProgramacion
}

func (o *observacionesFalsas) GuardarObservacion(_ context.Context, ob modelos.ObservacionProgramacion) (int64, error) {
	ob.ID = int64(len(o.guardadas) + 1)
	o.guardadas = append(o.guardadas, ob)
	return ob.ID, nil
}

func (o *observacionesFalsas) UltimaObservacion(_ context.Context, progID int64, clave string) (modelos.ObservacionProgramacion, bool, error) {
	for i := len(o.guardadas) - 1; i >= 0; i-- {
		if o.guardadas[i].ProgramacionID == progID && o.guardadas[i].Clave == clave {
			return o.guardadas[i], true, nil
		}
	}
	return modelos.ObservacionProgramacion{}, false, nil
}

func (o *observacionesFalsas) ObservacionesDeProgramacion(_ context.Context, progID int64) ([]modelos.ObservacionProgramacion, error) {
	salida := []modelos.ObservacionProgramacion{}
	for _, ob := range o.guardadas {
		if ob.ProgramacionID == progID {
			salida = append(salida, ob)
		}
	}
	return salida, nil
}

func ejecutar(t *testing.T, r *Registro, nombre, args string) string {
	t.Helper()
	salida, err := r.Ejecutar(context.Background(), nombre, json.RawMessage(args))
	if err != nil {
		t.Fatalf("%s fallo: %v", nombre, err)
	}
	return salida
}

func ejecutarError(t *testing.T, r *Registro, nombre, args string) error {
	t.Helper()
	_, err := r.Ejecutar(context.Background(), nombre, json.RawMessage(args))
	if err == nil {
		t.Fatalf("%s deberia haber fallado y devolvio nil", nombre)
	}
	return err
}

func TestElTurnoRealLlevaLasHerramientas(t *testing.T) {
	var respuesta, estado string
	registrar := RegistrarParaTurno("../../habilidades")

	r := registrar(servicios.ContextoHerramientas{
		ChatJID:          "51999999999@s.whatsapp.net",
		OwnerID:          "dueno-de-prueba",
		HiloID:           7,
		Respuesta:        &respuesta,
		Estado:           &estado,
		Programaciones:   nuevoProg(),
		Tareas:           nuevasTareas(),
		Observaciones:    &observacionesFalsas{},
		DirectorioFuente: "../../",
	})

	for _, nombre := range []string{
		"read_source", "task", "proactive_issue", "schedule_record_observation",
	} {
		hay := false
		for _, d := range r.Definiciones() {
			if d.Nombre == nombre {
				hay = true
				break
			}
		}
		if !hay {
			t.Errorf("el turno no trae %q", nombre)
		}
	}

	if _, err := r.Ejecutar(context.Background(), "schedule_list", json.RawMessage(`{}`)); err != nil {
		t.Errorf("schedule_list en un turno real fallo: %v", err)
	}
}

func TestLeerFuenteListaYLee(t *testing.T) {
	raiz := t.TempDir()
	if err := os.WriteFile(filepath.Join(raiz, "uno.go"), []byte("package x\n\nfunc hola() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx := &Contexto{DirectorioFuente: raiz}
	r := NuevoRegistro()
	RegistrarProactivas(r, ctx)

	listado := ejecutar(t, r, "read_source", `{}`)
	if !strings.Contains(listado, "uno.go") {
		t.Errorf("el listado no trae el archivo: %q", listado)
	}

	contenido := ejecutar(t, r, "read_source", `{"ruta":"uno.go"}`)
	if !strings.Contains(contenido, "3| func hola() {}") {
		t.Errorf("no vino numerado o no vino el contenido: %q", contenido)
	}
}

func TestLeerFuenteNoEscapa(t *testing.T) {
	raiz := t.TempDir()
	ctx := &Contexto{DirectorioFuente: raiz}
	r := NuevoRegistro()
	RegistrarProactivas(r, ctx)

	ejecutarError(t, r, "read_source", `{"ruta":"../../etc/passwd"}`)
	ejecutarError(t, r, "read_source", `{"ruta":"/etc/passwd"}`)
}

func TestLeerFuenteSinDirectorioSeNiega(t *testing.T) {
	r := NuevoRegistro()
	RegistrarProactivas(r, &Contexto{})

	err := ejecutarError(t, r, "read_source", `{"ruta":"x.go"}`)
	if !strings.Contains(err.Error(), "código") {
		t.Errorf("el error deberia explicar que no hay codigo: %v", err)
	}
}

func TestTareaCreaListaYTermina(t *testing.T) {
	ta := nuevasTareas()
	r := NuevoRegistro()
	RegistrarProactivas(r, &Contexto{Tareas: ta})

	creada := ejecutar(t, r, "task", `{"accion":"crear","titulo":"llamar al contador"}`)
	if !strings.Contains(creada, "llamar al contador") {
		t.Errorf("no confirmo la tarea: %q", creada)
	}

	lista := ejecutar(t, r, "task", `{"accion":"listar","abiertas":true}`)
	if !strings.Contains(lista, "llamar al contador") {
		t.Errorf("la tarea no aparece en la lista: %q", lista)
	}

	ejecutar(t, r, "task", `{"accion":"terminar","id":1}`)
	vacia := ejecutar(t, r, "task", `{"accion":"listar","abiertas":true}`)
	if !strings.Contains(vacia, "no hay tareas abiertas") {
		t.Errorf("una tarea terminada sigue abierta: %q", vacia)
	}
}

func TestTareaExigeTitulo(t *testing.T) {
	r := NuevoRegistro()
	RegistrarProactivas(r, &Contexto{Tareas: nuevasTareas()})
	ejecutarError(t, r, "task", `{"accion":"crear"}`)
}

func TestTareaAceptaIDComoTexto(t *testing.T) {
	ta := nuevasTareas()
	_, _ = ta.Crear(context.Background(), servicios.NuevaTarea{Titulo: "x"})

	r := NuevoRegistro()
	RegistrarProactivas(r, &Contexto{Tareas: ta})

	// cancelar acepta el id como texto: el modelo a veces lo manda asi
	if salida := ejecutar(t, r, "task", `{"accion":"cancelar","id":"1"}`); !strings.Contains(salida, "cancelada") {
		t.Errorf("no acepto el id como texto: %q", salida)
	}
}

func TestProblemaSeApuntaComoProactivo(t *testing.T) {
	ta := nuevasTareas()
	r := NuevoRegistro()
	RegistrarProactivas(r, &Contexto{Tareas: ta})

	ejecutar(t, r, "proactive_issue", `{"titulo":"el webhook no entrega","detalle":"3 fallos seguidos"}`)

	if len(ta.tareas) != 1 {
		t.Fatalf("esperaba una tarea y hay %d", len(ta.tareas))
	}
	if ta.tareas[0].Origen != modelos.TareaProactiva {
		t.Errorf("el origen deberia ser proactivo, es %q", ta.tareas[0].Origen)
	}
	if !strings.Contains(ta.tareas[0].Detalle, "media") {
		t.Errorf("la gravedad por defecto deberia quedar escrita: %q", ta.tareas[0].Detalle)
	}
}

func TestProblemaExigeDetalle(t *testing.T) {
	r := NuevoRegistro()
	RegistrarProactivas(r, &Contexto{Tareas: nuevasTareas()})
	ejecutarError(t, r, "proactive_issue", `{"titulo":"algo va mal"}`)
}

func TestProblemaRechazaGravedadInventada(t *testing.T) {
	r := NuevoRegistro()
	RegistrarProactivas(r, &Contexto{Tareas: nuevasTareas()})
	ejecutarError(t, r, "proactive_issue", `{"titulo":"x","detalle":"y","gravedad":"catastrofica"}`)
}

func TestObservacionDistingueCambioDePrimeraVez(t *testing.T) {
	obs := &observacionesFalsas{}
	r := NuevoRegistro()
	RegistrarProactivas(r, &Contexto{Observaciones: obs})

	primera := ejecutar(t, r, "schedule_record_observation",
		`{"programacion_id":1,"clave":"precio","valor":"100","comparar":true}`)
	if !strings.Contains(primera, "no había un valor anterior") {
		t.Errorf("la primera observacion no deberia llamarse cambio: %q", primera)
	}

	igual := ejecutar(t, r, "schedule_record_observation",
		`{"programacion_id":1,"clave":"precio","valor":"100","comparar":true}`)
	if !strings.Contains(igual, "sin cambios") {
		t.Errorf("mismo valor deberia decir sin cambios: %q", igual)
	}

	cambio := ejecutar(t, r, "schedule_record_observation",
		`{"programacion_id":1,"clave":"precio","valor":"120","comparar":true}`)
	if !strings.Contains(cambio, "CAMBIÓ") {
		t.Errorf("un valor distinto deberia avisar: %q", cambio)
	}
}

func TestObservacionValorVacioNoEsCambio(t *testing.T) {
	obs := &observacionesFalsas{}
	r := NuevoRegistro()
	RegistrarProactivas(r, &Contexto{Observaciones: obs})

	ejecutar(t, r, "schedule_record_observation",
		`{"programacion_id":1,"clave":"precio","valor":"100"}`)
	vacio := ejecutar(t, r, "schedule_record_observation",
		`{"programacion_id":1,"clave":"precio","valor":"","comparar":true}`)
	if !strings.Contains(vacio, "CAMBIÓ") {
		t.Errorf("un valor distinto si es un valor: %q", vacio)
	}
}

func TestObservacionExigeClave(t *testing.T) {
	r := NuevoRegistro()
	RegistrarProactivas(r, &Contexto{Observaciones: &observacionesFalsas{}})
	ejecutarError(t, r, "schedule_record_observation", `{"programacion_id":1,"valor":"x"}`)
}

func TestObservacionExigeProgramacion(t *testing.T) {
	r := NuevoRegistro()
	RegistrarProactivas(r, &Contexto{Observaciones: &observacionesFalsas{}})
	ejecutarError(t, r, "schedule_record_observation", `{"clave":"precio","valor":"x"}`)
}
