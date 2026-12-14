import type { InvestigationStatus, QuadrantMeta, RingMeta, TechItem } from './types';
import type { RadarTheme } from './themes';

export interface RadarRenderOptions {
  quadrants: QuadrantMeta[];
  rings: RingMeta[];
  allItems: TechItem[];
  matchedIds: Set<number>;
  selectedId: number | null;
  zoomedQuadrantId: string | null;
  theme: RadarTheme;
  onSelect: (item: TechItem) => void;
  onHover: (item: TechItem | null, event?: MouseEvent) => void;
  onToggleZoom: (quadrantId: string | null) => void;
}

const SVG_NS = 'http://www.w3.org/2000/svg';

function el<K extends keyof SVGElementTagNameMap>(
  tag: K,
  attrs: Record<string, string | number> = {}
): SVGElementTagNameMap[K] {
  const node = document.createElementNS(SVG_NS, tag);
  for (const [k, v] of Object.entries(attrs)) {
    node.setAttribute(k, String(v));
  }
  return node;
}

// Deterministic hash so plots stay in the same spot across reloads.
function hashInt(n: number): number {
  let x = (n * 2654435761) >>> 0;
  x = ((x ^ (x >>> 16)) * 0x45d9f3b) >>> 0;
  x = (x ^ (x >>> 16)) >>> 0;
  return x / 0xffffffff;
}

function statusStyle(
  status: InvestigationStatus,
  theme: RadarTheme
): { fill: string; stroke: string; shape: 'circle' | 'diamond' | 'hollow' } {
  switch (status) {
    case 'investigated':
      return { fill: theme.investigatedFill, stroke: theme.investigatedStroke, shape: 'circle' };
    case 'investigating':
      return { fill: theme.investigatingFill, stroke: theme.investigatingStroke, shape: 'diamond' };
    case 'uninvestigated':
    default:
      return { fill: theme.uninvestigatedFill, stroke: theme.uninvestigatedStroke, shape: 'hollow' };
  }
}

export function renderRadarSvg(container: HTMLElement, opts: RadarRenderOptions): void {
  const { quadrants, rings, allItems, matchedIds, selectedId, zoomedQuadrantId, theme, onSelect, onHover, onToggleZoom } = opts;
  const size = 760;
  const cx = size / 2;
  const cy = size / 2;
  const maxR = 325;

  const qIndexMap = new Map(quadrants.map((q, i) => [q.id, i]));
  const zoomedIdx = zoomedQuadrantId ? (qIndexMap.get(zoomedQuadrantId) ?? -1) : -1;

  // Compute viewBox for full view or zoomed single-quadrant view.
  const quadrantViewBoxes = [
    '350 0 410 410',   // Q0: Top-Right
    '350 350 410 410', // Q1: Bottom-Right
    '0 350 410 410',   // Q2: Bottom-Left
    '0 0 410 410',     // Q3: Top-Left
  ];
  const viewBox = zoomedIdx >= 0 ? quadrantViewBoxes[zoomedIdx % 4] : `0 0 ${size} ${size}`;

  const svg = el('svg', {
    viewBox,
    class: 'radar-svg',
    role: 'img',
    'aria-label': 'Technology Radar',
    style: `background:${theme.canvasBg};border-radius:10px;`,
  });

  // Embed minimal styles inside SVG so exported SVG/PNG files look identical standalone.
  const embeddedStyle = el('style');
  embeddedStyle.textContent = `
    text { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "Yu Gothic UI", Meiryo, sans-serif; }
    .radar-ring-label { font-size: 11px; font-weight: 700; letter-spacing: 0.06em; }
    .radar-quadrant-label { font-size: 13px; font-weight: 700; cursor: pointer; }
    .radar-quadrant-label:hover { text-decoration: underline; }
    .radar-blip-label { font-size: 11px; font-weight: 600; paint-order: stroke; stroke-width: 3px; stroke-linejoin: round; }
    .radar-blip.is-dimmed { opacity: 0.18; }
  `;
  svg.appendChild(embeddedStyle);

  const ringCount = Math.max(1, rings.length);
  const ringStep = maxR / ringCount;

  // Draw concentric rings from outer to inner.
  for (let i = ringCount - 1; i >= 0; i--) {
    const r = ringStep * (i + 1);
    svg.appendChild(
      el('circle', {
        cx,
        cy,
        r,
        fill: theme.ringBackgrounds[i % theme.ringBackgrounds.length],
        stroke: theme.ringStroke,
        'stroke-width': 1.25,
      })
    );
  }

  // Draw quadrant divider lines.
  const qCount = Math.max(1, Math.min(4, quadrants.length));
  if (qCount >= 2) {
    svg.appendChild(el('line', { x1: cx - maxR, y1: cy, x2: cx + maxR, y2: cy, stroke: theme.axisStroke, 'stroke-width': 1.25 }));
  }
  if (qCount >= 3) {
    svg.appendChild(el('line', { x1: cx, y1: cy - maxR, x2: cx, y2: cy + maxR, stroke: theme.axisStroke, 'stroke-width': 1.25 }));
  }

  // Ring labels along the horizontal axis.
  rings.forEach((ring, idx) => {
    const innerR = ringStep * idx;
    const outerR = ringStep * (idx + 1);
    const midR = (innerR + outerR) / 2;
    const label = el('text', {
      x: cx + midR,
      y: cy - 6,
      'text-anchor': 'middle',
      class: 'radar-ring-label',
      fill: theme.ringLabelColor,
    });
    label.textContent = ring.name.toUpperCase();
    svg.appendChild(label);
  });

  // Quadrant labels placed neatly in corners (clickable to zoom into that quadrant).
  const quadrantCorners: Array<{ x: number; y: number; anchor: string }> = [
    { x: size - 16, y: 28, anchor: 'end' },        // Q0: Top-Right
    { x: size - 16, y: size - 16, anchor: 'end' }, // Q1: Bottom-Right
    { x: 16, y: size - 16, anchor: 'start' },      // Q2: Bottom-Left
    { x: 16, y: 28, anchor: 'start' },             // Q3: Top-Left
  ];
  quadrants.forEach((q, idx) => {
    const pos = quadrantCorners[idx % 4];
    const isThisZoomed = zoomedQuadrantId === q.id;
    const text = el('text', {
      x: pos.x,
      y: pos.y,
      'text-anchor': pos.anchor,
      class: 'radar-quadrant-label',
      fill: theme.quadrantLabelColor,
    });
    text.textContent = isThisZoomed ? `${q.name}（クリックで全体表示）` : `${q.name} ⌕`;
    text.addEventListener('click', () => onToggleZoom(isThisZoomed ? null : q.id));
    svg.appendChild(text);
  });

  // Group items by (quadrantIdx, ringIdx) to spread them cleanly and avoid overlap.
  const rIndexMap = new Map(rings.map((r, i) => [r.id, i]));
  const buckets = new Map<string, TechItem[]>();

  for (const item of allItems) {
    const qi = qIndexMap.get(item.quadrantId) ?? 0;
    const ri = rIndexMap.get(item.ringId) ?? ringCount - 1;
    const key = `${qi}:${ri}`;
    const list = buckets.get(key) ?? [];
    list.push(item);
    buckets.set(key, list);
  }

  // Angle ranges in radians (SVG: 0 = right, -PI/2 = top, PI/2 = bottom).
  const quadrantAngles: Array<[number, number]> = [
    [-Math.PI / 2, 0],            // Q0: Top-Right
    [0, Math.PI / 2],             // Q1: Bottom-Right
    [Math.PI / 2, Math.PI],       // Q2: Bottom-Left
    [-Math.PI, -Math.PI / 2],     // Q3: Top-Left
  ];

  const plotsLayer = el('g', { class: 'radar-plots' });
  const paddingAngle = 0.14;

  buckets.forEach((items, key) => {
    const [qiStr, riStr] = key.split(':');
    const qi = Number(qiStr);
    const ri = Number(riStr);
    const [startA, endA] = quadrantAngles[qi % 4];
    const minR = ri * ringStep + 18;
    const maxRingR = (ri + 1) * ringStep - 16;

    // Sort deterministically by ID.
    items.sort((a, b) => a.id - b.id);

    items.forEach((item, idx) => {
      const t = (idx + 0.5) / Math.max(1, items.length);
      const jitterA = (hashInt(item.id * 31) - 0.5) * 0.08;
      const angle = startA + paddingAngle + t * (endA - startA - paddingAngle * 2) + jitterA;

      const radialSpread = 0.25 + 0.55 * hashInt(item.id * 97 + idx * 13);
      const r = minR + Math.max(0, maxRingR - minR) * radialSpread;

      const x = cx + Math.cos(angle) * r;
      const y = cy + Math.sin(angle) * r;

      const isMatched = matchedIds.has(item.id);
      const isSelected = selectedId === item.id;
      const style = statusStyle(item.investigationStatus, theme);

      const g = el('g', {
        transform: `translate(${x.toFixed(1)}, ${y.toFixed(1)})`,
        class: `radar-blip${isMatched ? '' : ' is-dimmed'}${isSelected ? ' is-selected' : ''}`,
        tabindex: '0',
        role: 'button',
        'aria-label': `${item.name} (${item.redmineStatusName})`,
      });

      if (isSelected) {
        g.appendChild(
          el('circle', {
            cx: 0,
            cy: 0,
            r: 15,
            fill: 'none',
            stroke: theme.selectedStroke,
            'stroke-width': 2.5,
          })
        );
      }

      if (style.shape === 'diamond') {
        g.appendChild(
          el('polygon', {
            points: '0,-10 10,0 0,10 -10,0',
            fill: style.fill,
            stroke: style.stroke,
            'stroke-width': 2,
          })
        );
      } else if (style.shape === 'hollow') {
        g.appendChild(
          el('circle', {
            cx: 0,
            cy: 0,
            r: 8.5,
            fill: style.fill,
            stroke: style.stroke,
            'stroke-width': 2,
            'stroke-dasharray': '3 2',
          })
        );
      } else {
        g.appendChild(
          el('circle', {
            cx: 0,
            cy: 0,
            r: 9,
            fill: style.fill,
            stroke: style.stroke,
            'stroke-width': 1.8,
          })
        );
      }

      // Movement indicator badge (Thoughtworks-style: up ▲ / down ▼ / new dot)
      if (item.movement === 'up') {
        g.appendChild(
          el('polygon', {
            points: '8,-14 13,-7 3,-7',
            fill: '#059669',
            stroke: '#ffffff',
            'stroke-width': 1,
          })
        );
      } else if (item.movement === 'down') {
        g.appendChild(
          el('polygon', {
            points: '8,-6 13,-13 3,-13',
            fill: '#dc2626',
            stroke: '#ffffff',
            'stroke-width': 1,
          })
        );
      } else if (item.movement === 'new' || item.isNew) {
        g.appendChild(
          el('circle', {
            cx: 8,
            cy: -9,
            r: 4,
            fill: '#2563eb',
            stroke: '#ffffff',
            'stroke-width': 1.2,
          })
        );
      }

      // Short label beside matched blips (always show when zoomed in, or when total count <= 60).
      if (isMatched && (zoomedIdx >= 0 || allItems.length <= 60)) {
        const maxLen = zoomedIdx >= 0 ? 24 : 16;
        const shortName = item.name.length > maxLen ? item.name.slice(0, maxLen - 1) + '…' : item.name;
        const lbl = el('text', {
          x: 12,
          y: 4,
          class: 'radar-blip-label',
          fill: theme.blipLabelColor,
          stroke: theme.blipLabelHalo,
        });
        lbl.textContent = shortName;
        g.appendChild(lbl);
      }

      g.addEventListener('click', () => onSelect(item));
      g.addEventListener('keydown', (e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault();
          onSelect(item);
        }
      });
      g.addEventListener('mouseenter', (e) => onHover(item, e));
      g.addEventListener('mousemove', (e) => onHover(item, e));
      g.addEventListener('mouseleave', () => onHover(null));

      plotsLayer.appendChild(g);
    });
  });

  svg.appendChild(plotsLayer);
  container.innerHTML = '';
  container.appendChild(svg);
}
