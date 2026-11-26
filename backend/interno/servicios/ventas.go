package servicios

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"ros/backend/interno/repositorios"
)

// Las reglas del embudo. Todo lo que decide —donde nace un negocio, que pasa al
// moverlo, cuando se cierra— vive aqui y no en el controlador: el controlador
// valida y responde, el servicio decide. Las herramientas del agente llaman a
// este mismo servicio, asi que no hay dos caminos que puedan divergir.

var (
	ErrSinEmbudo         = errors.New("todavia no hay un embudo de ventas")
	ErrEtapaDeOtroEmbudo = errors.New("esa etapa no es de este embudo")
	ErrMotivoObligatorio = errors.New("para perder un negocio hace falta un motivo")
	ErrNegocioYaCerrado  = errors.New("el negocio ya esta cerrado asi")
	ErrNotaVacia         = errors.New("la nota esta vacia")
	ErrNoSeCreaPerdido   = errors.New("no se crea un negocio ya perdido: crealo y despues marcalo como perdido, con su motivo")
	// ErrSinEtapaDeEntrada: el embudo no tiene ninguna etapa en la que un
	// negocio nuevo pueda entrar.
	ErrSinEtapaDeEntrada = errors.New("el embudo no tiene una etapa donde abrir el negocio")
)

type ServicioVentas struct {
	Repo    *repositorios.RepoVentas
	OwnerID string
}

func NuevoServicioVentas(repo *repositorios.RepoVentas, ownerID string) *ServicioVentas {
	return &ServicioVentas{Repo: repo, OwnerID: ownerID}
}

func (s *ServicioVentas) dueno() string {
	if s == nil || s.OwnerID == "" {
		return "dueno"
	}
	return s.OwnerID
}

// EntradaNegocio es lo que la pantalla y el agente mandan para abrir un negocio.
// Todo es opcional menos la intencion: el embudo y la etapa se resuelven solos.
type EntradaNegocio struct {
	EmbudoID      int64
	EtapaID       int64
	ContactoJID   string
	Titulo        string
	ValorCentavos *int64
	Moneda        string
	Campos        map[string]any
	Origen        string
}

// Columna es una etapa con sus tarjetas y sus totales. Los totales van POR
// MONEDA: sumar soles con dolares da un numero que no existe en ninguna.
type Columna struct {
	Etapa    repositorios.Etapa
	Negocios []repositorios.Negocio
	Abiertos int
	Totales  map[string]int64
	SinValor int
}

type Tablero struct {
	Embudo   repositorios.Embudo
	Columnas []Columna
	Abiertos int
	// Ocultos son los negocios abiertos que viven en una etapa archivada: no se
	// pintan, pero no desaparecen del conteo. Esconderlos en silencio haria que
	// el tablero no cuadre con la base y nadie sabria por que.
	Ocultos int
}

type FichaNegocio struct {
	Negocio     repositorios.Negocio
	Etapa       repositorios.Etapa
	Embudo      repositorios.Embudo
	Contacto    repositorios.ContactoCRM
	Actividades []repositorios.Actividad
}

func (s *ServicioVentas) Sembrar(ctx context.Context) (bool, error) {
	return s.Repo.Sembrar(ctx, s.dueno(), repositorios.MonedaPorDefecto)
}

func (s *ServicioVentas) Embudos(ctx context.Context) ([]repositorios.Embudo, error) {
	return s.Repo.Embudos(ctx, s.dueno())
}

func (s *ServicioVentas) CrearEmbudo(ctx context.Context, nombre, moneda string) (repositorios.Embudo, error) {
	return s.Repo.CrearEmbudo(ctx, s.dueno(), nombre, moneda)
}

func (s *ServicioVentas) EditarEmbudo(ctx context.Context, id int64, cambio repositorios.CambioEmbudo) (repositorios.Embudo, error) {
	return s.Repo.ActualizarEmbudo(ctx, s.dueno(), id, cambio)
}

func (s *ServicioVentas) CrearEtapa(ctx context.Context, embudoID int64, nombre, tipo string) (repositorios.Etapa, error) {
	return s.Repo.CrearEtapa(ctx, s.dueno(), embudoID, nombre, tipo)
}

func (s *ServicioVentas) EditarEtapa(ctx context.Context, id int64, cambio repositorios.CambioEtapa) (repositorios.Etapa, error) {
	return s.Repo.ActualizarEtapa(ctx, s.dueno(), id, cambio)
}

// Tablero arma las columnas con lo que hay abierto. Las etapas archivadas no se
// pintan, y sus negocios se cuentan aparte en Ocultos.
func (s *ServicioVentas) Tablero(ctx context.Context, embudoID int64) (Tablero, error) {
	embudo, err := s.embudo(ctx, embudoID)
	if err != nil {
		return Tablero{}, err
	}
	negocios, err := s.Repo.NegociosAbiertos(ctx, s.dueno(), embudo.ID)
	if err != nil {
		return Tablero{}, err
	}

	porEtapa := map[int64][]repositorios.Negocio{}
	for _, n := range negocios {
		porEtapa[n.EtapaID] = append(porEtapa[n.EtapaID], n)
	}

	visibles := 0
	columnas := make([]Columna, 0, len(embudo.Etapas))
	for _, etapa := range embudo.Etapas {
		if etapa.Archivada {
			continue
		}
		columna := Columna{Etapa: etapa, Totales: map[string]int64{}}
		for _, n := range porEtapa[etapa.ID] {
			columna.Negocios = append(columna.Negocios, n)
			if n.ValorCentavos == nil {
				columna.SinValor++
				continue
			}
			columna.Totales[n.Moneda] += *n.ValorCentavos
		}
		columna.Abiertos = len(columna.Negocios)
		visibles += columna.Abiertos
		columnas = append(columnas, columna)
	}
	return Tablero{
		Embudo:   embudo,
		Columnas: columnas,
		Abiertos: visibles,
		Ocultos:  len(negocios) - visibles,
	}, nil
}

func (s *ServicioVentas) Ficha(ctx context.Context, id uuid.UUID) (FichaNegocio, error) {
	negocio, err := s.Repo.NegocioPorUUID(ctx, s.dueno(), id)
	if err != nil {
		return FichaNegocio{}, err
	}
	embudo, err := s.Repo.EmbudoPorID(ctx, s.dueno(), negocio.EmbudoID)
	if err != nil {
		return FichaNegocio{}, err
	}
	etapa, ok := buscarEtapa(embudo, negocio.EtapaID)
	if !ok {
		return FichaNegocio{}, repositorios.ErrEtapaNoExiste
	}
	contacto, err := s.Repo.ContactoPorJID(ctx, negocio.ContactoJID)
	if err != nil {
		return FichaNegocio{}, err
	}
	actividades, err := s.Repo.Actividades(ctx, negocio.ID, 50)
	if err != nil {
		return FichaNegocio{}, err
	}
	return FichaNegocio{
		Negocio:     negocio,
		Etapa:       etapa,
		Embudo:      embudo,
		Contacto:    contacto,
		Actividades: actividades,
	}, nil
}

// CrearDesdeConversacion abre un negocio para el contacto de una conversacion,
// sin que quien llama tenga que saber de embudos ni de etapas: el negocio
// entra en la primera etapa del embudo por defecto, que es donde empieza
// cualquier venta.
func (s *ServicioVentas) CrearDesdeConversacion(ctx context.Context, contactoJID, titulo string, valorCentavos *int64) (repositorios.Negocio, error) {
	embudo, err := s.Repo.EmbudoPorDefecto(ctx, s.dueno())
	if err != nil {
		return repositorios.Negocio{}, err
	}
	etapaID := int64(0)
	for _, e := range embudo.Etapas {
		if e.Archivada {
			continue
		}
		if e.Tipo == "ganado" || e.Tipo == "perdido" {
			continue
		}
		etapaID = e.ID
		break
	}
	if etapaID == 0 {
		return repositorios.Negocio{}, ErrSinEtapaDeEntrada
	}
	return s.Crear(ctx, EntradaNegocio{
		EmbudoID:      embudo.ID,
		EtapaID:       etapaID,
		ContactoJID:   contactoJID,
		Titulo:        titulo,
		ValorCentavos: valorCentavos,
		Moneda:        embudo.Moneda,
		Origen:        "bandeja",
	})
}

func (s *ServicioVentas) Crear(ctx context.Context, entrada EntradaNegocio) (repositorios.Negocio, error) {
	embudo, err := s.embudo(ctx, entrada.EmbudoID)
	if err != nil {
		return repositorios.Negocio{}, err
	}
	etapa, err := s.etapaParaEntrar(embudo, entrada.EtapaID)
	if err != nil {
		return repositorios.Negocio{}, err
	}
	// crear directo en 'perdido' dejaria un negocio perdido sin motivo, que es
	// justo el dato que hace util el reporte de perdidas.
	if etapa.Tipo == "perdido" {
		return repositorios.Negocio{}, ErrNoSeCreaPerdido
	}

	titulo := strings.TrimSpace(entrada.Titulo)
	if titulo == "" {
		titulo = s.tituloPorDefecto(ctx, entrada.ContactoJID)
	}
	moneda := strings.ToUpper(strings.TrimSpace(entrada.Moneda))
	if moneda == "" {
		moneda = embudo.Moneda
	}
	origen := entrada.Origen
	if origen == "" {
		origen = "manual"
	}
	campos := entrada.Campos
	if campos == nil {
		campos = map[string]any{}
	}
	if entrada.ContactoJID != "" {
		if err := s.Repo.AsegurarContacto(ctx, entrada.ContactoJID); err != nil {
			return repositorios.Negocio{}, err
		}
	}

	primera, err := s.Repo.PrimeraPosicionDeEtapa(ctx, etapa.ID, 0)
	if err != nil {
		return repositorios.Negocio{}, err
	}

	return s.Repo.CrearNegocio(ctx, repositorios.Negocio{
		OwnerID:       s.dueno(),
		EmbudoID:      embudo.ID,
		EtapaID:       etapa.ID,
		ContactoJID:   entrada.ContactoJID,
		Titulo:        titulo,
		ValorCentavos: entrada.ValorCentavos,
		Moneda:        moneda,
		Posicion:      PosicionDeEntrada(primera),
		Campos:        campos,
		Origen:        origen,
		Estado:        estadoDeLaEtapa(etapa),
		CerradoEn:     cierreDeLaEtapa(etapa),
	}, []repositorios.ActividadNueva{{
		Tipo:    "negocio_creado",
		Payload: map[string]any{"etapa_id": etapa.ID, "origen": origen},
		Autor:   "sistema",
	}})
}

func (s *ServicioVentas) Editar(ctx context.Context, id uuid.UUID, cambio repositorios.CambioNegocio, autor string) (repositorios.Negocio, error) {
	antes, err := s.Repo.NegocioPorUUID(ctx, s.dueno(), id)
	if err != nil {
		return repositorios.Negocio{}, err
	}

	actividades := []repositorios.ActividadNueva{}
	if cambio.LimpiarValor || cambio.ValorCentavos != nil {
		payload := map[string]any{"antes": antes.ValorCentavos, "moneda": antes.Moneda}
		if cambio.ValorCentavos != nil {
			payload["despues"] = *cambio.ValorCentavos
		}
		actividades = append(actividades, repositorios.ActividadNueva{
			Tipo: "valor_cambiado", Payload: payload, Autor: autorDe(autor),
		})
	}
	if cambio.ContactoJID != nil && *cambio.ContactoJID != antes.ContactoJID {
		if err := s.Repo.AsegurarContacto(ctx, *cambio.ContactoJID); err != nil {
			return repositorios.Negocio{}, err
		}
		actividades = append(actividades, repositorios.ActividadNueva{
			Tipo:    "contacto_vinculado",
			Payload: map[string]any{"antes": antes.ContactoJID, "despues": *cambio.ContactoJID},
			Autor:   autorDe(autor),
		})
	}
	if len(actividades) == 0 {
		actividades = append(actividades, repositorios.ActividadNueva{
			Tipo: "negocio_editado", Payload: map[string]any{}, Autor: autorDe(autor),
		})
	}
	return s.Repo.ActualizarNegocio(ctx, s.dueno(), id, cambio, actividades)
}

// Mover lleva un negocio a otra etapa. Soltar la tarjeta en la misma columna no
// es un cambio y no ensucia la timeline.
func (s *ServicioVentas) Mover(ctx context.Context, id uuid.UUID, aEtapaID int64, motivo, autor string) (repositorios.Negocio, error) {
	negocio, err := s.Repo.NegocioPorUUID(ctx, s.dueno(), id)
	if err != nil {
		return repositorios.Negocio{}, err
	}
	embudo, err := s.Repo.EmbudoPorID(ctx, s.dueno(), negocio.EmbudoID)
	if err != nil {
		return repositorios.Negocio{}, err
	}
	etapa, ok := buscarEtapa(embudo, aEtapaID)
	if !ok || etapa.Archivada {
		return repositorios.Negocio{}, ErrEtapaDeOtroEmbudo
	}
	return s.moverA(ctx, negocio, etapa, motivo, autor)
}

// Cerrar es el atajo de mover a la etapa de cierre. Existe para que la pantalla
// y el agente no tengan que buscar cual es esa etapa en cada llamada.
func (s *ServicioVentas) Cerrar(ctx context.Context, id uuid.UUID, resultado, motivo, autor string) (repositorios.Negocio, error) {
	resultado = strings.ToLower(strings.TrimSpace(resultado))
	if resultado != "ganado" && resultado != "perdido" {
		return repositorios.Negocio{}, fmt.Errorf("resultado invalido: %q (usa ganado o perdido)", resultado)
	}
	negocio, err := s.Repo.NegocioPorUUID(ctx, s.dueno(), id)
	if err != nil {
		return repositorios.Negocio{}, err
	}
	embudo, err := s.Repo.EmbudoPorID(ctx, s.dueno(), negocio.EmbudoID)
	if err != nil {
		return repositorios.Negocio{}, err
	}
	etapa, ok := embudo.EtapaDeCierre(resultado)
	if !ok {
		return repositorios.Negocio{}, fmt.Errorf("el embudo %q no tiene etapa de %s", embudo.Nombre, resultado)
	}
	if negocio.Estado == resultado && negocio.EtapaID == etapa.ID {
		return repositorios.Negocio{}, ErrNegocioYaCerrado
	}
	return s.moverA(ctx, negocio, etapa, motivo, autor)
}

func (s *ServicioVentas) Anotar(ctx context.Context, id uuid.UUID, texto, autor string) error {
	texto = strings.TrimSpace(texto)
	if texto == "" {
		return ErrNotaVacia
	}
	negocio, err := s.Repo.NegocioPorUUID(ctx, s.dueno(), id)
	if err != nil {
		return err
	}
	return s.Repo.AnotarActividad(ctx, negocio.ID, repositorios.ActividadNueva{
		Tipo: "nota", Payload: map[string]any{"texto": texto}, Autor: autorDe(autor),
	})
}

// RegistrarActividad anota una linea en la timeline de un negocio por id
// interno. La usan los modulos que ya tienen el id a mano (el motor de
// seguimiento, el recordatorio) y que no necesitan pasar por la ficha.
//
// El tipo se valida contra el vocabulario: escribir un tipo que la pantalla no
// sabe pintar no es un error de tipos en Go, asi que se comprueba aqui.
func (s *ServicioVentas) RegistrarActividad(ctx context.Context, negocioID int64, tipo string,
	payload map[string]any, autor string) error {
	if !TipoDeActividadValido(tipo) {
		return fmt.Errorf("el tipo de actividad %q no esta en el vocabulario", tipo)
	}
	return s.Repo.AnotarActividad(ctx, negocioID, repositorios.ActividadNueva{
		Tipo: tipo, Payload: payload, Autor: autorDe(autor),
	})
}

// moverA concentra la unica transicion de estado del sistema. estado y
// cerrado_en salen del TIPO de la etapa destino, no de lo que mande la pantalla.
func (s *ServicioVentas) moverA(ctx context.Context, negocio repositorios.Negocio, etapa repositorios.Etapa, motivo, autor string) (repositorios.Negocio, error) {
	if negocio.EtapaID == etapa.ID {
		return negocio, nil
	}

	estado := "abierto"
	var cerradoEn *time.Time
	motivoFinal := ""
	switch etapa.Tipo {
	case "ganado":
		ahora := time.Now().UTC()
		estado, cerradoEn = "ganado", &ahora
	case "perdido":
		motivo = strings.TrimSpace(motivo)
		if motivo == "" {
			return repositorios.Negocio{}, ErrMotivoObligatorio
		}
		ahora := time.Now().UTC()
		estado, cerradoEn, motivoFinal = "perdido", &ahora, motivo
	}

	primera, err := s.Repo.PrimeraPosicionDeEtapa(ctx, etapa.ID, negocio.ID)
	if err != nil {
		return repositorios.Negocio{}, err
	}

	actividades := []repositorios.ActividadNueva{{
		Tipo: "etapa_cambiada",
		Payload: map[string]any{
			"de_etapa_id": negocio.EtapaID,
			"a_etapa_id":  etapa.ID,
			"de_estado":   negocio.Estado,
			"a_estado":    estado,
		},
		Autor: autorDe(autor),
	}}
	if estado != "abierto" {
		tipo := "negocio_ganado"
		if estado == "perdido" {
			tipo = "negocio_perdido"
		}
		payload := map[string]any{"valor_centavos": negocio.ValorCentavos, "moneda": negocio.Moneda}
		if motivoFinal != "" {
			payload["motivo"] = motivoFinal
		}
		actividades = append(actividades, repositorios.ActividadNueva{
			Tipo: tipo, Payload: payload, Autor: autorDe(autor),
		})
	}

	var motivoPtr *string
	if motivoFinal != "" {
		motivoPtr = &motivoFinal
	}
	return s.Repo.MoverNegocio(ctx, s.dueno(), negocio.UUID, etapa.ID,
		PosicionDeEntrada(primera), estado, cerradoEn, motivoPtr, actividades)
}

func (s *ServicioVentas) embudo(ctx context.Context, embudoID int64) (repositorios.Embudo, error) {
	if embudoID > 0 {
		embudo, err := s.Repo.EmbudoPorID(ctx, s.dueno(), embudoID)
		if errors.Is(err, repositorios.ErrEmbudoNoExiste) {
			return repositorios.Embudo{}, ErrSinEmbudo
		}
		return embudo, err
	}
	embudo, err := s.Repo.EmbudoPorDefecto(ctx, s.dueno())
	if errors.Is(err, repositorios.ErrEmbudoNoExiste) {
		return repositorios.Embudo{}, ErrSinEmbudo
	}
	return embudo, err
}

// etapaParaEntrar: si no se pide etapa, se entra por la de menor posicion.
func (s *ServicioVentas) etapaParaEntrar(embudo repositorios.Embudo, etapaID int64) (repositorios.Etapa, error) {
	if etapaID > 0 {
		etapa, ok := buscarEtapa(embudo, etapaID)
		if !ok || etapa.Archivada {
			return repositorios.Etapa{}, ErrEtapaDeOtroEmbudo
		}
		return etapa, nil
	}
	entrada, ok := embudo.EtapaDeEntrada()
	if !ok {
		return repositorios.Etapa{}, ErrEtapaDeOtroEmbudo
	}
	return entrada, nil
}

func (s *ServicioVentas) tituloPorDefecto(ctx context.Context, jid string) string {
	if jid == "" {
		return "Negocio sin titulo"
	}
	contacto, err := s.Repo.ContactoPorJID(ctx, jid)
	if err == nil {
		if nombre := strings.TrimSpace(contacto.Nombre); nombre != "" {
			return nombre
		}
		if numero := strings.TrimSpace(contacto.Numero); numero != "" {
			return numero
		}
	}
	if i := strings.IndexByte(jid, '@'); i > 0 {
		return jid[:i]
	}
	return jid
}

func buscarEtapa(embudo repositorios.Embudo, id int64) (repositorios.Etapa, bool) {
	for _, etapa := range embudo.Etapas {
		if etapa.ID == id {
			return etapa, true
		}
	}
	return repositorios.Etapa{}, false
}

// estadoDeLaEtapa y cierreDeLaEtapa son la regla de que el estado sale del TIPO
// de la etapa y no de lo que mande la pantalla. Se usan al crear (una venta ya
// cerrada que se carga a mano) y al mover.
func estadoDeLaEtapa(etapa repositorios.Etapa) string {
	if etapa.Tipo == "ganado" || etapa.Tipo == "perdido" {
		return etapa.Tipo
	}
	return "abierto"
}

func cierreDeLaEtapa(etapa repositorios.Etapa) *time.Time {
	if etapa.Tipo != "ganado" && etapa.Tipo != "perdido" {
		return nil
	}
	ahora := time.Now().UTC()
	return &ahora
}
func autorDe(autor string) string {
	autor = strings.TrimSpace(autor)
	if autor == "" {
		return "dueno"
	}
	return autor
}
