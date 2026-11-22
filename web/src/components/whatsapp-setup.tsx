import { useEffect, useRef, useState } from 'react';
import { QRCodeSVG } from 'qrcode.react';
import type { ChannelLinkStatus, ChannelSetupSummary } from '../shared/contracts';
import { api, errorMessage } from '../lib/api';
import { Button, Checkbox, Field, Input, Notice } from './ui';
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
  selfChatOnly = false,
}: {
  setup?: ChannelSetupSummary;
  busy: boolean;
  ready: boolean;
  error: string;
  onSave(input: {
    mode: 'bot' | 'self-chat';
    allowedNumber?: string;
    policyConfirmed: true;
  }): Promise<boolean>;
  onRefresh(): Promise<unknown>;
  onCloud?(): void;
  onDone(): void;
  onDisconnect?(): void;
  onWarning?(message: string): void;
  selfChatOnly?: boolean;
}) {
  const [mode, setMode] = useState<'bot' | 'self-chat'>(
    selfChatOnly ? 'self-chat' : (setup?.linkMode ?? 'bot'),
  );
  const [number, setNumber] = useState('');
  const [policy, setPolicy] = useState(false);
  const [link, setLink] = useState<ChannelLinkStatus>();
  const [failure, setFailure] = useState('');
  const [restarting, setRestarting] = useState(false);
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
        if (next.state === 'connected' && currentLink.current?.state !== 'connected')
          void onRefresh();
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
            if (policy)
              void onSave({
                mode: selfChatOnly ? 'self-chat' : mode,
                ...(!selfChatOnly && mode === 'bot' ? { allowedNumber: number.trim() } : {}),
                policyConfirmed: true,
              });
          }}
        >
          {!selfChatOnly && (
            <fieldset disabled={busy} className="channel-modes">
              <legend>Elige cómo hablarás con Rous ✨</legend>
              <label>
                <input
                  type="radio"
                  name="whatsapp-mode"
                  checked={mode === 'bot'}
                  onChange={() => setMode('bot')}
                />{' '}
                Número de bot aparte
              </label>
              <label>
                <input
                  type="radio"
                  name="whatsapp-mode"
                  checked={mode === 'self-chat'}
                  onChange={() => setMode('self-chat')}
                />{' '}
                Usar mi propio número
              </label>
            </fieldset>
          )}
          {!selfChatOnly && mode === 'bot' ? (
            <>
              <p>
                Registra un segundo número en WhatsApp o en WhatsApp Business. Ese número
                será el que vincules a Rous ✨.
              </p>
              <Field
                label="Tu número personal de WhatsApp"
                hint="Incluye el código de país, sin + ni espacios. Solo este número puede dar órdenes."
              >
                <Input
                  type="tel"
                  inputMode="tel"
                  autoComplete="tel"
                  pattern="[0-9]{7,15}"
                  maxLength={15}
                  required
                  value={number}
                  onChange={(event) => setNumber(event.target.value)}
                  disabled={busy}
                />
              </Field>
            </>
          ) : (
            <p>
              Usa <strong>Mensaje a ti mismo</strong> para hablar con Rous ✨. Los demás chats quedan fuera de Rous ✨.
            </p>
          )}
          <p>
            WhatsApp no admite oficialmente esta conexión, así que hay un pequeño riesgo de
            restricciones en la cuenta. Rous ✨ solo te escribe a ti.
            {!selfChatOnly && ' Un número de bot aparte mantiene tus chats personales a salvo.'}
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
          {!selfChatOnly && onCloud && (
            <Button type="button" variant="ghost" size="sm" disabled={busy} onClick={onCloud}>
              Usar la API de Meta
            </Button>
          )}
        </form>
      ) : (
        <>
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
