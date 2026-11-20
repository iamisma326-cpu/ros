-- 0026: el negocio y su linea de tiempo.
--
-- un negocio es la oportunidad comercial: un contacto, una etapa, un valor.
-- la linea de tiempo (negocio_actividades) es lo que hace confiable un
-- automatismo: sin ella, un negocio aparece en el tablero sin que nadie sepa
-- de donde salio, y "aparecio solo" es como se pierde la confianza.
--
-- decisiones:
--
--   * valor_centavos nulo NO es cero. "no se puso precio" y "se vendio en 0"
--     son hechos distintos y los reportes los cuentan distinto. por eso no
--     lleva not null default 0.
--
--   * moneda por negocio, no por base. ros es de un solo dueno y hoy usa
--     soles, pero un negocio en otra moneda no puede sumarse con los demas:
--     un total que mezcla monedas no existe en ninguna.
--
--   * negocio_actividades.tipo NO lleva check. el vocabulario esta cerrado en
--     go (servicios/actividades.go) y lo vigila un test; un tipo viejo que no
--     conocemos no puede reventar un insert.
--
--   * estado y cerrado_en los deriva el servicio a partir de etapas.tipo. el
--     check de abajo solo guarda el vocabulario: no hay trigger decidiendo
--     flujo, porque una maquina de estados en la base es logica que nadie
--     prueba aislada.

create table if not exists negocios (
    id             bigint generated always as identity primary key,
    uuid           uuid not null default gen_random_uuid(),
    owner_id       text not null default 'dueno',
    embudo_id      bigint not null references embudos(id),
    etapa_id       bigint not null references etapas(id),
    contacto_jid   text references contacts(jid) on delete set null,
    titulo         text not null default '',
    valor_centavos bigint,
    moneda         text not null default 'PEN',
    estado         text not null default 'abierto'
                   check (estado in ('abierto', 'ganado', 'perdido')),
    motivo_perdida text,
    -- orden DENTRO de la etapa. menor primero; quien entra va arriba.
    posicion       numeric not null,
    campos         jsonb not null default '{}'::jsonb,
    origen         text not null default 'manual',
    cerrado_en     timestamptz,
    creado         timestamptz not null default now(),
    actualizado    timestamptz not null default now()
);

create unique index if not exists negocios_uuid on negocios (uuid);

create index if not exists negocios_en_la_etapa
    on negocios (etapa_id, posicion) where estado = 'abierto';

-- sostiene la regla "no nace negocio si el contacto ya tiene uno abierto"
create index if not exists negocios_abiertos_del_contacto
    on negocios (contacto_jid) where estado = 'abierto';

create table if not exists negocio_actividades (
    id         bigint generated always as identity primary key,
    negocio_id bigint not null references negocios(id) on delete cascade,
    tipo       text not null,
    payload    jsonb not null default '{}'::jsonb,
    autor      text not null default 'sistema',
    cuando     timestamptz not null default now()
);

create index if not exists actividades_del_negocio
    on negocio_actividades (negocio_id, cuando desc);
