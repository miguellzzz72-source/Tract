// The console's own icons, on a grid of 20 with one weight of line. A screen's icon has the
// name of its address, so the menu, the page and the search box always agree.
const paths = {
  inicio: 'M3.5 8.5 10 3.5l6.5 5v8h-13zM8 16.5V12h4v4.5',
  // A phone with a line of light: something arrived.
  resumo: 'M6 2.5h8v15H6zM8.5 5.5h3M8.5 8h3M9.2 14.8h1.6',
  conferir: 'M3.5 3.5h8v10h-8zM11.5 6.5h5v10h-8v-3',
  achados: 'M5 17V3.5h10.5L13 7l2.5 3.5H5',
  conciliacoes: 'M3 7h13l-3-3M17 13H4l3 3',
  fechamentos: 'M4.5 9h11v7.5h-11zM7 9V6.5a3 3 0 0 1 6 0V9M10 12v1.5',
  fontes: 'M3 8l7-4.5L17 8zM5 8v6M10 8v6M15 8v6M3 16.5h14',
  pagamentos: 'M2.5 5h15v10.5h-15zM2.5 8.5h15M5.5 12.5h3',
  livro: 'M4 15V5a1.5 1.5 0 0 1 1.5-1.5H16v13H5.5a1.5 1.5 0 0 1 0-3H16M7.5 7H13',
  chaves: 'M3.5 13a3.5 3.5 0 1 0 7 0 3.5 3.5 0 1 0-7 0M9.5 10.5l7-7M13.5 6.5l2.5 2.5',
  assistentes: 'M3.5 4h13v9.5H10L6.5 17v-3.5h-3zM7 7.5h6M7 10h4',
  avisos: 'M10 3.5a4.5 4.5 0 0 1 4.5 4.5v4l2 2.5h-13l2-2.5V8A4.5 4.5 0 0 1 10 3.5M8 17h4',
  usuarios: 'M4.5 7a3 3 0 1 0 6 0 3 3 0 1 0-6 0M2 16.5c0-3 2.4-4.5 5.5-4.5s5.5 1.5 5.5 4.5M13 4.3a3 3 0 0 1 0 5.4M15 12.4c1.9.6 3 2 3 4.1',
  'login-da-empresa': 'M10 3l6 2v5c0 3.5-2.5 6-6 7-3.5-1-6-3.5-6-7V5zM7.3 10l2 2 3.5-3.6',
  atividade: 'M3 10a7 7 0 1 0 14 0 7 7 0 1 0-14 0M10 6v4.2l2.8 1.8',
  plano: 'M4 15.5a7.2 7.2 0 1 1 12 0M10 11.5l3-4',
  empresa: 'M4.5 16.5v-13h7v13M11.5 8h4v8.5M3 16.5h14M7 7h2M7 10h2M7 13h2',
  conta: 'M7 6.5a3 3 0 1 0 6 0 3 3 0 1 0-6 0M4 16.5c0-3 2.7-4.5 6-4.5s6 1.5 6 4.5',
  buscar: 'M3.5 8.5a5 5 0 1 0 10 0 5 5 0 1 0-10 0M12.2 12.2l4.3 4.3',
  conectar: 'M7 3v4M13 3v4M5 7h10v3a5 5 0 0 1-10 0zM10 15v3',
  mais: 'M10 4v12M4 10h12',
  menu: 'M3 6h14M3 10h14M3 14h14',
  fechar: 'M5 5l10 10M15 5L5 15',
  painel: 'M3 4h14v12H3zM8 4v12',
  abrir: 'M6 8l4 4 4-4',
  seguir: 'M8 6l4 4-4 4',
  sair: 'M11.5 3.5h-7v13h7M9 10h8M14 7l3 3-3 3',
  feito: 'M4.5 10.5 8 14l7.5-8',
}

export const Icon = ({ name, className = '' }) => (
  <svg className={`icon ${className}`} viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinejoin="round" strokeLinecap="square" aria-hidden="true">
    <path d={paths[name] || paths.inicio} />
  </svg>
)

// Emblem is the frame of the mark, round at two opposite corners, around an icon or a letter.
export const Emblem = ({ name, letter, className = '' }) => (
  <span className={`emblem ${letter ? 'lettered' : ''} ${className}`} aria-hidden="true">
    {letter || <Icon name={name} />}
  </span>
)

// initial is the letter that stands for a company or a person.
export const initial = (text) => (text || '').trim().charAt(0).toUpperCase() || 'T'
