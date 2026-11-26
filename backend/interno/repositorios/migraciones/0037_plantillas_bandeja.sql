-- Respuestas rápidas de la bandeja. Son de un solo dueño, igual que el resto
-- de Rous, y no se envían solas: la persona las inserta en el compositor.
create table if not exists plantillas_bandeja (
  id bigserial primary key,
  titulo text not null,
  texto text not null,
  creado timestamptz not null default now(),
  actualizado timestamptz not null default now()
);

create index if not exists plantillas_bandeja_orden_idx
  on plantillas_bandeja (actualizado desc, id desc);
