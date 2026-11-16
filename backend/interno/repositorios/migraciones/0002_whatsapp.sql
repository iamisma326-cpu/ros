-- paso 2 de la migracion de whatsapp. corre DESPUES del primer Upgrade() del
-- sqlstore, que es quien crea las tablas whatsmeow_*.
-- los mensajes llegan con LID, no con numero: este indice resuelve la relacion.
--
-- en una base nueva (Neon de produccion) esta migracion corre antes de que
-- whatsmeow cree sus tablas, asi que los indices se crean solo si existen y
-- main los vuelve a pedir despues de arrancar el transporte
-- (repositorios.AsegurarIndicesWhatsmeow). sin el guardia, el primer deploy
-- moria en "relation whatsmeow_device does not exist".

do $$
begin
  if to_regclass('whatsmeow_device') is not null then
    create index if not exists whatsmeow_device_jid on whatsmeow_device (jid);
  end if;
  if to_regclass('whatsmeow_lid_map') is not null then
    create index if not exists whatsmeow_lid_map_lid on whatsmeow_lid_map (lid);
  end if;
end
$$;
