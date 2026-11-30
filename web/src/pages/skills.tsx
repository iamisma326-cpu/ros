import { useMemo, useState } from 'react';
import Markdown from 'react-markdown';
import { ChevronDown, Search, Sparkles } from '../components/icons';
import { PageTitle } from '../components/page-title';
import { Button, Loading, Notice } from '../components/ui';
import { usePageData } from '../hooks/use-page-data';
import { api } from '../lib/api';
import { descripcionDeGuia, tituloDeGuia } from '../shared/guias';

interface SkillSummary {
  name: string;
  description: string;
  category?: string;
  chars: number;
}

interface SkillDetail {
  name: string;
  description: string;
  markdown: string;
}

export function Skills() {
  const lista = usePageData<SkillSummary[]>('/api/skills');
  const [consulta, setConsulta] = useState('');
  const [abierta, setAbierta] = useState<string | null>(null);

  const habilidades = lista.data ?? [];
  const filtradas = useMemo(() => {
    const q = consulta.trim().toLowerCase();
    if (!q) return habilidades;
    return habilidades.filter(
      (h) =>
        h.name.toLowerCase().includes(q) ||
        h.description.toLowerCase().includes(q) ||
        (h.category ?? '').toLowerCase().includes(q),
    );
  }, [habilidades, consulta]);

  return (
    <section className="content-page secondary-page skills-page">
      <a className="migas" href="/settings/conexiones">
        Ajustes › Cuentas y conexiones
      </a>
      <PageTitle path="/skills" />
      <p className="skills-intro">
        Lo que Rous ✨ sabe hacer. Cada skill se carga en la conversación solo cuando hace falta,
        así que puede explicarte cómo trabaja sin cargárselo todo de golpe.
      </p>

      <label className="skills-search">
        <Search size={16} aria-hidden="true" />
        <input
          type="search"
          value={consulta}
          onChange={(event) => setConsulta(event.target.value)}
          placeholder="Buscar un skill…"
          aria-label="Buscar skills"
        />
      </label>

      {lista.error ? (
        <Notice kind="error">No se pudieron cargar los skills.</Notice>
      ) : !lista.data ? (
        <Loading label="Cargando skills…" />
      ) : !habilidades.length ? (
        <Notice>Rous ✨ todavía no tiene skills instaladas.</Notice>
      ) : !filtradas.length ? (
        <Notice>Ningún skill coincide con «{consulta}».</Notice>
      ) : (
        <ul className="skills-list">
          {filtradas.map((h) => {
            const abierto = abierta === h.name;
            return (
              <li key={h.name} className={abierto ? 'skill open' : 'skill'}>
                <button
                  type="button"
                  className="skill-row"
                  aria-expanded={abierto}
                  onClick={() => setAbierta(abierto ? null : h.name)}
                >
                  <span className="skill-mark" aria-hidden="true">
                    <Sparkles size={15} />
                  </span>
                  <span className="skill-texts">
                    <strong>{tituloDeGuia(h.name)}</strong>
                    <span className="skill-description">{descripcionDeGuia(h.description)}</span>
                  </span>
                  <ChevronDown
                    size={16}
                    aria-hidden="true"
                    className={abierto ? 'skill-chevron open' : 'skill-chevron'}
                  />
                </button>
                {abierto && <SkillBody nombre={h.name} />}
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}

function SkillBody({ nombre }: { nombre: string }) {
  const detalle = usePageData<SkillDetail>(`/api/skills/${nombre}`);
  if (detalle.error) {
    return (
      <div className="skill-body">
        <Notice kind="error">No se pudo leer el skill.</Notice>
        <Button variant="outline" size="sm" onClick={() => void detalle.refresh()}>
          Reintentar
        </Button>
      </div>
    );
  }
  if (!detalle.data) {
    return (
      <div className="skill-body">
        <Loading label="Leyendo el skill…" />
      </div>
    );
  }
  return (
    <div className="skill-body">
      <Markdown>{detalle.data.markdown}</Markdown>
    </div>
  );
}

export { Skills as SkillsPage };
