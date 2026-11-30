import { useEffect, useState, type MouseEvent } from 'react';
import { BrandMark } from '../components/brand';
import { navigate } from '../lib/navigation';
import './landing.css';

const capabilities = [
  {
    number: '01',
    title: 'Tu negocio, en movimiento',
    text: 'Responde a clientes, ordena pendientes y da seguimiento sin perder el hilo de cada conversación.',
    icon: '↗',
    tone: 'lime',
  },
  {
    number: '02',
    title: 'Tu vida, con más espacio',
    text: 'Organiza tu agenda, guarda lo importante y convierte tus ideas en próximos pasos.',
    icon: '⌁',
    tone: 'pink',
  },
  {
    number: '03',
    title: 'Una conversación que conecta',
    text: 'Habla con Rous por WhatsApp o desde la web. Tus conversaciones y contexto siguen contigo.',
    icon: '✳',
    tone: 'blue',
  },
];

const faqs = [
  {
    question: '¿Rous es para negocios o para uso personal?',
    answer:
      'Para ambos. Puede acompañarte en tareas del negocio —como responder y dar seguimiento— o ayudarte a organizar tu día, agenda e ideas personales.',
  },
  {
    question: '¿Dónde puedo hablar con Rous?',
    answer:
      'Puedes conversar desde esta web y, si tienes el canal conectado, también por WhatsApp.',
  },
  {
    question: '¿Tengo que explicar todo de nuevo cada vez?',
    answer:
      'Rous trabaja con el contexto y la memoria que tienes disponibles en tu espacio, para dar continuidad a tus conversaciones.',
  },
  {
    question: '¿Qué puedo hacer después de empezar?',
    answer:
      'Puedes conversar, organizar tareas, conectar aplicaciones y ajustar tu espacio desde la propia app.',
  },
];

function Arrow({ diagonal = false }: { diagonal?: boolean }) {
  return <span aria-hidden="true">{diagonal ? '↗' : '→'}</span>;
}

// La demo va dibujada con HTML y CSS, no con capturas: una imagen de la app
// arrastra lo que había en pantalla al capturarla (avisos de reconexión,
// estados vacíos) y eso en la portada se lee como que el producto falla.
function ChatPreview() {
  return (
    <figure className="landing-preview" aria-label="Cómo se ve una conversación con Rous">
      <div className="preview-topbar">
        <span className="preview-brand"><BrandMark /><span>Rous <b>✨</b></span></span>
        <span className="preview-window-controls" aria-hidden="true"><i /><i /><i /></span>
      </div>
      <div className="preview-body">
        <div className="preview-rail" aria-hidden="true">
          <span className="preview-rail-active">✳</span>
          <span>☰</span>
          <span>✓</span>
          <span>↗</span>
          <span className="preview-rail-bottom">☺</span>
        </div>
        <div className="preview-thread">
          <div className="preview-thread-head"><span>Hoy</span><span className="preview-online"><i /> en línea</span></div>
          <p className="preview-day">HOY</p>
          <p className="preview-message">Mañana tengo la reunión con el cliente y no he preparado nada.</p>
          <div className="preview-reply">
            <span className="preview-reply-brand"><BrandMark /><span>Rous <b>✨</b></span></span>
            <p>Te ordeno el arranque: los tres puntos que hay que cerrar y, después, el correo con la propuesta.</p>
            <div className="preview-draft">Asunto: Propuesta — alcance y próximos pasos.</div>
          </div>
          <div className="preview-task">
            <span className="preview-check">✓</span>
            <span><strong>Preparar la reunión</strong><small>mañana · 9:00</small></span>
            <span className="preview-task-arrow">↗</span>
          </div>
          <div className="preview-composer"><span>Escríbele a Rous…</span><span className="preview-send">↑</span></div>
        </div>
        <div className="preview-margin" aria-hidden="true">
          <p className="preview-margin-label">HOY</p>
          <div className="preview-note"><small>AGENDA</small><strong>Reunión cliente</strong><span>9:00 · pendiente</span></div>
          <p className="preview-memory"><span className="preview-memory-dot" />Memoria: prefiere respuestas cortas y un paso a la vez.</p>
        </div>
      </div>
    </figure>
  );
}

export function useReveal() {
  useEffect(() => {
    const elements = Array.from(document.querySelectorAll<HTMLElement>('[data-reveal]'));
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
      elements.forEach((element) => element.classList.add('is-visible'));
      return;
    }
    const observer = new IntersectionObserver(
      (entries) => {
        entries.forEach((entry) => {
          if (entry.isIntersecting) {
            entry.target.classList.add('is-visible');
            observer.unobserve(entry.target);
          }
        });
      },
      { threshold: 0.12, rootMargin: '0px 0px -36px 0px' },
    );
    elements.forEach((element) => observer.observe(element));
    return () => observer.disconnect();
  }, []);
}

export function Landing() {
  const [menuOpen, setMenuOpen] = useState(false);
  useReveal();
  useEffect(() => {
    if (!menuOpen) return;
    const close = (event: KeyboardEvent) => event.key === 'Escape' && setMenuOpen(false);
    window.addEventListener('keydown', close);
    return () => window.removeEventListener('keydown', close);
  }, [menuOpen]);
  // los enlaces a la app se siguen con el router: abrirlos como enlace normal
  // recarga la pagina entera y deja un fotograma en blanco antes de la pantalla
  // del token, que es justo lo que hace que aparezca "de la nada"
  function seguirEnlace(event: MouseEvent<HTMLElement>) {
    const enlace =
      event.target instanceof Element ? event.target.closest<HTMLAnchorElement>('a[href]') : null;
    if (!enlace || event.defaultPrevented) return;
    // ctrl/cmd/clic central y target=_blank siguen siendo cosa del navegador
    if (event.button || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    if (enlace.target && enlace.target !== '_self') return;
    if (enlace.hasAttribute('download')) return;
    const url = new URL(enlace.href);
    if (url.origin !== window.location.origin) return;
    // las anclas (#dos-formas) las mueve el navegador: son scroll, no ruta
    if (url.hash && url.pathname === window.location.pathname) return;
    event.preventDefault();
    setMenuOpen(false);
    navigate(url.pathname + url.search);
  }

  return (
    <main className="rous-landing" onClick={seguirEnlace}>
      <a className="landing-skip" href="#contenido">Saltar al contenido</a>
      <header className="landing-header">
        <a href="/" className="landing-logo" aria-label="Rous ✨, inicio"><BrandMark /><span>Rous <b>✨</b></span></a>
        <button className="landing-menu-toggle" type="button" aria-expanded={menuOpen} aria-controls="landing-nav" aria-label={menuOpen ? 'Cerrar menú' : 'Abrir menú'} onClick={() => setMenuOpen((open) => !open)}>{menuOpen ? '×' : '☰'}</button>
        <nav id="landing-nav" className={menuOpen ? 'landing-nav is-open' : 'landing-nav'} aria-label="Navegación principal">
          <a href="#dos-formas" onClick={() => setMenuOpen(false)}>Para quién</a>
          <a href="#como-ayuda" onClick={() => setMenuOpen(false)}>Qué hace</a>
          <a href="#preguntas" onClick={() => setMenuOpen(false)}>Preguntas</a>
          <a href="/planes" onClick={() => setMenuOpen(false)}>Planes</a>
          <a href="/contacto" onClick={() => setMenuOpen(false)}>Contacto</a>
          <a className="landing-login" href="/app">Iniciar sesión</a>
          <a className="landing-nav-cta" href="/app">Conoce a Rous <Arrow /></a>
        </nav>
      </header>

      <div id="contenido" tabIndex={-1}>
        <section className="landing-hero">
          <svg className="landing-hero-art" viewBox="0 0 1440 700" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
            <defs>
              <linearGradient id="rous-prism" x1="0" y1="0" x2="1" y2=".45">
                <stop offset="0" stopColor="#11122e" />
                <stop offset=".18" stopColor="#362145" />
                <stop offset=".34" stopColor="#19476c" />
                <stop offset=".5" stopColor="#276f59" />
                <stop offset=".66" stopColor="#9a5a37" />
                <stop offset=".82" stopColor="#324583" />
                <stop offset="1" stopColor="#12132d" />
              </linearGradient>
              <linearGradient id="rous-prism-light" x1="0" y1="0" x2=".95" y2=".9">
                <stop offset="0" stopColor="#10132e" />
                <stop offset=".27" stopColor="#315f8c" />
                <stop offset=".48" stopColor="#5a956d" />
                <stop offset=".67" stopColor="#ae6a50" />
                <stop offset=".86" stopColor="#244c99" />
                <stop offset="1" stopColor="#151432" />
              </linearGradient>
              <filter id="rous-soft-glow" x="-20%" y="-80%" width="140%" height="260%"><feGaussianBlur stdDeviation="18" /></filter>
            </defs>
            <g className="prism-ribbons">
              <path className="prism-glow" d="M180 -120 C290 90 300 240 520 315 S790 485 1020 430 S1300 355 1510 235" />
              <path className="prism-wide" d="M180 -120 C290 90 300 240 520 315 S790 485 1020 430 S1300 355 1510 235" />
              <path className="prism-edge" d="M215 -100 C315 95 330 205 548 285 S820 450 1034 394 S1302 324 1495 225" />
              <path className="prism-ribbon-two" d="M430 -120 C500 30 545 182 700 250 S930 390 1110 352 S1340 285 1520 210" />
            </g>
          </svg>
          <div className="landing-hero-copy" data-reveal>
            <div className="landing-eyebrow"><span className="eyebrow-line" /> PARA TU NEGOCIO Y TU DÍA A DÍA</div>
            <h1>Un agente para llevar<br />tus ideas <em>más lejos.</em></h1>
            <p className="landing-lead">Rous te acompaña a emprender, organizarte y hacer espacio para lo que importa. Una conversación para seguir avanzando.</p>
            <div className="landing-actions"><a href="/app" className="button-lime">Empieza con Rous <Arrow diagonal /></a><a href="#dos-formas" className="button-quiet">Descubre cómo funciona <Arrow /></a></div>
            <div className="landing-trustline"><span className="trust-chip">NEGOCIO</span><span className="trust-separator">✳</span><span className="trust-chip">PERSONAL</span><span className="trust-separator">✳</span><span className="trust-chip">WHATSAPP + WEB</span></div>
          </div>
          <div className="landing-hero-visual" data-reveal><ChatPreview /></div>
          <div className="hero-bottom-note"><span>01 — UN AGENTE CON CONTEXTO</span><span>NEGOCIO <i>·</i> VIDA <i>·</i> TODO LO DEMÁS</span></div>
        </section>

        <section className="landing-intro" aria-label="Presentación" data-reveal>
          <div className="intro-mark"><BrandMark /></div>
          <p>No necesitas otra pestaña abierta en tu cabeza. <em>Necesitas a alguien que te ayude a llevar las cosas hacia adelante.</em></p>
          <span className="intro-spark">✳</span>
        </section>

        <section className="landing-audience section-wrap" id="dos-formas">
          <div className="section-heading" data-reveal><div><div className="landing-eyebrow"><span className="eyebrow-line" /> UNA ASISTENTE, MUCHAS FORMAS</div><h2>Lo tuyo no cabe<br />en una sola categoría.</h2></div><p>Rous se adapta a lo que necesitas hoy, sea una decisión de negocio o poner un poco de orden en el día.</p></div>
          <div className="audience-grid">
            <article className="audience-card audience-business" data-reveal>
              <div className="audience-top"><span className="audience-index">01 / PARA QUIENES EMPRENDEN</span><span className="audience-symbol">↗</span></div>
              <div className="audience-illustration business-illustration" aria-hidden="true"><span className="orbit-ring ring-one"/><span className="orbit-ring ring-two"/><span className="orbit-node node-main">R</span><span className="orbit-node node-a">✳</span><span className="orbit-node node-b">↗</span><span className="orbit-node node-c">✓</span><span className="orbit-line line-one"/><span className="orbit-line line-two"/><span className="orbit-line line-three"/><span className="business-sticker">en marcha <b>↗</b></span></div>
              <div className="audience-content"><span className="audience-kicker">AGENTE EMPRENDEDOR</span><h3>Haz crecer tu negocio.<br /><em>No tu lista de pendientes.</em></h3><p>Atiende conversaciones, prepara respuestas y mantén los seguimientos a la vista para que puedas enfocarte en lo que viene.</p><a href="/app">Explora Rous para tu negocio <Arrow diagonal /></a></div>
            </article>
            <article className="audience-card audience-personal" data-reveal>
              <div className="audience-top"><span className="audience-index">02 / PARA TU DÍA A DÍA</span><span className="audience-symbol">⌁</span></div>
              <div className="personal-illustration" aria-hidden="true"><div className="personal-sun">✳</div><div className="personal-note note-left"><small>HOY</small><span>Respirar un poco</span><b>✓</b></div><div className="personal-note note-center"><small>UNA IDEA</small><span>Ese proyecto<br />que no quiero olvidar</span><i>guardado contigo</i></div><div className="personal-note note-right"><small>MAÑANA</small><span>Un paso a la vez</span></div><span className="personal-doodle">〰</span></div>
              <div className="audience-content"><span className="audience-kicker">AGENTE PERSONAL</span><h3>Hazle sitio a lo<br /><em>que también eres tú.</em></h3><p>Tu agenda, tus ideas, tus planes. Rous te ayuda a recordar lo importante y a convertirlo en un siguiente paso.</p><a href="/app">Explora Rous para ti <Arrow diagonal /></a></div>
            </article>
          </div>
        </section>

        <section className="landing-marquee" aria-label="Rous te acompaña"><div className="marquee-track"><span>MENOS EN LA CABEZA</span><i>✳</i><span>MÁS EN MARCHA</span><i>✳</i><span>MENOS EN LA CABEZA</span><i>✳</i><span>MÁS EN MARCHA</span><i>✳</i></div></section>

        <section className="landing-capabilities section-wrap" id="como-ayuda">
          <div className="section-heading capabilities-heading" data-reveal><div><div className="landing-eyebrow"><span className="eyebrow-line" /> MÁS QUE RESPUESTAS</div><h2>De la conversación<br />a la <em>acción.</em></h2></div><p>Rous no se queda en decirte qué hacer. Te ayuda a ordenar el próximo paso y a mantener el contexto cerca.</p></div>
          <div className="capability-list">{capabilities.map((item) => <article className="capability-row" data-reveal key={item.number}><span className="capability-number">{item.number}</span><span className={`capability-icon ${item.tone}`} aria-hidden="true">{item.icon}</span><div className="capability-copy"><h3>{item.title}</h3><p>{item.text}</p></div><span className="capability-arrow" aria-hidden="true">↗</span></article>)}</div>
          <div className="capabilities-footnote"><span>UN POCO DE ORDEN CAMBIA MUCHO.</span><span>HECHA PARA EL MUNDO REAL <i>✳</i></span></div>
        </section>

        <section className="landing-feature-band">
          <div className="feature-band-inner" data-reveal><div className="feature-visual" aria-hidden="true"><div className="feature-ring"><span>✳</span></div><div className="feature-pill pill-chat">conversaciones</div><div className="feature-pill pill-agenda">agenda <b>✓</b></div><div className="feature-pill pill-memory">contexto <b>↗</b></div><div className="feature-pill pill-apps">tus apps <b>+</b></div><div className="feature-orbit orbit-a"/><div className="feature-orbit orbit-b"/></div><div className="feature-band-copy"><div className="landing-eyebrow"><span className="eyebrow-line" /> TODO MÁS CERCA</div><h2>Una sola Rous.<br /><em>Todo tu contexto.</em></h2><p>Conversaciones, tareas, aplicaciones y memoria en un mismo lugar. Menos saltar entre herramientas. Más continuidad para lo que estás haciendo.</p><a className="feature-link" href="/app">Conoce tu espacio <Arrow diagonal /></a></div></div>
        </section>

        <section className="landing-faq section-wrap" id="preguntas">
          <div className="faq-heading" data-reveal><div className="landing-eyebrow"><span className="eyebrow-line" /> ANTES DE EMPEZAR</div><h2>Unas preguntas<br />que quizás tienes.</h2><p>¿Tienes otra? Hablemos dentro de Rous.</p><a href="/app" className="button-quiet">Pregúntale a Rous <Arrow /></a></div>
          <div className="faq-list" data-reveal>{faqs.map((faq) => <details key={faq.question}><summary>{faq.question}<span aria-hidden="true">+</span></summary><p>{faq.answer}</p></details>)}</div>
        </section>

        <section className="landing-cta" data-reveal><div className="cta-spark spark-left" aria-hidden="true">✳</div><div className="landing-eyebrow"><span className="eyebrow-line" /> AQUÍ EMPIEZA LO QUE SIGUE</div><h2>Lo que estás construyendo<br /><em>merece llegar más lejos.</em></h2><p>Un espacio para tu negocio, tus planes y todo lo que sueñas hacer.</p><a href="/app" className="button-lime">Empieza una conversación <Arrow diagonal /></a><div className="cta-spark spark-right" aria-hidden="true">✦</div></section>
      </div>

      <footer className="landing-footer"><a href="/" className="landing-logo"><BrandMark /><span>Rous <b>✨</b></span></a><span className="footer-note">Un agente de tu lado, para lo que importa.</span><div className="footer-links"><a href="#dos-formas">Para quién</a><a href="#como-ayuda">Qué hace</a><a href="/planes">Planes</a><a href="/contacto">Contacto</a><a href="/privacy">Privacidad</a><a href="/app">Abrir Rous ↗</a></div><span className="footer-copy">© {new Date().getFullYear()} Rous ✨</span></footer>
    </main>
  );
}
