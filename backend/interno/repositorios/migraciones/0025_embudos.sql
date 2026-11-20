-- 0025: el embudo de ventas. etapas ordenadas, una sola de cierre por tipo.
--
-- hasta aqui ros era una bandeja: chats, mensajes y un agente. no habia donde
-- poner un negocio ni un estado comercial, asi que cada conversacion moria
-- fuera de cualquier estructura.
--
-- dos decisiones que no son de estilo:
--
--   * la etapa de ENTRADA no lleva flag. es la de menor posicion entre las no
--     archivadas. un segundo lugar para la misma verdad es donde nace la
--     divergencia, y con un flag habria que mantenerlo coherente al reordenar.
--
--   * el embudo por defecto lo garantiza un indice unico parcial, no un if en
--     el codigo. dos embudos marcados como predeterminados dejan la ingesta
--     eligiendo uno al azar.
--
-- los nombres de tabla y columna van en espanol porque el resto del proyecto
-- tambien (hilos, turnos, tareas, programaciones). contacts y messages siguen
-- como estaban: no se renombra lo que ya funciona.

create table if not exists embudos (
    id          bigint generated always as identity primary key,
    owner_id    text not null default 'dueno',
    nombre      text not null,
    por_defecto boolean not null default false,
    archivado   boolean not null default false,
    -- moneda del embudo, motivos de perdida, campos personalizados,
    -- etapas donde el agente puede mover (agente_etapas)
    ajustes     jsonb not null default '{}'::jsonb,
    creado      timestamptz not null default now()
);

create unique index if not exists embudos_uno_por_defecto
    on embudos (owner_id) where por_defecto and not archivado;

create table if not exists etapas (
    id        bigint generated always as identity primary key,
    embudo_id bigint not null references embudos(id) on delete cascade,
    nombre    text not null,
    -- el orden del embudo ES la posicion. numeric y no int: mover una etapa
    -- entre otras dos tiene que poder hacerse sin reescribir las demas.
    posicion  numeric not null,
    tipo      text not null default 'normal'
              check (tipo in ('normal', 'ganado', 'perdido')),
    archivada boolean not null default false,
    ajustes   jsonb not null default '{}'::jsonb
);

create index if not exists etapas_del_embudo
    on etapas (embudo_id, posicion) where not archivada;

-- dos "ganado" en el mismo embudo harian ambiguo en cual cerrar un negocio
create unique index if not exists etapas_un_solo_cierre
    on etapas (embudo_id, tipo) where tipo <> 'normal' and not archivada;
