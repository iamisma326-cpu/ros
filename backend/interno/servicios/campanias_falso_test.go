package servicios_test

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"

	"ros/backend/interno/repositorios"
)

// repoCampaniasFalso imita lo justo de RepositorioCampanias para poder probar
// las reglas de la campania sin base.
//
// Imita de verdad: PendientesEntrega devuelve solo pendientes y como mucho los
// que se piden, MarcarDestinatario aplica el parche con las mismas reglas de
// punteros, y CuentasDe se calcula contando filas. Un doble que dice que si a
// todo convierte estos tests en una ceremonia.
type repoCampaniasFalso struct {
	campanias     map[uuid.UUID]*repositorios.Campania
	destinatarios map[int64][]*repositorios.Destinatario
	// candidatos es lo que devuelve Candidatos: la audiencia que el test arma
	candidatos  []repositorios.ContactoDeCampania
	siguienteID int64
	// filtrosPedidos guarda con que filtros se pregunto, para comprobar que el
	// servicio no consulta antes de validar
	filtrosPedidos []repositorios.FiltrosDeAudiencia
}

func nuevoRepoCampaniasFalso() *repoCampaniasFalso {
	return &repoCampaniasFalso{
		campanias:     map[uuid.UUID]*repositorios.Campania{},
		destinatarios: map[int64][]*repositorios.Destinatario{},
	}
}

func (f *repoCampaniasFalso) agregarCampania(c repositorios.Campania) repositorios.Campania {
	if c.UUID == uuid.Nil {
		c.UUID = uuid.New()
	}
	if c.ID == 0 {
		f.siguienteID++
		c.ID = f.siguienteID
	}
	if c.Estado == "" {
		c.Estado = repositorios.CampaniaBorrador
	}
	if c.PorMinuto == 0 {
		c.PorMinuto = 6
	}
	copia := c
	f.campanias[c.UUID] = &copia
	return copia
}

func (f *repoCampaniasFalso) agregarDestinatarios(envioID int64, filas ...repositorios.Destinatario) {
	for _, d := range filas {
		f.siguienteID++
		d.ID = f.siguienteID
		copia := d
		f.destinatarios[envioID] = append(f.destinatarios[envioID], &copia)
	}
}

func (f *repoCampaniasFalso) Campanias(context.Context, string) ([]repositorios.Campania, error) {
	salida := make([]repositorios.Campania, 0, len(f.campanias))
	for _, c := range f.campanias {
		salida = append(salida, *c)
	}
	sort.Slice(salida, func(i, j int) bool { return salida[i].ID < salida[j].ID })
	return salida, nil
}

func (f *repoCampaniasFalso) CampaniaPorUUID(_ context.Context, _ string, id uuid.UUID) (repositorios.Campania, error) {
	c, ok := f.campanias[id]
	if !ok {
		return repositorios.Campania{}, repositorios.ErrCampaniaNoExiste
	}
	copia := *c
	copia.Cuentas = f.cuentas(copia.ID)
	return copia, nil
}

func (f *repoCampaniasFalso) CrearCampania(_ context.Context, c repositorios.Campania) (repositorios.Campania, error) {
	creada := f.agregarCampania(c)
	return creada, nil
}

func (f *repoCampaniasFalso) CambiarCampania(_ context.Context, _ string, id uuid.UUID,
	c repositorios.CambioCampania) (repositorios.Campania, error) {
	actual, ok := f.campanias[id]
	if !ok {
		return repositorios.Campania{}, repositorios.ErrCampaniaNoExiste
	}
	if c.Nombre != nil {
		actual.Nombre = *c.Nombre
	}
	if c.Plantilla != nil {
		actual.Plantilla = *c.Plantilla
	}
	if c.Filtros != nil {
		actual.Filtros = *c.Filtros
	}
	if c.PorMinuto != nil {
		actual.PorMinuto = *c.PorMinuto
	}
	if c.Estado != nil {
		actual.Estado = *c.Estado
	}
	if c.MotivoPausa != nil {
		actual.MotivoPausa = *c.MotivoPausa
	}
	if c.FallosSeguidos != nil {
		actual.FallosSeguidos = *c.FallosSeguidos
	}
	if c.ProgramadoPara != nil {
		actual.ProgramadoPara = *c.ProgramadoPara
	}
	copia := *actual
	copia.Cuentas = f.cuentas(copia.ID)
	return copia, nil
}

func (f *repoCampaniasFalso) Candidatos(_ context.Context, filtros repositorios.FiltrosDeAudiencia, limite int) ([]repositorios.ContactoDeCampania, error) {
	f.filtrosPedidos = append(f.filtrosPedidos, filtros)
	if limite > 0 && len(f.candidatos) > limite {
		return f.candidatos[:limite], nil
	}
	return f.candidatos, nil
}

func (f *repoCampaniasFalso) ReemplazarDestinatarios(_ context.Context, envioID int64, filas []repositorios.Destinatario) error {
	f.destinatarios[envioID] = nil
	f.agregarDestinatarios(envioID, filas...)
	return nil
}

func (f *repoCampaniasFalso) Destinatarios(_ context.Context, envioID int64, estado string, _ int) ([]repositorios.Destinatario, error) {
	salida := []repositorios.Destinatario{}
	for _, d := range f.destinatarios[envioID] {
		if estado != "" && d.Estado != estado {
			continue
		}
		salida = append(salida, *d)
	}
	return salida, nil
}

func (f *repoCampaniasFalso) PendientesEntrega(_ context.Context, envioID int64, cuantos int) ([]repositorios.PendienteDeEnvio, error) {
	salida := []repositorios.PendienteDeEnvio{}
	for _, d := range f.destinatarios[envioID] {
		if len(salida) >= cuantos {
			break
		}
		if d.Estado != repositorios.DestinatarioPendiente {
			continue
		}
		// el contacto se busca en los candidatos: es de donde sale el telefono y
		// el veto, igual que en la consulta real
		var contacto repositorios.ContactoDeCampania
		for _, c := range f.candidatos {
			if c.JID == d.ContactoJID {
				contacto = c
				break
			}
		}
		salida = append(salida, repositorios.PendienteDeEnvio{ID: d.ID, ContactoDeCampania: contacto})
	}
	return salida, nil
}

func (f *repoCampaniasFalso) MarcarDestinatario(_ context.Context, id int64, c repositorios.CambioDestinatario) error {
	for _, filas := range f.destinatarios {
		for _, d := range filas {
			if d.ID != id {
				continue
			}
			if c.Estado != nil {
				d.Estado = *c.Estado
			}
			if c.Motivo != nil {
				d.MotivoExclusion = *c.Motivo
			}
			if c.MsgID != nil {
				d.MsgID = *c.MsgID
			}
			if c.Error != nil {
				d.Error = *c.Error
			}
			if c.EnviadoEn != nil {
				d.EnviadoEn = c.EnviadoEn
			}
			return nil
		}
	}
	return repositorios.ErrDestinatarioNoExiste
}

func (f *repoCampaniasFalso) EnviadosEnElUltimoMinuto(_ context.Context, envioID int64, ahora time.Time) (int, error) {
	cuantos := 0
	for _, d := range f.destinatarios[envioID] {
		if d.EnviadoEn != nil && d.EnviadoEn.After(ahora.Add(-time.Minute)) {
			cuantos++
		}
	}
	return cuantos, nil
}

func (f *repoCampaniasFalso) CuentasDe(_ context.Context, envioID int64) (repositorios.CuentasDeCampania, error) {
	return f.cuentas(envioID), nil
}

func (f *repoCampaniasFalso) cuentas(envioID int64) repositorios.CuentasDeCampania {
	var c repositorios.CuentasDeCampania
	for _, d := range f.destinatarios[envioID] {
		c.Total++
		switch d.Estado {
		case repositorios.DestinatarioPendiente:
			c.Pendientes++
		case repositorios.DestinatarioExcluido:
			c.Excluidos++
		case repositorios.DestinatarioFallido:
			c.Fallidos++
		default:
			c.Enviados++
		}
	}
	return c
}

func (f *repoCampaniasFalso) CampaniasProgramadas(_ context.Context, ahora time.Time, _ int) ([]repositorios.Campania, error) {
	salida := []repositorios.Campania{}
	for _, c := range f.campanias {
		if c.Estado == repositorios.CampaniaProgramado && c.ProgramadoPara != nil &&
			!c.ProgramadoPara.After(ahora) {
			salida = append(salida, *c)
		}
	}
	return salida, nil
}

func (f *repoCampaniasFalso) CampaniasEnCurso(context.Context) ([]repositorios.Campania, error) {
	salida := []repositorios.Campania{}
	for _, c := range f.campanias {
		if c.Estado == repositorios.CampaniaEnCurso {
			copia := *c
			copia.Cuentas = f.cuentas(copia.ID)
			salida = append(salida, copia)
		}
	}
	sort.Slice(salida, func(i, j int) bool { return salida[i].ID < salida[j].ID })
	return salida, nil
}

func (f *repoCampaniasFalso) CerrarCanceladas(_ context.Context, envioID int64) (int64, error) {
	var cuantos int64
	for _, d := range f.destinatarios[envioID] {
		if d.Estado != repositorios.DestinatarioPendiente {
			continue
		}
		d.Estado = repositorios.DestinatarioExcluido
		d.MotivoExclusion = repositorios.MotivoCancelado
		cuantos++
	}
	return cuantos, nil
}
