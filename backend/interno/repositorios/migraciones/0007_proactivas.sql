-- fase 6.9: lo que el agente hace sin que se lo pidan.
--
-- dos huecos que quedaban: donde apuntar un problema que el agente detecta
-- solo, y donde guardar el valor que vio la ultima vez una programacion.
-- sin lo segundo, una vigilancia no tiene con que comparar y avisa siempre
-- o no avisa nunca.

-- de donde salio la tarea. 'manual' es lo que pide el dueno, 'proactivo' lo
-- que abre el agente por su cuenta, 'programacion' lo que crea un despertar
alter table tareas add column if not exists origen text not null default 'manual';

do $$
begin
    if not exists (
        select 1 from pg_constraint where conname = 'tareas_origen_check'
    ) then
        alter table tareas add constraint tareas_origen_check
            check (origen in ('manual', 'proactivo', 'programacion'));
    end if;
end $$;

-- un problema abierto por el agente necesita saberse cerrado por alguien, o
-- se queda para siempre en la lista
alter table tareas add column if not exists cerrada timestamptz;

-- observaciones de una programacion: el valor que se vio la ultima vez.
--
-- la clave es corta y estable ("ultimo_mensaje", "precio", "estado") porque
-- es lo que se compara entre ejecuciones: si cambia el nombre, cambia el
-- historial y la vigilancia se rompe en silencio
create table if not exists observaciones_programacion (
    id              bigint generated always as identity primary key,
    programacion_id bigint not null references programaciones (id) on delete cascade,
    clave           text not null check (char_length(clave) between 1 and 80),
    -- el valor observado, en texto comparable
    valor           text not null default '' check (char_length(valor) <= 2000),
    nota            text not null default '' check (char_length(nota) <= 2000),
    -- cuando se observo de verdad, no cuando se guardo
    observada       timestamptz not null default now(),
    creada          timestamptz not null default now()
);

-- la ultima observacion de cada clave es lo que se lee al despertar
create index if not exists observaciones_programacion_ultima
    on observaciones_programacion (programacion_id, clave, observada desc);