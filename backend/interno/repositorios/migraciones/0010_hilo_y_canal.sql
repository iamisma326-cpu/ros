-- 0010: el hilo manda, el canal es un atributo.
--
-- hasta aqui el esquema nacio como crm de whatsapp: un hilo era un chat de
-- whatsapp (chat_jid obligatorio) y un turno se respondia enviando por
-- whatsapp. al portar la interfaz de nod quedo claro que esta al reves: en
-- nod el caso normal es el chat web (`channel text NOT NULL DEFAULT 'web'`
-- en su tabla turns) y whatsapp es un canal opcional que se enchufa encima.
--
-- esto no renombra nada ni rompe lo que ya funciona. anade:
--   * hilos.uuid  -> el id que la interfaz espera (uuid, como nod)
--   * hilos.canal -> 'web' por defecto; 'whatsapp' cuando viene de un chat
--   * turnos.canal -> por donde hay que entregar la respuesta de ese turno

-- el id publico del hilo. la interfaz pide uuid y las rutas de nod lo son,
-- asi que se anade al lado del bigint en vez de sustituirlo: el bigint sigue
-- siendo la clave interna y las claves foraneas no se tocan.
alter table hilos add column if not exists uuid uuid not null default gen_random_uuid();

create unique index if not exists hilos_uuid on hilos (uuid);

-- por donde llega y por donde sale la conversacion de este hilo.
-- web: el chat de la interfaz. whatsapp/telegram: un canal vinculado.
alter table hilos add column if not exists canal text not null default 'web';

-- los hilos que ya existen son todos de whatsapp: se marcan como tales para
-- que una respuesta a un chat real siga saliendo por whatsapp y no se quede
-- solo en la base. el chat_jid con @ es la marca de que viene de un canal.
update hilos set canal = 'whatsapp'
where canal = 'web' and chat_jid like '%@%';

-- un hilo web no tiene chat de whatsapp. la columna era obligatoria porque
-- no habia otro caso; ahora se relaja.
alter table hilos alter column chat_jid drop not null;

-- el hilo web se identifica por un chat_jid sintetico ("web:<owner>") para
-- que siga habiendo uno solo por dueno y el indice unico siga valiendo.
comment on column hilos.chat_jid is
    'chat de origen. en un hilo web es "web:<owner_id>"; en un canal es el jid real';

-- por donde se entrega la respuesta de este turno. se copia del hilo al
-- encolar para que un cambio de canal no desvie un turno ya en curso.
alter table turnos add column if not exists canal text not null default 'web';

update turnos t set canal = 'whatsapp'
from hilos h
where t.hilo_id = h.id and h.canal = 'whatsapp' and t.canal = 'web';

-- quien mando el mensaje que disparo el turno, cuando no es el dueno
-- (whatsapp). en web es siempre el dueno.
alter table turnos add column if not exists autor text not null default '';

comment on column turnos.canal is
    'destino de la respuesta: web (interfaz), whatsapp o telegram';
