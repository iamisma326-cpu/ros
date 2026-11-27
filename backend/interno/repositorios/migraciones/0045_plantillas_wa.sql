-- las plantillas de WhatsApp aprobadas por Meta.
--
-- Son distintas de `plantillas_bandeja` (respuestas rápidas que se pegan en el
-- compositor): una plantilla de Meta se manda APROBADA, con variables, y es lo
-- único que WhatsApp oficial deja enviar pasadas 24 horas desde el último
-- mensaje del cliente.
--
-- Se guardan aquí aunque el envío real necesite las credenciales de Meta: así
-- el dueño las escribe una vez, las ve y las previsualiza con sus variables.

create table if not exists mensaje_plantillas (
    id          bigint generated always as identity primary key,
    owner_id    text not null default 'dueno',
    nombre      text not null,
    idioma      text not null default 'es',
    categoria   text not null default 'UTILITY'
        check (categoria in ('UTILITY', 'MARKETING', 'AUTHENTICATION')),
    -- el cuerpo con {{1}}, {{2}}… tal como se registró en Meta
    cuerpo      text not null,
    -- cuántas variables tiene, para validar antes de mandar
    variables   int not null default 0,
    estado      text not null default 'borrador'
        check (estado in ('borrador', 'aprobada', 'rechazada')),
    -- el id que devuelve Meta al sincronizar
    meta_id     text not null default '',
    creado      timestamptz not null default now(),
    actualizado timestamptz not null default now()
);

create unique index if not exists mensaje_plantillas_nombre
    on mensaje_plantillas (owner_id, lower(nombre), idioma);

-- la campaña puede mandar con plantilla. `envios` sigue siendo el motor: la
-- plantilla solo cambia el cuerpo de lo que se manda.
alter table envios add column if not exists plantilla_id bigint
    references mensaje_plantillas(id) on delete set null;
alter table envios add column if not exists plantilla_variables jsonb not null default '[]'::jsonb;
