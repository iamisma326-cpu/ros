import { useEffect, useState } from 'react';
import { api, errorMessage } from '../lib/api';
import { Notice } from './ui';

/**
 * Selector de transporte de WhatsApp (R3.1).
 *
 * Rous ✨ puede hablar con WhatsApp de dos maneras: con un teléfono vinculado por
 * QR (whatsmeow) o con la Cloud API de Meta. El servidor decide cuál está
 * arrancado; aquí solo se elige cuál se usa y se dice claramente por qué el
 * otro no se puede usar todavía.
 */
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
        // sin backend de transporte no se muestra nada: no es un error del
        // dueño y un cartel rojo aquí solo asusta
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
