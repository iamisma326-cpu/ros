import { useEffect, useRef, type ComponentProps } from 'react';
import { ExternalLink } from './icons';
import { RousGlyph } from './motion';
import { ServiceLogo } from './service-logo';
import { Button, Dialog, DialogContent, DialogDescription, DialogTitle } from './ui';

export type AppSignIn = {
  service: string;
  name: string;
  logoUrl?: string;
  accountLabel?: string;
  url?: string;
  opened: boolean;
  reopened?: boolean;
  pairingConfirmed?: boolean;
  broker?: boolean;
  outcome?: 'connected' | 'cancelled' | 'failed' | 'unavailable';
};

export function AppConnectionDialog({
  signIn,
  opening,
  error,
  onClose,
  onOpened,
  onRetry,
  onCloseAutoFocus,
  fallbackOnly = false,
}: {
  signIn?: AppSignIn;
  opening: boolean;
  error?: string;
  onClose(): void;
  onOpened(): void;
  onRetry?(): void;
  onCloseAutoFocus?: ComponentProps<typeof DialogContent>['onCloseAutoFocus'];
  fallbackOnly?: boolean;
}) {
  const title = useRef<HTMLHeadingElement>(null);
  const outcome = signIn?.outcome ?? (error ? 'failed' : undefined);
  const connected = outcome === 'connected';
  const recovery = Boolean(outcome && !connected);
  const canOpen = !outcome && signIn?.url && !signIn.opened && !signIn.pairingConfirmed && !opening;
  useEffect(() => {
    if (connected) onClose();
  }, [connected, onClose]);
  const heading =
    outcome === 'unavailable'
      ? 'Usar un enlace de inicio de sesión nuevo'
      : outcome === 'cancelled'
        ? 'Inicio de sesión cancelado'
        : outcome === 'failed'
          ? 'El inicio de sesión no terminó'
          : `Connect ${signIn?.name}`;
  const description =
    error ||
    (outcome === 'unavailable'
      ? onRetry
        ? 'Este inicio de sesión ya no está activo. Inténtalo otra vez para abrir una ventana nueva.'
        : 'Este enlace ya no está disponible. Pídele a Rous ✨ un enlace nuevo.'
      : outcome === 'cancelled'
        ? 'Puedes intentarlo otra vez cuando quieras conectar esta cuenta.'
        : outcome === 'failed'
          ? onRetry
            ? 'No se pudo confirmar el inicio de sesión. Inténtalo otra vez con una ventana nueva.'
            : 'Pídele a Rous ✨ un enlace nuevo para volver a intentarlo.'
          : signIn?.reopened && !onRetry
            ? 'El inicio de sesión ya está abierto en tu navegador. Si lo cerraste, pídele a Rous ✨ un enlace nuevo.'
            : signIn?.broker
              ? `${signIn.name} te pedirá permitir Composio, el servicio que Rous ✨ usa para conectar apps. Revisa a qué puede acceder y permítelo.`
              : opening || !signIn?.url
                ? 'Tu navegador se abrirá cuando el inicio de sesión esté listo.'
                : 'Revisa en tu navegador a qué puede acceder Rous ✨.');
  return (
    <Dialog
      open={Boolean(
        signIn && !connected && (!fallbackOnly || (signIn.url && !signIn.opened && !opening)),
      )}
      onOpenChange={(open) => !open && onClose()}
    >
      <DialogContent
        className="app-connect-dialog"
        onOpenAutoFocus={(event) => {
          event.preventDefault();
          title.current?.focus();
        }}
        onCloseAutoFocus={onCloseAutoFocus}
        onPointerDownOutside={(event) => event.preventDefault()}
      >
        {signIn && (
          <>
            <div className="app-connect-heading" role={recovery ? 'alert' : undefined}>
              <div className="app-connect-flow" aria-hidden="true">
                <span className="app-connect-logo">
                  <RousGlyph size={40} mode={!outcome && opening ? 'bounce' : 'still'} />
                </span>
                <span className="app-connect-route" data-pending={!outcome || undefined}>
                  <span />
                  <span />
                  <span />
                </span>
                <span className="app-connect-logo">
                  <ServiceLogo slug={signIn.service} logoUrl={signIn.logoUrl} size={36} />
                </span>
              </div>
              <DialogTitle ref={title} tabIndex={-1}>
                {heading}
              </DialogTitle>
              {(signIn.accountLabel || recovery) && (
                <p className="app-connect-account" data-analytics-private>
                  {recovery ? `${signIn.name}${signIn.accountLabel ? ' · ' : ''}` : ''}
                  {signIn.accountLabel}
                </p>
              )}
              <DialogDescription>{description}</DialogDescription>
            </div>
            {!outcome && (
              <p className="app-connect-waiting" role="status">
                {opening || !signIn.url
                  ? 'Preparando el inicio de sesión…'
                  : signIn.opened || signIn.pairingConfirmed
                    ? 'Esperando el inicio de sesión'
                    : 'Listo para abrir el inicio de sesión'}
              </p>
            )}
            <div className="app-connect-actions">
              <Button variant="ghost" onClick={onClose}>
                {recovery ? 'Ahora no' : 'Cerrar'}
              </Button>
              {recovery && onRetry ? (
                <Button onClick={onRetry}>Reintentar</Button>
              ) : canOpen ? (
                <Button asChild>
                  <a href={signIn.url} target="_blank" rel="noreferrer" onClick={onOpened}>
                    Abrir la ventana de inicio de sesión <ExternalLink size={16} aria-hidden="true" />
                  </a>
                </Button>
              ) : !outcome && onRetry && !opening ? (
                <Button variant="outline" onClick={onRetry}>
                  Empezar de nuevo
                </Button>
              ) : null}
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}
