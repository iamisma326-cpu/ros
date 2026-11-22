import { useEffect, useRef, useState } from 'react';
import type { ChannelSetupSummary } from '../shared/contracts';
import { api, errorMessage } from '../lib/api';
import { Button, Field, Input, Notice } from './ui';

type MetaResponse = { channel: ChannelSetupSummary; warning?: string };

function Copiar({ etiqueta, valor }: { etiqueta: string; valor: string }) {
  const [copiado, setCopiado] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);
  return (
    <div className="meta-copy">
      <div>
        <span>{etiqueta}</span>
        <code data-analytics-private>{valor}</code>
      </div>
      <Button
        type="button"
        variant="outline"
        size="sm"
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(valor);
            setCopiado(true);
            timer.current = setTimeout(() => setCopiado(false), 1800);
          } catch {
            setCopiado(false);
          }
        }}
      >
        {copiado ? 'Copiado' : 'Copiar'}
      </Button>
    </div>
  );
}

export function MetaCredentialsForm({
  setup,
  disabled = false,
  onSaved,
  onWarning,
}: {
  setup?: ChannelSetupSummary;
  disabled?: boolean;
  onSaved?(): void;
  onWarning?(message: string): void;
}) {
  const [phoneNumberId, setPhoneNumberId] = useState(setup?.phoneNumberId ?? '');
  const [wabaId, setWabaId] = useState(setup?.wabaId ?? '');
  const [accessToken, setAccessToken] = useState('');
  const [appSecret, setAppSecret] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  async function enviar(event: React.FormEvent) {
    event.preventDefault();
    if (busy || disabled) return;
    setBusy(true);
    setError('');
    try {
      const respuesta = await api<MetaResponse>('/api/channel-settings/whatsapp/meta', {
        method: 'PUT',
        body: JSON.stringify({
          phoneNumberId: phoneNumberId.trim(),
          wabaId: wabaId.trim(),
          accessToken: accessToken.trim(),
          appSecret: appSecret.trim(),
        }),
      });
      setAccessToken('');
      setAppSecret('');
      if (respuesta.warning) onWarning?.(respuesta.warning);
      onSaved?.();
    } catch (cause) {
      setError(errorMessage(cause));
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="meta-form" onSubmit={(event) => void enviar(event)}>
      <p>
        Conecta un número de empresa con la API oficial de WhatsApp. Rous ✨ valida las
        credenciales con Meta antes de guardarlas, así que si algo no responde no queda nada
        conectado a medias.
      </p>
      <Field
        label="ID del número de teléfono"
        hint="Está en Meta → WhatsApp → Configuración de la API. No es el número de teléfono."
      >
        <Input
          inputMode="numeric"
          autoComplete="off"
          pattern="[0-9]+"
          required
          value={phoneNumberId}
          onChange={(event) => setPhoneNumberId(event.target.value)}
          disabled={busy || disabled}
        />
      </Field>
      <Field
        label="ID de la cuenta de WhatsApp Business (WABA)"
        hint="Meta → WhatsApp → Configuración de la API; es el ID de la cuenta, no del número."
      >
        <Input
          inputMode="numeric"
          autoComplete="off"
          pattern="[0-9]+"
          required
          value={wabaId}
          onChange={(event) => setWabaId(event.target.value)}
          disabled={busy || disabled}
        />
      </Field>
      <Field
        label="Token de acceso"
        hint="Un token permanente de usuario del sistema con permiso sobre este número."
      >
        <Input
          type="password"
          autoComplete="off"
          required
          minLength={20}
          value={accessToken}
          onChange={(event) => setAccessToken(event.target.value)}
          disabled={busy || disabled}
        />
      </Field>
      <Field
        label="Secreto de la app de Meta"
        hint="Meta → Configuración de la app → Básica. Rous ✨ lo usa para comprobar que los mensajes que llegan son de Meta."
      >
        <Input
          type="password"
          autoComplete="off"
          required
          value={appSecret}
          onChange={(event) => setAppSecret(event.target.value)}
          disabled={busy || disabled}
        />
      </Field>
      <p className="meta-note">
        Las credenciales se guardan cifradas y no se vuelven a mostrar. El token de verificación
        del webhook lo genera Rous ✨ al conectar.
      </p>
      {error && <Notice>{error}</Notice>}
      <div className="channel-wizard-actions">
        <Button type="submit" disabled={busy || disabled}>
          {busy ? 'Validando con Meta…' : 'Validar y conectar'}
        </Button>
      </div>
    </form>
  );
}

export function MetaConnectionDetails({
  setup,
  onChanged,
  onWarning,
}: {
  setup?: ChannelSetupSummary;
  onChanged?(): void;
  onWarning?(message: string): void;
}) {
  const [editando, setEditando] = useState(false);
  const callback = `${window.location.origin}/api/webhooks/whatsapp`;

  if (editando) {
    return (
      <MetaCredentialsForm
        setup={setup}
        onSaved={() => {
          setEditando(false);
          onChanged?.();
        }}
        onWarning={onWarning}
      />
    );
  }

  return (
    <section className="meta-connection">
      <h3>Conexión oficial de Meta</h3>
      <dl>
        <div>
          <dt>ID del número</dt>
          <dd>{setup?.phoneNumberId || '—'}</dd>
        </div>
        <div>
          <dt>Cuenta WABA</dt>
          <dd>{setup?.wabaId || '—'}</dd>
        </div>
      </dl>
      <p>
        Para recibir mensajes, en Meta → WhatsApp → Configuración → Webhook pega esta URL y este
        token, y suscribe los mensajes de la cuenta.
      </p>
      <Copiar etiqueta="URL de callback" valor={callback} />
      {setup?.verifyToken ? (
        <Copiar etiqueta="Token de verificación" valor={setup.verifyToken} />
      ) : null}
      <div className="channel-wizard-actions">
        <Button variant="outline" size="sm" onClick={() => setEditando(true)}>
          Cambiar credenciales
        </Button>
      </div>
    </section>
  );
}
