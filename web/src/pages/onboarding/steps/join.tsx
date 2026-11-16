import { useRef, useState } from 'react';
import { regexes } from 'zod';
import {
  communityLinks,
  updatesEmailConsent,
  type OnboardingProfile,
} from '../../../shared/onboarding';
import { onboardingPersonProperties } from '../../../shared/onboarding-analytics';
import { ArrowUpRight } from '../../../components/icons';
import { ServiceLogo } from '../../../components/service-logo';
import { Input } from '../../../components/ui';
import { api, errorMessage } from '../../../lib/api';
import { analyticsForCurrentSession, captureAnalytics } from '../../../lib/analytics';
import type { StepProps } from '..';
import { Bubble, Footer, Messages } from '../motion';
import { readStored } from '../storage';

export function Join({ onNext, onBack, nextLabel, updatesEmail, usageShared }: StepProps) {
  const [email, setEmail] = useState('');
  const [consent, setConsent] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<{
    field: 'email' | 'consent' | 'server';
    message: string;
  } | null>(null);
  const submitting = useRef(false);
  const canSubscribe = Boolean(updatesEmail && usageShared);

  async function advance(retry = false) {
    if (submitting.current) return;
    const address = email.trim();
    if (!canSubscribe || !address || (error?.field === 'server' && !retry)) return onNext();
    if (address.length > 254 || !regexes.email.test(address)) {
      setError({ field: 'email', message: 'Escribe un correo válido.' });
      return;
    }
    if (!consent) {
      setError({ field: 'consent', message: 'Marca la casilla para recibir novedades.' });
      return;
    }
    submitting.current = true;
    setSaving(true);
    setError(null);
    const capture = analyticsForCurrentSession();
    try {
      const about = readStored<{ current?: string; profile?: OnboardingProfile }>('about');
      const currentProfile =
        about?.current === 'done' &&
        Array.isArray(about.profile?.roles) &&
        Array.isArray(about.profile?.jobs)
          ? onboardingPersonProperties(about.profile)
          : undefined;
      const sharedProfile =
        readStored<ReturnType<typeof onboardingPersonProperties>>('about-shared');
      const profile =
        currentProfile &&
        sharedProfile &&
        JSON.stringify(currentProfile) === JSON.stringify(sharedProfile)
          ? currentProfile
          : undefined;
      await api('/api/onboarding/updates-email', {
        method: 'POST',
        body: JSON.stringify({ email: address, consent: true, ...(profile ? { profile } : {}) }),
      });
      capture('onboarding_updates_email_submitted');
      onNext();
    } catch (cause) {
      setError({ field: 'server', message: errorMessage(cause) });
    } finally {
      submitting.current = false;
      setSaving(false);
    }
  }

  return (
    <section className="ob-step ob-join">
      <Messages
        className="ob-join-intro"
        items={[
          <Bubble>
            {canSubscribe ? (
              <>
                <strong>Mantente al día.</strong> Déjanos tu correo para recibir novedades sobre Rous ✨
                y otros productos de n8n.
              </>
            ) : (
              <>Únete a la comunidad de Rous ✨ en Discord o en el foro.</>
            )}
          </Bubble>,
        ]}
      />
      {canSubscribe && (
        <div className="ob-join-card" data-analytics-private>
          <form
            className="ob-join-form"
            noValidate
            onSubmit={(event) => {
              event.preventDefault();
              void advance();
            }}
            onKeyDown={(event) => {
              if (event.key !== 'Enter' || !(event.target instanceof HTMLInputElement)) return;
              event.preventDefault();
              void advance();
            }}
          >
            <label className="sr-only" htmlFor="ob-join-email">
              Correo electrónico
            </label>
            <Input
              id="ob-join-email"
              type="email"
              autoComplete="email"
              placeholder="you@example.com"
              value={email}
              disabled={saving}
              aria-invalid={error?.field === 'email'}
              aria-describedby={error?.field === 'email' ? 'ob-join-error' : undefined}
              onChange={(event) => {
                setEmail(event.target.value);
                setError(null);
              }}
            />
            <label className="ob-join-consent">
              <input
                type="checkbox"
                checked={consent}
                disabled={saving}
                aria-invalid={error?.field === 'consent'}
                aria-describedby={error?.field === 'consent' ? 'ob-join-error' : undefined}
                onChange={(event) => {
                  setConsent(event.target.checked);
                  setError(null);
                }}
              />
              <span>
                {updatesEmailConsent.text}{' '}
                <a href={updatesEmailConsent.privacyUrl} target="_blank" rel="noreferrer">
                  Política de privacidad
                </a>
              </span>
            </label>
            {error && (
              <p id="ob-join-error" className="ob-join-feedback ob-join-error" role="alert">
                {error.message}
                {error.field === 'server' && (
                  <button
                    type="button"
                    className="ob-join-retry"
                    onClick={() => void advance(true)}
                  >
                    Reintentar
                  </button>
                )}
              </p>
            )}
          </form>
        </div>
      )}
      {canSubscribe && (
        <p className="ob-join-consent-note">
          Puedes darte de baja con el enlace de cada correo. Desvincula tu correo de los datos de
          uso en privacy@n8n.io.
        </p>
      )}
      <div className="ob-join-community" data-analytics-public>
        <div className="ob-join-links">
          <a
            href={communityLinks.discord}
            target="_blank"
            rel="noreferrer"
            onClick={() => captureAnalytics('onboarding_community_opened', { channel: 'discord' })}
          >
            <ServiceLogo slug="discord" logoUrl="/logos/discord.svg" size={18} />
            <span>Habla con el equipo de Rous ✨ y la comunidad en Discord</span>
            <ArrowUpRight size={16} aria-hidden="true" />
          </a>
          <a
            href={communityLinks.forum}
            target="_blank"
            rel="noreferrer"
            onClick={() => captureAnalytics('onboarding_community_opened', { channel: 'forum' })}
          >
            <ServiceLogo slug="n8n" logoUrl="/logos/n8n.svg" size={18} />
            <span>Comparte ideas y ayuda a mejorar Rous ✨ en el foro</span>
            <ArrowUpRight size={16} aria-hidden="true" />
          </a>
        </div>
      </div>
      <Footer
        onBack={onBack}
        onNext={() => void advance()}
        nextLabel={error?.field === 'server' ? 'Continuar al chat' : (nextLabel ?? 'Continuar')}
        busy={saving}
      />
    </section>
  );
}
