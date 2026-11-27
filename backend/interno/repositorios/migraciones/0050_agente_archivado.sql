-- Un agente archivado sigue existiendo (con su historial), pero ya no atiende
-- conversaciones. El estado «archivado» se usaba en el codigo desde el
-- principio y la tabla no lo permitia: por eso «Archivar» daba error.
--
-- La comprobacion se cambia en vez de quitarse: los estados siguen siendo
-- tres y se sigue viendo si alguien escribe uno mal escrito.
do $$
begin
  if exists (select 1 from pg_constraint where conname = 'agentes_estado_valido') then
    alter table agentes drop constraint agentes_estado_valido;
    alter table agentes add constraint agentes_estado_valido
      check (estado in ('activo', 'pausado', 'archivado'));
  end if;
end
$$;
