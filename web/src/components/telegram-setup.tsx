import { useState } from 'react';
import { Check, ExternalLink, LoaderCircle } from './icons';
import { QRCodeSVG } from 'qrcode.react';
import type { ChannelSetupSummary } from '../shared/contracts';
import { telegramState } from '../hooks/use-channel-settings';
import { Button, Field, Input, Notice } from './ui';

function TelegramLink({
  url,
  title,
  children,
}: {
  url: string;
  title: string;
  children: React.ReactNode;
}) {
  return (
    <div className="telegram-setup-link">
      <div className="telegram-setup-qr" data-analytics-private>
        <QRCodeSVG value={url} size={152} marginSize={4} level="M" title={title} />
      </div>
      <div>
        <p>{children}</p>
        <Button asChild variant="outline" size="sm">
          <a data-telegram-primary href={url} target="_blank" rel="noopener noreferrer">
            Abrir Telegram
            <ExternalLink size={14} />
          </a>
        </Button>
      </div>
    </div>
  );
}

export function TelegramSetup({
  setup,
  pairingUrl,
  manual,
  fields,
  busy,
  error,
  unavailable = false,
  onField,
  onVerify,
  onConfirm,
  onNewLink,
  onManual,
  onSaveId,
}: {
  setup?: ChannelSetupSummary;
  pairingUrl: string | null;
  manual: boolean;
  fields: Record<string, string>;
  busy: boolean;
  error: string;
  unavailable?: boolean;
  onField(name: string, value: string): void;
  onVerify(event: React.FormEvent): void;
  onConfirm(): void;
  onNewLink(): void;
  onManual(value: boolean): void;
  onSaveId(event: React.FormEvent): void;
}) {
  const [hasToken, setHasToken] = useState(false);
  const [tokenError, setTokenError] = useState('');
  const [copyResult, setCopyResult] = useState<{ url: string; ok: boolean }>();
  const state = telegramState(setup);
  const disabled = busy || unavailable;
  const candidate = manual ? undefined : state.candidate;
  const current = candidate ? 4 : state.saved ? 3 : hasToken ? 2 : 1;
  const liveUrl = state.waiting ? pairingUrl : null;
  let pairingCommand = '';
  if (liveUrl && setup?.accountHandle) {
    try {
      const target = new URL(liveUrl);
      const code = target.searchParams.get('start');
      if (
        target.origin === 'https://t.me' &&
        !target.username &&
        !target.password &&
        !target.hash &&
        target.pathname.toLowerCase() === `/${setup.accountHandle.slice(1).toLowerCase()}` &&
        [...target.searchParams].length === 1 &&
        code &&
        /^[A-Za-z0-9_-]{32}$/.test(code)
      )
        pairingCommand = `/start ${code}`;
    } catch {}
  }
  const steps = ['Crear un bot', 'Añadir el token', 'Vincula tu cuenta', 'Confirma la cuenta'];
  const setupError =
    error ||
    (unavailable && !state.paired && !setup?.managed
      ? 'Falta la clave de cifrado en el servidor (BOVEDA_CLAVE): sin ella no se puede guardar el token del bot.'
      : '');

  function verify(event: React.FormEvent) {
    event.preventDefault();
    if (disabled) return;
    if (!fields.botToken?.trim()) {
      setTokenError('Pega primero el token de tu bot.');
      return;
    }
    setTokenError('');
    onVerify(event);
  }

  return (
    <div className="telegram-setup">
      {setupError && <Notice>{setupError}</Notice>}
      {setup?.managed && (
        <p>
          Telegram ya está configurado en Rous ✨. Cambia su configuración ahí y reinicia Rous ✨.
        </p>
      )}
      {state.paired || setup?.managed ? null : (
        <ol className="telegram-setup-steps">
          {steps.map((title, index) => {
            const step = index + 1;
            const active = current === step;
            const done = current > step;
            return (
              <li
                key={title}
                data-state={done ? 'done' : active ? 'active' : 'next'}
                aria-current={active ? 'step' : undefined}
              >
                <span className="telegram-setup-marker" aria-hidden="true">
                  {done ? <Check size={14} /> : step}
                </span>
                <div className="telegram-setup-step">
                  <strong>{title}</strong>
                  {active && step === 1 && (
                    <div className="telegram-setup-content">
                      <TelegramLink
                        url="https://t.me/BotFather"
                        title="Escanea para abrir BotFather en Telegram"
                      >
                        Abre <strong>@BotFather</strong> o escanea el código.
                      </TelegramLink>
                      <p>
                        Envía <code>/newbot</code> y sigue las instrucciones para crear tu bot.
                      </p>
                      <Button
                        size="sm"
                        data-telegram-token-step
                        onClick={() => {
                          setTokenError('');
                          setHasToken(true);
                        }}
                      >
                        Ya tengo mi token
                      </Button>
                    </div>
                  )}
                  {active && step === 2 && (
                    <form className="telegram-setup-content" onSubmit={verify}>
                      <p>Pega el token o la respuesta completa de BotFather.</p>
                      <Field label="Token del bot">
                        <Input
                          type="password"
                          autoComplete="off"
                          autoFocus
                          required
                          spellCheck={false}
                          placeholder="123456789:AAF…"
                          aria-invalid={Boolean(tokenError) || undefined}
                          data-analytics-private
                          value={fields.botToken ?? ''}
                          disabled={disabled}
                          onChange={(event) => {
                            setTokenError('');
                            onField('botToken', event.target.value);
                          }}
                          onPaste={(event) => {
                            const text = event.clipboardData.getData('text/plain');
                            if (!/[\r\n]/.test(text)) return;
                            event.preventDefault();
                            const input = event.currentTarget;
                            input.setRangeText(
                              text.replace(/[\r\n]+/g, ' '),
                              input.selectionStart ?? input.value.length,
                              input.selectionEnd ?? input.value.length,
                              'end',
                            );
                            setTokenError('');
                            onField('botToken', input.value);
                          }}
                        />
                      </Field>
                      {tokenError && <p role="alert">{tokenError}</p>}
                      <div className="telegram-setup-actions">
                        <Button type="submit" size="sm" disabled={disabled}>
                          {busy ? 'Conectando…' : 'Conectar bot'}
                        </Button>
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          disabled={busy}
                          onClick={() => {
                            setTokenError('');
                            setHasToken(false);
                          }}
                        >
                          Volver
                        </Button>
                      </div>
                    </form>
                  )}
                  {active && step === 3 && (
                    <div className="telegram-setup-content">
                      {state.needsDelivery ? (
                        <>
                          <p>Tu bot está guardado, pero Rous ✨ no pudo empezar a recibir mensajes.</p>
                          <Button
                            size="sm"
                            data-telegram-primary
                            disabled={disabled}
                            onClick={onNewLink}
                          >
                            {busy ? 'Conectando…' : 'Reintentar la conexión'}
                          </Button>
                        </>
                      ) : manual ? (
                        <form
                          className="telegram-setup-content"
                          onSubmit={(event) => {
                            event.preventDefault();
                            if (!disabled) onSaveId(event);
                          }}
                        >
                          <p>
                            Escríbele a{' '}
                            <a
                              href="https://t.me/userinfobot"
                              target="_blank"
                              rel="noopener noreferrer"
                            >
                              @userinfobot
                            </a>{' '}
                            en Telegram. Pega el ID que te envía.
                          </p>
                          <Field
                            label="Tu ID de usuario de Telegram"
                            hint="Solo este ID podrá escribirle a Rous ✨."
                          >
                            <Input
                              inputMode="numeric"
                              pattern="[1-9][0-9]{0,15}"
                              required
                              autoFocus
                              placeholder="123456789"
                              disabled={disabled}
                              data-analytics-private
                              value={fields.allowedUserId ?? ''}
                              onChange={(event) => onField('allowedUserId', event.target.value)}
                            />
                          </Field>
                          <div className="telegram-setup-actions">
                            <Button type="submit" size="sm" disabled={disabled}>
                              {busy ? 'Guardando…' : 'Guardar ID'}
                            </Button>
                            <Button
                              type="button"
                              variant="ghost"
                              size="sm"
                              disabled={busy}
                              onClick={() => onManual(false)}
                            >
                              Usar código QR
                            </Button>
                          </div>
                        </form>
                      ) : (
                        <>
                          {liveUrl ? (
                            <>
                              <TelegramLink
                                url={liveUrl}
                                title="Escanea para abrir tu bot y vincular Telegram"
                              >
                                Abre tu bot o escanea el código y pulsa <strong>Iniciar</strong>.
                              </TelegramLink>
                              {pairingCommand && (
                                <div data-analytics-private>
                                  <Button
                                    size="sm"
                                    variant="ghost"
                                    disabled={disabled}
                                    onClick={async () => {
                                      try {
                                        await navigator.clipboard.writeText(pairingCommand);
                                        setCopyResult({ url: liveUrl, ok: true });
                                      } catch {
                                        setCopyResult({ url: liveUrl, ok: false });
                                      }
                                    }}
                                  >
                                    {copyResult?.url === liveUrl && copyResult.ok
                                      ? 'Copiado'
                                      : 'Copiar comando'}
                                  </Button>

                                  {copyResult?.url === liveUrl && !copyResult.ok && (
                                    <Input
                                      aria-label="Comando de vinculación"
                                      readOnly
                                      value={pairingCommand}
                                    />
                                  )}
                                </div>
                              )}
                              <p className="telegram-setup-waiting" role="status">
                                <LoaderCircle size={14} aria-hidden="true" />
                                Esperando a que pulses Start…
                              </p>
                              <p>El enlace caduca en 15 minutos.</p>
                            </>
                          ) : (
                            <>
                              <p>
                                {state.expired
                                  ? 'Este código ha caducado. Pide uno nuevo y pulsa Start en Telegram.'
                                  : 'Pide un código para abrir tu bot y vincular tu cuenta de Telegram.'}
                              </p>
                              <Button
                                size="sm"
                                data-telegram-primary
                                disabled={disabled}
                                onClick={onNewLink}
                              >
                                {busy ? 'Creando código…' : 'Pedir un código nuevo'}
                              </Button>
                            </>
                          )}
                          <button
                            type="button"
                            className="telegram-setup-manual"
                            disabled={busy}
                            onClick={() => onManual(true)}
                          >
                            Prefiero escribir mi ID de usuario
                          </button>
                        </>
                      )}
                    </div>
                  )}
                  {active && step === 4 && candidate && (
                    <div className="telegram-setup-content">
                      <p>¿Es esta tu cuenta de Telegram?</p>
                      <div className="telegram-setup-identity" role="status" data-analytics-private>
                        <strong>{candidate.name || 'Tu cuenta de Telegram'}</strong>
                        {candidate.username && <span>@{candidate.username.replace(/^@/, '')}</span>}
                      </div>
                      <p>Solo esta cuenta podrá escribirle a Rous ✨.</p>
                      <div className="telegram-setup-actions">
                        <Button
                          size="sm"
                          data-telegram-primary
                          disabled={disabled}
                          onClick={onConfirm}
                        >
                          {busy ? 'Conectando…' : 'Conectar la cuenta'}
                        </Button>
                        <Button variant="ghost" size="sm" disabled={disabled} onClick={onNewLink}>
                          No soy yo
                        </Button>
                      </div>
                    </div>
                  )}
                </div>
              </li>
            );
          })}
        </ol>
      )}
    </div>
  );
}
