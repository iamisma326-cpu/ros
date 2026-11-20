-- fase 4: las tareas del crm y la ficha del negocio.
--
-- hasta ahora `tareas` era la libreta del agente: titulo, detalle, vence. eso
-- alcanza para "apunta esto", pero no para el trabajo de ventas, donde lo que
-- hay que hacer casi siempre es "llamar a este cliente por este negocio".
--
-- estas tres columnas son lo que falta para eso, y nada mas.

-- el negocio al que pertenece la tarea.
--
-- on delete set null y no cascade: si alguien borra un negocio, la tarea no
-- desaparece. "llamar a la clinica el jueves" sigue siendo cierto aunque la
-- tarjeta se haya borrado por error, y perder el aviso seria peor que tenerlo
-- huerfano.
alter table tareas add column if not exists negocio_id bigint
    references negocios (id) on delete set null;

-- cuando se aviso que estaba vencida.
--
-- sin esta marca el recordatorio se repetiria cada 5 minutos para siempre, que
-- es la forma mas rapida de que alguien apague las notificaciones y se pierda
-- tambien las que importan. null = todavia no se aviso. se vuelve a null cuando
-- la tarea se repite.
alter table tareas add column if not exists recordada timestamptz;

-- recurrencia simple: si se repite y cada cuanto.
--
-- 'ninguna' es el caso normal. las otras tres son lo que de verdad se repite en
-- una venta pequena: llamar todos los dias, visitar cada semana, facturar cada
-- mes. una regla rica (cada 2 martes y jueves) necesita una interfaz que nadie
-- pidio; esto se explica solo en un desplegable de cuatro opciones.
alter table tareas add column if not exists recurrencia text not null default 'ninguna';

do $$
begin
    if not exists (
        select 1 from pg_constraint where conname = 'tareas_recurrencia_check'
    ) then
        alter table tareas add constraint tareas_recurrencia_check
            check (recurrencia in ('ninguna', 'diaria', 'semanal', 'mensual'));
    end if;
end $$;

-- las tareas de un negocio, para pintarlas en la ficha. el indice lleva el
-- estado porque la ficha solo pinta las abiertas y el historial se pide aparte.
create index if not exists tareas_por_negocio
    on tareas (negocio_id, vence) where negocio_id is not null;

-- lo que mira el recordatorio: vencidas y todavia sin avisar.
--
-- es un indice parcial y no una consulta con dos filtros porque esta se corre
-- cada pocos minutos para siempre: con el indice, "que hay que avisar" cuesta
-- lo que mide la respuesta, no lo que mide la tabla.
create index if not exists tareas_por_recordar
    on tareas (owner_id, vence)
    where recordada is null and estado in ('pendiente', 'en-curso');
