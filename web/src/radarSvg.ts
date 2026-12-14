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

type ViewBoxTuple = [number, number, number, number];

let currentViewBox: ViewBoxTuple = [0, 0, 760, 760];
let activeAnimFrame: number | null = null;

function easeOutCubic(t: number): number {
  return 1 - Math.pow(1 - t, 3);
}

function formatViewBox(vb: ViewBoxTuple): string {
  return `${vb[0].toFixed(1)} ${vb[1].toFixed(1)} ${vb[2].toFixed(1)} ${vb[3].toFixed(1)}`;
}

function animateViewBox(svg: SVGSVGElement, from: ViewBoxTuple, to: ViewBoxTuple, durationMs = 380): void {
  if (activeAnimFrame !== null) {
    cancelAnimationFrame(activeAnimFrame);
    activeAnimFrame = null;
  }

  const reducedMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
  const same =
    Math.abs(from[0] - to[0]) < 0.5 &&
    Math.abs(from[1] - to[1]) < 0.5 &&
    Math.abs(from[2] - to[2]) < 0.5 &&
    Math.abs(from[3] - to[3]) < 0.5;
  if (reducedMotion || same) {
    currentViewBox = [...to];
    svg.setAttribute('viewBox', formatViewBox(to));
    return;
  }

  const start = performance.now();
  const step = (now: number) => {
    const rawT = Math.min(1, (now - start) / durationMs);
    const e = easeOutCubic(rawT);
    const next: ViewBoxTuple = [
      from[0] + (to[0] - from[0]) * e,
      from[1] + (to[1] - from[1]) * e,
      from[2] + (to[2] - from[2]) * e,
      from[3] + (to[3] - from[3]) * e,
    ];
    currentViewBox = next;
    svg.setAttribute('viewBox', formatViewBox(next));

    if (rawT < 1) {
      activeAnimFrame = requestAnimationFrame(step);
    } else {
      activeAnimFrame = null;
      currentViewBox = [...to];
    }
  };

  svg.setAttribute('viewBox', formatViewBox(from));
  activeAnimFrame = requestAnimationFrame(step);
}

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

  // Target viewBox for smooth camera pan & zoom.
  const quadrantViewBoxes: ViewBoxTuple[] = [
    [355, 5, 400, 400],   // Q0: Top-Right
    [355, 355, 400, 400], // Q1: Bottom-Right
    [5, 355, 400, 400],   // Q2: Bottom-Left
    [5, 5, 400, 400],     // Q3: Top-Left
  ];
  const targetViewBox: ViewBoxTuple = zoomedIdx >= 0 ? quadrantViewBoxes[zoomedIdx % 4] : [0, 0, size, size];

  const svg = el('svg', {
    viewBox: formatViewBox(currentViewBox),
    class: 'radar-svg',
    role: 'img',
    'aria-label': 'Technology Radar',
    style: `background:${theme.canvasBg};border-radius:10px;`,
  });

  // Embed minimal styles inside SVG so exported SVG/PNG files look identical standalone.
  const embeddedStyle = el('style');
  embeddedStyle.textContent = `
    text { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "Yu Gothic UI", Meiryo, sans-serif; }
    .radar-ring-label { font-size: 12px; font-weight: 500; }
    .radar-quadrant-label { font-size: 13px; font-weight: 600; cursor: pointer; transition: opacity 0.2s ease; }
    .radar-quadrant-label:hover { opacity: 0.72; }
    .radar-blip { cursor: pointer; transition: opacity 0.24s ease; }
    .radar-blip:focus-visible { outline: none; }
    .radar-blip .focus-ring { opacity: 0; transition: opacity 0.18s ease; }
    .radar-blip:focus-visible .focus-ring,
    .radar-blip.is-hovered .focus-ring,
    .radar-blip.is-selected .focus-ring { opacity: 1; }
    .radar-blip.is-dimmed { opacity: 0.18; }
    .radar-blip.is-out-of-focus { opacity: 0.04; pointer-events: none; }
    .radar-blip-label { font-size: 12px; font-weight: 500; paint-order: stroke; stroke-width: 3px; stroke-linejoin: round; }
    @media (prefers-reduced-motion: reduce) {
      .radar-blip, .radar-blip .focus-ring { transition: none; }
    }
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
        'stroke-width': 1,
      })
    );
  }

  // Draw soft dashed quadrant divider lines.
  const qCount = Math.max(1, Math.min(4, quadrants.length));
  if (qCount >= 2) {
    svg.appendChild(el('line', { x1: cx - maxR, y1: cy, x2: cx + maxR, y2: cy, stroke: theme.axisStroke, 'stroke-width': 1, 'stroke-dasharray': '4 4' }));
  }
  if (qCount >= 3) {
    svg.appendChild(el('line', { x1: cx, y1: cy - maxR, x2: cx, y2: cy + maxR, stroke: theme.axisStroke, 'stroke-width': 1, 'stroke-dasharray': '4 4' }));
  }

  // Ring labels in soft sentence-case along the visible horizontal axis.
  const showLeftRingLabels = zoomedIdx === 2 || zoomedIdx === 3;
  rings.forEach((ring, idx) => {
    const innerR = ringStep * idx;
    const outerR = ringStep * (idx + 1);
    const midR = (innerR + outerR) / 2;
    const labelX = showLeftRingLabels ? cx - midR : cx + midR;
    const labelY = zoomedIdx === 1 || zoomedIdx === 2 ? cy + 16 : cy - 8;
    const label = el('text', {
      x: labelX,
      y: labelY,
      'text-anchor': 'middle',
      class: 'radar-ring-label',
      fill: theme.ringLabelColor,
    });
    label.textContent = ring.name;
    svg.appendChild(label);
  });

  // Quadrant labels placed neatly in corners (clickable to zoom into that quadrant).
  const quadrantCorners: Array<{ x: number; y: number; anchor: string }> = [
    { x: size - 18, y: 30, anchor: 'end' },        // Q0: Top-Right
    { x: size - 18, y: size - 18, anchor: 'end' }, // Q1: Bottom-Right
    { x: 18, y: size - 18, anchor: 'start' },      // Q2: Bottom-Left
    { x: 18, y: 30, anchor: 'start' },             // Q3: Top-Left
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
      opacity: zoomedIdx >= 0 && !isThisZoomed ? 0.15 : 1,
    });
    text.textContent = isThisZoomed ? `${q.name}` : q.name;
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

    items.sort((a, b) => a.id - b.id);

    items.forEach((item, idx) => {
      const t = (idx + 0.5) / Math.max(1, items.length);
      const jitterA = (hashInt(item.id * 31) - 0.5) * 0.08;
      const angle = startA + paddingAngle + t * (endA - startA - paddingAngle * 2) + jitterA;

      const radialSpread = 0.25 + 0.55 * hashInt(item.id * 97 + idx * 13);
      const r = minR + Math.max(0, maxRingR - minR) * radialSpread;

      const x = cx + Math.cos(angle) * r;
      const y = cy + Math.sin(angle) * r;

      const isOutOfFocus = zoomedIdx >= 0 && qi !== zoomedIdx;
      const isMatched = matchedIds.has(item.id);
      const isSelected = selectedId === item.id;
      const style = statusStyle(item.investigationStatus, theme);

      const classes = ['radar-blip'];
      if (isOutOfFocus) classes.push('is-out-of-focus');
      else if (!isMatched) classes.push('is-dimmed');
      if (isSelected) classes.push('is-selected');

      const g = el('g', {
        transform: `translate(${x.toFixed(1)}, ${y.toFixed(1)})`,
        class: classes.join(' '),
        tabindex: isOutOfFocus ? '-1' : '0',
        role: 'button',
        'data-blip-id': item.id,
        'aria-label': `${item.name} (${item.redmineStatusName})`,
      });

      g.appendChild(
        el('circle', {
          cx: 0,
          cy: 0,
          r: 16,
          fill: theme.selectedStroke,
          'fill-opacity': '0.16',
          stroke: theme.selectedStroke,
          'stroke-width': 1.5,
          class: 'focus-ring',
        })
      );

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

      // Short label beside matched blips (always show when zoomed into this quadrant, or when total count <= 60).
      if (!isOutOfFocus && isMatched && (zoomedIdx >= 0 || allItems.length <= 60)) {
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

  // Smoothly animate viewBox from previous state to target state.
  animateViewBox(svg, currentViewBox, targetViewBox, 360);
}
