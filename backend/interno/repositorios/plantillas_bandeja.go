package repositorios

import (
	"context"
	"errors"
	"time"
)

var ErrPlantillaNoExiste = errors.New("la plantilla no existe")

type PlantillaBandeja struct {
	ID          int64
	Titulo      string
	Texto       string
	Actualizado time.Time
}

func (r *RepoBandeja) Plantillas(ctx context.Context) ([]PlantillaBandeja, error) {
	filas, err := r.pool.Query(ctx, `select id, titulo, texto, actualizado
     from plantillas_bandeja
     order by actualizado desc, id desc`)
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	salida := make([]PlantillaBandeja, 0, 8)
	for filas.Next() {
		var p PlantillaBandeja
		if err := filas.Scan(&p.ID, &p.Titulo, &p.Texto, &p.Actualizado); err != nil {
			return nil, err
		}
		salida = append(salida, p)
	}
	return salida, filas.Err()
}

func (r *RepoBandeja) CrearPlantilla(ctx context.Context, titulo, texto string) (PlantillaBandeja, error) {
	var p PlantillaBandeja
	err := r.pool.QueryRow(ctx, `insert into plantillas_bandeja (titulo, texto)
     values ($1, $2)
     returning id, titulo, texto, actualizado`, titulo, texto).
		Scan(&p.ID, &p.Titulo, &p.Texto, &p.Actualizado)
	return p, err
}

func (r *RepoBandeja) BorrarPlantilla(ctx context.Context, id int64) error {
	orden, err := r.pool.Exec(ctx, "delete from plantillas_bandeja where id = $1", id)
	if err != nil {
		return err
	}
	if orden.RowsAffected() == 0 {
		return ErrPlantillaNoExiste
	}
	return nil
}
