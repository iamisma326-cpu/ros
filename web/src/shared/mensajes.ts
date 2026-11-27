// El texto que se ve de un mensaje.
//
// Cuando alguien manda una nota de voz, un vídeo o una figurita, el teléfono
// no manda texto: deja un marcador («[audio]», «[video]», «[sticker]»). Ese
// marcador no se lo enseñamos a nadie: se enseña lo que fue.

const TIPOS: Record<string, string> = {
  audio: 'Nota de voz',
  voz: 'Nota de voz',
  video: 'Vídeo',
  sticker: 'Figurita',
  image: 'Imagen',
  imagen: 'Imagen',
  document: 'Documento',
  documento: 'Documento',
  location: 'Ubicación',
  ubicacion: 'Ubicación',
  contact: 'Contacto',
  contacto: 'Contacto',
  videollamada: 'Videollamada',
  video_call: 'Videollamada',
  llamada: 'Llamada',
  reaction: 'Reacción',
  reacion: 'Reacción',
};

/**
 * Texto de un mensaje, ya en palabras.
 *
 * Si el texto es solo un marcador de tipo («[audio]»), se devuelve la frase
 * que lo describe. Cualquier otra cosa se devuelve tal cual: los mensajes de
 * verdad no se tocan.
 */
export function textoDeMensaje(texto: string): string {
  const limpio = texto.trim();
  const marca = /^\[([^\]]+)\]$/.exec(limpio);
  if (!marca) return texto;
  return TIPOS[marca[1].toLowerCase().trim()] ?? texto;
}
