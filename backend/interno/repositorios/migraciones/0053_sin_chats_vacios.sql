-- La primera sincronización de WhatsApp creaba una conversación por CADA
-- chat del teléfono, incluso los que nunca tuvieron un mensaje. Eso
-- llenaba la bandeja de conversaciones vacías. Ya no se importan (el
-- historial se salta los chats sin mensajes); esta migración borra las que
-- quedaron vacías de antes.
delete from conversations c
where not exists (select 1 from messages m where m.chat_jid = c.chat_jid);
