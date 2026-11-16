// La marca de Rous ✨: la gatita clásica de ASCII
//
//   /\_/\
//  ( o.o )
//   > ^ <
//
// dentro del círculo rosa de la marca. El arte es texto monoespaciado a
// propósito: es el dibujo que la gente reconoce y se ve profesional sobre el
// fondo rosa. Los colores son fijos para que la marca no cambie con el tema.
export function CatMark({ className }: { className?: string }) {
  return (
    <svg className={className} viewBox="0 0 32 32" fill="none" aria-hidden="true">
      <circle cx="16" cy="16" r="15" fill="#f6c9d4" />
      <text
        x="16"
        y="11"
        textAnchor="middle"
        fontFamily="ui-monospace, 'SF Mono', Menlo, Consolas, monospace"
        fontWeight="800"
        fontSize="5"
        fill="#2e2a3b"
      >
        <tspan x="16"> /\_/\ </tspan>
        <tspan x="16" y="15.6">
          ( o.o )
        </tspan>
        <tspan x="16" y="20.2">
          {' > ^ <'}
        </tspan>
      </text>
    </svg>
  );
}

export function BrandMark({ small = false }: { small?: boolean }) {
  return (
    <span className={`brand-glyph ${small ? 'brand-glyph-small' : ''}`} aria-hidden="true">
      <CatMark />
    </span>
  );
}
