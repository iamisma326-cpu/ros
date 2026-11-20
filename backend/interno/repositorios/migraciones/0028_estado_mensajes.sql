-- fase 2: estado de entrega de los mensajes.
--
-- Sin esta columna, "le llego?" se responde mirando el telefono. Y peor: la fase
-- 6 (campanias) necesita distinguir "se envio" de "se entrego" y de "fallo" para
-- no reintentar lo que ya llego ni dar por bueno lo que nunca salio.
--
-- Los valores son un vocabulario cerrado; el CHECK lo vigila. `recibido` es el
-- unico estado de un mensaje que entra; `pendiente` existe porque entre escribir
-- en la base y obtener el id de WhatsApp hay un instante en que no se sabe.
--
-- El backfill es obligatorio: la columna pasa a NOT NULL y las filas viejas no
-- tienen estado. Se deduce de lo unico que se sabe con certeza: si lo mandamos
-- nosotros, esta enviado; si no, recibido.

alter table messages add column if not exists estado text;
alter table messages add column if not exists error text;

update messages
set estado = case when from_me then 'enviado' else 'recibido' end
where estado is null;

alter table messages alter column estado set not null;
alter table messages alter column estado set default 'enviado';

do $$
begin
  if not exists (select 1 from pg_constraint where conname = 'messages_estado_valido') then
    alter table messages add constraint messages_estado_valido
      check (estado in ('pendiente', 'enviado', 'entregado', 'leido', 'recibido', 'fallido'));
  end if;
end
$$;

-- el reporte de entrega pregunta "cuantos de los que mande se leyeron", que es
-- siempre una pregunta por chat y solo sobre lo que salio de aqui
create index if not exists messages_por_estado
    on messages (chat_jid, estado) where from_me;
