import { useState } from 'react';
import { DataSharing } from '../../../components/data-sharing';
import { Rise } from '../../../components/motion';
import { Button } from '../../../components/ui';
import { errorMessage } from '../../../lib/api';
import type { StepProps } from '..';
import { Bubble, Footer, Messages, useReveal, type RevealStep } from '../motion';

export function Privacy({ arrived, onNext, onBack, nextLabel, traces, usageShared }: StepProps) {
  const items = [
    ...(traces
      ? [
          <Bubble>¿Ayudas al equipo de Rous ✨ a mejorarme?</Bubble>,
          <Bubble>
            Puedo enviar nuestras conversaciones, incluido lo que leo y hago, al equipo de Rous ✨ en
            n8n para que vean dónde fallo. Antes quito los datos personales que reconozco. Se
            guardan 14 días y nunca se usan para entrenar IA.
          </Bubble>,
        ]
      : [<Bubble>Las trazas de conversación no están disponibles en esta versión de Rous ✨.</Bubble>]),
    ...(usageShared
      ? [
          <Bubble>
            {traces ? 'También comparto' : 'Comparto'} datos básicos de uso, como tus respuestas de
            «Sobre ti» y las pantallas que abres, pero nunca tus mensajes ni tus grabaciones de
            pantalla. Puedes desactivarlo en Ajustes.
          </Bubble>,
        ]
      : []),
  ];
  const sequence: RevealStep[] = [
    { typing: 450 },
    ...items.slice(1).map(() => ({ wait: 200 })),
    { wait: 200 },
  ];
  const { revealed, typing, done, skip } = useReveal(sequence, {
    enabled: arrived === 'forward',
  });
  const [saving, setSaving] = useState<boolean | null>(null);
  const [error, setError] = useState('');
  async function choose(value: boolean) {
    if (!traces || saving !== null) return;
    setSaving(value);
    setError('');
    try {
      await traces.onChange(value);
      onNext();
    } catch (cause) {
      setError(errorMessage(cause));
    } finally {
      setSaving(null);
    }
  }
  return (
    <section className="ob-step ob-privacy" onClick={done ? undefined : skip}>
      <Messages revealed={revealed} typing={typing} items={items} />
      <Rise show={done} className="ob-choices">
        <DataSharing
          className="ob-link ob-data-sharing"
          usage={Boolean(usageShared)}
          traces={traces?.enabled}
        />
        {traces ? (
          <>
            <Button
              variant="secondary"
              disabled={saving !== null}
              aria-busy={saving === false}
              onClick={() => void choose(false)}
            >
              Ahora no
            </Button>
            <Button
              disabled={saving !== null}
              aria-busy={saving === true}
              onClick={() => void choose(true)}
            >
              Compartir trazas
            </Button>
          </>
        ) : (
          <Button onClick={onNext}>{nextLabel ?? 'Continuar'}</Button>
        )}
        {error && (
          <p className="ob-choices-error" role="alert" data-analytics-private>
            {error}
          </p>
        )}
      </Rise>
      <Footer onBack={onBack} busy={saving !== null} />
    </section>
  );
}
