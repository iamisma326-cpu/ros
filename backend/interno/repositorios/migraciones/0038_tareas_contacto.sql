-- Las tareas pueden colgar de una conversacion de WhatsApp, no solo de un
-- negocio. chat_jid vacio/NULL significa "tarea suelta".
alter table tareas add column if not exists chat_jid text;

create index if not exists tareas_chat_idx
  on tareas (owner_id, chat_jid)
  where chat_jid is not null;
