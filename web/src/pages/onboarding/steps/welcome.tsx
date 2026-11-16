import { useEffect, type CSSProperties } from 'react';
import { DataSharing } from '../../../components/data-sharing';
import { LockKeyhole, MousePointerClick, ShieldCheck, Sparkles } from '../../../components/icons';
import { NodGlyph } from '../../../components/motion';
import { Button } from '../../../components/ui';
import { desktopRuntimeAvailable } from '../../../lib/desktop';
import { legalLinks } from '../../../shared/onboarding';
import type { StepProps } from '..';

function differentiators(local: boolean) {
  return [
    {
      icon: MousePointerClick,
      title: 'Hace el trabajo',
      text: 'Rous ✨ usa tus apps y su propio navegador para completar tareas.',
    },
    {
      icon: Sparkles,
      title: 'Trabaja por su cuenta',
      text: 'Activa la preparación automática en Ajustes → Notificaciones para sacar partido de los cambios en tus apps, dentro de una asignación mensual.',
    },
    {
      icon: LockKeyhole,
      title: local ? 'Funciona en tu ordenador' : 'Funciona en privado',
      text: 'Rous ✨ trabaja en un espacio privado. Inicia sesión con tu proveedor de IA o usa tu propia clave.',
    },
    {
      icon: ShieldCheck,
      title: 'Tú tienes el control',
      text: 'Rous ✨ te pregunta antes de hacer algo potencialmente peligroso.',
    },
  ];
}

export function Welcome({
  onNext,
  usageShared,
  traces,
  actionLabel = 'Get started',
  local = desktopRuntimeAvailable() ||
    ['localhost', '127.0.0.1', '[::1]'].includes(location.hostname),
  note = true,
}: StepProps & { actionLabel?: string; local?: boolean; note?: boolean }) {
  useEffect(() => {
    const press = (event: KeyboardEvent) => {
      const surface =
        event.target === document.body || event.target === document.querySelector('.ob-main');
      if (event.key !== 'Enter' || !surface || event.repeat) return;
      onNext();
    };
    window.addEventListener('keydown', press);
    return () => window.removeEventListener('keydown', press);
  }, [onNext]);

  return (
    <section className="ob-step ob-welcome">
      <div className="ob-welcome-content">
        <h1 className="ob-welcome-wordmark" aria-label="Rous ✨">
          <NodGlyph size={48} mode="bounce" className="ob-welcome-mark" />
          <span aria-hidden="true">Rous ✨</span>
        </h1>
        <p className="ob-welcome-copy">Un asistente que te quita trabajo de encima.</p>
        <ul className="ob-welcome-points">
          {differentiators(local).map(({ icon: Icon, title, text }, index) => (
            <li
              key={title}
              className="ob-welcome-point"
              style={{ '--point-delay': `${200 + index * 90}ms` } as CSSProperties}
            >
              <span className="ob-welcome-point-icon" aria-hidden="true">
                <Icon size={18} />
              </span>
              <span>
                <strong>{title}</strong>
                <span>{text}</span>
              </span>
            </li>
          ))}
        </ul>
        {usageShared && (
          <p className="ob-welcome-usage">
            Deja los datos de uso activados para que el equipo de Rous ✨ vea dónde me atasco.
            <br />
            <DataSharing className="ob-link" usage traces={traces?.enabled} />
          </p>
        )}
        <Button onClick={onNext}>{actionLabel}</Button>
      </div>
      {note && <WelcomeNote />}
    </section>
  );
}

export function WelcomeNote() {
  return (
    <p className="ob-welcome-note">
      Esta es una versión de vista previa de Rous ✨, creada por n8n
      <br />
      <a className="ob-link" href={legalLinks.terms} target="_blank" rel="noreferrer">
        Términos de uso
      </a>
      {' · '}
      <a className="ob-link" href={legalLinks.privacy} target="_blank" rel="noreferrer">
        Política de privacidad
      </a>
    </p>
  );
}
