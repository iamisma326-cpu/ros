const browserErrors = {
  browser_click_intercepted:
    'No se hizo el clic porque otro elemento tapa el objetivo. Revisa la página otra vez, cierra el diálogo que tapa o elige otro control visible antes de reintentar.',
  browser_navigation_failed:
    'El sitio no cargó bien. Abre otra página pública o vuelve a intentar la navegación más tarde; una captura no puede recuperar una página que falló.',
  browser_action_failed:
    'La página no aceptó esa acción del navegador. Toma una captura nueva y usa un control que siga vigente.',
  browser_dialog_open:
    'Un diálogo de JavaScript bloquea la página, así que la acción no se ejecutó. Toma una captura para leerlo y luego usa accept_dialog o dismiss_dialog.',
  browser_not_open: 'No hay ninguna página abierta en el navegador. Abre el sitio primero.',
  browser_observation_failed:
    'El navegador no pudo leer la página actualizada. Toma una captura nueva antes de pedir otro resumen. Deja la página abierta y revisa su estado antes de repetir cualquier clic o envío.',
  browser_card_paused:
    'Todavía hay un documento de entrada privada abierto. Recárgalo antes de que Rous ✨ lo lea o lo controle. Revisa el resultado antes de otro intento.',
  browser_script_paused:
    'Rous ✨ rellenó un valor privado en esta página, así que los scripts están en pausa aquí. Usa una captura, o recarga o cambia de página antes de ejecutar un script.',
  browser_card_reload:
    'Un script se ejecutó en este documento, así que Rous ✨ no escribirá en él un valor guardado. Recarga la página y toma una captura nueva antes de otra operación privada.',
  browser_card_field:
    'Rous ✨ no pudo verificar el campo de la tarjeta, así que no se escribió nada más. Revisa el resultado antes de otro intento.',
  browser_card_site:
    'El campo de la tarjeta aprobado no aceptó el valor, así que no se escribió nada más. Revisa el resultado antes de otro intento.',
  browser_card_changed:
    'La página de pago cambió. Puede que la operación haya llegado al sitio. Revisa el resultado antes de otro intento.',
  browser_target_changed:
    'Rous ✨ no pudo confirmar que seguía en la página y el control que revisó, así que no se hizo nada. Toma una captura nueva y elige el control otra vez.',
  browser_script_writes: 'Este script cambia la página, así que necesita una revisión antes de correr.',
  browser_download_control:
    'Este control no es un enlace de descarga. Haz clic y luego descarga sin selector para guardar el archivo que abre.',
} as const;

export type BrowserErrorCode = keyof typeof browserErrors;
export const browserErrorCodes = Object.keys(browserErrors) as [
  BrowserErrorCode,
  ...BrowserErrorCode[],
];

export function browserErrorMessage(code: unknown): string | undefined {
  return typeof code === 'string' && Object.hasOwn(browserErrors, code)
    ? browserErrors[code as BrowserErrorCode]
    : undefined;
}
