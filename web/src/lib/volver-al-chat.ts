// El recuerdo de «llegué aquí desde un chat». La ficha del contacto se
// alcanza desde la bandeja y desde Clientes; si se llegó desde un chat, el
// botón de atrás devuelve a ese chat y no a la lista de Clientes.
//
// Vive en memoria del navegador (sin query strings ni localStorage): el
// router no parsea query en el jid y el recuerdo no debe sobrevivir a la
// sesión. Se limpia al salir de la ficha, así no contamina otra ficha.

let chatDeOrigen: string | null = null;

export function marcarVolverAlChat(jid: string): void {
  chatDeOrigen = jid;
}

export function volverAlChat(): string | null {
  return chatDeOrigen;
}

export function limpiarVolverAlChat(): void {
  chatDeOrigen = null;
}
