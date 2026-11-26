-- F2 del CRM: empresas y su relación con los contactos.
--
-- Una empresa es una ficha con nombre e identificación; un contacto puede
-- pertenecer a una. La relación es opcional: casi todo contacto del flesh
-- track es de una persona sin empresa detrás.

create table if not exists empresas (
  id            uuid primary key default gen_random_uuid(),
  owner_id      text not null default 'dueno',
  nombre        text not null,
  identificacion text not null default '',
  sector        text not null default '',
  telefono      text not null default '',
  notas         text not null default '',
  campos        jsonb not null default '{}'::jsonb,
  archivada     boolean not null default false,
  creado        timestamptz not null default now(),
  actualizado   timestamptz not null default now()
);

create unique index if not exists empresas_owner_nombre
  on empresas (owner_id, lower(nombre)) where not archivada;

alter table contacts add column if not exists empresa_id uuid
  references empresas (id) on delete set null;

create index if not exists contacts_empresa
  on contacts (empresa_id) where empresa_id is not null;
