import { useLayoutEffect, useState } from 'react';
import type { SpeechVoice } from '../shared/speech';
import { useModelSignIn, useModels } from '../hooks/use-models';
import { Check, ExternalLink, LoaderCircle, RefreshCw } from './icons';
import { modelProviderNames } from '../shared/models';
import { ModelKeyHelp } from './models';
import { useSettingsDraft } from './settings-drafts';
import { navigate } from '../lib/navigation';
import type { ModelConnection } from '../shared/models';
import { Button, Dialog, DialogContent, DialogTitle, Field, Input, Notice } from './ui';

export function VoiceConnections({
  voices,
  provider,
  onRefresh,
  onConnected,
  onBusyChange,
  onDirtyChange,
  disabled = false,
}: {
  voices: readonly SpeechVoice[];
  provider: 'elevenlabs' | 'openrouter' | 'openai';
  onRefresh(): Promise<void>;
  onConnected(): void;
  onBusyChange(busy: boolean): void;
  onDirtyChange(dirty: boolean): void;
  disabled?: boolean;
}) {
  const models = useModels();
  const [keyProvider, setKeyProvider] = useState<'elevenlabs' | 'openrouter' | 'openai' | null>(
    null,
  );
  const [key, setKey] = useState('');
  const [refreshing, setRefreshing] = useState(false);
  const [callback, setCallback] = useState('');
  const [disconnecting, setDisconnecting] = useState<ModelConnection | null>(null);
  const flow = useModelSignIn(models, () => {
    setKey('');
    setCallback('');
    setKeyProvider(null);
    onConnected();
  });
  const busy = models.busy || flow.pending || !!flow.signIn || refreshing;
  const dirty = Boolean(key.trim() || callback.trim());
  useLayoutEffect(() => {
    onBusyChange(busy);
    return () => onBusyChange(false);
  }, [busy, onBusyChange]);
  useLayoutEffect(() => {
    onDirtyChange(dirty);
    return () => onDirtyChange(false);
  }, [dirty, onDirtyChange]);
  async function saveKey() {
    if (disabled || busy || !key.trim()) return false;
    const saved = await models.change('/api/models/keys', 'POST', { provider, key: key.trim() });
    if (saved) {
      setKey('');
      setKeyProvider(null);
      onConnected();
    }
    return saved;
  }
  async function completeCallback() {
    if (disabled || flow.pending || models.busy || !callback.trim()) return false;
    const saved = await flow.complete(callback.trim());
    if (saved) setCallback('');
    return saved;
  }
  useSettingsDraft('voice-connection', {
    changes: dirty
      ? [
          {
            label: `${modelProviderNames[provider]} voice connection`,
            before: 'Sin guardar',
            after: 'Datos de la conexión introducidos',
          },
        ]
      : [],
    busy,
    save: () => (keyProvider ? saveKey() : completeCallback()),
    discard: () => {
      setKey('');
      setCallback('');
      setKeyProvider(null);
      models.setError('');
    },
  });
  function addKey(provider: 'elevenlabs' | 'openrouter' | 'openai') {
    setKey('');
    setCallback('');
    models.setError('');
    setKeyProvider(provider);
  }
  const directConnections =
    models.data?.connections.filter(
      (connection) => connection.provider === provider && connection.method !== 'subscription',
    ) ?? [];
  const eligibleConnections = directConnections.filter(
    (connection) => connection.status === 'connected',
  );
  const selectedConnection = eligibleConnections.find(
    (connection) => connection.id === models.data?.selection?.connectionId,
  );
  const ambiguous = eligibleConnections.length > 1 && !selectedConnection;
  const available = voices.some(
    (voice) =>
      voice.source === provider ||
      (!voice.source &&
        (provider === 'openrouter'
          ? /^(elevenlabs|kokoro):/.test(voice.id)
          : voice.id.startsWith(provider === 'elevenlabs' ? 'elevenlabs-direct:' : 'openai:'))),
  );
  const connected =
    available ||
    models.data?.connections.some(
      (connection) =>
        connection.provider === provider &&
        connection.status === 'connected' &&
        connection.method !== 'subscription',
    );
  return (
    <div className="voice-connections">
      {!models.data && models.loading && !available ? (
        <p className="field-hint" role="status">
          Cargando la conexión…
        </p>
      ) : (
        (models.data || available) && (
          <section className="voice-connect-option" key={provider}>
            {!connected && (
              <p className="field-hint">
                {provider === 'elevenlabs'
                  ? 'Conecta tu cuenta de ElevenLabs para usar sus voces.'
                  : provider === 'openrouter'
                    ? 'ElevenLabs y más, usando tus créditos de OpenRouter.'
                    : 'Conecta con una clave de API de OpenAI. Va aparte de un plan de ChatGPT.'}
              </p>
            )}
            {connected && keyProvider !== provider && (
              <>
                <p className="voice-connection-status">
                  {available && <Check size={14} aria-hidden="true" />}
                  {available
                    ? `Usa tu conexión de ${modelProviderNames[provider]}`
                    : `No hay voces disponibles en tu conexión de ${modelProviderNames[provider]}.`}
                </p>
                {provider === 'elevenlabs' && (
                  <div className="voice-connect-actions">
                    <a
                      className="voice-library-link"
                      href="https://elevenlabs.io/app/voice-library"
                      target="_blank"
                      rel="noreferrer"
                    >
                      Ver voces <ExternalLink size={13} />
                    </a>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      disabled={disabled || (busy && !refreshing) || Boolean(key.trim())}
                      aria-disabled={refreshing || undefined}
                      onClick={() => {
                        if (refreshing) return;
                        setRefreshing(true);
                        void onRefresh().finally(() => setRefreshing(false));
                      }}
                    >
                      <RefreshCw
                        size={14}
                        className={refreshing ? 'voice-preview-loading' : undefined}
                      />
                      Actualizar voces
                    </Button>
                  </div>
                )}
              </>
            )}
            {keyProvider !== provider && flow.signIn?.provider !== provider && (
              <div className="voice-connect-actions">
                {provider === 'openrouter' && (
                  <Button
                    type="button"
                    size="sm"
                    disabled={disabled || busy || Boolean(key.trim())}
                    onClick={() => {
                      setKey('');
                      setKeyProvider(null);
                      setCallback('');
                      void flow.connect('openrouter');
                    }}
                  >
                    {flow.pending && !flow.signIn ? (
                      <>
                        <LoaderCircle size={14} className="voice-preview-loading" />
                        Abriendo el inicio de sesión…
                      </>
                    ) : connected ? (
                      'Conectar otra cuenta'
                    ) : (
                      'Iniciar sesión con OpenRouter'
                    )}
                  </Button>
                )}
                <Button
                  type="button"
                  variant={provider === 'openrouter' ? 'ghost' : 'outline'}
                  size="sm"
                  disabled={disabled || busy || Boolean(key.trim())}
                  onClick={() => addKey(provider)}
                >
                  {provider === 'openrouter'
                    ? 'Usar clave de API'
                    : connected
                      ? 'Añadir clave de API'
                      : 'Conectar'}
                </Button>
              </div>
            )}
            {directConnections.length > 0 && (
              <div className="voice-connect-manage">
                {directConnections.map((connection) => (
                  <div className="voice-connection-entry" key={connection.id}>
                    <span className="voice-connection-identity" data-analytics-private>
                      <span>
                        {connection.managed
                          ? 'Configurar en este dispositivo'
                          : connection.method === 'oauth'
                            ? connection.label
                            : connection.keyEnding
                              ? `Key …${connection.keyEnding}`
                              : 'Clave guardada'}
                      </span>
                      <small>
                        {connection.status === 'reconnect'
                          ? 'Vuelve a conectar para continuar'
                          : connection.status === 'loading'
                            ? 'Cargando la conexión…'
                            : connection.id === selectedConnection?.id
                              ? 'Conexión de modelo seleccionada'
                              : 'Conectada'}
                      </small>
                    </span>
                    {!connection.managed && (
                      <div className="voice-connect-actions">
                        {provider === 'openrouter' &&
                          connection.method === 'oauth' &&
                          connection.status === 'reconnect' && (
                            <Button
                              type="button"
                              variant="outline"
                              size="sm"
                              disabled={disabled || busy || Boolean(key.trim())}
                              onClick={() => void flow.connect('openrouter', connection.id)}
                            >
                              Reconnect
                            </Button>
                          )}
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          disabled={disabled || busy || Boolean(key.trim())}
                          onClick={() => setDisconnecting(connection)}
                        >
                          Desconectar
                        </Button>
                      </div>
                    )}
                  </div>
                ))}
                {ambiguous && (
                  <p className="field-hint">
                    {provider === 'elevenlabs' ? (
                      'Deja una sola conexión de ElevenLabs para usar sus voces.'
                    ) : (
                      <>
                        Elige una {modelProviderNames[provider]} conexión de modelo en{' '}
                        <a
                          href="/settings/models"
                          onClick={(event) => {
                            if (
                              event.button ||
                              event.metaKey ||
                              event.ctrlKey ||
                              event.shiftKey ||
                              event.altKey
                            )
                              return;
                            event.preventDefault();
                            navigate('/settings/models');
                          }}
                        >
                          Modelos
                        </a>
                        , o desconecta las cuentas sobrantes.
                      </>
                    )}
                  </p>
                )}
              </div>
            )}
            {keyProvider === provider && (
              <form
                className="voice-connect-form"
                onSubmit={(event) => {
                  event.preventDefault();
                  void saveKey();
                }}
              >
                <Field label={`${modelProviderNames[provider]} API key`}>
                  <Input
                    type="password"
                    data-analytics-private
                    value={key}
                    required
                    minLength={8}
                    maxLength={32000}
                    autoComplete="off"
                    spellCheck={false}
                    autoFocus
                    disabled={disabled || busy}
                    onChange={(event) => setKey(event.target.value)}
                  />
                </Field>
                <ModelKeyHelp provider={provider} />
                {provider === 'elevenlabs' && (
                  <p className="field-hint">
                    Permite lectura de texto a voz, voz a texto y voces. Puedes fijar un límite de
                    crédito.
                  </p>
                )}
                <div className="voice-connect-actions">
                  <Button type="submit" size="sm" disabled={disabled || busy || !key.trim()}>
                    {models.busy ? 'Conectando…' : 'Conectar'}
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={disabled || busy}
                    onClick={() => {
                      setKey('');
                      setKeyProvider(null);
                      models.setError('');
                    }}
                  >
                    Cancelar
                  </Button>
                </div>
              </form>
            )}
            {flow.signIn?.provider === provider && (
              <div className="voice-connect-form">
                <p role="status">Termina de iniciar sesión con OpenRouter y vuelve aquí.</p>
                <div className="voice-connect-actions">
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={disabled || flow.pending || models.busy}
                    onClick={flow.reopen}
                  >
                    Abrir el inicio de sesión <ExternalLink size={14} />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={disabled || flow.pending || models.busy}
                    onClick={() => {
                      setCallback('');
                      void flow.cancel();
                    }}
                  >
                    Cancelar el inicio de sesión
                  </Button>
                </div>
                <details>
                  <summary>¿Tienes problemas?</summary>
                  <p className="field-hint">
                    Si el navegador acaba en una página que no carga, pega su dirección completa.
                  </p>
                  <form
                    onSubmit={(event) => {
                      event.preventDefault();
                      void completeCallback();
                    }}
                  >
                    <Field label="URL de retorno">
                      <Input
                        type="url"
                        data-analytics-private
                        value={callback}
                        required
                        autoComplete="off"
                        spellCheck={false}
                        disabled={disabled || flow.pending || models.busy}
                        onChange={(event) => setCallback(event.target.value)}
                      />
                    </Field>
                    <Button
                      type="submit"
                      size="sm"
                      disabled={disabled || flow.pending || models.busy || !callback.trim()}
                    >
                      {models.busy ? 'Conectando…' : 'Completar inicio de sesión'}
                    </Button>
                  </form>
                </details>
              </div>
            )}
          </section>
        )
      )}
      {models.error && (
        <Notice>
          {models.error}
          {!models.data && (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={models.refreshing}
              onClick={() => {
                models.setError('');
                void models.refresh();
              }}
            >
              Reintentar
            </Button>
          )}
        </Notice>
      )}
      <Dialog
        open={disconnecting !== null}
        onOpenChange={(open) => {
          if (!open && !models.busy) setDisconnecting(null);
        }}
      >
        <DialogContent aria-describedby={undefined}>
          <DialogTitle>Desconectar {modelProviderNames[provider]}?</DialogTitle>
          <p className="field-hint">
            Las voces y modelos que usan esta conexión necesitarán otra cuenta.
          </p>
          {models.error && <Notice>{models.error}</Notice>}
          <div className="dialog-actions">
            <Button
              type="button"
              variant="ghost"
              disabled={models.busy}
              onClick={() => setDisconnecting(null)}
            >
              Cancelar
            </Button>
            <Button
              type="button"
              variant="destructive"
              disabled={models.busy}
              onClick={() => {
                if (!disconnecting) return;
                void models
                  .change(`/api/models/connections/${disconnecting.id}`, 'DELETE')
                  .then((removed) => {
                    if (removed) {
                      setDisconnecting(null);
                      void onRefresh();
                    }
                  });
              }}
            >
              Desconectar
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}
