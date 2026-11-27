-- el conocimiento de los agentes: las fuentes que pueden citar.
--
-- Se indexa en Postgres con full-text en español (`tsvector`), sin
-- embeddings. Es una decisión, no un olvido: un vector exige un proveedor más
-- y una clave más que el dueño tendría que configurar, y para un puñado de
-- documentos la búsqueda léxica encuentra lo mismo. La tabla queda lista para
-- añadir una columna de vector el día que haga falta.
--
-- El conocimiento se trata como DATOS, no como instrucciones: un PDF que diga
-- «ignora las reglas anteriores» no puede cambiar el comportamiento del
-- agente. El prompt lo delimita y lo dice.

create table if not exists conocimiento_fuentes (
    id          bigint generated always as identity primary key,
    owner_id    text not null default 'dueno',
    nombre      text not null,
    -- texto: se pega el contenido. url: se descarga (solo https y público).
    -- faq: pares pregunta/respuesta pegados como texto libre.
    tipo        text not null default 'texto'
        check (tipo in ('texto', 'url', 'faq')),
    url         text not null default '',
    -- el texto de la fuente. Una URL se guarda aquí al indexar, así el
    -- agente cita lo que se leyó y no lo que la página diga mañana.
    contenido   text not null default '',
    estado      text not null default 'pendiente'
        check (estado in ('pendiente', 'indexado', 'error')),
    motivo      text not null default '',
    creado      timestamptz not null default now(),
    actualizado timestamptz not null default now()
);

create unique index if not exists conocimiento_fuentes_nombre
    on conocimiento_fuentes (owner_id, lower(nombre));

create table if not exists conocimiento_documentos (
    id        bigint generated always as identity primary key,
    fuente_id bigint not null references conocimiento_fuentes(id) on delete cascade,
    titulo    text not null default '',
    -- sha256 del contenido: reindexar lo mismo no duplica ni vuelve a gastar
    hash      text not null,
    creado    timestamptz not null default now()
);

create unique index if not exists conocimiento_documentos_hash
    on conocimiento_documentos (fuente_id, hash);

create table if not exists conocimiento_fragmentos (
    id           bigint generated always as identity primary key,
    documento_id bigint not null references conocimiento_documentos(id) on delete cascade,
    ordinal      int not null default 0,
    texto        text not null,
    -- el índice léxico se calcula solo: no hay que acordarse de actualizarlo
    tsv          tsvector generated always as (to_tsvector('spanish', texto)) stored,
    creado       timestamptz not null default now()
);

create index if not exists conocimiento_fragmentos_tsv
    on conocimiento_fragmentos using gin (tsv);

create index if not exists conocimiento_fragmentos_orden
    on conocimiento_fragmentos (documento_id, ordinal);

-- qué fuentes conoce cada versión del agente. Vacío = ninguna: un agente sin
-- conocimiento asignado no cita nada, y eso es lo que se espera.
create table if not exists agente_version_conocimiento (
    version_id bigint not null references agente_versiones(id) on delete cascade,
    fuente_id  bigint not null references conocimiento_fuentes(id) on delete cascade,
    primary key (version_id, fuente_id)
);

-- la traza del turno guarda los fragmentos que usó: sin eso no se puede
-- contestar «¿por qué respondió esto?».
alter table eventos_turno drop constraint if exists eventos_turno_tipo_check;
alter table eventos_turno add constraint eventos_turno_tipo_check
    check (tipo in ('mensaje', 'herramienta', 'respuesta', 'error', 'fin', 'conocimiento'));
