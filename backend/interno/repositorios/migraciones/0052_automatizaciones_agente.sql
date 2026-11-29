-- Las reglas del dueño absorben el reparto: una regla ahora también puede
-- elegir qué agente contesta, y puede dispararse por etiqueta o solo dentro
-- de una franja horaria. El «reparto» de los enrutadores queda jubilado.
--
-- Las condiciones nuevas son todas opcionales: vacías quieren decir «siempre»
-- (con la franja vacía, la regla vale a toda hora; sin palabras ni etiquetas
-- vale para cualquier mensaje dentro de su franja).

alter table automatizaciones
  add column if not exists etiquetas text[] not null default '{}',
  add column if not exists desde text not null default '',
  add column if not exists hasta text not null default '',
  add column if not exists dias int[] not null default '{}',
  add column if not exists zona text not null default 'America/Lima';

-- La acción nueva: «que conteste un agente». El valor es el id del agente.
alter table automatizaciones drop constraint if exists automatizaciones_accion_check;
alter table automatizaciones add constraint automatizaciones_accion_check
  check (accion in ('etiquetar', 'pausar', 'abrir_caso', 'responder', 'agente'));
