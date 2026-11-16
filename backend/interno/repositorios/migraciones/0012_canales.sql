-- canales: la configuracion que elige el dueno (vincular con QR o API de
-- Meta) y si el canal esta encendido. la sesion de whatsapp en si vive en las
-- tablas whatsmeow_*; aqui solo va lo que no es sesion.
create table if not exists canales (
	proveedor         text primary key,
	habilitado        boolean not null default false,
	-- 'linked' es whatsmeow (QR); 'webhook' es la api de meta
	modo              text not null default 'linked',
	-- como se usa el numero: 'self-chat' (tu propio numero) o 'bot'
	enlace_modo       text,
	-- solo el numero del dueno puede dar ordenes en modo bot
	numero_permitido  text,
	actualizado       timestamptz not null default now()
);
