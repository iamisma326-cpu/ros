package repositorios

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// La lectura de los reportes: filas crudas, sin decidir nada.
//
// Aqui no hay sumas ni porcentajes a proposito. El repositorio devuelve lo que
// hay y servicios/reportes.go decide que significa. La razon es que las reglas
// de un reporte (que queda fuera, que es una venta, como se agrupa) se prueban
// mejor sin base de datos, con filas inventadas.

// VentaCerrada es un negocio que ya termino, con lo justo para contarlo.
type VentaCerrada struct {
	UUID          uuid.UUID
	Titulo        string
	ContactoJID   string
	EtapaID       int64
	EtapaNombre   string
	ValorCentavos *int64
	Moneda        string
	Estado        string
	MotivoPerdida string
	Origen        string
	CerradoEn     *time.Time
	Creado        time.Time
}

// Cerrados trae los negocios ganados y perdidos para el reporte.
//
// Incluye los que no tienen `cerrado_en` aunque esten fuera de la ventana: sin
// fecha no hay forma de recortarlos, y callarlos seria peor que contarlos aparte
// (el servicio los declara en `excluidos.sin_fecha_de_cierre`).
//
// Devuelve `truncado` cuando se llego al tope de filas: un reporte recortado se
// declara, nunca se presenta como total.
func (r *RepoVentas) Cerrados(ctx context.Context, ownerID string, desde, hasta time.Time, limite int) ([]VentaCerrada, bool, error) {
	if limite <= 0 || limite > 20000 {
		limite = 5000
	}
	filas, err := r.pool.Query(ctx, `
		select n.uuid, n.titulo, coalesce(n.contacto_jid, ''), n.etapa_id, e.nombre,
		       n.valor_centavos, n.moneda, n.estado, coalesce(n.motivo_perdida, ''),
		       n.origen, n.cerrado_en, n.creado
		from negocios n
		join etapas e on e.id = n.etapa_id
		where n.owner_id = $1
		  and n.estado in ('ganado', 'perdido')
		  and (n.cerrado_en is null or (n.cerrado_en >= $2 and n.cerrado_en < $3))
		order by n.cerrado_en nulls last, n.id
		limit $4`, duenoDe(ownerID), desde, hasta, limite+1)
	if err != nil {
		return nil, false, err
	}
	defer filas.Close()

	salida := make([]VentaCerrada, 0, 64)
	for filas.Next() {
		var v VentaCerrada
		if err := filas.Scan(&v.UUID, &v.Titulo, &v.ContactoJID, &v.EtapaID, &v.EtapaNombre,
			&v.ValorCentavos, &v.Moneda, &v.Estado, &v.MotivoPerdida,
			&v.Origen, &v.CerradoEn, &v.Creado); err != nil {
			return nil, false, err
		}
		salida = append(salida, v)
	}
	if err := filas.Err(); err != nil {
		return nil, false, err
	}

	truncado := len(salida) > limite
	if truncado {
		salida = salida[:limite]
	}
	return salida, truncado, nil
}

// Movimiento es la entrada de un negocio a una etapa, tal como la dejo la
// timeline. `negocio_creado` cuenta como entrada a la etapa donde nacio.
type Movimiento struct {
	NegocioID int64
	EtapaID   int64
	Posicion  float64
	Cuando    time.Time
	// CerradoEn viene repetido en cada fila del negocio: es lo que permite medir
	// el ultimo tramo (de la ultima etapa al cierre) sin una segunda consulta.
	CerradoEn *time.Time
}

// MovimientosDeLosQueSeMovieron trae la historia completa de los negocios que se
// movieron dentro de la ventana.
//
// Se leen TODOS los movimientos de esos negocios, no solo los de la ventana: sin
// los de antes no se puede saber de donde venian, y la mitad de la pregunta del
// embudo ("cuantos pasaron de aqui a alla") se queda sin respuesta.
func (r *RepoVentas) MovimientosDeLosQueSeMovieron(ctx context.Context, ownerID string, desde, hasta time.Time, limite int) ([]Movimiento, bool, error) {
	if limite <= 0 || limite > 40000 {
		limite = 8000
	}
	filas, err := r.pool.Query(ctx, `
		with tocados as (
			select distinct a.negocio_id
			from negocio_actividades a
			join negocios n on n.id = a.negocio_id
			where n.owner_id = $1
			  and a.cuando >= $2 and a.cuando < $3
			  and a.tipo in ('negocio_creado', 'etapa_cambiada')
		)
		select a.negocio_id,
		       coalesce((a.payload->>'etapa_id')::bigint, (a.payload->>'a_etapa_id')::bigint) as etapa_id,
		       e.posicion, a.cuando, n.cerrado_en
		from negocio_actividades a
		join tocados t on t.negocio_id = a.negocio_id
		join negocios n on n.id = a.negocio_id
		join etapas e on e.id = coalesce((a.payload->>'etapa_id')::bigint, (a.payload->>'a_etapa_id')::bigint)
		where a.tipo in ('negocio_creado', 'etapa_cambiada')
		order by a.negocio_id, a.cuando, a.id
		limit $4`, duenoDe(ownerID), desde, hasta, limite+1)
	if err != nil {
		return nil, false, err
	}
	defer filas.Close()

	salida := make([]Movimiento, 0, 128)
	for filas.Next() {
		var m Movimiento
		if err := filas.Scan(&m.NegocioID, &m.EtapaID, &m.Posicion, &m.Cuando, &m.CerradoEn); err != nil {
			return nil, false, err
		}
		salida = append(salida, m)
	}
	if err := filas.Err(); err != nil {
		return nil, false, err
	}

	truncado := len(salida) > limite
	if truncado {
		salida = salida[:limite]
	}
	return salida, truncado, nil
}
