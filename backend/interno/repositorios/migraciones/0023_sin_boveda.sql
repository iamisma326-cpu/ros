-- 0023: se va la bóveda de contraseñas y tarjetas.
--
-- no la usaba nadie: el agente no tenía herramienta que la leyera, no hay
-- navegador que rellene formularios y no hay cobros. guardar contraseñas del
-- dueño sin que nada las use es superficie de ataque a cambio de nada.
--
-- ojo: `boveda_entradas` (0008) NO se toca. ahí viven los tokens cifrados de
-- las apps conectadas (composio, mcp propio); sin ella no hay integraciones.
drop table if exists boveda_actividad;
drop table if exists boveda_sesiones;
drop table if exists boveda_elementos;
