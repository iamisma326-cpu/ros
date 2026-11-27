/**
 * Las zonas horarias, con un nombre que se pueda leer.
 *
 * Debajo se guardan como `America/Lima` o `America/Indiana/Indianapolis`, que
 * es el formato que entiende el navegador y el servidor. En pantalla, al
 * dueño le sirve «Lima».
 */

const CIUDADES: Record<string, string> = {
  'Mexico City': 'Ciudad de México',
  'New York': 'Nueva York',
  Kolkata: 'Calcuta',
  Ho_Chi_Minh: 'Ho Chi Minh',
  'Ho Chi Minh City': 'Ciudad de Ho Chi Minh',
  St_Johns: 'San Juan de Terranova',
  'Buenos Aires': 'Buenos Aires',
  'La Paz': 'La Paz',
};

/** El nombre corto de la ciudad de una zona horaria. */
export function nombreDeZona(zona: string): string {
  if (!zona) return '';
  if (zona === 'UTC') return 'UTC';
  const partes = zona.split('/');
  const ciudad = partes[partes.length - 1].replaceAll('_', ' ');
  return CIUDADES[ciudad] ?? ciudad;
}

/** La región de una zona horaria, para distinguir dos ciudades con el mismo nombre. */
export function regionDeZona(zona: string): string {
  const partes = zona.split('/');
  if (partes.length < 2) return '';
  return partes[partes.length - 2].replaceAll('_', ' ');
}
