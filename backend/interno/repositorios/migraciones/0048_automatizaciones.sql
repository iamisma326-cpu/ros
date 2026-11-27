-- las automatizaciones.
--
-- Son la versión del dueño de los disparadores: «si el cliente dice X, hazme Y».
-- Se separan de los enrutadores a propósito: un enrutador decide QUÉ AGENTE
-- atiende; una automatización solo hace algo observable (etiquetar, pausar,
-- abrir un caso, contestar). Mezclar las dos cosas en una tabla haría que activar
-- un agente dependiera de que no hubiera una etiqueta puesta.

create table if not exists automatizaciones (
    id          bigint generated always as identity primary key,
    owner_id    text not null default 'dueno',
    nombre      text not null,
    activo      boolean not null default true,
    -- qué la dispara. Hoy solo el texto de un mensaje entrante.
    disparador  text not null default 'mensaje'
        check (disparador in ('mensaje')),
    -- las palabras, separadas como el dueño las escriba
    palabras    text[] not null default '{}',
    accion      text not null
        check (accion in ('etiquetar', 'pausar', 'abrir_caso', 'responder')),
    -- la etiqueta, el motivo de pausa o el texto de la respuesta
    valor       text not null default '',
    veces       int not null default 0,
    ultima_vez  timestamptz,
    creado      timestamptz not null default now()
);

create index if not exists automatizaciones_owner on automatizaciones (owner_id, activo);
