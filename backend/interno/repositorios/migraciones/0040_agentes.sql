-- fase 8: los agentes.
--
-- Hasta ahora Rous tenía un solo agente: el prompt, el modelo y las
-- herramientas venían del entorno y no se podían cambiar sin reiniciar. Con
-- esta tabla hay varios agentes, cada uno con su nombre, su estado y su
-- presupuesto, y cada conversación atiende el agente que se le asigne.
--
-- Las versiones son inmutables. Editar no reescribe: crea una versión nueva.
-- Publicar mueve un puntero (agente_versiones.publicada). Volver atrás es
-- mover el puntero otra vez, dejando el historial entero. Un turno que ya
-- empezó termina con la versión con la que empezó.

create table if not exists agentes (
    id             bigint generated always as identity primary key,
    uuid           uuid not null default gen_random_uuid() unique,
    owner_id       text not null default 'dueno',
    nombre         text not null,
    descripcion    text not null default '',
    color          text not null default '',
    estado         text not null default 'activo',
    es_defecto     boolean not null default false,
    creado         timestamptz not null default now(),
    actualizado    timestamptz not null default now()
);

-- Dos agentes con el mismo nombre en la misma cuenta no se'entienden al
-- hablar de «el agente de ventas».
create unique index if not exists agentes_nombre_unico
    on agentes (owner_id, lower(nombre));
create unique index if not exists agentes_defecto_unico
    on agentes (owner_id) where es_defecto;
create index if not exists agentes_actualizado on agentes (owner_id, actualizado desc);

do $$
begin
  if not exists (select 1 from pg_constraint where conname = 'agentes_estado_valido') then
    alter table agentes add constraint agentes_estado_valido
      check (estado in ('activo', 'pausado'));
  end if;
end
$$;

create table if not exists agente_versiones (
    id             bigint generated always as identity primary key,
    agente_id      bigint not null references agentes(id) on delete cascade,
    numero         int not null,
    estado         text not null default 'borrador',
    prompt         text not null default '',
    proveedor      text not null default '',
    modelo         text not null default '',
    temperatura    numeric not null default 0.7,
    max_pasos      int not null default 8,
    tope_tokens    int not null default 0,
    tope_costo     numeric not null default 0,
    herramientas   text[] not null default '{}',
    habilidades    text[] not null default '{}',
    disparadores   jsonb not null default '{}'::jsonb,
    handoff        jsonb not null default '{}'::jsonb,
    creado         timestamptz not null default now(),
    publicado      timestamptz not null default now()
);

create unique index if not exists agente_versiones_numero
    on agente_versiones (agente_id, numero);
create index if not exists agente_versiones_agente
    on agente_versiones (agente_id, numero desc);

do $$
begin
  if not exists (select 1 from pg_constraint where conname = 'agente_versiones_estado_valido') then
    alter table agente_versiones add constraint agente_versiones_estado_valido
      check (estado in ('borrador', 'publicada', 'archivada'));
  end if;
end
$$;

-- El puntero de publicación: qué versión está viva. Va en la tabla de
-- agentes para que la resolución sea una sola lectura.
alter table agentes add column if not exists publicado_id bigint
    references agente_versiones(id) on delete set null;

-- La conversación sabe qué agente la atiende. Null = el agente por defecto.
alter table conversations add column if not exists agente_id bigint
    references agentes(id) on delete set null;

-- Cada turno sabe qué agente lo atendió y con qué versión: sin esto no hay
-- forma de atribuir el gasto ni de comparar versiones.
alter table turnos add column if not exists agente_id bigint
    references agentes(id) on delete set null;
alter table turnos add column if not exists version_id bigint;
alter table turnos add column if not exists version_numero int not null default 0;
alter table turnos add column if not exists latencia_ms int not null default 0;
alter table turnos add column if not exists handoff jsonb not null default '{}'::jsonb;
alter table turnos add column if not exists herramientas text[] not null default '{}';

create index if not exists turnos_agente on turnos (agente_id, creado desc);

-- La memoria se separa por agente: la que escribió el agente de ventas no
-- aparece en el prompt del agente de soporte.
alter table memoria add column if not exists agente_id bigint
    references agentes(id) on delete set null;

-- El agente por defecto lo siembra el servicio, que sabe de quién es la
-- cuenta: la migracion no puede saber el nombre del dueno.
