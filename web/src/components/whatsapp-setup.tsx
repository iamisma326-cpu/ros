import { useEffect, useRef, useState } from 'react';
import { QRCodeSVG } from 'qrcode.react';
import type { ChannelLinkStatus, ChannelSetupSummary } from '../shared/contracts';
import { api, errorMessage } from '../lib/api';
import { VaciarBandeja } from './vaciar-bandeja';
import { Button, Checkbox, Notice } from './ui';
import { TransportSelector } from './transport-selector';

export function WhatsAppSetup({
  setup,
  busy,
  ready,
  error,
  onSave,
  onRefresh,
  onCloud,
  onDone,
  onDisconnect,
  onWarning,
}: {
  setup?: ChannelSetupSummary;
  busy: boolean;
  ready: boolean;
  error: string;
  onSave(input: {
    mode: 'bot' | 'self-chat';
    policyConfirmed: true;
  }): Promise<boolean>;
  onRefresh(): Promise<unknown>;
  onCloud?(): void;
  onDone(): void;
  onDisconnect?(): void;
  onWarning?(message: string): void;
}) {
  const [mode, setMode] = useState<'bot' | 'self-chat'>(setup?.linkMode ?? 'bot');
  const [policy, setPolicy] = useState(false);
  const [link, setLink] = useState<ChannelLinkStatus>();
  const [failure, setFailure] = useState('');
  const [restarting, setRestarting] = useState(false);
  // Conectar un número distinto al de antes es el momento de preguntar si
  // quiere empezar con la bandeja limpia. Se pregunta una vez por conexión.
  const [sugerirLimpieza, setSugerirLimpieza] = useState(false);
  const currentLink = useRef<ChannelLinkStatus | undefined>(undefined);
  const visible = useRef(false);
  const restartPending = useRef(false);
  const revision = useRef(0);
  const saved = Boolean(setup?.enabled && setup.mode === 'linked');
  async function cancel(link?: ChannelLinkStatus) {
    if (setup?.managed) return;
    if (!link?.pairingId || link.state === 'connected') return;
    await api('/api/channel-settings/whatsapp/pairing', {
      method: 'DELETE',
      body: JSON.stringify({ pairingId: link.pairingId }),
    })
      .then(() => onRefresh())
      .catch(() => {});
  }
  useEffect(() => {
    if (!saved) return;
    visible.current = true;
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    async function poll() {
      const version = revision.current;
      try {
        if (restartPending.current) return;
        const next = await api<ChannelLinkStatus>('/api/channel-settings/whatsapp/pairing', {
          signal: AbortSignal.any([controller.signal, AbortSignal.timeout(10_000)]),
          cache: 'no-store',
        });
        if (controller.signal.aborted || restartPending.current || version !== revision.current)
          return;
        setLink(next);
        setFailure('');
        if (next.state === 'connected' && currentLink.current?.state !== 'connected') {
          void onRefresh();
          const numeroViejo = setup?.accountHandle?.replace(/^\+/, '');
          const numeroNuevo = next.accountHandle?.replace(/^\+/, '');
          setSugerirLimpieza(
            Boolean(numeroViejo && numeroNuevo && numeroViejo !== numeroNuevo),
          );
        }
        currentLink.current = next;
      } catch (cause) {
        if (!controller.signal.aborted && !restartPending.current && version === revision.current) {
          setLink((current) => (current ? { ...current, qr: undefined } : current));
          setFailure(errorMessage(cause));
        }
      } finally {
        if (!controller.signal.aborted) timer = setTimeout(() => void poll(), 2000);
      }
    }
    void poll();
    return () => {
      visible.current = false;
      controller.abort();
      clearTimeout(timer);
      void cancel(currentLink.current);
    };
  }, [saved]);

  useEffect(() => {
    const expiresAt = link?.expiresAt;
    if (!link?.qr || !expiresAt) return;
    const timer = setTimeout(
      () => {
        setLink((current) =>
          current?.expiresAt === expiresAt ? { ...current, qr: undefined } : current,
        );
      },
      Math.max(0, Date.parse(expiresAt) - Date.now()),
    );
    return () => clearTimeout(timer);
  }, [link?.qr, link?.expiresAt]);

  async function restart() {
    const pairingId = currentLink.current?.pairingId;
    if (busy || restartPending.current || !pairingId) return;
    restartPending.current = true;
    revision.current++;
    setRestarting(true);
    setLink((current) => (current ? { ...current, qr: undefined } : current));
    try {
      const next = await api<ChannelLinkStatus>('/api/channel-settings/whatsapp/pairing', {
        method: 'POST',
        body: JSON.stringify({ pairingId }),
      });
      currentLink.current = next;
      if (!visible.current) {
        await cancel(next);
        return;
      }
      setLink(next);
      setFailure('');
      await onRefresh();
    } catch (cause) {
      if (visible.current) setFailure(errorMessage(cause));
    } finally {
      restartPending.current = false;
      if (visible.current) setRestarting(false);
    }
  }

  const state = link?.state ?? setup?.connectionState ?? 'connecting';
  const hasAccount = state === 'connected' || Boolean(link?.accountHandle || setup?.accountHandle);
  const canRestart = state === 'failed' || state === 'expired' || state === 'logged_out';
  const linkedNumber = (link?.accountHandle ?? setup?.accountHandle)?.replace(/^\+/, '');
  const chatUrl =
    linkedNumber && /^\d{7,15}$/.test(linkedNumber) ? `https://wa.me/${linkedNumber}` : undefined;
  return (
    <div className="channel-wizard-step" data-analytics-private>
      {(error || failure) && <Notice>{error || failure}</Notice>}
      <TransportSelector
        disabled={busy}
        meta={setup}
        onChanged={() => void onRefresh()}
        onWarning={onWarning}
      />
      {!saved ? (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            if (policy) void onSave({ mode, policyConfirmed: true });
          }}
        >
          {/* Una sola pregunta, la del dueño: ¿por dónde me escriben? El
           * formulario de antes pedía Registrar un segundo número y el
           * número personal «que puede dar órdenes», y el backend ni siquiera
           * usaba ese segundo número. Para una pyme eso es ruido. */}
          <fieldset disabled={busy} className="channel-modes">
            <legend>¿Por dónde te escriben tus clientes?</legend>
            <label>
              <input
                type="radio"
                name="whatsapp-mode"
                checked={mode === 'bot'}
                onChange={() => setMode('bot')}
              />{' '}
              Al número de mi negocio
            </label>
            <label>
              <input
                type="radio"
                name="whatsapp-mode"
                checked={mode === 'self-chat'}
                onChange={() => setMode('self-chat')}
              />{' '}
              A mi WhatsApp personal
            </label>
          </fieldset>
          {mode === 'bot' ? (
            <p>
              Es el número al que te escriben los clientes. Rous ✨ les responde por ese mismo
              número.
            </p>
          ) : (
            <p>
              Hablas con Rous ✨ en <strong>Mensaje a ti mismo</strong>. Los demás chats quedan
              fuera de Rous ✨.
            </p>
          )}
          <p>
            WhatsApp no admite oficialmente esta conexión, así que hay un pequeño riesgo de
            restricciones en la cuenta. Rous ✨ escribe solo a este número.
          </p>
          <label className="channel-policy">
            <Checkbox
              checked={policy}
              required
              disabled={busy}
              onChange={(event) => setPolicy(event.target.checked)}
            />
            <span>
              Entiendo este riesgo y he leído los{' '}
              <a
                href="https://www.whatsapp.com/legal/terms-of-service"
                target="_blank"
                rel="noopener noreferrer"
              >
                términos de WhatsApp
              </a>
              .
            </span>
          </label>
          <div className="channel-wizard-actions">
            <Button type="submit" disabled={busy || !ready || !policy}>
              {busy ? 'Preparando la conexión…' : 'Mostrar código QR'}
            </Button>
          </div>
          {onCloud && (
            <Button type="button" variant="ghost" size="sm" disabled={busy} onClick={onCloud}>
              Usar la API de Meta
            </Button>
          )}
        </form>
      ) : (
        <>
          {sugerirLimpieza && (
            <Notice kind="info">
              Conectaste un número distinto al que estaba guardado. Si los chats viejos ya no
              te sirven, puedes vaciar la bandeja y empezar de cero (se conserva lo que pidió
              no recibir mensajes).
              <div style={{ marginTop: 10 }}>
                <VaciarBandeja etiqueta="Vaciar la bandeja y empezar de cero" />
              </div>
            </Notice>
          )}
          <div className="whatsapp-setup-status" role="status" aria-live="polite">
            {state === 'connected' ? (
              <>
                <div className="whatsapp-connected-identity">
                  <strong>
                    {link?.accountName || setup?.accountName || 'Tu cuenta de WhatsApp'}
                  </strong>
                  {(link?.accountHandle || setup?.accountHandle) && (
                    <span>{link?.accountHandle || setup?.accountHandle}</span>
                  )}
                </div>
                <p>
                  {chatUrl ? (
                    <a
                      className="channel-external-link"
                      href={chatUrl}
                      target="_blank"
                      rel="noopener noreferrer"
                    >
                      Abrir WhatsApp
                    </a>
                  ) : (
                    'Abrir WhatsApp'
                  )}
                  {setup?.linkMode === 'self-chat'
                    ? ', elige Mensaje a ti mismo y envíale un mensaje a Rous ✨.'
                    : ' en tu teléfono y envíale un mensaje al número vinculado.'}
                </p>
              </>
            ) : state === 'awaiting_scan' ? (
              <>
                <p>
                  En WhatsApp, abre <strong>Ajustes → Dispositivos vinculados → Vincular un dispositivo</strong>, y
                  escanea este código.
                </p>
                {link?.qr && link.expiresAt && Date.parse(link.expiresAt) > Date.now() ? (
                  <div className="whatsapp-setup-qr">
                    <QRCodeSVG
                      value={link.qr}
                      size={196}
                      marginSize={4}
                      level="M"
                      title="Vincular WhatsApp a Rous ✨"
                    />
                  </div>
                ) : (
                  <p>Esperando un código QR nuevo…</p>
                )}
              </>
            ) : state === 'connecting' || state === 'disconnected' ? (
              <p>
                {state === 'connecting'
                  ? 'Conectando con WhatsApp…'
                  : (link?.error ?? 'WhatsApp está desconectado. Rous ✨ intenta reconectar.')}
              </p>
            ) : (
              <Notice>
                {link?.error ??
                  (state === 'expired'
                    ? 'El código QR caducó. Vuelve a empezar para generar uno nuevo.'
                    : state === 'logged_out'
                      ? 'WhatsApp cerró la sesión de este dispositivo. Vincula la cuenta otra vez.'
                      : 'No se pudo conectar con WhatsApp. Revisa tu conexión e inténtalo de nuevo.')}
              </Notice>
            )}
          </div>
          {!hasAccount && link?.pairingId && !canRestart && (
            <p className="whatsapp-setup-hint">Si cierras esta ventana se cancela la vinculación.</p>
          )}
          {(hasAccount || canRestart) && (
            <div className="channel-wizard-actions">
              {hasAccount && onDisconnect && (
                <Button
                  type="button"
                  variant="ghost"
                  disabled={busy || restarting}
                  onClick={onDisconnect}
                >
                  Desconectar
                </Button>
              )}
              {state === 'connected' && (
                <Button type="button" onClick={onDone}>
                  Listo
                </Button>
              )}
              {canRestart && (
                <Button
                  type="button"
                  onClick={() => void restart()}
                  disabled={busy || restarting || !link?.pairingId}
                >
                  {restarting ? 'Preparando la conexión…' : 'Empezar de nuevo'}
                </Button>
              )}
            </div>
          )}
        </>
      )}
    </div>
  );
}
