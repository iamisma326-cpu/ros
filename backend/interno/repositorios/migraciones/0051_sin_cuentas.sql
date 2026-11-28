-- Rous es para pymes: el dueño tiene un numero, no un catalogo de cuentas.
--
-- La tabla de cuentas de canal (0049) y la columna `conversations.cuenta_id`
-- sirvian para llevar la cuenta de varios numeros: que cada conversacion
-- guardara por que numero ento y que la bandeja se pudiera filtrar por el.
-- Rous solo tiene una sesion de WhatsApp QR y una de Telegram, asi que eso no
-- llego a usarse nunca: la tabla estaba vacia y ninguna conversacion tenia
-- cuenta asignada.
--
-- Se quitan las dos. La columna va primero, porque hace referencia a la tabla.

drop index if exists conversations_cuenta;

alter table conversations drop column if exists cuenta_id;

drop table if exists canal_cuentas;
