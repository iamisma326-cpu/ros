import { useState } from 'react';
import { desktopSettingsAvailable } from '../lib/desktop';
import { useDesktopSettings } from './desktop-settings';
import { BrowserNotificationPrompt } from './browser-notifications';
import { Button, Notice } from './ui';

function DesktopNotificationPrompt({ ownerId, messageId }: { ownerId: string; messageId: string }) {
  const key = `ros.notifications.dismissed.${ownerId}.${messageId}`;
  const [dismissed, setDismissed] = useState(() => {
    try {
      return (
        localStorage.getItem(key) === 'true' ||
        localStorage.getItem(`ros.notifications.dismissed.${messageId}`) === 'true'
      );
    } catch {}
    return false;
  });
  const native = useDesktopSettings(!dismissed);
  if (dismissed || native.settings?.notifications) return null;
  function dismiss() {
    try {
      localStorage.setItem(key, 'true');
    } catch {}
    setDismissed(true);
  }
  return (
    <aside className="notification-choice" aria-label="Notificaciones">
      <div className="notification-choice-copy">
        <strong>Recibe avisos de Rous ✨</strong>
        <p>Deja que Rous ✨ te avise cuando la respuesta esté lista aunque no estés.</p>
      </div>
      <div className="notification-choice-actions">
        <Button
          size="sm"
          variant="outline"
          disabled={native.busy || native.loading}
          onClick={() =>
            native.settings
              ? void native
                  .save({ notifications: true })
                  .then(dismiss)
                  .catch(() => {})
              : void native.refresh()
          }
        >
          {native.loading ? 'Cargando…' : native.settings ? 'Activar notificaciones' : 'Reintentar'}
        </Button>
        <Button size="sm" variant="ghost" disabled={native.busy} onClick={dismiss}>
          Ahora no
        </Button>
      </div>
      {native.error && <Notice>{native.error}</Notice>}
    </aside>
  );
}

export function ChatNotifications({ ownerId, messageId }: { ownerId: string; messageId: string }) {
  return desktopSettingsAvailable() ? (
    <DesktopNotificationPrompt
      key={`${ownerId}.${messageId}`}
      ownerId={ownerId}
      messageId={messageId}
    />
  ) : (
    <BrowserNotificationPrompt key={ownerId} ownerId={ownerId} />
  );
}
