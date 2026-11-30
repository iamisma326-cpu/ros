import { useEffect, useState, type MouseEvent } from 'react';
import { BrandMark } from '../components/brand';
import { navigate } from '../lib/navigation';
import { useReveal } from './landing';
import './landing.css';
import './planes.css';

// Los precios salen del perfil de proyecto (sección 12, modelo económico).
// Un solo plan comercial, en modalidad mensual o anual, sin IGV.
const PLAN_MENSUAL = 'S/ 159';
const PLAN_ANUAL = 'S/ 1 590';
const CUOTA_ANUAL = 'S/ 132,50';

const incluye = [
  'WhatsApp y Telegram conectados',
  'Agenda, apps y documentos',
  'Ventas: embudo, seguimiento y campañas',
  'Reportes y memoria del negocio',
  'Soporte y acompañamiento de implementación',
];

// La portada y estas páginas comparten el enlace interno con router para no
// recargar la app: mismo criterio que el de la portada (seguirEnlace).
function seguirEnlace(event: MouseEvent<HTMLElement>) {
  const enlace =
    event.target instanceof Element ? event.target.closest<HTMLAnchorElement>('a[href]') : null;
  if (!enlace || event.defaultPrevented) return;
  if (event.button || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
  if (enlace.target && enlace.target !== '_self') return;
  if (enlace.hasAttribute('download')) return;
  const url = new URL(enlace.href);
  if (url.origin !== window.location.origin) return;
  if (url.hash && url.pathname === window.location.pathname) return;
  event.preventDefault();
  navigate(url.pathname + url.search);
}

export function Planes() {
  const [menuOpen, setMenuOpen] = useState(false);
  useReveal();
  useEffect(() => {
    const previousTitle = document.title;
    document.title = 'Planes · Rous ✨';
    return () => {
      document.title = previousTitle;
    };
  }, []);
  useEffect(() => {
    if (!menuOpen) return;
    const close = (event: KeyboardEvent) => event.key === 'Escape' && setMenuOpen(false);
    window.addEventListener('keydown', close);
    return () => window.removeEventListener('keydown', close);
  }, [menuOpen]);

  return (
    <main className="rous-landing planes-page" onClick={seguirEnlace}>
      <a className="landing-skip" href="#planes-contenido">Saltar al contenido</a>
      <header className="landing-header">
        <a href="/" className="landing-logo" aria-label="Rous ✨, inicio"><BrandMark /><span>Rous <b>✨</b></span></a>
        <button className="landing-menu-toggle" type="button" aria-expanded={menuOpen} aria-controls="planes-nav" aria-label={menuOpen ? 'Cerrar menú' : 'Abrir menú'} onClick={() => setMenuOpen((open) => !open)}>{menuOpen ? '×' : '☰'}</button>
        <nav id="planes-nav" className={menuOpen ? 'landing-nav is-open' : 'landing-nav'} aria-label="Navegación principal">
          <a href="/" onClick={() => setMenuOpen(false)}>Inicio</a>
          <a href="/contacto" onClick={() => setMenuOpen(false)}>Contacto</a>
          <a className="landing-login" href="/app">Iniciar sesión</a>
          <a className="landing-nav-cta" href="/contacto">Hablar con nosotros</a>
        </nav>
      </header>

      <div id="planes-contenido" tabIndex={-1}>
        <section className="section-wrap planes-head" data-reveal>
          <div className="landing-eyebrow">UN PLAN, TODO INCLUIDO</div>
          <h1>Precio claro,<br /><em>producto completo.</em></h1>
          <p>Una suscripción mensual por todo lo que Rous hace por tu negocio. Sin cobros por consumo: la inteligencia se paga con la clave de IA de tu propio proveedor.</p>
        </section>

        <section className="section-wrap planes-grid">
          <article className="plan-card is-featured" data-reveal>
            <div className="plan-top">
              <span className="plan-name">ROUS CLOUD · MENSUAL</span>
              <span className="plan-badge">RECOMENDADO PARA EMPEZAR</span>
            </div>
            <div>
              <div className="plan-price"><strong>{PLAN_MENSUAL}</strong><small>/ mes</small></div>
              <p className="plan-equiv">Precio sin IGV · hasta 10 usuarios</p>
            </div>
            <ul className="plan-include">
              {incluye.map((item) => <li key={item}>{item}</li>)}
            </ul>
            <p className="plan-users">SUSCRIPCIÓN MENSUAL · CANCELAS CUANDO QUIERAS</p>
            <div className="plan-actions">
              <a className="button-lime" href="/contacto">Empezar con Rous ↗</a>
            </div>
          </article>

          <article className="plan-card" data-reveal>
            <div className="plan-top">
              <span className="plan-name">ROUS CLOUD · ANUAL</span>
              <span className="plan-badge">PAGAS 10, USAS 12</span>
            </div>
            <div>
              <div className="plan-price"><strong>{PLAN_ANUAL}</strong><small>/ año</small></div>
              <p className="plan-equiv">Equivale a <b>{CUOTA_ANUAL} al mes</b></p>
            </div>
            <ul className="plan-include">
              {incluye.map((item) => <li key={item}>{item}</li>)}
            </ul>
            <p className="plan-users">UNA SOLA COBRANZA AL AÑO · MISMA GARANTÍA DE 30 DÍAS</p>
            <div className="plan-actions">
              <a className="button-quiet" href="/contacto">Consultar el plan anual →</a>
            </div>
            <p className="plan-note">El plan anual se ofrece después de la primera factura mensual, cuando ya probaste el servicio con tu negocio.</p>
          </article>
        </section>

        <section className="section-wrap planes-notes">
          <div className="planes-note-card" data-reveal>
            <span>SIN COSTO POR CONSUMO</span>
            <p>La suscripción no se cobra por mensaje. <b>La inferencia la pagas tú</b>, en la cuenta del proveedor de IA que elijas, con tu propia clave.</p>
          </div>
          <div className="planes-note-card" data-reveal>
            <span>CAMPAÑAS APARTE</span>
            <p>Las campañas de WhatsApp se facturan aparte, <b>al costo de Meta más 35 %</b>, porque dependen del país y del volumen de conversaciones.</p>
          </div>
          <div className="planes-note-card" data-reveal>
            <span>GARANTÍA DE 30 DÍAS</span>
            <p>Si en el primer mes el servicio no es lo que esperabas, <b>te devolvemos el pago</b>. Así de simple, en cualquiera de las dos modalidades.</p>
          </div>
        </section>

        <section className="section-wrap planes-fineprint" data-reveal>
          Precios en soles peruanos, sin IGV. El plan se cobra por suscripción, no por consumo.
        </section>

        <section className="landing-cta" data-reveal>
          <div className="cta-spark spark-left" aria-hidden="true">✳</div>
          <div className="landing-eyebrow">¿LISTO PARA EMPEZAR?</div>
          <h2>Probemos Rous<br /><em>con tu negocio.</em></h2>
          <p>Escríbenos y coordinamos una demostración con tus propias conversaciones.</p>
          <a href="/contacto" className="button-lime">Escríbenos por WhatsApp o correo <span>↗</span></a>
          <div className="cta-spark spark-right" aria-hidden="true">✦</div>
        </section>
      </div>

      <footer className="landing-footer">
        <a href="/" className="landing-logo"><BrandMark /><span>Rous <b>✨</b></span></a>
        <span className="footer-note">Un agente de tu lado, para lo que importa.</span>
        <div className="footer-links">
          <a href="/">Inicio</a>
          <a href="/planes">Planes</a>
          <a href="/contacto">Contacto</a>
          <a href="/privacy">Privacidad</a>
          <a href="/app">Abrir Rous ↗</a>
        </div>
        <span className="footer-copy">© {new Date().getFullYear()} Rous ✨</span>
      </footer>
    </main>
  );
}
