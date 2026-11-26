package servicios_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"ros/backend/interno/modelos"
	"ros/backend/interno/servicios"
)

// ───────────────────────── la regla de repetición ─────────────────────────

func dia(anio int, mes time.Month, d, hora int) time.Time {
	return time.Date(anio, mes, d, hora, 0, 0, 0, time.UTC)
}

func TestLaRepeticionCuentaDesdeHoyYNoDesdeLaFechaVieja(t *testing.T) {
	// una tarea semanal que venció hace tres semanas y se termina hoy: la
	// siguiente es dentro de siete días, no tres recordatorios seguidos por las
	// semanas que se saltaron
	vencida := dia(2026, time.September, 1, 23)
	ahora := dia(2026, time.September, 22, 9)

	proxima, err := servicios.ProximaRepeticion(modelos.RecurrenciaSemanal, &vencida, ahora, time.UTC)
	if err != nil {
		t.Fatalf("no pude calcular: %v", err)
	}
	if !proxima.Equal(dia(2026, time.September, 29, 23)) {
		t.Errorf("proxima = %v, esperaba el 29 (una semana despues de la ultima, no de hoy)", proxima)
	}
	if !proxima.After(ahora) {
		t.Errorf("la proxima tiene que estar en el futuro: %v", proxima)
	}
}

func TestLaRepeticionDiariaSaltaHastaElFuturo(t *testing.T) {
	vencida := dia(2025, time.January, 1, 8)
	ahora := dia(2026, time.November, 19, 10)

	proxima, err := servicios.ProximaRepeticion(modelos.RecurrenciaDiaria, &vencida, ahora, time.UTC)
	if err != nil {
		t.Fatalf("no pude calcular: %v", err)
	}
	if !proxima.After(ahora) {
		t.Errorf("proxima = %v, tiene que ser futura", proxima)
	}
	// casi dos años de vueltas: aun asi cae al dia siguiente y no en 2027
	if proxima.Sub(ahora) > 48*time.Hour {
		t.Errorf("proxima = %v, se fue demasiado lejos", proxima)
	}
}

func TestElMesRespetaElCalendario(t *testing.T) {
	casos := []struct {
		desde  time.Time
		quiero time.Time
	}{
		// 15 de enero + 1 mes = 15 de febrero, no 14
		{dia(2026, time.January, 15, 9), dia(2026, time.February, 15, 9)},
		// 31 de enero + 1 mes: febrero no tiene 31, se recorta al 28
		{dia(2026, time.January, 31, 9), dia(2026, time.February, 28, 9)},
		// año bisiesto
		{dia(2028, time.January, 31, 9), dia(2028, time.February, 29, 9)},
		// 31 de marzo + 1 mes: abril tiene 30
		{dia(2026, time.March, 31, 9), dia(2026, time.April, 30, 9)},
	}
	for _, caso := range casos {
		proxima, err := servicios.ProximaRepeticion(modelos.RecurrenciaMensual, &caso.desde, caso.desde, time.UTC)
		if err != nil {
			t.Fatalf("no pude calcular desde %v: %v", caso.desde, err)
		}
		if !proxima.Equal(caso.quiero) {
			t.Errorf("desde %v esperaba %v y dio %v", caso.desde, caso.quiero, proxima)
		}
	}
}

func TestLaRepeticionNoEntraEnBucleConLoQueNoSeRepite(t *testing.T) {
	if _, err := servicios.ProximaRepeticion(modelos.RecurrenciaNinguna, nil, time.Now(), time.UTC); err == nil {
		t.Error("'ninguna' no se repite: tiene que dar error y no la misma fecha para siempre")
	}
}

// ───────────────────────── el servicio, con un repositorio de mentira ─────────────────────────

type repoDeTareas struct {
	tareas    []modelos.Tarea
	siguiente int64
	ahora     time.Time
}

func (r *repoDeTareas) CrearTarea(_ context.Context, t modelos.Tarea) (modelos.Tarea, error) {
	r.siguiente++
	t.ID = r.siguiente
	r.tareas = append(r.tareas, t)
	return t, nil
}

func (r *repoDeTareas) ListarTareas(_ context.Context, _ string, _ string, abiertas bool, _ int) ([]modelos.Tarea, error) {
	return r.tareas, nil
}

func (r *repoDeTareas) CambiarEstadoTarea(_ context.Context, _ string, id int64, estado string) (modelos.Tarea, error) {
	for i := range r.tareas {
		if r.tareas[i].ID == id {
			r.tareas[i].Estado = estado
			return r.tareas[i], nil
		}
	}
	return modelos.Tarea{}, servicios.ErrTareaNoExiste
}

func (r *repoDeTareas) TareaPorID(_ context.Context, _ string, id int64) (modelos.Tarea, error) {
	for _, t := range r.tareas {
		if t.ID == id {
			return t, nil
		}
	}
	return modelos.Tarea{}, servicios.ErrTareaNoExiste
}

func (r *repoDeTareas) TareasDeNegocio(_ context.Context, _ string, _ int64, _ bool, _ int) ([]modelos.Tarea, error) {
	return r.tareas, nil
}

func (r *repoDeTareas) TareasDeContacto(_ context.Context, _, _ string, _ bool, _ int) ([]modelos.Tarea, error) {
	return r.tareas, nil
}

func (r *repoDeTareas) TareasPorRecordar(_ context.Context, ahora time.Time, _ int) ([]modelos.Tarea, error) {
	var salida []modelos.Tarea
	for _, t := range r.tareas {
		if t.Recordada == nil && t.Vence != nil && t.Vence.Before(ahora) &&
			(t.Estado == modelos.TareaPendiente || t.Estado == modelos.TareaEnCurso) {
			salida = append(salida, t)
		}
	}
	return salida, nil
}

func (r *repoDeTareas) MarcarTareaRecordada(_ context.Context, id int64, cuando time.Time) error {
	for i := range r.tareas {
		if r.tareas[i].ID == id {
			r.tareas[i].Recordada = &cuando
		}
	}
	return nil
}

func (r *repoDeTareas) RodarTarea(_ context.Context, _ string, id int64, vence time.Time) (modelos.Tarea, error) {
	for i := range r.tareas {
		if r.tareas[i].ID == id {
			r.tareas[i].Vence = &vence
			r.tareas[i].Recordada = nil
			r.tareas[i].Estado = modelos.TareaPendiente
			return r.tareas[i], nil
		}
	}
	return modelos.Tarea{}, servicios.ErrTareaNoExiste
}

func (r *repoDeTareas) CambiarTarea(_ context.Context, _ string, id int64, titulo, detalle string,
	vence *time.Time, recurrencia string) (modelos.Tarea, error) {
	for i := range r.tareas {
		if r.tareas[i].ID == id {
			r.tareas[i].Titulo = titulo
			r.tareas[i].Detalle = detalle
			r.tareas[i].Vence = vence
			r.tareas[i].Recurrencia = recurrencia
			return r.tareas[i], nil
		}
	}
	return modelos.Tarea{}, servicios.ErrTareaNoExiste
}

func servicioDeTareasDePrueba(ahora time.Time) (*servicios.ServicioTareas, *repoDeTareas) {
	repo := &repoDeTareas{ahora: ahora}
	servicio := servicios.NuevoServicioTareas(repo, nil, "dueno", "time.UTC")
	servicio.Ahora = func() time.Time { return ahora }
	return servicio, repo
}

func TestTerminarUnaTareaQueSeRepiteNoLaCierra(t *testing.T) {
	ahora := dia(2026, time.September, 22, 9)
	servicio, repo := servicioDeTareasDePrueba(ahora)
	vence := dia(2026, time.September, 22, 23)

	creada, err := servicio.Crear(context.Background(), servicios.NuevaTarea{
		Titulo: "llamar a la clinica", Vence: &vence, Recurrencia: modelos.RecurrenciaSemanal,
	})
	if err != nil {
		t.Fatalf("no pude crear: %v", err)
	}

	terminada, err := servicio.Terminar(context.Background(), creada.ID, "dueno")
	if err != nil {
		t.Fatalf("no pude terminar: %v", err)
	}
	if terminada.Estado != modelos.TareaPendiente {
		t.Errorf("estado = %q: una tarea que se repite no se cierra", terminada.Estado)
	}
	if terminada.Vence == nil || !terminada.Vence.Equal(dia(2026, time.September, 29, 23)) {
		t.Errorf("vence = %v, esperaba el 29", terminada.Vence)
	}
	if terminada.Recordada != nil {
		t.Error("la tarea rodada no puede quedar marcada como recordada: el aviso de la proxima vez se perderia")
	}
	if len(repo.tareas) != 1 {
		t.Errorf("se creo otra tarea en vez de rodar la misma: hay %d", len(repo.tareas))
	}
}

func TestTerminarUnaTareaNormalLaCierra(t *testing.T) {
	ahora := dia(2026, time.September, 22, 9)
	servicio, _ := servicioDeTareasDePrueba(ahora)
	vence := dia(2026, time.September, 22, 23)

	creada, _ := servicio.Crear(context.Background(), servicios.NuevaTarea{Titulo: "mandar la cotizacion", Vence: &vence})
	terminada, err := servicio.Terminar(context.Background(), creada.ID, "dueno")
	if err != nil {
		t.Fatalf("no pude terminar: %v", err)
	}
	if terminada.Estado != modelos.TareaHecha {
		t.Errorf("estado = %q, esperaba hecha", terminada.Estado)
	}
}

func TestNoSeCreaUnaRepeticionSinFecha(t *testing.T) {
	servicio, _ := servicioDeTareasDePrueba(time.Now())
	_, err := servicio.Crear(context.Background(), servicios.NuevaTarea{
		Titulo: "sin fecha", Recurrencia: modelos.RecurrenciaDiaria,
	})
	if err == nil {
		t.Fatal("una tarea diaria sin fecha no se puede repetir: tenia que fallar")
	}
	if !strings.Contains(err.Error(), "fecha") {
		t.Errorf("el error deberia hablar de la fecha: %v", err)
	}
}

func TestNoSeCreaUnaTareaSinTituloNiConRecurrenciaInventada(t *testing.T) {
	servicio, _ := servicioDeTareasDePrueba(time.Now())
	if _, err := servicio.Crear(context.Background(), servicios.NuevaTarea{Titulo: "   "}); err == nil {
		t.Error("una tarea sin titulo no sirve para nada")
	}
	vence := time.Now().Add(time.Hour)
	_, err := servicio.Crear(context.Background(), servicios.NuevaTarea{
		Titulo: "x", Vence: &vence, Recurrencia: "cada luna llena",
	})
	if err == nil {
		t.Error("la recurrencia inventada tenia que fallar")
	}
}

func TestTerminarDosVecesFalla(t *testing.T) {
	servicio, _ := servicioDeTareasDePrueba(time.Now())
	creada, _ := servicio.Crear(context.Background(), servicios.NuevaTarea{Titulo: "x"})
	if _, err := servicio.Terminar(context.Background(), creada.ID, "dueno"); err != nil {
		t.Fatalf("la primera vez tenia que funcionar: %v", err)
	}
	if _, err := servicio.Terminar(context.Background(), creada.ID, "dueno"); err == nil {
		t.Error("terminar dos veces la misma tarea tiene que fallar, no dar por bueno")
	}
}

// ───────────────────────── el texto del aviso ─────────────────────────

func TestElAvisoNombraLasTareasYNoSeVuelveUnMuro(t *testing.T) {
	ahora := dia(2026, time.September, 22, 9)
	vencida := dia(2026, time.September, 15, 23)
	var tareas []modelos.Tarea
	for i := 1; i <= 14; i++ {
		v := vencida
		tareas = append(tareas, modelos.Tarea{ID: int64(i), Titulo: "tarea " + string(rune('a'+i)), Vence: &v})
	}

	texto := servicios.InstruccionDeVencidas(tareas, ahora, time.UTC)

	if !strings.Contains(texto, "tarea b") {
		t.Errorf("no nombra las tareas:\n%s", texto)
	}
	if !strings.Contains(texto, "4 más") {
		t.Errorf("con 14 tareas y tope de 10 tiene que decir cuantas quedan:\n%s", texto)
	}
	if strings.Contains(texto, "tarea o") {
		t.Errorf("nombró mas de 10:\n%s", texto)
	}
	// del 15 al 22 van siete dias de calendario
	if !strings.Contains(texto, "hace 7 días") {
		t.Errorf("no dice cuanto llevan vencidas:\n%s", texto)
	}
	if !strings.Contains(texto, "No escribas a ningún cliente") {
		t.Errorf("el aviso tiene que dejar claro que no se le escribe al cliente:\n%s", texto)
	}
}

func TestElAvisoDistingueHoyDeAyer(t *testing.T) {
	ahora := dia(2026, time.September, 22, 9)
	hoy := dia(2026, time.September, 22, 8)
	ayer := dia(2026, time.September, 21, 20)

	texto := servicios.InstruccionDeVencidas([]modelos.Tarea{
		{ID: 1, Titulo: "una", Vence: &hoy},
		{ID: 2, Titulo: "otra", Vence: &ayer},
	}, ahora, time.UTC)

	if !strings.Contains(texto, "venció hoy") {
		t.Errorf("falta el caso de hoy:\n%s", texto)
	}
	if !strings.Contains(texto, "venció ayer") {
		t.Errorf("falta el caso de ayer:\n%s", texto)
	}
}
