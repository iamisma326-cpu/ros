-- fase 7: la bandeja de WhatsApp.
--
-- `conversations` nacio como una tabla minima para saber que chats existian.
-- A partir de aqui es la fuente de verdad del estado operativo de la bandeja:
-- no leidos, ultimo mensaje, estado, etiquetas, pausa de la IA y posposicion.
--
-- El estado se actualiza con un trigger sobre `messages` para que funcione
-- igual si el mensaje entra por whatsmeow, por la API de Meta o por un envio
-- manual. Asi no hay dos caminos que puedan desincronizarse.

alter table conversations add column if not exists estado text not null default 'abierta';
alter table conversations add column if not exists no_leidos int not null default 0;
alter table conversations add column if not exists ultimo_mensaje_at timestamptz;
alter table conversations add column if not exists ultimo_mensaje_texto text not null default '';
alter table conversations add column if not exists ultimo_mensaje_de_mi boolean not null default false;
alter table conversations add column if not exists leido_hasta timestamptz;
alter table conversations add column if not exists pausado boolean not null default false;
alter table conversations add column if not exists pausado_motivo text not null default '';
alter table conversations add column if not exists pospuesto_hasta timestamptz;
alter table conversations add column if not exists etiquetas text[] not null default '{}';
alter table conversations add column if not exists fijada boolean not null default false;
alter table conversations add column if not exists actualizado timestamptz not null default now();

do $$
begin
  if not exists (select 1 from pg_constraint where conname = 'conversations_estado_valido') then
    alter table conversations add constraint conversations_estado_valido
      check (estado in ('abierta', 'pendiente', 'cerrada'));
  end if;
end
$$;

-- La lista se ordena por actividad y se filtra por estado. El indice parcial
-- de no leidos evita recorrer conversaciones dormidas para el contador.
create index if not exists conversations_bandeja
    on conversations (estado, ultimo_mensaje_at desc nulls last, chat_jid);
create index if not exists conversations_no_leidos
    on conversations (ultimo_mensaje_at desc nulls last) where no_leidos > 0;
-- La bandeja ordena primero lo fijado. El cursor de paginacion usa las tres
-- columnas, asi que el indice tiene que respetar ese mismo orden.
create index if not exists conversations_bandeja_orden
    on conversations (fijada desc, ultimo_mensaje_at desc nulls last, chat_jid)
    where not archivada;

create table if not exists notas_conversacion (
    id        bigint generated always as identity primary key,
    chat_jid  text not null,
    texto     text not null,
    autor     text not null default 'dueño',
    creado    timestamptz not null default now(),
    actualizado timestamptz not null default now()
);

create index if not exists notas_conversacion_chat
    on notas_conversacion (chat_jid, creado desc);

-- Rellena las conversaciones que ya existian. Las filas creadas por el codigo
-- viejo no tenian ultimo mensaje ni no leidos; se calcula desde `messages`.
with ultimo as (
  select distinct on (m.chat_jid)
         m.chat_jid,
         m.ts,
         left(coalesce(nullif(m.texto, ''), nullif(m.caption, ''), '[' || m.kind || ']'), 280) as texto,
         m.from_me
  from messages m
  order by m.chat_jid, m.ts desc, m.id desc
),
sin_leer as (
  select m.chat_jid, count(*)::int as cantidad
  from messages m
  where not m.from_me
    and m.ts > coalesce((
      select max(o.ts) from messages o
      where o.chat_jid = m.chat_jid and o.from_me
    ), '-infinity'::timestamptz)
  group by m.chat_jid
)
insert into conversations (
  chat_jid, estado, no_leidos, ultimo_mensaje_at, ultimo_mensaje_texto,
  ultimo_mensaje_de_mi, leido_hasta, actualizado
)
select u.chat_jid, 'abierta', coalesce(s.cantidad, 0), u.ts, u.texto,
       u.from_me,
       case when coalesce(s.cantidad, 0) = 0 then now() else null end,
       now()
from ultimo u
left join sin_leer s on s.chat_jid = u.chat_jid
on conflict (chat_jid) do update set
  ultimo_mensaje_at = excluded.ultimo_mensaje_at,
  ultimo_mensaje_texto = excluded.ultimo_mensaje_texto,
  ultimo_mensaje_de_mi = excluded.ultimo_mensaje_de_mi,
  no_leidos = excluded.no_leidos,
  leido_hasta = excluded.leido_hasta,
  actualizado = now()
where conversations.ultimo_mensaje_at is null;

create or replace function ros_actualizar_conversacion() returns trigger
language plpgsql
as $$
declare
  texto text;
  anterior timestamptz;
begin
  texto := left(coalesce(nullif(new.texto, ''), nullif(new.caption, ''), '[' || new.kind || ']'), 280);

  insert into conversations (
    chat_jid, estado, no_leidos, ultimo_mensaje_at, ultimo_mensaje_texto,
    ultimo_mensaje_de_mi, leido_hasta, actualizado
  )
  values (
    new.chat_jid, 'abierta', case when new.from_me then 0 else 1 end,
    new.ts, texto, new.from_me,
    case when new.from_me then new.ts else null end, now()
  )
  on conflict (chat_jid) do update set
    ultimo_mensaje_at = greatest(coalesce(conversations.ultimo_mensaje_at, new.ts), new.ts),
    ultimo_mensaje_texto = case
      when new.ts >= coalesce(conversations.ultimo_mensaje_at, '-infinity'::timestamptz)
        then excluded.ultimo_mensaje_texto
      else conversations.ultimo_mensaje_texto
    end,
    ultimo_mensaje_de_mi = case
      when new.ts >= coalesce(conversations.ultimo_mensaje_at, '-infinity'::timestamptz)
        then new.from_me
      else conversations.ultimo_mensaje_de_mi
    end,
    no_leidos = case
      when new.ts < coalesce(conversations.ultimo_mensaje_at, '-infinity'::timestamptz)
        then conversations.no_leidos
      when new.from_me then 0
      else conversations.no_leidos + 1
    end,
    leido_hasta = case when new.from_me then new.ts else conversations.leido_hasta end,
    estado = case
      when not new.from_me
       and conversations.estado = 'cerrada'
       and new.ts >= coalesce(conversations.ultimo_mensaje_at, '-infinity'::timestamptz)
        then 'abierta'
      else conversations.estado
    end,
    pospuesto_hasta = case
      when not new.from_me
       and new.ts >= coalesce(conversations.ultimo_mensaje_at, '-infinity'::timestamptz)
        then null
      else conversations.pospuesto_hasta
    end,
    actualizado = now();

  return new;
end
$$;

drop trigger if exists messages_actualizan_conversacion on messages;
create trigger messages_actualizan_conversacion
after insert on messages
for each row execute function ros_actualizar_conversacion();
