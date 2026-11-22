-- mensajes de WhatsApp programados desde el agente.
--
-- reutiliza `programaciones` para que el dueno los vea, pueda pausarlos o
-- borrarlos en la misma pantalla que el resto de la agenda. la diferencia es
-- `chat_jid`: si tiene valor, el planificador manda `instruccion` tal cual al
-- numero, sin despertar al modelo. asi "en 2 minutos mandame hola" no depende
-- de que el modelo se acuerde de llamar a una herramienta dos minutos despues.

alter table programaciones
    add column if not exists chat_jid text not null default '';

-- una programacion normal siempre tiene cron; un mensaje directo no lo
-- necesita. sin esto el insert de schedule_message choca con el not null de
-- 0005 y el mensaje no se puede guardar.
alter table programaciones
    alter column cron drop not null;

comment on column programaciones.chat_jid is
    'jid de destino de un mensaje programado; vacio = programacion normal del agente';

-- el resultado de una ejecucion ya no es solo "se encolo": un mensaje directo
-- puede terminar enviado. el check es la lista cerrada que lee la interfaz.
alter table ejecuciones_programacion
    drop constraint if exists ejecuciones_programacion_resultado_check;
alter table ejecuciones_programacion
    add constraint ejecuciones_programacion_resultado_check
    check (resultado in ('programada', 'enviada', 'saltada', 'fallida'));
