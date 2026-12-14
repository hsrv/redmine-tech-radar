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

// Non-linear ring radii so the innermost ring (Adopt / Recommended) gets generous area.
function computeRingRadii(ringCount: number, maxR: number): number[] {
  const radii: number[] = [0];
  for (let i = 1; i <= ringCount; i++) {
    const t = i / ringCount;
    radii.push(maxR * Math.pow(t, 0.74));
  }
  return radii;
}

function estimateLabelWidth(text: string, fontSize: number): number {
  let w = 0;
  for (const ch of text) {
    // Full-width CJK chars are roughly 1.0em, ASCII chars ~0.58em.
    w += ch.charCodeAt(0) > 255 ? fontSize * 0.98 : fontSize * 0.58;
  }
  return w;
}

interface PlacedBlip {
  item: TechItem;
  qi: number;
  ri: number;
  x: number;
  y: number;
  label: string;
  labelLeft: boolean;
  labelW: number;
  minR: number;
  maxR: number;
  startA: number;
  endA: number;
}

function clampToCell(b: PlacedBlip, cx: number, cy: number): void {
  let dx = b.x - cx;
  let dy = b.y - cy;
  let r = Math.hypot(dx, dy);
  let ang = Math.atan2(dy, dx);

  // Normalize angle to match quadrant interval [startA, endA]
  if (b.startA < -Math.PI / 2 && ang > 0) {
    ang -= Math.PI * 2;
  }
  if (ang < b.startA) ang = b.startA;
  if (ang > b.endA) ang = b.endA;

  if (r < b.minR) r = b.minR;
  if (r > b.maxR) r = b.maxR;

  b.x = cx + Math.cos(ang) * r;
  b.y = cy + Math.sin(ang) * r;
}

function resolveBlipCollisions(blips: PlacedBlip[], cx: number, cy: number, showLabels: boolean): void {
  const labelH = 17;
  const iterations = 70;

  for (let iter = 0; iter < iterations; iter++) {
    let moved = false;
    for (let i = 0; i < blips.length; i++) {
      const a = blips[i];
      for (let j = i + 1; j < blips.length; j++) {
        const b = blips[j];

        // 1. Keep dot centers comfortably separated.
        const dx = b.x - a.x;
        const dy = b.y - a.y;
        const dist = Math.hypot(dx, dy) || 0.01;
        const minDotDist = 26;
        if (dist < minDotDist) {
          const push = (minDotDist - dist) * 0.55;
          const ux = dx / dist;
          const uy = dy / dist;
          a.x -= ux * push;
          a.y -= uy * push;
          b.x += ux * push;
          b.y += uy * push;
          moved = true;
        }

        // 2. Keep label bounding boxes from overlapping each other.
        if (showLabels && a.label && b.label) {
          const ax1 = a.labelLeft ? a.x - 12 - a.labelW : a.x - 10;
          const ax2 = a.labelLeft ? a.x + 10 : a.x + 12 + a.labelW;
          const ay1 = a.y - labelH / 2;
          const ay2 = a.y + labelH / 2;

          const bx1 = b.labelLeft ? b.x - 12 - b.labelW : b.x - 10;
          const bx2 = b.labelLeft ? b.x + 10 : b.x + 12 + b.labelW;
          const by1 = b.y - labelH / 2;
          const by2 = b.y + labelH / 2;

          const overlapX = Math.min(ax2, bx2) - Math.max(ax1, bx1);
          const overlapY = Math.min(ay2, by2) - Math.max(ay1, by1);

          if (overlapX > 0 && overlapY > 0) {
            // Prefer vertical separation for readable stacked labels, with slight horizontal nudge.
            const dirY = a.y <= b.y ? -1 : 1;
            const pushY = (overlapY * 0.55 + 1.2) * dirY;
            const dirX = a.x <= b.x ? -1 : 1;
            const pushX = Math.min(overlapX * 0.12, 3) * dirX;

            a.y += pushY;
            b.y -= pushY;
            a.x += pushX;
            b.x -= pushX;
            moved = true;
          }
        }
      }
      clampToCell(a, cx, cy);
    }
    if (!moved) break;
  }
}

export function renderRadarSvg(container: HTMLElement, opts: RadarRenderOptions): void {
  const { quadrants, rings, allItems, matchedIds, selectedId, zoomedQuadrantId, theme, onSelect, onHover, onToggleZoom } = opts;
  const size = 760;
  const cx = size / 2;
  const cy = size / 2;
  const maxR = 328;

  const qIndexMap = new Map(quadrants.map((q, i) => [q.id, i]));
  const zoomedIdx = zoomedQuadrantId ? (qIndexMap.get(zoomedQuadrantId) ?? -1) : -1;

  // Target viewBox for smooth camera pan & zoom.
  const quadrantViewBoxes: ViewBoxTuple[] = [
    [350, 0, 410, 410],   // Q0: Top-Right
    [350, 350, 410, 410], // Q1: Bottom-Right
    [0, 350, 410, 410],   // Q2: Bottom-Left
    [0, 0, 410, 410],     // Q3: Top-Left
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
    .radar-ring-label { font-size: 11px; font-weight: 600; }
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
    .radar-blip-label { font-size: 11px; font-weight: 500; paint-order: stroke; stroke-width: 3.5px; stroke-linejoin: round; }
    @media (prefers-reduced-motion: reduce) {
      .radar-blip, .radar-blip .focus-ring { transition: none; }
    }
  `;
  svg.appendChild(embeddedStyle);

  const ringCount = Math.max(1, rings.length);
  const ringRadii = computeRingRadii(ringCount, maxR);

  // Draw concentric rings from outer to inner.
  for (let i = ringCount - 1; i >= 0; i--) {
    const r = ringRadii[i + 1];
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

  // Ring labels placed cleanly along the horizontal axis with a subtle pill backdrop.
  const showLeftRingLabels = zoomedIdx === 2 || zoomedIdx === 3;
  rings.forEach((ring, idx) => {
    const innerR = ringRadii[idx];
    const outerR = ringRadii[idx + 1];
    const midR = (innerR + outerR) / 2;
    const labelX = showLeftRingLabels ? cx - midR : cx + midR;
    const labelY = cy + 4;

    const pillW = Math.max(42, estimateLabelWidth(ring.name, 11) + 14);
    svg.appendChild(
      el('rect', {
        x: (labelX - pillW / 2).toFixed(1),
        y: (labelY - 12).toFixed(1),
        width: pillW.toFixed(1),
        height: 16,
        rx: 8,
        fill: theme.canvasBg,
        'fill-opacity': '0.88',
      })
    );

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
    text.textContent = q.name;
    text.addEventListener('click', () => onToggleZoom(isThisZoomed ? null : q.id));
    svg.appendChild(text);
  });

  // Group items by (quadrantIdx, ringIdx) for balanced initial placement.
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
    [-Math.PI / 2, 0],        // Q0: Top-Right
    [0, Math.PI / 2],         // Q1: Bottom-Right
    [Math.PI / 2, Math.PI],   // Q2: Bottom-Left
    [-Math.PI, -Math.PI / 2], // Q3: Top-Left
  ];

  const showLabels = zoomedIdx >= 0 || allItems.length <= 60;
  const maxLabelChars = zoomedIdx >= 0 ? 22 : 14;
  const placed: PlacedBlip[] = [];

  buckets.forEach((items, key) => {
    const [qiStr, riStr] = key.split(':');
    const qi = Number(qiStr);
    const ri = Number(riStr);
    const [rawStartA, rawEndA] = quadrantAngles[qi % 4];

    // Extra padding near the horizontal axis so blips stay clear of ring name pills.
    const padNearHoriz = ri === 0 ? 0.24 : 0.16;
    const padNearVert = ri === 0 ? 0.18 : 0.12;
    const startA = qi === 1 || qi === 3 ? rawStartA + padNearHoriz : rawStartA + padNearVert;
    const endA = qi === 0 || qi === 2 ? rawEndA - padNearHoriz : rawEndA - padNearVert;

    const innerEdge = ringRadii[ri] + (ri === 0 ? 24 : 16);
    const outerEdge = ringRadii[ri + 1] - 14;
    const minR = Math.min(innerEdge, outerEdge);
    const maxRingR = Math.max(innerEdge, outerEdge);

    items.sort((a, b) => a.id - b.id);

    // Place items in staggered radial bands so neighboring dots naturally avoid colliding.
    items.forEach((item, idx) => {
      const t = (idx + 0.5) / Math.max(1, items.length);
      const angle = startA + t * (endA - startA);
      const band = items.length <= 2 ? 0.5 : (idx % 2 === 0 ? 0.3 : 0.72);
      const jitterR = (hashInt(item.id * 97 + idx * 13) - 0.5) * 0.14;
      const rFrac = Math.max(0.12, Math.min(0.88, band + jitterR));
      const r = minR + (maxRingR - minR) * rFrac;

      const x = cx + Math.cos(angle) * r;
      const y = cy + Math.sin(angle) * r;

      const shortName = item.name.length > maxLabelChars ? item.name.slice(0, maxLabelChars - 1) + '…' : item.name;
      // Put labels on the left for left-side quadrants (Q2, Q3) so they extend outward instead of crossing the center axis.
      const labelLeft = qi === 2 || qi === 3;

      placed.push({
        item,
        qi,
        ri,
        x,
        y,
        label: showLabels ? shortName : '',
        labelLeft,
        labelW: showLabels ? estimateLabelWidth(shortName, 11) : 0,
        minR,
        maxR: maxRingR,
        startA,
        endA,
      });
    });
  });

  // Resolve dot and label overlaps across the radar.
  resolveBlipCollisions(placed, cx, cy, showLabels);

  const plotsLayer = el('g', { class: 'radar-plots' });

  for (const b of placed) {
    const { item, qi, x, y, label, labelLeft } = b;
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
        r: 15,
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
          points: '0,-8.5 8.5,0 0,8.5 -8.5,0',
          fill: style.fill,
          stroke: style.stroke,
          'stroke-width': 1.8,
        })
      );
    } else if (style.shape === 'hollow') {
      g.appendChild(
        el('circle', {
          cx: 0,
          cy: 0,
          r: 7.5,
          fill: style.fill,
          stroke: style.stroke,
          'stroke-width': 1.8,
          'stroke-dasharray': '3 2',
        })
      );
    } else {
      g.appendChild(
        el('circle', {
          cx: 0,
          cy: 0,
          r: 8,
          fill: style.fill,
          stroke: style.stroke,
          'stroke-width': 1.8,
        })
      );
    }

    // Movement indicator badge (up ▲ / down ▼ / new ●)
    if (item.movement === 'up') {
      g.appendChild(
        el('polygon', {
          points: '7,-13 12,-6 2,-6',
          fill: '#059669',
          stroke: '#ffffff',
          'stroke-width': 1,
        })
      );
    } else if (item.movement === 'down') {
      g.appendChild(
        el('polygon', {
          points: '7,-5 12,-12 2,-12',
          fill: '#dc2626',
          stroke: '#ffffff',
          'stroke-width': 1,
        })
      );
    } else if (item.movement === 'new' || item.isNew) {
      g.appendChild(
        el('circle', {
          cx: 7,
          cy: -8,
          r: 3.6,
          fill: '#2563eb',
          stroke: '#ffffff',
          'stroke-width': 1.1,
        })
      );
    }

    if (!isOutOfFocus && isMatched && label) {
      const lbl = el('text', {
        x: labelLeft ? -11 : 11,
        y: 4,
        'text-anchor': labelLeft ? 'end' : 'start',
        class: 'radar-blip-label',
        fill: theme.blipLabelColor,
        stroke: theme.blipLabelHalo,
      });
      lbl.textContent = label;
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
  }

  svg.appendChild(plotsLayer);
  container.innerHTML = '';
  container.appendChild(svg);

  animateViewBox(svg, currentViewBox, targetViewBox, 380);
}
