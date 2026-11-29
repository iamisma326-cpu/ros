import { useEffect, useState } from 'react';
import { api, errorMessage } from '../lib/api';
import type { ChannelSetupSummary } from '../shared/contracts';
import { MetaCredentialsForm } from './meta-setup';
import { Notice, Button } from './ui';

interface TransportOption {
  id: string;
  label: string;
  available: boolean;
  reason?: string;
}

interface TransportState {
  active: string;
  transports: TransportOption[];
}

export function TransportSelector({
  disabled = false,
  meta,
  onChanged,
  onWarning,
}: {
  disabled?: boolean;
  meta?: ChannelSetupSummary;
  onChanged?(): void;
  onWarning?(message: string): void;
}) {
  const [state, setState] = useState<TransportState | null>(null);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState<string | null>(null);
  const [conectandoMeta, setConectandoMeta] = useState(false);
  // La elección visual del dueño: mientras llena las credenciales de Meta, el
  // radio muestra «API de WhatsApp (Meta)» marcada, aunque el transporte
  // activo en el servidor siga siendo el QR hasta que se guarden.
  const [metaElegida, setMetaElegida] = useState(false);

  async function cargar(signal?: AbortSignal) {
    try {
      const value = await api<TransportState>('/api/channel-settings/whatsapp/transport', {
        signal,
        cache: 'no-store',
      });
      if (!signal?.aborted) setState(value);
    } catch {
      // el selector es opcional: si falla, WhatsApp sigue funcionando como estaba
    }
  }

  useEffect(() => {
    const controller = new AbortController();
    void cargar(controller.signal);
    return () => controller.abort();
  }, []);

  if (!state || state.transports.length < 2) return null;

  async function choose(id: string) {
    if (id === state?.active && !metaElegida) return;
    if (saving) return;
    const opcion = state?.transports.find((item) => item.id === id);
    if (id === 'meta' && !opcion?.available) {
      setError('');
      setConectandoMeta(true);
      setMetaElegida(true);
      return;
    }
    if (id !== 'meta') {
      // volvió a marcar el QR: se cierra el formulario de credenciales
      setMetaElegida(false);
      setConectandoMeta(false);
    }
    setSaving(id);
    setError('');
    try {
      setState(
        await api<TransportState>('/api/channel-settings/whatsapp/transport', {
          method: 'PUT',
          body: JSON.stringify({ transport: id }),
        }),
      );
      onChanged?.();
    } catch (cause) {
      setError(errorMessage(cause));
    } finally {
      setSaving(null);
    }
  }

  const activo = state.transports.find((item) => item.id === state.active);
  const opcionMeta = state.transports.find((item) => item.id === 'meta');
  // Para una pyme esto es ruido: un botón de radio apagado con un motivo
  // técnico. Cuando lo único que hay es el QR, se dice en una línea y la API
  // de Meta queda a un clic, en su sitio.
  const soloQR = !conectandoMeta && state.active === 'whatsmeow' && opcionMeta && !opcionMeta.available;
  if (soloQR) {
    return (
      <div className="channel-transport-simple">
        <p className="hint">Rous ✨ entra por tu teléfono: un código QR y ya está.</p>
        <Button
          variant="ghost"
          size="sm"
          disabled={disabled}
          onClick={() => {
            setConectandoMeta(true);
            setMetaElegida(true);
          }}
        >
          Prefiero la API oficial de Meta
        </Button>
        {error && <Notice>{error}</Notice>}
      </div>
    );
  }
  return (
    <fieldset className="channel-modes" disabled={disabled || saving !== null}>
      <legend>Cómo se conecta WhatsApp</legend>
      {state.transports.map((item) => (
        <label key={item.id}>
          <input
            type="radio"
            name="whatsapp-transport"
            checked={item.id === (metaElegida ? 'meta' : state.active)}
            disabled={!item.available && item.id !== 'meta'}
            onChange={() => void choose(item.id)}
          />{' '}
          {item.label}
          {!item.available && item.reason ? <span className="hint"> — {item.reason}</span> : null}
        </label>
      ))}
      {conectandoMeta ? (
        <MetaCredentialsForm
          setup={meta}
          disabled={disabled || saving !== null}
          onSaved={() => {
            setConectandoMeta(false);
            setMetaElegida(false);
            void cargar();
            onChanged?.();
          }}
          onWarning={onWarning}
        />
      ) : null}
      {error && <Notice>{error}</Notice>}
      {activo ? (
        <p className="hint">
          Ahora mismo Rous ✨ usa <strong>{activo.label}</strong>. El cambio se aplica al instante y se
          recuerda al reiniciar.
        </p>
      ) : null}
    </fieldset>
  );
}
