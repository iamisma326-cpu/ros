-- adjuntos: lo que el dueno sube al chat (fotos, pdf, textos).
--
-- los bytes viven en la base y no en un disco: el backend corre en railway, que
-- no tiene volumen persistente, y un archivo que desaparece al redesplegar es
-- peor que no aceptarlo. 25 MB por archivo es el tope del controlador.
create table if not exists adjuntos (
  id uuid primary key default gen_random_uuid(),
  owner_id text not null,
  nombre text not null,
  mime text not null,
  tamano bigint not null,
  datos bytea not null,
  creado timestamptz not null default now()
);

create index if not exists adjuntos_owner on adjuntos (owner_id, creado desc);

-- que adjuntos van con cada globo del chat. sin esto, el archivo se sube y el
-- mensaje no lo muestra al recargar.
alter table mensajes_hilo
  add column if not exists adjuntos uuid[] not null default '{}';
