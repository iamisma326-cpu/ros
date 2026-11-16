-- 0015: la reaccion del dueno a un mensaje del agente.
--
-- el agente ya reacciona a los mensajes de whatsapp (send_reaction), pero la
-- interfaz tambien deja reaccionar a mano. sin columna, ese clic se perdia:
-- el icono cambiaba un segundo y al recargar volvia a estar vacio.
--
-- una sola reaccion por mensaje y del dueno: de momento la interfaz solo
-- representa eso. las reacciones de whatsapp viven en wa_reactions.
alter table mensajes_hilo add column if not exists reaccion text;
