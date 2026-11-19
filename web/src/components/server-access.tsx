import { useState, type FormEvent } from 'react';
import { apiResponse } from '../lib/api';
import { navigate } from '../lib/navigation';
import { RousGlyph } from './motion';
import { ArrowLeft } from './icons';
import { Button, Field, Input, Notice } from './ui';

export function ServerAccess({ onConnected }: { onConnected(): Promise<boolean> }) {
  const [key, setKey] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  async function connect(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy || !key.trim()) return;
    setBusy(true);
    setError('');
    try {
      const response = await apiResponse('/api/access', {
        method: 'POST',
        redirect: 'error',
        body: JSON.stringify({ key: key.trim() }),
      });
      if (!response.ok) {
        setError(
          response.status === 401
            ? 'El token no es correcto. Revísalo e inténtalo otra vez.'
            : 'No se pudo conectar. Inténtalo otra vez.',
        );
        return;
      }
      if (!(await onConnected())) throw new Error('No se pudo abrir la sesión.');
      setKey('');
    } catch {
      setError('No se pudo conectar. Inténtalo otra vez.');
    } finally {
      setBusy(false);
    }
  }
  return (
    <main className="server-access-page">
      <a
        className="server-access-back"
        href="/"
        onClick={(event) => {
          // deja pasar ctrl+clic, cmd+clic y el boton central: abrir la portada
          // en otra pestaña es una salida legitima
          if (event.button || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey)
            return;
          event.preventDefault();
          navigate('/');
        }}
      >
        <ArrowLeft size={16} aria-hidden="true" />
        Volver a la portada
      </a>
      <form
        className="server-access"
        aria-labelledby="server-access-title"
        onSubmit={(event) => void connect(event)}
      >
        <header className="server-access-header">
          <RousGlyph size={72} mode="still" />
          <h1 id="server-access-title">Conecta con Rous ✨</h1>
          <p>Escribe tu token de acceso para abrir tu asistente.</p>
        </header>
        <Field label="Token de acceso">
          <Input
            type="password"
            autoComplete="current-password"
            name="token"
            value={key}
            onChange={(event) => setKey(event.target.value)}
            required
            disabled={busy}
          />
        </Field>
        {error && <Notice>{error}</Notice>}
        <Button type="submit" disabled={busy || !key.trim()}>
          {busy ? 'Conectando…' : 'Conectar'}
        </Button>
        <p className="server-access-note">
          Tus chats, archivos y apps conectadas se quedan en privado.
        </p>
      </form>
    </main>
  );
}
