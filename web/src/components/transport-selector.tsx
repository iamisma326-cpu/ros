import { useEffect, useState } from 'react';
import { api, errorMessage } from '../lib/api';
import { Notice } from './ui';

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

export function TransportSelector({ disabled = false }: { disabled?: boolean }) {
  const [state, setState] = useState<TransportState | null>(null);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState<string | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    void api<TransportState>('/api/channel-settings/whatsapp/transport', {
      signal: controller.signal,
      cache: 'no-store',
    })
      .then((value) => {
        if (!controller.signal.aborted) setState(value);
      })
      .catch(() => {
      });
    return () => controller.abort();
  }, []);

  if (!state || state.transports.length < 2) return null;

  async function choose(id: string) {
    if (id === state?.active || saving) return;
    setSaving(id);
    setError('');
    try {
      setState(
        await api<TransportState>('/api/channel-settings/whatsapp/transport', {
          method: 'PUT',
          body: JSON.stringify({ transport: id }),
        }),
      );
    } catch (cause) {
      setError(errorMessage(cause));
    } finally {
      setSaving(null);
    }
  }

  const activo = state.transports.find((item) => item.id === state.active);
  return (
    <fieldset className="channel-modes" disabled={disabled || saving !== null}>
      <legend>Cómo se conecta WhatsApp</legend>
      {state.transports.map((item) => (
        <label key={item.id}>
          <input
            type="radio"
            name="whatsapp-transport"
            checked={item.id === state.active}
            disabled={!item.available}
            onChange={() => void choose(item.id)}
          />{' '}
          {item.label}
          {!item.available && item.reason ? <span className="hint"> — {item.reason}</span> : null}
        </label>
      ))}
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
