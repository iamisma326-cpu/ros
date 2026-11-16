-- agenda: lo que la pantalla ya sabia pedir y el servidor no contestaba.
--
-- la tabla de 0005 solo contemplaba "repetida" con cron obligatorio. la
-- pantalla ofrece tambien "una vez" con una fecha exacta, y manda runAt. sin
-- esta columna esa programacion no se podia guardar.

alter table programaciones add column if not exists run_at timestamptz;

-- una programacion de una sola vez no tiene cron: la fecha vive en run_at.
-- se relaja el not null de 0005 para no tener que inventar un cron falso.
alter table programaciones alter column cron drop not null;

-- el titulo es lo que el dueno ve; la instruccion es lo que recibe el agente.
-- 0005 solo tenia nombre, y la pantalla manda los dos por separado.
alter table programaciones alter column nombre drop constraint if exists programaciones_nombre_check;
alter table programaciones
    add constraint programaciones_nombre_check
    check (char_length(nombre) between 1 and 120);

-- una de una sola vez sin fecha no se puede programar nunca
alter table programaciones drop constraint if exists programaciones_una_vez_con_fecha;
alter table programaciones
    add constraint programaciones_una_vez_con_fecha
    check (tipo <> 'una-vez' or run_at is not null or proxima is not null);

-- el planificador tambien despierta las de una sola vez: el indice de 0005 ya
-- cubre estado = 'activa', asi que solo hace falta que proxima sea correcta
create index if not exists programaciones_run_at
    on programaciones (run_at) where estado = 'activa';

-- las ejecuciones manuales necesitan distinguirse de las del reloj: la pantalla
-- muestra las dos, pero solo las automaticas adelantan la proxima
alter table ejecuciones_programacion
    add column if not exists manual boolean not null default false;
alter table ejecuciones_programacion
    add column if not exists source_id text not null default '';

-- el mismo requestId no puede lanzar dos turnos: es lo que hace que pulsar
-- "Reintentar" tras un timeout compruebe en vez de duplicar
create unique index if not exists ejecuciones_manual_unica
    on ejecuciones_programacion (programacion_id, source_id)
    where source_id <> '';
