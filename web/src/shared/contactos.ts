// Tipos de la ficha del contacto, tal como los devuelve /api/contactos/{jid}.

import type { ActividadVentas, NegocioVentas } from './ventas';

export interface ContactoDatos {
  jid: string;
  empresaId?: string | null;
  numero: string;
  nombre: string;
  alias: string;
  notas: string;
  bloqueado: boolean;
  recusa: string | null;
  campos: Record<string, unknown>;
  creado: string;
}

export interface MensajeDeLaFicha {
  msgId: string;
  desdeMi: boolean;
  momento: string;
  texto: string;
  tipo: string;
}

export interface FichaContacto {
  contacto: ContactoDatos;
  negocios: NegocioVentas[];
  actividades: ActividadVentas[];
  mensajes: MensajeDeLaFicha[];
  puedeResponder: boolean;
  motivoDelVeto: string;
}

// nombreVisible prefiere el nombre, luego el alias, luego el telefono y al
// final el usuario del jid. Nunca devuelve vacio: una ficha sin titulo parece
// rota aunque tenga todos los datos debajo.
export function nombreVisible(c: ContactoDatos): string {
  if (c.nombre) return c.nombre;
  if (c.alias) return c.alias;
  if (c.numero) return c.numero;
  const arroba = c.jid.indexOf('@');
  return arroba > 0 ? c.jid.slice(0, arroba) : c.jid;
}

/**
 * El teléfono de un chat, sin lo que viene detrás.
 *
 * Los chats se guardan como «51987654321@s.whatsapp.net». Al dueño le
 * interesa el número, no el identificador.
 */
export function numeroDe(jid: string): string {
  const arroba = jid.indexOf('@');
  return arroba > 0 ? jid.slice(0, arroba) : jid;
}
