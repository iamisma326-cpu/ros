import { PageTitle } from '../components/page-title';
import { useEffect, useId, useRef, useState } from 'react';
import { QRCodeSVG } from 'qrcode.react';
import {
  ArrowRight,
  Bot,
  CircleCheck,
  ExternalLink,
  Settings,
  Unlink,
  UserRound,
} from '../components/icons';
import { IntegrationCard } from '../components/integration-card';
import { MetaConnectionDetails } from '../components/meta-setup';
import { TelegramSetup } from '../components/telegram-setup';
import { TransportSelector } from '../components/transport-selector';
import { WhatsAppSetup } from '../components/whatsapp-setup';
import { VaciarBandeja } from '../components/vaciar-bandeja';
import type { ChannelProvider, ChannelSetupSummary } from '../shared/contracts';
import { telegramState, useChannelSettings } from '../hooks/use-channel-settings';
import { telegramBotUrl } from '../lib/secondary-pages';
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
  DialogTrigger,
  Loading,
  Notice,
} from '../components/ui';

const providers = [
  {
    id: 'telegram' as const,
    name: 'Telegram',
    description: 'Habla con Rous ✨ en Telegram.',
  },
  {
    id: 'whatsapp' as const,
    name: 'WhatsApp',
    description: 'Tus clientes escriben a este número y Rous ✨ les responde.',
  },
];
const channelStatus = {
  'needs-setup': 'Falta configurar',
  'coming-soon': 'Próximamente',
  'connection-failed': 'Falló la conexión',
};

function TelegramChat({ url }: { url: string }) {
  const [phone, setPhone] = useState(false);
  const id = useId();
  return (
    <section className="channel-chat" aria-labelledby={`${id}-title`}>
      <h3 id={`${id}-title`}>Chat desde Telegram</h3>
      <div className="channel-chat-actions">
        <Button asChild>
          <a href={url} target="_blank" rel="noopener noreferrer">
            Abrir en este ordenador
            <ExternalLink size={16} aria-hidden="true" />
          </a>
        </Button>
        <Button
          variant="outline"
          aria-expanded={phone}
          aria-controls={`${id}-phone`}
          onClick={() => setPhone((value) => !value)}
        >
          Escanear con el teléfono
        </Button>
      </div>
      <div className="channel-chat-phone" id={`${id}-phone`} hidden={!phone}>
        <div className="channel-chat-qr" data-analytics-private>
          <QRCodeSVG
            value={url}
            size={160}
            marginSize={4}
            level="M"
            role="img"
            title="Abrir tu bot de Telegram en el teléfono"
          />
        </div>
        <p>Escanea con la cámara del teléfono para abrir este bot en Telegram.</p>
      </div>
    </section>
  );
}


function ChannelCard({
  provider,
  setup,
  configured,
  connected,
  busy,
  onConnect,
  onPair,
  onReconnect,
  available,
  error,
  numero,
}: {
  provider: (typeof providers)[number];
  setup?: ChannelSetupSummary;
  configured: boolean;
  connected: boolean;
  busy: boolean;
  onConnect(): void;
  onPair(): void;
  onReconnect(): void;
  available?: boolean;
  error?: string;
  numero?: string;
}) {
  const comingSoon = 'comingSoon' in provider;
  const needsDelivery = Boolean(
    setup?.enabled &&
    (setup.webhookStatus === 'registration_pending' ||
      (setup.mode === 'webhook' && setup.webhookStatus !== 'registered')),
  );
  const needsPairing = Boolean(
    setup?.enabled &&
    ((provider.id === 'telegram' && (!setup.allowedUserId || setup.pairingExpiresAt)) ||
      (setup.mode === 'linked' && setup.connectionState !== 'connected')),
  );
  const status: keyof typeof channelStatus | null = connected
    ? error
      ? 'connection-failed'
      : needsDelivery || needsPairing || !configured
        ? 'needs-setup'
        : null
    : comingSoon
      ? 'coming-soon'
      : null;
  const reconnect =
    setup?.enabled &&
    (setup.managed || setup.mode === 'linked' || (provider.id === 'telegram' && setup.allowedUserId)) ? (
      <Button
        variant="outline"
        size="sm"
        aria-label={`Reconectar ${provider.name}`}
        disabled={busy}
        onClick={onReconnect}
      >
        Reconectar
      </Button>
    ) : null;
  return (
    <IntegrationCard
      id={`channel-${provider.id}`}
      className="channel-option"
      name={provider.name}
      logo={<img src={`/logos/${provider.id}.svg`} alt="" width={24} height={24} />}
      description={provider.description}
      detail={
        error
          ? `${setup?.managed ? 'Gestionado por Rous ✨. ' : ''}${error}`
          : numero
            ? `${provider.id === 'telegram' ? 'Tu bot' : 'Tu número'}: ${numero}`
            : setup?.managed
              ? 'Gestionado por Rous ✨'
              : undefined
      }
      badge={
        status && (
          <span className="channel-chip" data-status={status}>
            {channelStatus[status]}
          </span>
        )
      }
      actions={
        setup?.managed ? (
          reconnect
        ) : connected ? (
          <div className="channel-account-actions">
            {reconnect}
            {provider.id === 'telegram' && (needsDelivery || needsPairing) ? (
              <Button variant="outline" size="sm" disabled={busy} onClick={onPair}>
                {needsDelivery ? 'Reintentar conexión' : 'Terminar configuración'}
                <ArrowRight size={16} />
              </Button>
            ) : needsDelivery ? (
              <Dialog>
                <DialogTrigger asChild>
                  <Button variant="outline" size="sm" disabled={busy}>
                    Terminar configuración
                    <ArrowRight size={16} />
                  </Button>
                </DialogTrigger>
                <DialogContent>
                  <DialogTitle>Finish {provider.name} setup</DialogTitle>
                  <DialogDescription>
                    {setup?.webhookStatus === 'registration_pending'
                      ? 'Reinicia Rous ✨ para reintentar la configuración guardada.'
                      : 'Termina el callback en Meta y suscribe los mensajes.'}
                  </DialogDescription>
                  {setup?.webhookUrl && (
                    <div className="channel-delivery-address">
                      <span>URL de callback</span>
                      <code>{setup.webhookUrl}</code>
                    </div>
                  )}
                  {setup?.webhookStatus !== 'registration_pending' && (
                    <p>Usa el token de verificación que guardaste al conectar este canal.</p>
                  )}
                </DialogContent>
              </Dialog>
            ) : null}
            <Button
              variant="ghost"
              size="icon"
              data-manage-channel={provider.id}
              title={`Gestionar ${provider.name}`}
              aria-label={`Gestionar ${provider.name}`}
              disabled={busy}
              onClick={onConnect}
            >
              <Settings size={16} aria-hidden="true" />
            </Button>
          </div>
        ) : (
          !comingSoon && (
            <Button
              variant="outline"
              size="sm"
              className="channel-connect"
              aria-label={`Conectar ${provider.name}`}
              data-connect-channel={provider.id}
              disabled={busy}
              onClick={onConnect}
            >
              Conectar
            </Button>
          )
        )
      }
    />
  );
}

export function Channels() {
  const [editing, setEditing] = useState<ChannelProvider | null>(null);
  const {
    data,
    settings,
    error,
    setError,
    loadError,
    loading,
    busy,
    pairingUrl,
    setPairingUrl,
    load,
    save,
    telegramAction: telegramRequest,
    remove,
    reconnect,
  } = useChannelSettings({
    watchTelegram: editing === 'telegram',
    watchWhatsApp: editing === 'whatsapp',
  });
  const [fields, setFields] = useState<Record<string, string>>({});
  const [metaWarning, setMetaWarning] = useState('');
  const [manualId, setManualId] = useState(false);
  const [resuming, setResuming] = useState(false);
  const [removing, setRemoving] = useState<ChannelProvider | null>(null);
  const [removeError, setRemoveError] = useState('');
  const page = useRef<HTMLDivElement>(null);
  const removeTrigger = useRef<HTMLButtonElement | null>(null);
  const setupTrigger = useRef<HTMLButtonElement | null>(null);
  const manageTitle = useRef<HTMLHeadingElement>(null);
  const removeProvider = useRef<ChannelProvider | null>(null);
  const channels = providers.map((provider) => {
    const setup = settings?.channels.find((item) => item.provider === provider.id);
    const live = data?.channels.find((item) => item.provider === provider.id);
    const configured = Boolean(
      data?.channels.some((item) => item.provider === provider.id && item.status === 'configured'),
    );
    // WhatsApp guarda la configuración en cuanto se pide el QR, así que solo cuenta
    // como conectado cuando el enlace está realmente activo.
    const linked = setup?.mode === 'linked';
    return {
      provider,
      setup,
      configured,
      connected: Boolean(
        linked ? setup.connectionState === 'connected' : setup?.enabled || configured,
      ),
      available: live?.available,
      error: live?.error,
      // El número enlazado es lo único que el dueño necesita ver: por
      // dónde entran los mensajes. Ni una lista de cuentas ni un contador.
      numero: setup?.accountHandle,
    };
  });
  const telegramSetup = channels[0].setup;
  const telegramStatus = telegramState(telegramSetup);
  const telegramUrl = telegramBotUrl(telegramSetup?.accountHandle);
  const telegramWaiting = editing === 'telegram' && telegramStatus.waiting;
  const telegramStage =
    editing !== 'telegram'
      ? ''
      : [
          telegramSetup?.enabled,
          telegramSetup?.webhookStatus,
          telegramSetup?.allowedUserId,
          telegramSetup?.pairingCandidate?.id,
          telegramWaiting,
          pairingUrl,
          manualId,
        ].join(':');
  const connected = channels.filter((channel) => channel.connected);
  const available = channels.filter((channel) => !channel.connected);
  useEffect(() => {
    if (telegramStage)
      document
        .querySelector<HTMLElement>('[role="dialog"] [data-telegram-primary]')
        ?.focus({ preventScroll: true });
  }, [telegramStage]);
  function close() {
    setEditing(null);
    setFields({});
    setError('');
    setMetaWarning('');
    setPairingUrl(null);
    setManualId(false);
  }
  function open(provider: ChannelProvider) {
    setupTrigger.current =
      document.activeElement instanceof HTMLButtonElement ? document.activeElement : null;
    setFields({});
    setError('');
    setMetaWarning('');
    setEditing(provider);
  }
  async function submitTelegram(event: React.FormEvent) {
    event.preventDefault();
    if (busy || !settings?.ready) return;
    const result = await save('telegram', {
      botToken: fields.botToken?.trim(),
      webhookUrl: fields.webhookUrl?.trim() || undefined,
    });
    if (result.ok && telegramState(result.channel).paired) close();
    else if (result.ok || result.channel?.enabled) setFields({});
  }
  async function telegramAction(action: 'pairing' | 'confirm' | 'user', body: object = {}) {
    if (busy || !settings?.ready) return;
    if (!(await telegramRequest(action, body))) return;
    if (action !== 'pairing') {
      close();
      return;
    }
    setManualId(false);
    setFields({});
    setEditing('telegram');
  }
  async function resumeTelegram() {
    if (busy || resuming) return;
    setupTrigger.current =
      document.activeElement instanceof HTMLButtonElement ? document.activeElement : null;
    setError('');
    setManualId(false);
    setEditing('telegram');
    setResuming(true);
    try {
      const latest = await load();
      if (!latest?.ready) return;
      const state = telegramState(
        latest.channels.find((channel) => channel.provider === 'telegram'),
      );
      if (state.saved && !state.paired && (!state.candidate || !state.waiting))
        await telegramAction('pairing');
    } finally {
      setResuming(false);
    }
  }
  async function disconnect() {
    const provider = removing;
    if (!provider || busy) return;
    setRemoveError('');
    const failure = await remove(provider);
    if (failure === '') {
      setRemoving(null);
      close();
    } else if (failure) setRemoveError(failure);
  }
  function confirmDisconnect(provider: ChannelProvider) {
    removeTrigger.current =
      document.activeElement instanceof HTMLButtonElement ? document.activeElement : null;
    removeProvider.current = provider;
    setRemoveError('');
    setRemoving(provider);
  }
  const selected = channels.find((channel) => channel.provider.id === editing);
  const managing = Boolean(
    selected?.setup &&
    (editing === 'telegram'
      ? telegramStatus.paired
      : selected.setup.mode === 'webhook' ||
        (selected.setup.enabled && selected.setup.mode !== 'linked')),
  );
  function cards(items: typeof channels) {
    return (
      <div className="channel-options">
        {items.map((channel) => (
          <ChannelCard
            key={channel.provider.id}
            {...channel}
            busy={busy || resuming || (!settings?.ready && !channel.setup?.managed)}
            onConnect={() => open(channel.provider.id)}
            onPair={() =>
              channel.provider.id === 'whatsapp' ? open('whatsapp') : void resumeTelegram()
            }
            onReconnect={async () => {
              if ((await reconnect(channel.provider.id)) && channel.setup?.mode === 'linked')
                open('whatsapp');
            }}
          />
        ))}
      </div>
    );
  }
  return (
    <div className="content-page secondary-page channels-page" ref={page}>
      <header className="page-heading secondary-heading">
        {/* Canales es un apartado de la barra: no hace falta migas de
         * «Ajustes», porque se llega desde el propio icono. */}
        <PageTitle path="/channels" />
        <p className="channel-runtime-note">
          Rous ✨ debe estar en marcha para recibir mensajes. Si Rous ✨ corre en esta computadora,
          mantenla despierta.
        </p>
      </header>
      {(error || loadError) && !editing && <Notice>{error || loadError}</Notice>}
      {loadError && !editing && (
        <Button variant="outline" size="sm" disabled={loading || busy} onClick={() => void load()}>
          {loading ? 'Reintentando…' : 'Reintentar carga'}
        </Button>
      )}
      {data?.error && !data.channels.some((channel) => channel.error === data.error) && (
        <Notice>{data.error}</Notice>
      )}
      {settings && !settings.ready && (
        <Notice>La caja fuerte de claves necesita configurarse antes de guardar un canal.</Notice>
      )}
      {!data || !settings ? (
        loading ? (
          <Loading label="Comprobando canales…" />
        ) : null
      ) : (
        <>
          {connected.length > 0 && (
            <section className="channels-group" aria-labelledby="channels-connected">
              <h2 id="channels-connected">Tus canales</h2>
              {cards(connected)}
            </section>
          )}
          {available.length > 0 && (
            <section className="channels-group" aria-labelledby="channels-available">
              <h2 id="channels-available">{connected.length ? 'Más' : 'Disponibles'}</h2>
              {cards(available)}
            </section>
          )}
          <section className="channels-group vaciar-grupo" aria-labelledby="vaciar-bandeja">
            <h2 id="vaciar-bandeja">Empezar de cero</h2>
            <div className="vaciar-tarjeta">
              <p>
                Si vas a conectar un número nuevo, puedes vaciar la bandeja para no arrastrar
                los chats viejos. Se borra todo y no hay vuelta atrás; lo que pidieron no
                recibir mensajes se conserva.
              </p>
              <VaciarBandeja />
            </div>
          </section>
        </>
      )}
      <Dialog
        open={Boolean(removing)}
        onOpenChange={(value) => {
          if (!value && !busy) setRemoving(null);
        }}
      >
        <DialogContent
          className="channel-remove-dialog"
          aria-busy={busy}
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            document
              .querySelector<HTMLButtonElement>('[data-keep-channel]')
              ?.focus({ preventScroll: true });
          }}
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            const trigger = removeTrigger.current;
            if (trigger?.isConnected) trigger.focus({ preventScroll: true });
            else
              (
                document.querySelector<HTMLButtonElement>('[data-channel-disconnect]') ??
                page.current?.querySelector<HTMLButtonElement>(
                  `[data-connect-channel="${removeProvider.current}"]`,
                ) ??
                document.querySelector<HTMLElement>('#workspace')
              )?.focus({ preventScroll: true });
          }}
        >
          <DialogTitle>
            ¿Desconectar {removing === 'whatsapp' ? 'WhatsApp' : 'Telegram'}?
          </DialogTitle>
          <DialogDescription>
            Rous ✨ dejará de recibir mensajes aquí. Puedes volver a conectarlo cuando quieras.
          </DialogDescription>
          {removeError && <Notice>{removeError}</Notice>}
          <div className="channel-remove-actions">
            <Button
              data-keep-channel
              variant="outline"
              disabled={busy}
              onClick={() => setRemoving(null)}
            >
              Mantener conectado
            </Button>
            <Button variant="destructive" disabled={busy} onClick={() => void disconnect()}>
              {busy ? 'Desconectando…' : 'Desconectar'}
            </Button>
          </div>
        </DialogContent>
      </Dialog>
      <Dialog
        open={Boolean(editing) && !removing}
        onOpenChange={(value) => {
          if (!value && !busy && !resuming) close();
        }}
      >
        <DialogContent
          className={
            managing ? 'channel-wizard app-manage-dialog channel-manage-dialog' : 'channel-wizard'
          }
          {...(managing ? { 'aria-describedby': undefined } : {})}
          onOpenAutoFocus={(event) => {
            if (!managing) return;
            event.preventDefault();
            manageTitle.current?.focus({ preventScroll: true });
          }}
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            if (removing) return;
            const trigger = setupTrigger.current;
            if (trigger?.isConnected) trigger.focus({ preventScroll: true });
            else
              (
                page.current?.querySelector<HTMLElement>(
                  '[data-manage-channel], [data-connect-channel]',
                ) ?? document.querySelector<HTMLElement>('#workspace')
              )?.focus({ preventScroll: true });
          }}
        >
          {metaWarning && <Notice>{metaWarning}</Notice>}
          {managing ? (
            <>
              <div className="dialog-heading app-manage-heading">
                <img src={`/logos/${editing}.svg`} alt="" width={28} height={28} />
                <DialogTitle ref={manageTitle} tabIndex={-1}>
                  {selected?.provider.name}
                </DialogTitle>
              </div>
              <div className="compact-account" data-analytics-private>
                <span className="app-account-avatar" aria-hidden="true">
                  {editing === 'telegram' ? <Bot size={18} /> : <UserRound size={18} />}
                </span>
                <div className="compact-account-details">
                  <span className="compact-account-name">
                    {selected?.setup?.accountName ||
                      selected?.setup?.accountHandle ||
                      'Tu cuenta'}
                  </span>
                  {selected?.setup?.accountName && selected.setup.accountHandle && (
                    <span className="compact-account-email">{selected.setup.accountHandle}</span>
                  )}
                  <span className="app-account-status">
                    <CircleCheck size={12} aria-hidden="true" />
                    {selected?.setup?.mode === 'webhook' && !selected.setup.enabled
                      ? 'Configuración incompleta'
                      : 'Conectado'}
                  </span>
                </div>
                <div className="app-account-actions">
                  <Button
                    variant="ghost"
                    size="icon"
                    className="account-disconnect"
                    data-channel-disconnect
                    aria-label={`Desconectar ${selected?.provider.name}`}
                    title={`Desconectar ${selected?.provider.name}`}
                    disabled={busy}
                    onClick={() => confirmDisconnect(editing!)}
                  >
                    <Unlink size={16} aria-hidden="true" />
                  </Button>
                </div>
              </div>
              {editing === 'telegram' && (
                <div className="channel-authorized-account" data-analytics-private>
                  <span className="app-account-avatar" aria-hidden="true">
                    <UserRound size={18} />
                  </span>
                  <div className="compact-account-details">
                    <span className="channel-identity-label">Cuenta permitida</span>
                    <span className="compact-account-name">
                      {telegramSetup?.pairedUser || 'Tu cuenta de Telegram'}
                    </span>
                    {telegramSetup?.pairedUsername && (
                      <span className="compact-account-email">
                        @{telegramSetup.pairedUsername.replace(/^@/, '')}
                      </span>
                    )}
                  </div>
                </div>
              )}
              {editing === 'telegram' && telegramUrl ? (
                <TelegramChat key={telegramUrl} url={telegramUrl} />
              ) : editing === 'whatsapp' ? (
                <>
                  <TransportSelector
                    disabled={busy}
                    meta={selected?.setup}
                    onChanged={() => void load()}
                    onWarning={setMetaWarning}
                  />
                  {selected?.setup?.mode === 'webhook' && (
                    <MetaConnectionDetails
                      setup={selected.setup}
                      onChanged={() => void load()}
                      onWarning={setMetaWarning}
                    />
                  )}
                </>
              ) : null}
            </>
          ) : editing === 'telegram' ? (
            <>
              <DialogTitle className="channel-wizard-title">
                <img src="/logos/telegram.svg" alt="" width={24} height={24} />
                {telegramStatus.paired ? 'Telegram' : 'Conectar Telegram'}
              </DialogTitle>
              <DialogDescription>Crea un bot y luego vincula tu cuenta.</DialogDescription>
              <TelegramSetup
                setup={telegramSetup}
                pairingUrl={pairingUrl}
                manual={manualId}
                fields={fields}
                busy={busy || resuming}
                error={error || loadError}
                unavailable={!settings?.ready}
                onField={(name, value) => setFields((current) => ({ ...current, [name]: value }))}
                onVerify={(event) => void submitTelegram(event)}
                onConfirm={() => void telegramAction('confirm')}
                onNewLink={() => void telegramAction('pairing')}
                onManual={(value) => {
                  setError('');
                  setManualId(value);
                }}
                onSaveId={(event) => {
                  event.preventDefault();
                  void telegramAction('user', { allowedUserId: fields.allowedUserId?.trim() });
                }}
              />
              <div className="channel-wizard-actions">
                {telegramSetup?.enabled && (
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={busy || resuming}
                    onClick={() => confirmDisconnect('telegram')}
                  >
                    Desconectar
                  </Button>
                )}
                {loadError && (
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={loading || busy || resuming}
                    onClick={() => void load()}
                  >
                    {loading ? 'Reintentando…' : 'Reintentar carga'}
                  </Button>
                )}
              </div>
            </>
          ) : (
            <>
              <DialogTitle className="channel-wizard-title">
                <img src="/logos/whatsapp.svg" alt="" width={24} height={24} />
                {selected?.setup?.connectionState === 'connected' ? 'WhatsApp' : 'Conectar WhatsApp'}
              </DialogTitle>
              <DialogDescription>
                {selected?.setup?.connectionState === 'connected'
                  ? 'Mantén Rous ✨ en marcha para recibir mensajes.'
                  : 'Vincula un teléfono con un código QR o conecta la API oficial de Meta.'}
              </DialogDescription>
              <WhatsAppSetup
                setup={channels.find((item) => item.provider.id === 'whatsapp')?.setup}
                busy={busy}
                ready={Boolean(settings?.ready)}
                error={error}
                onSave={async (input) => (await save('whatsapp', input)).ok}
                onRefresh={load}
                onDisconnect={
                  selected?.setup?.managed ? undefined : () => confirmDisconnect('whatsapp')
                }
                onDone={close}
                onWarning={setMetaWarning}
              />
            </>
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}
