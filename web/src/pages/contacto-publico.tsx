import { useEffect, useState, type ChangeEvent, type FormEvent, type MouseEvent } from 'react';
import { BrandMark } from '../components/brand';
import { navigate } from '../lib/navigation';
import { useReveal } from './landing';
import './landing.css';
import './contacto-publico.css';

// Puntos de contacto del servicio. Son los que se publican en la web:
// el formulario arma el mensaje y lo deja listo en WhatsApp o en el correo.
const WHATSAPP = '51999999999'; // número con código de país, sin «+» ni espacios
const CORREO = 'hola@rous.com';

const temas = [
  'Quiero empezar con Rous',
  'Quiero una demostración',
  'Consultar el plan anual',
  'Soporte o una duda',
  'Otro tema',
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

interface DatosFormulario {
  nombre: string;
  negocio: string;
  respuesta: string; // por dónde contestar: WhatsApp o correo
  tema: string;
  mensaje: string;
}

const vacio: DatosFormulario = { nombre: '', negocio: '', respuesta: '', tema: temas[0], mensaje: '' };

// El cuerpo del mensaje es el mismo para los dos canales: lo arma una sola vez
// y WhatsApp y el correo solo lo envuelven cada uno a su manera.
function armarMensaje(datos: DatosFormulario) {
  return [
    `Nombre: ${datos.nombre.trim()}`,
    datos.negocio.trim() ? `Negocio: ${datos.negocio.trim()}` : null,
    `Tema: ${datos.tema}`,
    datos.respuesta.trim() ? `Contestar a: ${datos.respuesta.trim()}` : null,
    '',
    datos.mensaje.trim(),
  ]
    .filter((linea) => linea !== null)
    .join('\n');
}

export function ContactoPublico() {
  const [menuOpen, setMenuOpen] = useState(false);
  const [datos, setDatos] = useState<DatosFormulario>(vacio);
  const [error, setError] = useState<string | null>(null);
  useReveal();
  useEffect(() => {
    const previousTitle = document.title;
    document.title = 'Contacto · Rous ✨';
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

  const actualizar =
    (campo: keyof DatosFormulario) =>
    (evento: ChangeEvent<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>) => {
    setDatos((actual) => ({ ...actual, [campo]: evento.target.value }));
  };

  // Al enviar se valida y se abre el canal elegido con el mensaje ya escrito:
  // WhatsApp con un texto prellenado y el correo con asunto y cuerpo listos.
  function enviar(evento: FormEvent<HTMLFormElement>) {
    evento.preventDefault();
    if (!datos.nombre.trim() || !datos.mensaje.trim()) {
      setError('Escribe tu nombre y tu mensaje para poder responderte.');
      return;
    }
    setError(null);
    const texto = armarMensaje(datos);
    const asunto = `Rous ✨ — ${datos.tema}${datos.nombre.trim() ? ` · ${datos.nombre.trim()}` : ''}`;
    window.open(
      `https://wa.me/${WHATSAPP}?text=${encodeURIComponent(texto)}`,
      '_blank',
      'noopener',
    );
    // El correo se deja también armado en un enlace visible, por si el canal
    // de WhatsApp no está disponible en el dispositivo de quien escribe.
    document
      .getElementById('cform-mailto')
      ?.setAttribute(
        'href',
        `mailto:${CORREO}?subject=${encodeURIComponent(asunto)}&body=${encodeURIComponent(texto)}`,
      );
  }

  return (
    <main className="rous-landing contacto-page" onClick={seguirEnlace}>
      <a className="landing-skip" href="#contacto-contenido">Saltar al contenido</a>
      <header className="landing-header">
        <a href="/" className="landing-logo" aria-label="Rous ✨, inicio"><BrandMark /><span>Rous <b>✨</b></span></a>
        <button className="landing-menu-toggle" type="button" aria-expanded={menuOpen} aria-controls="contacto-nav" aria-label={menuOpen ? 'Cerrar menú' : 'Abrir menú'} onClick={() => setMenuOpen((open) => !open)}>{menuOpen ? '×' : '☰'}</button>
        <nav id="contacto-nav" className={menuOpen ? 'landing-nav is-open' : 'landing-nav'} aria-label="Navegación principal">
          <a href="/" onClick={() => setMenuOpen(false)}>Inicio</a>
          <a href="/planes" onClick={() => setMenuOpen(false)}>Planes</a>
          <a className="landing-login" href="/app">Iniciar sesión</a>
          <a className="landing-nav-cta" href="/app">Conoce a Rous ↗</a>
        </nav>
      </header>

      <div id="contacto-contenido" tabIndex={-1}>
        <section className="section-wrap contacto-head" data-reveal>
          <div className="landing-eyebrow">HABLEMOS DE TU NEGOCIO</div>
          <h1>Escríbenos.<br /><em>Te contestamos.</em></h1>
          <p>Cuéntanos qué necesitas y coordinamos una demostración con tus propias conversaciones. El mensaje llega por WhatsApp o por correo, como prefieras.</p>
        </section>

        <section className="section-wrap contacto-layout">
          <form className="contacto-form" data-reveal onSubmit={enviar} noValidate>
            <div className="cform-row">
              <div className="cform-field">
                <label htmlFor="cform-nombre">Tu nombre</label>
                <input id="cform-nombre" value={datos.nombre} onChange={actualizar('nombre')} placeholder="Ej. Rosa Quispe" autoComplete="name" />
              </div>
              <div className="cform-field">
                <label htmlFor="cform-negocio">Tu negocio <span aria-hidden="true">· opcional</span></label>
                <input id="cform-negocio" value={datos.negocio} onChange={actualizar('negocio')} placeholder="Ej. Bodega Doña Rosa" autoComplete="organization" />
              </div>
            </div>
            <div className="cform-row">
              <div className="cform-field">
                <label htmlFor="cform-respuesta">¿Por dónde te contestamos?</label>
                <input id="cform-respuesta" value={datos.respuesta} onChange={actualizar('respuesta')} placeholder="Tu WhatsApp o tu correo" autoComplete="tel" />
              </div>
              <div className="cform-field">
                <label htmlFor="cform-tema">Tema</label>
                <select id="cform-tema" value={datos.tema} onChange={actualizar('tema')}>
                  {temas.map((tema) => <option key={tema} value={tema}>{tema}</option>)}
                </select>
              </div>
            </div>
            <div className="cform-field">
              <label htmlFor="cform-mensaje">Tu mensaje</label>
              <textarea id="cform-mensaje" value={datos.mensaje} onChange={actualizar('mensaje')} placeholder="Cuéntanos qué hace tu negocio y qué quieres que Rous te ayude a resolver." />
            </div>
            {error && <p className="cform-error" role="alert">{error}</p>}
            <div className="cform-actions">
              <button className="button-lime" type="submit">Enviar por WhatsApp ↗</button>
              <a id="cform-mailto" className="button-quiet" href={`mailto:${CORREO}`}>Enviar por correo ✉</a>
            </div>
            <p className="cform-hint">Al enviar se abre WhatsApp con tu mensaje ya escrito. Si prefieres el correo, el enlace de al lado lo deja armado con asunto y cuerpo.</p>
          </form>

          <aside className="contacto-direct" data-reveal>
            <div className="contacto-direct-card">
              <span>CONTACTO DIRECTO</span>
              <div className="contacto-direct-row">
                <strong>WhatsApp</strong>
                <small>Mensaje directo, sin formularios</small>
                <a href={`https://wa.me/${WHATSAPP}`} target="_blank" rel="noopener">Escríbenos por WhatsApp ↗</a>
              </div>
              <div className="contacto-direct-row">
                <strong>Correo</strong>
                <small>Respuesta en 1–2 días hábiles</small>
                <a href={`mailto:${CORREO}`}>{CORREO}</a>
              </div>
              <p>También puedes preguntarle a Rous dentro de la app: está para eso.</p>
            </div>
            <div className="contacto-direct-card">
              <span>PLANES</span>
              <div className="contacto-direct-row" style={{ border: 0, paddingTop: 0 }}>
                <strong>Un plan, todo incluido</strong>
                <small>Mensual o anual, con garantía de 30 días</small>
                <a href="/planes">Ver los planes →</a>
              </div>
            </div>
          </aside>
        </section>

        <section className="landing-cta" data-reveal>
          <div className="cta-spark spark-left" aria-hidden="true">✳</div>
          <div className="landing-eyebrow">AQUÍ EMPIEZA LO QUE SIGUE</div>
          <h2>Lo que estás construyendo<br /><em>merece llegar más lejos.</em></h2>
          <p>Un espacio para tu negocio, tus planes y todo lo que sueñas hacer.</p>
          <a href="/app" className="button-lime">Empieza una conversación <span>↗</span></a>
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