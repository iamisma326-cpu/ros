package repositorios

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"ros/backend/interno/modelos"
)

// El conocimiento: fuentes, documentos y fragmentos.

var (
	// ErrFuenteNoExiste = la fuente pedida no está o no es de este dueño.
	ErrFuenteNoExiste = errors.New("la fuente no existe")
	// ErrNombreDeFuenteRepetido = ya hay una fuente con ese nombre para este
	// dueño (índice único por dueño y nombre).
	ErrNombreDeFuenteRepetido = errors.New("ya tienes una fuente con ese nombre")
)

type RepoConocimiento struct{ pool *pgxpool.Pool }

// consultaDeBusqueda convierte la pregunta del cliente en una búsqueda que
// no exige todas las palabras: «¿cuánto cuesta el rack de 6 botellas?»
// tiene que encontrar un fragmento que solo dice «rack» y «cuesta». Con el
// tsquery normal (todas las palabras) la pregunta natural fallaba y el
// agente contestaba de memoria. Con "palabra | palabra" bastan algunas y el
// ranking ordena la mejor coincidencia primero.
func consultaDeBusqueda(consulta string) string {
	// Palabras que están en cualquier frase y no dicen nada del contenido.
	parasitas := map[string]bool{
		"de": true, "el": true, "la": true, "los": true, "las": true,
		"un": true, "una": true, "del": true, "al": true,
		"y": true, "o": true, "que": true, "en": true, "por": true,
		"con": true, "para": true, "es": true, "son": true, "hay": true,
		"se": true, "lo": true, "le": true, "te": true, "me": true,
		"su": true, "si": true, "no": true,
	}
	tildes := map[rune]string{'á': "a", 'é': "e", 'í': "i", 'ó': "o", 'ú': "u", 'ü': "u"}
	palabras := make([]string, 0, 8)
	vista := map[string]bool{}
	for _, palabra := range strings.Fields(strings.ToLower(consulta)) {
		var limpia strings.Builder
		for _, r := range palabra {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				continue
			}
			// sin acentos: «garantía» y «garantia» buscan lo mismo
			if cambio, hay := tildes[r]; hay {
				limpia.WriteString(cambio)
			} else {
				limpia.WriteRune(r)
			}
		}
		palabra = limpia.String()
		if len(palabra) < 2 || parasitas[palabra] || vista[palabra] {
			continue
		}
		vista[palabra] = true
		palabras = append(palabras, palabra)
	}
	if len(palabras) == 0 {
		return ""
	}
	return strings.Join(palabras, " | ")
}

func NuevoRepoConocimiento(pool *pgxpool.Pool) *RepoConocimiento {
	return &RepoConocimiento{pool: pool}
}

const columnasFuente = `
  f.id, f.owner_id, f.nombre, f.tipo, f.url, f.contenido, f.estado, f.motivo,
  f.creado, f.actualizado`

// Fuentes lista las fuentes del dueño con su tamaño.
func (r *RepoConocimiento) Fuentes(ctx context.Context, ownerID string) ([]modelos.FuenteDeConocimiento, error) {
	filas, err := r.pool.Query(ctx, `
		select `+columnasFuente+`,
		  (select count(*) from conocimiento_documentos d where d.fuente_id = f.id),
		  (select count(*) from conocimiento_fragmentos fr
		     join conocimiento_documentos d on d.id = fr.documento_id
		    where d.fuente_id = f.id)
		from conocimiento_fuentes f
		where f.owner_id = $1
		order by f.nombre asc`, ownerID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var lista []modelos.FuenteDeConocimiento
	for filas.Next() {
		var f modelos.FuenteDeConocimiento
		if err := filas.Scan(&f.ID, &f.OwnerID, &f.Nombre, &f.Tipo, &f.URL, &f.Contenido,
			&f.Estado, &f.Motivo, &f.Creado, &f.Actualizado, &f.Documentos, &f.Fragmentos); err != nil {
			return nil, err
		}
		lista = append(lista, f)
	}
	return lista, filas.Err()
}

// FuentePorID busca una fuente del dueño, con lo que tiene indexado.
func (r *RepoConocimiento) FuentePorID(ctx context.Context, ownerID string, id int64) (modelos.FuenteDeConocimiento, error) {
	var f modelos.FuenteDeConocimiento
	err := r.pool.QueryRow(ctx, `
		select `+columnasFuente+`,
		  (select count(*) from conocimiento_documentos d where d.fuente_id = f.id),
		  (select count(*) from conocimiento_fragmentos fr
		     join conocimiento_documentos d on d.id = fr.documento_id
		    where d.fuente_id = f.id)
		from conocimiento_fuentes f
		where f.id = $1 and f.owner_id = $2`, id, ownerID).
		Scan(&f.ID, &f.OwnerID, &f.Nombre, &f.Tipo, &f.URL, &f.Contenido, &f.Estado,
			&f.Motivo, &f.Creado, &f.Actualizado, &f.Documentos, &f.Fragmentos)
	if errors.Is(err, pgx.ErrNoRows) {
		return modelos.FuenteDeConocimiento{}, ErrFuenteNoExiste
	}
	return f, err
}

// CrearFuente da de alta una fuente sin indexar.
func (r *RepoConocimiento) CrearFuente(ctx context.Context, f modelos.FuenteDeConocimiento) (modelos.FuenteDeConocimiento, error) {
	if f.Tipo == "" {
		f.Tipo = "texto"
	}
	if f.Estado == "" {
		f.Estado = modelos.FuentePendiente
	}
	var id int64
	err := r.pool.QueryRow(ctx, `
		insert into conocimiento_fuentes (owner_id, nombre, tipo, url, contenido, estado)
		values ($1, $2, $3, $4, $5, $6) returning id`,
		f.OwnerID, f.Nombre, f.Tipo, f.URL, f.Contenido, f.Estado).Scan(&id)
	if err != nil {
		// 23505: el índice único por dueño y nombre ya tiene esa fuente.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return modelos.FuenteDeConocimiento{}, ErrNombreDeFuenteRepetido
		}
		return modelos.FuenteDeConocimiento{}, err
	}
	return r.FuentePorID(ctx, f.OwnerID, id)
}

// ActualizarFuente cambia el contenido o el nombre. Marca la fuente como
// pendiente: el texto cambió, así que lo indexado ya no vale.
func (r *RepoConocimiento) ActualizarFuente(ctx context.Context, ownerID string, id int64,
	nombre, contenido, url string) (modelos.FuenteDeConocimiento, error) {

	_, err := r.pool.Exec(ctx, `
		update conocimiento_fuentes set
		  nombre = $2, contenido = $3, url = $4, estado = 'pendiente', motivo = '',
		  actualizado = now()
		where id = $1 and owner_id = $5`, id, nombre, contenido, url, ownerID)
	if err != nil {
		return modelos.FuenteDeConocimiento{}, err
	}
	return r.FuentePorID(ctx, ownerID, id)
}

// MarcarFuente deja el resultado de la indexación.
func (r *RepoConocimiento) MarcarFuente(ctx context.Context, id int64, estado, motivo string) error {
	_, err := r.pool.Exec(ctx, `
		update conocimiento_fuentes set estado = $2, motivo = $3, actualizado = now()
		where id = $1`, id, estado, motivo)
	return err
}

// BorrarFuente elimina la fuente, sus documentos y sus fragmentos.
func (r *RepoConocimiento) BorrarFuente(ctx context.Context, ownerID string, id int64) error {
	res, err := r.pool.Exec(ctx, `delete from conocimiento_fuentes where id = $1 and owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrFuenteNoExiste
	}
	return nil
}

// DocumentoExistente dice si ese contenido ya está indexado en la fuente.
// Reindexar el mismo texto no puede duplicar fragmentos.
func (r *RepoConocimiento) DocumentoExistente(ctx context.Context, fuenteID int64, hash string) (bool, error) {
	var hay bool
	err := r.pool.QueryRow(ctx, `
		select exists (select 1 from conocimiento_documentos where fuente_id = $1 and hash = $2)`,
		fuenteID, hash).Scan(&hay)
	return hay, err
}

// GuardarDocumento indexa un documento con sus fragmentos.
func (r *RepoConocimiento) GuardarDocumento(ctx context.Context, fuenteID int64, titulo, hash string,
	fragmentos []string) error {

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var documentoID int64
	if err := tx.QueryRow(ctx, `
		insert into conocimiento_documentos (fuente_id, titulo, hash)
		values ($1, $2, $3) returning id`, fuenteID, titulo, hash).Scan(&documentoID); err != nil {
		return err
	}
	for i, texto := range fragmentos {
		if _, err := tx.Exec(ctx, `
			insert into conocimiento_fragmentos (documento_id, ordinal, texto)
			values ($1, $2, $3)`, documentoID, i, texto); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// BorrarDocumentosDe vacía lo indexado de una fuente: se reindexa entera.
func (r *RepoConocimiento) BorrarDocumentosDe(ctx context.Context, fuenteID int64) error {
	_, err := r.pool.Exec(ctx, `delete from conocimiento_documentos where fuente_id = $1`, fuenteID)
	return err
}

// BuscarFragmentos busca en el conocimiento de las fuentes indicadas. Sin
// fuentes no busca nada: un agente sin conocimiento no cita.
func (r *RepoConocimiento) BuscarFragmentos(ctx context.Context, fuenteIDs []int64,
	consulta string, limite int) ([]modelos.FragmentoDeConocimiento, error) {

	if len(fuenteIDs) == 0 {
		return nil, nil
	}
	if limite <= 0 || limite > 20 {
		limite = 5
	}
	consultaTS := consultaDeBusqueda(consulta)
	if consultaTS == "" {
		return nil, nil
	}
	consulta = consultaTS
	filas, err := r.pool.Query(ctx, `
		select fr.id, d.fuente_id, f.nombre, fr.ordinal, fr.texto,
		       ts_rank(fr.tsv, q) as ranking
		from conocimiento_fragmentos fr
		join conocimiento_documentos d on d.id = fr.documento_id
		join conocimiento_fuentes f on f.id = d.fuente_id
		cross join to_tsquery('spanish', $1) q
		where fr.tsv @@ q and d.fuente_id = any($2)
		order by ranking desc, fr.id asc
		limit $3`, consulta, fuenteIDs, limite)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var lista []modelos.FragmentoDeConocimiento
	for filas.Next() {
		var f modelos.FragmentoDeConocimiento
		if err := filas.Scan(&f.ID, &f.FuenteID, &f.Fuente, &f.Ordinal, &f.Texto, &f.Ranking); err != nil {
			return nil, err
		}
		lista = append(lista, f)
	}
	return lista, filas.Err()
}

// FuentesDeVersion devuelve las fuentes que conoce una versión del agente.
func (r *RepoConocimiento) FuentesDeVersion(ctx context.Context, versionID int64) ([]int64, error) {
	filas, err := r.pool.Query(ctx, `
		select fuente_id from agente_version_conocimiento where version_id = $1
		order by fuente_id`, versionID)
	if err != nil {
		return nil, err
	}
	defer filas.Close()

	var lista []int64
	for filas.Next() {
		var id int64
		if err := filas.Scan(&id); err != nil {
			return nil, err
		}
		lista = append(lista, id)
	}
	return lista, filas.Err()
}

// AsignarFuentes reemplaza el conocimiento de una versión.
func (r *RepoConocimiento) AsignarFuentes(ctx context.Context, ownerID string, versionID int64,
	fuenteIDs []int64) error {

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `delete from agente_version_conocimiento where version_id = $1`,
		versionID); err != nil {
		return err
	}
	for _, fuenteID := range fuenteIDs {
		// solo se asignan fuentes del dueño: un id de otra cuenta no entra.
		if _, err := tx.Exec(ctx, `
			insert into agente_version_conocimiento (version_id, fuente_id)
			select $1, id from conocimiento_fuentes where id = $2 and owner_id = $3
			on conflict do nothing`, versionID, fuenteID, ownerID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
