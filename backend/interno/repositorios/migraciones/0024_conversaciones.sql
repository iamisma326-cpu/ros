-- 0024: varios hilos web por dueño, con nombre y con "sin leer".
--
-- hasta aqui la interfaz tenia un solo hilo web. se direccionaba por
-- chat_jid = 'web:<dueno>' y el boton de conversacion nueva lo renombraba a
-- 'web:<dueno>#<nanos>' para dejar el sitio libre. o sea: varios hilos ya
-- existian, pero sin nombre y sin forma de volver a ellos.
--
-- esta migracion los convierte en conversaciones de verdad:
--   * el hilo web deja de tener chat_jid; su direccion es el uuid
--   * los viejos (renombrados con #) vuelven a la lista, con titulo
--   * cada hilo guarda hasta cuando lo leyo el dueno
--
-- orden importante: los hilos vacios se borran ANTES de soltar el chat_jid.
-- despues ya no se distingue un hilo viejo sin usar de una conversacion nueva
-- que alguien acaba de abrir, y borrarla seria perder trabajo del dueno.

-- 1. el hilo web deja de tener chat real: el uuid pasa a ser su direccion.
--    dos chats de whatsapp distintos no pueden compartir hilo, y para eso
--    sigue valiendo el indice unico (owner_id, chat_jid): en postgres los
--    nulos no chocan entre si, asi que los web no entran en el.
comment on index hilos_chat is
    'un hilo por chat real de un canal. los hilos web no entran: su chat_jid es nulo y se direccionan por uuid';

-- 2. hilos web que se crearon y nunca se usaron (el reinicio que nadie
--    escribio): no son conversaciones y solo ensuciarian la lista.
delete from hilos h
where h.canal = 'web'
  and h.chat_jid like 'web:%'
  and btrim(h.titulo) = ''
  and not exists (select 1 from mensajes_hilo m where m.hilo_id = h.id);

-- 3. el chat_jid sintetico se va. el uuid ya lo traia la 0010 y es lo que la
--    interfaz usa como id.
alter table hilos alter column chat_jid drop not null;
update hilos
set chat_jid = null
where canal = 'web' or chat_jid like 'web:%';

-- 4. nombre para los hilos viejos: el primer mensaje del dueno, en una linea
--    y recortado, que es lo que la lista puede enseñar. nunca deja titulo
--    nulo: la columna no lo admite y la migracion entera fallaria.
update hilos h
set titulo = sub.titulo
from (
    select distinct on (m.hilo_id)
           m.hilo_id,
           left(regexp_replace(btrim(m.texto), '\s+', ' ', 'g'), 80) as titulo
    from mensajes_hilo m
    where m.papel = 'user' and btrim(m.texto) <> ''
    order by m.hilo_id, m.creado, m.id
) sub
where sub.hilo_id = h.id
  and h.canal = 'web'
  and btrim(h.titulo) = '';

-- 5. hasta cuando leyo el dueno. lo que llega despues esta sin leer. sin esta
--    columna la lista tendria que adivinar con el ultimo mensaje, y eso
--    miente cuando Rous escribe dos veces seguidas.
alter table hilos add column if not exists leido_hasta timestamptz;

-- 6. la lista pide lo mas reciente del dueno y solo mira los web.
create index if not exists hilos_web_recientes
    on hilos (owner_id, actualizado desc)
    where canal = 'web';
