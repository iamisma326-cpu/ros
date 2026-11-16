-- paso 2 de la migracion de whatsapp. corre DESPUES del primer Upgrade() del
-- sqlstore, que es quien crea las tablas whatsmeow_*.
-- los mensajes llegan con LID, no con numero: este indice resuelve la relacion.

create index if not exists whatsmeow_device_jid on whatsmeow_device (jid);
create index if not exists whatsmeow_lid_map_lid on whatsmeow_lid_map (lid);
