package servicios_test

import (
	"context"
	"errors"
	"sort"
	"time"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// repositorioFalso imita lo justo de RepositorioSecuencias para poder probar el
// servicio y el motor sin base.
//
// Imita de verdad, no "devuelve lo que el test quiere": el CAS de
// TomarInscripcion comprueba la fecha, InscripcionesVencidas solo devuelve las
// que ya tocan y las que no estan reclamadas, y GuardarInscripcion aplica el
// parche con las mismas reglas de punteros. Un doble que dice que si a todo
// convierte estos tests en una ceremonia.
type repositorioFalso struct {
	secuencias    map[int64]*repositorios.Secuencia
	inscripciones map[int64]*repositorios.Inscripcion
	siguienteID   int64
	// negocios es el estado del negocio de cada inscripcion: lo que el motor
	// mira para decidir si el paso sigue teniendo sentido
	negocios map[int64]negocioFalso
	// reclamos cuenta las reclamaciones ganadas, para comprobar que no se manda
	// dos veces la misma fila
	reclamos int
}

type negocioFalso struct {
	titulo  string
	estado  string
	etapaID int64
}

func nuevoRepoFalso() *repositorioFalso {
	return &repositorioFalso{
		secuencias:    map[int64]*repositorios.Secuencia{},
		inscripciones: map[int64]*repositorios.Inscripcion{},
		negocios:      map[int64]negocioFalso{},
		siguienteID:   1,
	}
}

func (f *repositorioFalso) agregarSecuencia(s repositorios.Secuencia) repositorios.Secuencia {
	if s.ID == 0 {
		s.ID = f.siguienteID
		f.siguienteID++
	}
	copia := s
	f.secuencias[s.ID] = &copia
	return copia
}

func (f *repositorioFalso) agregarInscripcion(i repositorios.Inscripcion) repositorios.Inscripcion {
	if i.ID == 0 {
		i.ID = f.siguienteID
		f.siguienteID++
	}
	copia := i
	f.inscripciones[i.ID] = &copia
	return copia
}

func (f *repositorioFalso) Secuencias(context.Context, string) ([]repositorios.Secuencia, error) {
	salida := make([]repositorios.Secuencia, 0, len(f.secuencias))
	for _, s := range f.secuencias {
		salida = append(salida, *s)
	}
	sort.Slice(salida, func(i, j int) bool { return salida[i].ID < salida[j].ID })
	return salida, nil
}

func (f *repositorioFalso) SecuenciaPorID(_ context.Context, _ string, id int64) (repositorios.Secuencia, error) {
	s, ok := f.secuencias[id]
	if !ok {
		return repositorios.Secuencia{}, repositorios.ErrSecuenciaNoExiste
	}
	return *s, nil
}

func (f *repositorioFalso) CrearSecuencia(_ context.Context, s repositorios.Secuencia) (repositorios.Secuencia, error) {
	return f.agregarSecuencia(s), nil
}

func (f *repositorioFalso) CambiarSecuencia(_ context.Context, _ string, id int64, c repositorios.CambioSecuencia) (repositorios.Secuencia, error) {
	s, ok := f.secuencias[id]
	if !ok {
		return repositorios.Secuencia{}, repositorios.ErrSecuenciaNoExiste
	}
	if c.Nombre != nil {
		s.Nombre = *c.Nombre
	}
	if c.Activa != nil {
		s.Activa = *c.Activa
	}
	if c.Huso != nil {
		s.Huso = *c.Huso
	}
	if c.Dias != nil {
		s.Dias = *c.Dias
	}
	if c.HoraInicio != nil {
		s.HoraInicio = *c.HoraInicio
	}
	if c.HoraFin != nil {
		s.HoraFin = *c.HoraFin
	}
	if c.EmbudoID != nil {
		s.EmbudoID = *c.EmbudoID
	}
	return *s, nil
}

func (f *repositorioFalso) ReemplazarPasos(_ context.Context, secuenciaID int64, pasos []repositorios.Paso) error {
	s, ok := f.secuencias[secuenciaID]
	if !ok {
		return repositorios.ErrSecuenciaNoExiste
	}
	s.Pasos = pasos
	return nil
}

func (f *repositorioFalso) Inscribir(_ context.Context, i repositorios.Inscripcion) (repositorios.Inscripcion, error) {
	for _, existente := range f.inscripciones {
		viva := existente.Estado == repositorios.InscripcionActiva ||
			existente.Estado == repositorios.InscripcionPausada
		if viva && existente.SecuenciaID == i.SecuenciaID && existente.NegocioID == i.NegocioID {
			return repositorios.Inscripcion{}, repositorios.ErrYaInscrito
		}
	}
	if i.Estado == "" {
		i.Estado = repositorios.InscripcionActiva
	}
	return f.agregarInscripcion(i), nil
}

func (f *repositorioFalso) Inscripciones(_ context.Context, _ string, secuenciaID int64, estado string, _ int) ([]repositorios.InscripcionEnCurso, error) {
	salida := []repositorios.InscripcionEnCurso{}
	for _, i := range f.inscripciones {
		if secuenciaID != 0 && i.SecuenciaID != secuenciaID {
			continue
		}
		if estado == "" && (i.Estado != repositorios.InscripcionActiva && i.Estado != repositorios.InscripcionPausada) {
			continue
		}
		if estado != "" && i.Estado != estado {
			continue
		}
		salida = append(salida, f.enCurso(i))
	}
	return salida, nil
}

func (f *repositorioFalso) enCurso(i *repositorios.Inscripcion) repositorios.InscripcionEnCurso {
	enCurso := repositorios.InscripcionEnCurso{Inscripcion: *i, OwnerID: "dueno"}
	if sec, ok := f.secuencias[i.SecuenciaID]; ok {
		enCurso.SecuenciaNombre = sec.Nombre
		enCurso.PasosTotal = len(sec.Pasos)
	}
	negocio, ok := f.negocios[i.NegocioID]
	if !ok {
		negocio = negocioFalso{estado: "abierto"}
	}
	enCurso.NegocioTitulo = negocio.titulo
	enCurso.NegocioEstado = negocio.estado
	enCurso.NegocioEtapaID = negocio.etapaID
	return enCurso
}

func (f *repositorioFalso) InscripcionPorID(_ context.Context, _ string, id int64) (repositorios.InscripcionEnCurso, error) {
	i, ok := f.inscripciones[id]
	if !ok {
		return repositorios.InscripcionEnCurso{}, repositorios.ErrInscripcionNoExiste
	}
	return f.enCurso(i), nil
}

func (f *repositorioFalso) InscripcionesDelNegocio(_ context.Context, negocioID int64) ([]repositorios.InscripcionEnCurso, error) {
	salida := []repositorios.InscripcionEnCurso{}
	for _, i := range f.inscripciones {
		if i.NegocioID != negocioID {
			continue
		}
		if i.Estado != repositorios.InscripcionActiva && i.Estado != repositorios.InscripcionPausada {
			continue
		}
		salida = append(salida, f.enCurso(i))
	}
	return salida, nil
}

func (f *repositorioFalso) InscripcionesVencidas(_ context.Context, ahora time.Time, _ int) ([]repositorios.InscripcionEnCurso, error) {
	salida := []repositorios.InscripcionEnCurso{}
	for _, i := range f.inscripciones {
		if i.Estado != repositorios.InscripcionActiva || i.ProximoEnvio == nil {
			continue
		}
		if i.ProximoEnvio.After(ahora) {
			continue
		}
		salida = append(salida, f.enCurso(i))
	}
	sort.Slice(salida, func(a, b int) bool { return salida[a].ID < salida[b].ID })
	return salida, nil
}

func (f *repositorioFalso) TomarInscripcion(_ context.Context, id int64, cuando time.Time) (bool, error) {
	i, ok := f.inscripciones[id]
	if !ok || i.Estado != repositorios.InscripcionActiva || i.ProximoEnvio == nil {
		return false, nil
	}
	if !i.ProximoEnvio.Equal(cuando) {
		// alguien la movio entre la lectura y la reclamacion
		return false, nil
	}
	i.ProximoEnvio = nil
	f.reclamos++
	return true, nil
}

func (f *repositorioFalso) GuardarInscripcion(_ context.Context, id int64, c repositorios.CambioInscripcion) (repositorios.Inscripcion, error) {
	i, ok := f.inscripciones[id]
	if !ok {
		return repositorios.Inscripcion{}, repositorios.ErrInscripcionNoExiste
	}
	if c.PasoActual != nil {
		i.PasoActual = *c.PasoActual
	}
	if c.Estado != nil {
		i.Estado = *c.Estado
	}
	if c.ProximoEnvio != nil {
		i.ProximoEnvio = *c.ProximoEnvio
	}
	if c.MotivoFin != nil {
		i.MotivoFin = *c.MotivoFin
	}
	if c.Intentos != nil {
		i.Intentos = *c.Intentos
	}
	if c.UltimoError != nil {
		i.UltimoError = *c.UltimoError
	}
	return *i, nil
}

func (f *repositorioFalso) FrenarPorContacto(_ context.Context, jid, motivo string) ([]repositorios.InscripcionEnCurso, error) {
	salida := []repositorios.InscripcionEnCurso{}
	for _, i := range f.inscripciones {
		if i.ContactoJID != jid {
			continue
		}
		if i.Estado != repositorios.InscripcionActiva && i.Estado != repositorios.InscripcionPausada {
			continue
		}
		i.Estado = repositorios.InscripcionTerminada
		i.MotivoFin = motivo
		i.ProximoEnvio = nil
		salida = append(salida, f.enCurso(i))
	}
	return salida, nil
}

func (f *repositorioFalso) RecuperarReclamadas(_ context.Context, antes time.Time) (int64, error) {
	var cuantas int64
	for _, i := range f.inscripciones {
		if i.Estado != repositorios.InscripcionActiva || i.ProximoEnvio != nil {
			continue
		}
		if i.Actualizado.IsZero() || !i.Actualizado.Before(antes) {
			continue
		}
		copia := i.Actualizado
		i.ProximoEnvio = &copia
		cuantas++
	}
	return cuantas, nil
}

func (f *repositorioFalso) ContarInscripcionesVivas(_ context.Context, secuenciaID int64) (int, error) {
	cuantas := 0
	for _, i := range f.inscripciones {
		if i.SecuenciaID != secuenciaID {
			continue
		}
		if i.Estado == repositorios.InscripcionActiva || i.Estado == repositorios.InscripcionPausada {
			cuantas++
		}
	}
	return cuantas, nil
}

// --- dobles del motor -------------------------------------------------------

type enviadorFalso struct {
	// enviados guarda el texto de cada mensaje que salio, y para a quien
	enviados []string
	para     []string
	fallo    error
	// fallan cuantos de los proximos envios fallan antes de empezar a
	// funcionar. Sirve para probar la pausa por fallos seguidos sin tener que
	// inventar un transporte que se rompe para siempre.
	fallan    int
	siguiente int
}

func (e *enviadorFalso) Enviar(_ context.Context, jid, texto string) (string, error) {
	if e.fallo != nil {
		return "", e.fallo
	}
	if e.fallan > 0 {
		e.fallan--
		return "", errors.New("whatsapp no esta conectado")
	}
	e.enviados = append(e.enviados, texto)
	e.para = append(e.para, jid)
	e.siguiente++
	return "wamid.falso." + string(rune('0'+e.siguiente)), nil
}

type registroFalso struct {
	guardados []string
}

func (r *registroFalso) Guardar(_ context.Context, m modelos.Mensaje) (int64, bool, error) {
	r.guardados = append(r.guardados, m.Texto)
	return int64(len(r.guardados)), true, nil
}
