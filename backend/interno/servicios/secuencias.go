package servicios

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"ros/backend/interno/repositorios"
)

// El seguimiento automatico: pasos con texto fijo que salen en dias distintos.
//
// La regla de fondo es que esto NO lo conduce el modelo. El texto de cada paso
// lo escribio el dueno y sale tal cual, en la ventana horaria del dueno, un dia
// despues del paso anterior. Un modelo reescribiendo el paso 2 a las 3 de la
// manana es exactamente lo que convierte un seguimiento en spam.
//
// Por eso todo lo que se puede decidir sin red vive aqui como funcion pura
// (ventana, proximo paso, condiciones) y se prueba sin base ni WhatsApp.

var (
	ErrSecuenciaSinNombre  = errors.New("la secuencia necesita un nombre")
	ErrSecuenciaSinPasos   = errors.New("la secuencia necesita al menos un paso")
	ErrSecuenciaNoExiste   = errors.New("la secuencia no existe")
	ErrSecuenciaInactiva   = errors.New("la secuencia esta apagada: el dueno tiene que encenderla")
	ErrSecuenciaEnUso      = errors.New("la secuencia tiene seguimientos en curso: no se pueden cambiar los pasos")
	ErrPasoVacio           = errors.New("un paso no puede estar vacio")
	ErrEsperaInvalida      = errors.New("la espera tiene que ser entre 0 y 1440 horas, y de al menos 1 hora salvo en el primer paso")
	ErrDiasInvalidos       = errors.New("los dias tienen que ser lun, mar, mie, jue, vie, sab o dom, y al menos uno")
	ErrHorasInvalidas      = errors.New("la hora de fin tiene que ser posterior a la de inicio")
	ErrSinVentana          = errors.New("con esos dias y esa ventana no hay ningun momento en el que enviar")
	ErrInscripcionNoExiste = errors.New("ese seguimiento no existe")
	ErrInscripcionCerrada  = errors.New("ese seguimiento ya termino")
	ErrInscripcionPausada  = errors.New("ese seguimiento esta en pausa: reanudalo antes")
	ErrInscripcionActiva   = errors.New("ese seguimiento ya esta en curso")
	ErrNegocioCerrado      = errors.New("ese negocio ya esta cerrado")
	ErrNegocioSinContacto  = errors.New("ese negocio no tiene contacto: sin a quien escribir no hay seguimiento")
	ErrContactoVetado      = errors.New("no se puede inscribir")
	ErrEmbudoDistinto      = errors.New("ese negocio es de otro embudo")
	ErrYaEnSeguimiento     = errors.New("ese negocio ya esta en esta secuencia")
)

// Ventana es cuando se puede escribir: dias, horas y el huso en el que hay que
// leer las dos cosas.
type Ventana struct {
	Dias   []string
	Inicio string // "09:00"
	Fin    string // "18:00"
	Huso   string
}

var nombresDeDia = [7]string{"dom", "lun", "mar", "mie", "jue", "vie", "sab"}

// diaCorto devuelve el codigo del dia de la semana de una fecha ya localizada.
func diaCorto(t time.Time) string { return nombresDeDia[int(t.Weekday())] }

// minutosDeVentana convierte "09:30" o "09:30:00" en minutos desde medianoche.
func minutosDeVentana(texto string) (int, error) {
	partes := strings.Split(strings.TrimSpace(texto), ":")
	if len(partes) < 2 || len(partes) > 3 {
		return 0, fmt.Errorf("hora invalida %q", texto)
	}
	hora, errHora := numeroDeDosDigitos(partes[0])
	minuto, errMinuto := numeroDeDosDigitos(partes[1])
	if errHora != nil || errMinuto != nil || hora > 23 || minuto > 59 {
		return 0, fmt.Errorf("hora invalida %q", texto)
	}
	return hora*60 + minuto, nil
}

func numeroDeDosDigitos(texto string) (int, error) {
	if len(texto) == 0 || len(texto) > 2 {
		return 0, errors.New("no es un numero de dos digitos")
	}
	valor := 0
	for _, r := range texto {
		if r < '0' || r > '9' {
			return 0, errors.New("no es un numero")
		}
		valor = valor*10 + int(r-'0')
	}
	return valor, nil
}

// DentroDeVentana dice si un instante cae dentro de la ventana. El fin es
// exclusivo: a las 18:00 en punto ya no se manda, porque "hasta las 18:00" es
// hasta antes de las 18:00 para quien lo lee.
func DentroDeVentana(t time.Time, v Ventana, loc *time.Location) bool {
	if loc == nil {
		loc = time.UTC
	}
	en := t.In(loc)
	if !contieneTexto(v.Dias, diaCorto(en)) {
		return false
	}
	inicio, err := minutosDeVentana(v.Inicio)
	if err != nil {
		return false
	}
	fin, err := minutosDeVentana(v.Fin)
	if err != nil {
		return false
	}
	minuto := en.Hour()*60 + en.Minute()
	return minuto >= inicio && minuto < fin
}

// ProximaVentana devuelve el primer instante igual o posterior a `desde` que
// cae dentro de la ventana.
//
// Se camina dia a dia y no se calcula de golpe porque los dias habiles no son
// aritmetica: un sabado a las 20:00 con ventana de lunes a viernes tiene que
// caer el lunes a las 09:00, y un martes a las 11:00 dentro de la ventana cae
// en el acto. El tope de 400 dias convierte una lista de dias imposible en un
// error en vez de un bucle.
func ProximaVentana(desde time.Time, v Ventana, loc *time.Location) (time.Time, error) {
	if loc == nil {
		loc = time.UTC
	}
	inicio, err := minutosDeVentana(v.Inicio)
	if err != nil {
		return time.Time{}, err
	}
	fin, err := minutosDeVentana(v.Fin)
	if err != nil {
		return time.Time{}, err
	}
	if fin <= inicio {
		return time.Time{}, ErrHorasInvalidas
	}
	if len(v.Dias) == 0 {
		return time.Time{}, ErrDiasInvalidos
	}

	t := desde.In(loc)
	for vuelta := 0; vuelta < 400; vuelta++ {
		dia := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
		if contieneTexto(v.Dias, diaCorto(dia)) {
			abre := dia.Add(time.Duration(inicio) * time.Minute)
			cierra := dia.Add(time.Duration(fin) * time.Minute)
			candidato := t
			if candidato.Before(abre) {
				candidato = abre
			}
			if candidato.Before(cierra) {
				return candidato, nil
			}
		}
		// el dia siguiente a medianoche: la hora de `t` no debe arrastrarse, o
		// un martes a las 20:00 miraria el miercoles a las 20:00 y no a las 09:00
		t = dia.AddDate(0, 0, 1)
	}
	return time.Time{}, ErrSinVentana
}

func contieneTexto(lista []string, buscado string) bool {
	for _, valor := range lista {
		if valor == buscado {
			return true
		}
	}
	return false
}

func contieneID(lista []int64, buscado int64) bool {
	for _, valor := range lista {
		if valor == buscado {
			return true
		}
	}
	return false
}

// PasoEn busca el paso por su `orden`. El paso se identifica por numero y no
// por indice: los pasos se reordenan y el 2 no siempre es el segundo.
func PasoEn(pasos []repositorios.Paso, orden int) (repositorios.Paso, bool) {
	for _, p := range pasos {
		if p.Orden == orden {
			return p, true
		}
	}
	return repositorios.Paso{}, false
}

// PasoQueToca devuelve el primer paso cuyo numero es mayor que el ultimo que
// salio. paso_actual guarda el ORDEN del ultimo paso enviado, no cuantos van:
// asi una secuencia cuyos numeros quedaron con huecos (1, 3, 5) sigue
// avanzando, mientras que "el siguiente al contador" se quedaria muda para
// siempre buscando un paso 2 que no existe.
func PasoQueToca(pasos []repositorios.Paso, pasoActual int) (repositorios.Paso, bool) {
	for _, p := range pasos {
		if p.Orden > pasoActual {
			return p, true
		}
	}
	return repositorios.Paso{}, false
}

// ---------------------------------------------------------------------------
// El servicio

// RepositorioSecuencias es lo que el servicio necesita del repositorio.
// Interface para poder probar las reglas —ventana, pasos, freno— sin base.
type RepositorioSecuencias interface {
	Secuencias(ctx context.Context, ownerID string) ([]repositorios.Secuencia, error)
	SecuenciaPorID(ctx context.Context, ownerID string, id int64) (repositorios.Secuencia, error)
	CrearSecuencia(ctx context.Context, s repositorios.Secuencia) (repositorios.Secuencia, error)
	CambiarSecuencia(ctx context.Context, ownerID string, id int64, c repositorios.CambioSecuencia) (repositorios.Secuencia, error)
	ReemplazarPasos(ctx context.Context, secuenciaID int64, pasos []repositorios.Paso) error
	Inscribir(ctx context.Context, i repositorios.Inscripcion) (repositorios.Inscripcion, error)
	Inscripciones(ctx context.Context, ownerID string, secuenciaID int64, estado string, limite int) ([]repositorios.InscripcionEnCurso, error)
	InscripcionPorID(ctx context.Context, ownerID string, id int64) (repositorios.InscripcionEnCurso, error)
	InscripcionesDelNegocio(ctx context.Context, negocioID int64) ([]repositorios.InscripcionEnCurso, error)
	InscripcionesVencidas(ctx context.Context, ahora time.Time, limite int) ([]repositorios.InscripcionEnCurso, error)
	TomarInscripcion(ctx context.Context, id int64, cuando time.Time) (bool, error)
	GuardarInscripcion(ctx context.Context, id int64, c repositorios.CambioInscripcion) (repositorios.Inscripcion, error)
	FrenarPorContacto(ctx context.Context, contactoJID, motivo string) ([]repositorios.InscripcionEnCurso, error)
	RecuperarReclamadas(ctx context.Context, antes time.Time) (int64, error)
	ContarInscripcionesVivas(ctx context.Context, secuenciaID int64) (int, error)
}

type ServicioSecuencias struct {
	Repo      RepositorioSecuencias
	Ventas    *ServicioVentas
	Contactos *ServicioContactos
	OwnerID   string
	Zona      string
	Ahora     func() time.Time
}

func NuevoServicioSecuencias(repo RepositorioSecuencias, ventas *ServicioVentas,
	contactos *ServicioContactos, ownerID, zona string) *ServicioSecuencias {
	return &ServicioSecuencias{Repo: repo, Ventas: ventas, Contactos: contactos,
		OwnerID: ownerID, Zona: zona}
}

func (s *ServicioSecuencias) ahora() time.Time {
	if s.Ahora != nil {
		return s.Ahora()
	}
	return time.Now()
}

func (s *ServicioSecuencias) dueno() string {
	if s == nil || s.OwnerID == "" {
		return "dueno"
	}
	return s.OwnerID
}

// VentanaDe arma la ventana de una secuencia. El huso de la secuencia manda; si
// viene vacio se usa el del dueno, que es lo que el 99% quiere y lo que hace
// que una secuencia creada sin pensar no mande a las 4 de la manana.
func (s *ServicioSecuencias) VentanaDe(sec repositorios.Secuencia) Ventana {
	huso := strings.TrimSpace(sec.Huso)
	if huso == "" || huso == "UTC" {
		if s.Zona != "" {
			huso = s.Zona
		}
	}
	return Ventana{Dias: sec.Dias, Inicio: sec.HoraInicio, Fin: sec.HoraFin, Huso: huso}
}

func (s *ServicioSecuencias) ubicacion(huso string) *time.Location {
	loc, err := time.LoadLocation(huso)
	if err != nil {
		return time.UTC
	}
	return loc
}

// NuevoPaso es un paso tal como llega de la pantalla o del agente.
type NuevoPaso struct {
	EsperaHoras int
	Texto       string
	Etapas      []int64
}

type NuevaSecuencia struct {
	Nombre     string
	EmbudoID   *int64
	Huso       string
	Dias       []string
	HoraInicio string
	HoraFin    string
	Pasos      []NuevoPaso
	// Activa nunca se toma de aqui al crear: una secuencia nueva nace apagada y
	// encenderla es un acto aparte.
}

// CambioSecuencia es un parche: nil = no lo toques.
type CambioSecuenciaEntrada struct {
	Nombre     *string
	Activa     *bool
	Huso       *string
	Dias       *[]string
	HoraInicio *string
	HoraFin    *string
	EmbudoID   **int64
	Pasos      *[]NuevoPaso
}

func normalizarDias(dias []string) ([]string, error) {
	salida := make([]string, 0, len(dias))
	for _, dia := range dias {
		dia = strings.ToLower(strings.TrimSpace(dia))
		switch dia {
		case "lun", "mar", "mie", "jue", "vie", "sab", "dom":
		case "lunes", "martes", "miercoles", "jueves", "viernes", "sabado", "domingo":
			// se aceptan los nombres largos porque es lo que uno escribe; se
			// guardan en corto porque es lo que compara la ventana
			dia = map[string]string{"lunes": "lun", "martes": "mar", "miercoles": "mie",
				"jueves": "jue", "viernes": "vie", "sabado": "sab", "domingo": "dom"}[dia]
		default:
			return nil, ErrDiasInvalidos
		}
		if !contieneTexto(salida, dia) {
			salida = append(salida, dia)
		}
	}
	if len(salida) == 0 {
		return nil, ErrDiasInvalidos
	}
	return salida, nil
}

func normalizarHoras(inicio, fin string) (string, string, error) {
	minutosInicio, err := minutosDeVentana(inicio)
	if err != nil {
		return "", "", ErrHorasInvalidas
	}
	minutosFin, err := minutosDeVentana(fin)
	if err != nil {
		return "", "", ErrHorasInvalidas
	}
	if minutosFin <= minutosInicio {
		return "", "", ErrHorasInvalidas
	}
	return fmt.Sprintf("%02d:%02d", minutosInicio/60, minutosInicio%60),
		fmt.Sprintf("%02d:%02d", minutosFin/60, minutosFin%60), nil
}

func normalizarPasos(pasos []NuevoPaso) ([]repositorios.Paso, error) {
	if len(pasos) == 0 {
		return nil, ErrSecuenciaSinPasos
	}
	salida := make([]repositorios.Paso, 0, len(pasos))
	for i, p := range pasos {
		texto := strings.TrimSpace(p.Texto)
		if texto == "" {
			return nil, ErrPasoVacio
		}
		// el primero puede salir en el acto (espera 0); los siguientes no: dos
		// pasos con espera 0 salen con cinco minutos de diferencia y eso no es
		// un seguimiento, es un golpe.
		minimo := 1
		if i == 0 {
			minimo = 0
		}
		if p.EsperaHoras < minimo || p.EsperaHoras > 60*24 {
			return nil, ErrEsperaInvalida
		}
		etapas := make([]int64, 0, len(p.Etapas))
		for _, id := range p.Etapas {
			if !contieneID(etapas, id) {
				etapas = append(etapas, id)
			}
		}
		salida = append(salida, repositorios.Paso{
			Orden:       i + 1,
			EsperaHoras: p.EsperaHoras,
			Texto:       texto,
			Etapas:      etapas,
		})
	}
	return salida, nil
}

func (s *ServicioSecuencias) Listar(ctx context.Context) ([]repositorios.Secuencia, error) {
	return s.Repo.Secuencias(ctx, s.dueno())
}

func (s *ServicioSecuencias) PorID(ctx context.Context, id int64) (repositorios.Secuencia, error) {
	return s.Repo.SecuenciaPorID(ctx, s.dueno(), id)
}

func (s *ServicioSecuencias) Crear(ctx context.Context, entrada NuevaSecuencia) (repositorios.Secuencia, error) {
	nombre := strings.TrimSpace(entrada.Nombre)
	if nombre == "" {
		return repositorios.Secuencia{}, ErrSecuenciaSinNombre
	}
	// sin dias se asume de lunes a viernes, igual que sin horas se asume 9 a 18.
	// Una secuencia que no manda nunca porque el campo vino vacio es un error
	// que solo se descubre dias despues.
	diasPedidos := entrada.Dias
	if len(diasPedidos) == 0 {
		diasPedidos = []string{"lun", "mar", "mie", "jue", "vie"}
	}
	dias, err := normalizarDias(diasPedidos)
	if err != nil {
		return repositorios.Secuencia{}, err
	}
	inicio, fin, err := normalizarHoras(or(entrada.HoraInicio, "09:00"), or(entrada.HoraFin, "18:00"))
	if err != nil {
		return repositorios.Secuencia{}, err
	}
	pasos, err := normalizarPasos(entrada.Pasos)
	if err != nil {
		return repositorios.Secuencia{}, err
	}
	huso := strings.TrimSpace(entrada.Huso)
	if huso == "" {
		huso = s.husoDelDueno()
	}

	creada, err := s.Repo.CrearSecuencia(ctx, repositorios.Secuencia{
		OwnerID:    s.dueno(),
		Nombre:     nombre,
		EmbudoID:   entrada.EmbudoID,
		Activa:     false,
		Huso:       huso,
		Dias:       dias,
		HoraInicio: inicio,
		HoraFin:    fin,
	})
	if err != nil {
		return repositorios.Secuencia{}, err
	}
	if err := s.Repo.ReemplazarPasos(ctx, creada.ID, pasos); err != nil {
		return repositorios.Secuencia{}, err
	}
	slog.Info("secuencia creada", "id", creada.ID, "nombre", nombre, "pasos", len(pasos))
	return s.Repo.SecuenciaPorID(ctx, s.dueno(), creada.ID)
}

// UbicacionDelDueno es el huso en el que el dueno lee las fechas. La usan la
// pantalla y el agente para no ensenar una hora en UTC que no es la suya.
func (s *ServicioSecuencias) UbicacionDelDueno() *time.Location {
	return s.ubicacion(s.husoDelDueno())
}

func (s *ServicioSecuencias) husoDelDueno() string {
	if s.Zona != "" {
		return s.Zona
	}
	return "UTC"
}

func or(valor, defecto string) string {
	if strings.TrimSpace(valor) == "" {
		return defecto
	}
	return valor
}

// Editar cambia la cabecera y, si vienen, los pasos.
//
// Los pasos de una secuencia que ya esta caminando NO se pueden tocar: la
// inscripcion guarda en que numero de paso va, y cambiar el texto del paso 2
// mientras alguien va por el 2 no es "editar", es mandarle otra cosa a mitad de
// camino. Se rechaza y el dueno decide: espera, duplica la secuencia, o la
// apaga.
func (s *ServicioSecuencias) Editar(ctx context.Context, id int64, cambio CambioSecuenciaEntrada) (repositorios.Secuencia, error) {
	actual, err := s.Repo.SecuenciaPorID(ctx, s.dueno(), id)
	if err != nil {
		return repositorios.Secuencia{}, noEsSecuencia(err)
	}

	parche := repositorios.CambioSecuencia{}

	if cambio.Nombre != nil {
		nombre := strings.TrimSpace(*cambio.Nombre)
		if nombre == "" {
			return repositorios.Secuencia{}, ErrSecuenciaSinNombre
		}
		parche.Nombre = &nombre
	}
	if cambio.Dias != nil {
		dias, err := normalizarDias(*cambio.Dias)
		if err != nil {
			return repositorios.Secuencia{}, err
		}
		parche.Dias = &dias
	}
	if cambio.Huso != nil {
		huso := strings.TrimSpace(*cambio.Huso)
		if _, err := time.LoadLocation(huso); err != nil {
			return repositorios.Secuencia{}, fmt.Errorf("el huso %q no existe", huso)
		}
		parche.Huso = &huso
	}
	if cambio.HoraInicio != nil || cambio.HoraFin != nil {
		inicio := actual.HoraInicio
		if cambio.HoraInicio != nil {
			inicio = *cambio.HoraInicio
		}
		fin := actual.HoraFin
		if cambio.HoraFin != nil {
			fin = *cambio.HoraFin
		}
		inicio, fin, err := normalizarHoras(inicio, fin)
		if err != nil {
			return repositorios.Secuencia{}, err
		}
		if cambio.HoraInicio != nil {
			parche.HoraInicio = &inicio
		}
		if cambio.HoraFin != nil {
			parche.HoraFin = &fin
		}
	}
	if cambio.EmbudoID != nil {
		parche.EmbudoID = cambio.EmbudoID
	}
	if cambio.Activa != nil {
		// encender una secuencia sin pasos es encender nada. Se dice al encender
		// y no al guardar para que el error aparezca donde duele.
		if *cambio.Activa && len(actual.Pasos) == 0 && cambio.Pasos == nil {
			return repositorios.Secuencia{}, ErrSecuenciaSinPasos
		}
		parche.Activa = cambio.Activa
	}

	if cambio.Pasos != nil {
		pasos, err := normalizarPasos(*cambio.Pasos)
		if err != nil {
			return repositorios.Secuencia{}, err
		}
		vivas, err := s.Repo.ContarInscripcionesVivas(ctx, id)
		if err != nil {
			return repositorios.Secuencia{}, err
		}
		if vivas > 0 {
			return repositorios.Secuencia{}, ErrSecuenciaEnUso
		}
		if err := s.Repo.ReemplazarPasos(ctx, id, pasos); err != nil {
			return repositorios.Secuencia{}, err
		}
	}

	if _, err := s.Repo.CambiarSecuencia(ctx, s.dueno(), id, parche); err != nil {
		return repositorios.Secuencia{}, noEsSecuencia(err)
	}
	return s.Repo.SecuenciaPorID(ctx, s.dueno(), id)
}

// Inscribir mete un negocio en una secuencia y calcula cuando le toca el primer
// paso.
//
// Las tres razones por las que NO se inscribe se dicen con nombre y apellido,
// no se aceptan en silencio: una secuencia apagada que no manda nada y una
// secuencia activa se ven igual en la pantalla hasta que pasan los dias.
func (s *ServicioSecuencias) Inscribir(ctx context.Context, negocioRef string, secuenciaID int64) (repositorios.Inscripcion, error) {
	if s.Ventas == nil {
		return repositorios.Inscripcion{}, errors.New("las ventas no estan configuradas")
	}
	sec, err := s.Repo.SecuenciaPorID(ctx, s.dueno(), secuenciaID)
	if err != nil {
		return repositorios.Inscripcion{}, noEsSecuencia(err)
	}
	if !sec.Activa {
		return repositorios.Inscripcion{}, ErrSecuenciaInactiva
	}
	pasos := sec.PasosOrdenados()
	primero, hay := PasoQueToca(pasos, 0)
	if !hay {
		return repositorios.Inscripcion{}, ErrSecuenciaSinPasos
	}

	id, err := uuid.Parse(strings.TrimSpace(negocioRef))
	if err != nil {
		return repositorios.Inscripcion{}, ErrNegocioInvalido
	}
	ficha, err := s.Ventas.Ficha(ctx, id)
	if err != nil {
		return repositorios.Inscripcion{}, err
	}
	if ficha.Negocio.OwnerID != s.dueno() {
		return repositorios.Inscripcion{}, ErrNegocioDeOtroDueno
	}
	if ficha.Negocio.Estado != "abierto" {
		return repositorios.Inscripcion{}, ErrNegocioCerrado
	}
	if sec.EmbudoID != nil && *sec.EmbudoID != ficha.Negocio.EmbudoID {
		return repositorios.Inscripcion{}, ErrEmbudoDistinto
	}
	jid := ficha.Negocio.ContactoJID
	if strings.TrimSpace(jid) == "" {
		return repositorios.Inscripcion{}, ErrNegocioSinContacto
	}
	// el veto se comprueba al inscribir Y otra vez antes de cada envio. Inscribir
	// a quien pidio no recibir mensajes y frenarlo tres dias despues es un
	// mensaje que ya salio.
	if puede, motivo := s.PuedeEscribir(ctx, jid); !puede {
		return repositorios.Inscripcion{}, fmt.Errorf("%w: %s", ErrContactoVetado, motivo)
	}

	ventana := s.VentanaDe(sec)
	proximo, err := ProximaVentana(s.ahora().Add(time.Duration(primero.EsperaHoras)*time.Hour),
		ventana, s.ubicacion(ventana.Huso))
	if err != nil {
		return repositorios.Inscripcion{}, err
	}

	inscripcion, err := s.Repo.Inscribir(ctx, repositorios.Inscripcion{
		SecuenciaID:  sec.ID,
		NegocioID:    ficha.Negocio.ID,
		ContactoJID:  jid,
		ProximoEnvio: &proximo,
	})
	if err != nil {
		if errors.Is(err, repositorios.ErrYaInscrito) {
			return repositorios.Inscripcion{}, ErrYaEnSeguimiento
		}
		return repositorios.Inscripcion{}, err
	}

	s.anotar(ctx, ficha.Negocio.ID, "seguimiento_iniciado", map[string]any{
		"secuencia": sec.Nombre,
		"pasos":     len(pasos),
		"texto": fmt.Sprintf("Entro en «%s», primer paso el %s", sec.Nombre,
			proximo.In(s.ubicacion(ventana.Huso)).Format("2/1 15:04")),
	})
	slog.Info("negocio inscrito en seguimiento", "negocio", ficha.Negocio.UUID,
		"secuencia", sec.Nombre, "proximo", proximo)
	return inscripcion, nil
}

// Inscripciones lista los seguimientos, por defecto los vivos.
func (s *ServicioSecuencias) Inscripciones(ctx context.Context, secuenciaID int64, estado string) ([]repositorios.InscripcionEnCurso, error) {
	return s.Repo.Inscripciones(ctx, s.dueno(), secuenciaID, estado, 100)
}

// DelNegocio son los seguimientos vivos de un negocio.
func (s *ServicioSecuencias) DelNegocio(ctx context.Context, negocioID int64) ([]repositorios.InscripcionEnCurso, error) {
	return s.Repo.InscripcionesDelNegocio(ctx, negocioID)
}

// Pausar detiene el reloj sin perder el paso en el que va.
func (s *ServicioSecuencias) Pausar(ctx context.Context, id int64) (repositorios.Inscripcion, error) {
	actual, err := s.enCurso(ctx, id)
	if err != nil {
		return repositorios.Inscripcion{}, err
	}
	estado := repositorios.InscripcionPausada
	guardada, err := s.Repo.GuardarInscripcion(ctx, id, repositorios.CambioInscripcion{Estado: &estado})
	if err != nil {
		return repositorios.Inscripcion{}, err
	}
	s.anotar(ctx, actual.NegocioID, "seguimiento_pausado", map[string]any{
		"secuencia": actual.SecuenciaNombre,
		"texto":     fmt.Sprintf("Se pauso «%s»", actual.SecuenciaNombre),
	})
	return guardada, nil
}

// Reanudar la vuelve a poner activa y calcula el proximo envio desde ahora: el
// paso perdido no se recupera, se reengancha en la proxima ventana. Recuperarlo
// seria mandar dos mensajes seguidos para "compensar", que es peor que no haber
// mandado el primero.
func (s *ServicioSecuencias) Reanudar(ctx context.Context, id int64) (repositorios.Inscripcion, error) {
	actual, err := s.inscripcion(ctx, id)
	if err != nil {
		return repositorios.Inscripcion{}, err
	}
	if actual.Estado == repositorios.InscripcionActiva {
		return repositorios.Inscripcion{}, ErrInscripcionActiva
	}
	if actual.Estado != repositorios.InscripcionPausada {
		return repositorios.Inscripcion{}, ErrInscripcionCerrada
	}
	sec, err := s.Repo.SecuenciaPorID(ctx, s.dueno(), actual.SecuenciaID)
	if err != nil {
		return repositorios.Inscripcion{}, noEsSecuencia(err)
	}
	ventana := s.VentanaDe(sec)
	proximo, err := ProximaVentana(s.ahora(), ventana, s.ubicacion(ventana.Huso))
	if err != nil {
		return repositorios.Inscripcion{}, err
	}
	estado := repositorios.InscripcionActiva
	guardada, err := s.Repo.GuardarInscripcion(ctx, id, repositorios.CambioInscripcion{
		Estado: &estado, ProximoEnvio: punteroA(proximo),
	})
	if err != nil {
		return repositorios.Inscripcion{}, err
	}
	s.anotar(ctx, actual.NegocioID, "seguimiento_reanudado", map[string]any{
		"secuencia": actual.SecuenciaNombre,
		"texto": fmt.Sprintf("Se reanudo «%s», proximo paso el %s", actual.SecuenciaNombre,
			proximo.In(s.ubicacion(ventana.Huso)).Format("2/1 15:04")),
	})
	return guardada, nil
}

// Posponer corre el proximo paso N horas, sin cambiar de paso.
func (s *ServicioSecuencias) Posponer(ctx context.Context, id int64, horas int) (repositorios.Inscripcion, error) {
	if horas <= 0 || horas > 60*24 {
		return repositorios.Inscripcion{}, ErrEsperaInvalida
	}
	// posponer un seguimiento en pausa no mueve nada: al reanudar, la fecha se
	// vuelve a calcular desde ahora y lo que el dueno pospuso se pierde en
	// silencio. Mejor decirlo.
	actual, err := s.enCurso(ctx, id)
	if err != nil {
		return repositorios.Inscripcion{}, err
	}
	sec, err := s.Repo.SecuenciaPorID(ctx, s.dueno(), actual.SecuenciaID)
	if err != nil {
		return repositorios.Inscripcion{}, noEsSecuencia(err)
	}
	ventana := s.VentanaDe(sec)
	proximo, err := ProximaVentana(s.ahora().Add(time.Duration(horas)*time.Hour),
		ventana, s.ubicacion(ventana.Huso))
	if err != nil {
		return repositorios.Inscripcion{}, err
	}
	guardada, err := s.Repo.GuardarInscripcion(ctx, id, repositorios.CambioInscripcion{ProximoEnvio: punteroA(proximo)})
	if err != nil {
		return repositorios.Inscripcion{}, err
	}
	s.anotar(ctx, actual.NegocioID, "seguimiento_pospuesto", map[string]any{
		"secuencia": actual.SecuenciaNombre,
		"texto": fmt.Sprintf("Se pospuso «%s» %d h, proximo paso el %s", actual.SecuenciaNombre,
			horas, proximo.In(s.ubicacion(ventana.Huso)).Format("2/1 15:04")),
	})
	return guardada, nil
}

// Saltar da el paso por hecho sin enviarlo y programa el siguiente.
func (s *ServicioSecuencias) Saltar(ctx context.Context, id int64) (repositorios.Inscripcion, error) {
	actual, err := s.viva(ctx, id)
	if err != nil {
		return repositorios.Inscripcion{}, err
	}
	sec, err := s.Repo.SecuenciaPorID(ctx, s.dueno(), actual.SecuenciaID)
	if err != nil {
		return repositorios.Inscripcion{}, noEsSecuencia(err)
	}
	pasos := sec.PasosOrdenados()
	saltado, hay := PasoQueToca(pasos, actual.PasoActual)
	if !hay {
		return repositorios.Inscripcion{}, ErrInscripcionCerrada
	}

	pasoActual := saltado.Orden
	cambio := repositorios.CambioInscripcion{PasoActual: &pasoActual}

	ventana := s.VentanaDe(sec)
	if siguiente, existe := PasoQueToca(pasos, pasoActual); existe {
		proximo, err := ProximaVentana(s.ahora().Add(time.Duration(siguiente.EsperaHoras)*time.Hour),
			ventana, s.ubicacion(ventana.Huso))
		if err != nil {
			return repositorios.Inscripcion{}, err
		}
		cambio.ProximoEnvio = punteroA(proximo)
	} else {
		// se salto el ultimo: la secuencia se acabo
		estado := repositorios.InscripcionTerminada
		motivo := "manual"
		var nada *time.Time
		cambio.Estado = &estado
		cambio.MotivoFin = &motivo
		cambio.ProximoEnvio = &nada
	}

	guardada, err := s.Repo.GuardarInscripcion(ctx, id, cambio)
	if err != nil {
		return repositorios.Inscripcion{}, err
	}
	s.anotar(ctx, actual.NegocioID, "seguimiento_saltado", map[string]any{
		"secuencia": actual.SecuenciaNombre,
		"paso":      saltado.Orden,
		"texto": fmt.Sprintf("Se salto el paso %d de «%s»", saltado.Orden,
			actual.SecuenciaNombre),
	})
	return guardada, nil
}

// Cancelar termina el seguimiento porque el dueno quiso, no porque el cliente
// haya hecho nada.
func (s *ServicioSecuencias) Cancelar(ctx context.Context, id int64) (repositorios.Inscripcion, error) {
	actual, err := s.viva(ctx, id)
	if err != nil {
		return repositorios.Inscripcion{}, err
	}
	estado := repositorios.InscripcionCancelada
	motivo := "manual"
	var nada *time.Time
	guardada, err := s.Repo.GuardarInscripcion(ctx, id, repositorios.CambioInscripcion{
		Estado: &estado, MotivoFin: &motivo, ProximoEnvio: &nada,
	})
	if err != nil {
		return repositorios.Inscripcion{}, err
	}
	s.anotar(ctx, actual.NegocioID, "seguimiento_terminado", map[string]any{
		"secuencia": actual.SecuenciaNombre,
		"texto":     fmt.Sprintf("Se cancelo «%s»", actual.SecuenciaNombre),
	})
	return guardada, nil
}

// FrenarPorContacto detiene todos los seguimientos vivos de un contacto. Lo
// llama la ingesta en cada mensaje entrante 1:1: si contesto, el seguimiento ya
// hizo su trabajo, y el paso siguiente seria hablarle encima.
//
// Devuelve cuantas freno, para el log.
func (s *ServicioSecuencias) FrenarPorContacto(ctx context.Context, contactoJID, motivo string) (int, error) {
	if s == nil || s.Repo == nil || strings.TrimSpace(contactoJID) == "" {
		return 0, nil
	}
	frenadas, err := s.Repo.FrenarPorContacto(ctx, contactoJID, motivo)
	if err != nil {
		return 0, err
	}
	for _, i := range frenadas {
		texto := "El contacto respondio y se detuvo el seguimiento"
		if motivo == "optout" {
			texto = "El contacto pidio no recibir mas mensajes y se detuvo el seguimiento"
		}
		s.anotar(ctx, i.NegocioID, "seguimiento_frenado", map[string]any{
			"secuencia": i.SecuenciaNombre,
			"motivo":    motivo,
			"texto":     texto,
		})
	}
	return len(frenadas), nil
}

// PuedeEscribir aplica el veto del contacto. Sin servicio de contactos no hay
// veto que aplicar (modo minimo), y se deja pasar: la decision es del dueno y
// ese servicio siempre esta en el servidor real.
func (s *ServicioSecuencias) PuedeEscribir(ctx context.Context, jid string) (bool, string) {
	if s.Contactos == nil {
		return PuedeResponder(ContactoParaDecidir{JID: jid})
	}
	return s.Contactos.PuedeEscribir(ctx, jid)
}

func (s *ServicioSecuencias) anotar(ctx context.Context, negocioID int64, tipo string, payload map[string]any) {
	if s.Ventas == nil {
		return
	}
	if err := s.Ventas.RegistrarActividad(ctx, negocioID, tipo, payload, "sistema"); err != nil {
		// la actividad es la historia, no la accion: si falla, el seguimiento ya
		// paso y perder la nota es feo pero no revierte nada
		slog.Warn("no pude anotar el seguimiento en la linea de tiempo", "negocio", negocioID, "error", err)
	}
}

func (s *ServicioSecuencias) inscripcion(ctx context.Context, id int64) (repositorios.InscripcionEnCurso, error) {
	actual, err := s.Repo.InscripcionPorID(ctx, s.dueno(), id)
	if err != nil {
		return repositorios.InscripcionEnCurso{}, noEsInscripcion(err)
	}
	return actual, nil
}

// enCurso exige que siga activa. Pausar algo terminado, o posponer algo en
// pausa, no es una operacion: es un malentendido, y contestar ok lo esconde.
func (s *ServicioSecuencias) enCurso(ctx context.Context, id int64) (repositorios.InscripcionEnCurso, error) {
	actual, err := s.inscripcion(ctx, id)
	if err != nil {
		return repositorios.InscripcionEnCurso{}, err
	}
	switch actual.Estado {
	case repositorios.InscripcionActiva:
		return actual, nil
	case repositorios.InscripcionPausada:
		return repositorios.InscripcionEnCurso{}, ErrInscripcionPausada
	default:
		return repositorios.InscripcionEnCurso{}, ErrInscripcionCerrada
	}
}

// viva exige que siga en curso: activa o pausada.
func (s *ServicioSecuencias) viva(ctx context.Context, id int64) (repositorios.InscripcionEnCurso, error) {
	actual, err := s.inscripcion(ctx, id)
	if err != nil {
		return repositorios.InscripcionEnCurso{}, err
	}
	if actual.Estado != repositorios.InscripcionActiva && actual.Estado != repositorios.InscripcionPausada {
		return repositorios.InscripcionEnCurso{}, ErrInscripcionCerrada
	}
	return actual, nil
}

// punteroA existe por la firma de CambioInscripcion: ProximoEnvio es un puntero
// a puntero para poder distinguir "no lo toques" (nil) de "ponlo en null"
// (apunta a nil), que es como se reclama una inscripcion para enviarla.
func punteroA(t time.Time) **time.Time {
	p := &t
	return &p
}

func noEsSecuencia(err error) error {
	if errors.Is(err, repositorios.ErrSecuenciaNoExiste) {
		return ErrSecuenciaNoExiste
	}
	return err
}

func noEsInscripcion(err error) error {
	if errors.Is(err, repositorios.ErrInscripcionNoExiste) {
		return ErrInscripcionNoExiste
	}
	return err
}

// elegible dice si un negocio puede recibir un paso hoy: abierto y en una etapa
// que el paso permita. Se usa en el motor, antes de tocar la red.
func elegible(negocioEstado string, etapaID int64, paso repositorios.Paso) (bool, string) {
	if negocioEstado != "abierto" {
		return false, "cerrado"
	}
	if len(paso.Etapas) == 0 {
		return true, ""
	}
	if !contieneID(paso.Etapas, etapaID) {
		return false, "sin_etapa"
	}
	return true, ""
}
