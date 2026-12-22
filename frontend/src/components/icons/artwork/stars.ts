import { createFallbackIcon } from '../createFallbackIcon'

// stars.ts supplies the Helstare stars currency artwork for balance labels.
// A sharp four-point core, tilted orbit, and satellite point keep the mark
// recognisable at sidebar sizes while distinguishing it from a generic star
// glyph or sparkles icon. Fixed amber and violet fills preserve the currency
// identity across light and dark surfaces.

export default createFallbackIcon('stars', [
  [
    'ellipse',
    {
      cx: '12',
      cy: '12',
      rx: '10.2',
      ry: '4.15',
      transform: 'rotate(-18 12 12)',
      fill: 'none',
      stroke: '#8B5CF6',
      'stroke-width': '1.35',
      opacity: '0.78',
    },
  ],
  [
    'path',
    {
      d: 'M12 1.9c.58 4.9 2.45 7.1 8.05 10.1-5.6 3-7.47 5.2-8.05 10.1-.58-4.9-2.45-7.1-8.05-10.1C9.55 9 11.42 6.8 12 1.9Z',
      fill: '#F59E0B',
      stroke: 'none',
    },
  ],
  [
    'path',
    {
      d: 'M12 6.1c.34 2.85 1.42 4.25 4.45 5.9-3.03 1.65-4.11 3.05-4.45 5.9-.34-2.85-1.42-4.25-4.45-5.9C10.58 10.35 11.66 8.95 12 6.1Z',
      fill: '#FFF3C4',
      stroke: 'none',
      opacity: '0.42',
    },
  ],
  [
    'circle',
    {
      cx: '12',
      cy: '12',
      r: '1.28',
      fill: '#FFFBEB',
      stroke: 'none',
    },
  ],
  [
    'circle',
    {
      cx: '20.15',
      cy: '7.05',
      r: '1.18',
      fill: '#8B5CF6',
      stroke: '#FFFBEB',
      'stroke-width': '0.65',
    },
  ],
])
