import type { RadarTheme } from './themes';
import type { TechItem } from './types';

export interface ExportFormatHelpers {
  quadrantName: (id: string) => string;
  ringName: (id: string) => string;
  statusLabel: (status: TechItem['investigationStatus']) => string;
  formatDate: (iso: string) => string;
}

function todayStamp(): string {
  const d = new Date();
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}${pad(d.getMonth() + 1)}${pad(d.getDate())}`;
}

function triggerDownload(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function serializeStandaloneSvg(svgEl: SVGSVGElement): string {
  const clone = svgEl.cloneNode(true) as SVGSVGElement;
  clone.setAttribute('xmlns', 'http://www.w3.org/2000/svg');
  if (!clone.getAttribute('width')) {
    clone.setAttribute('width', '1200');
    clone.setAttribute('height', '1200');
  }
  return new XMLSerializer().serializeToString(clone);
}

export function downloadRadarSvg(svgEl: SVGSVGElement): void {
  const xml = '<?xml version="1.0" encoding="UTF-8"?>\n' + serializeStandaloneSvg(svgEl);
  const blob = new Blob([xml], { type: 'image/svg+xml;charset=utf-8' });
  triggerDownload(blob, `tech-radar-${todayStamp()}.svg`);
}

export async function downloadRadarPng(svgEl: SVGSVGElement, bgColor: string): Promise<void> {
  const svgStr = serializeStandaloneSvg(svgEl);
  const svgBlob = new Blob([svgStr], { type: 'image/svg+xml;charset=utf-8' });
  const url = URL.createObjectURL(svgBlob);

  try {
    const img = await new Promise<HTMLImageElement>((resolve, reject) => {
      const i = new Image();
      i.onload = () => resolve(i);
      i.onerror = () => reject(new Error('SVGの画像変換に失敗しました'));
      i.src = url;
    });

    const size = 1520;
    const canvas = document.createElement('canvas');
    canvas.width = size;
    canvas.height = size;
    const ctx = canvas.getContext('2d');
    if (!ctx) throw new Error('Canvas 2D コンテキストが利用できません');

    ctx.fillStyle = bgColor || '#ffffff';
    ctx.fillRect(0, 0, size, size);
    ctx.drawImage(img, 0, 0, size, size);

    const pngBlob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/png'));
    if (!pngBlob) throw new Error('PNG生成に失敗しました');
    triggerDownload(pngBlob, `tech-radar-${todayStamp()}.png`);
  } finally {
    URL.revokeObjectURL(url);
  }
}

function escapeMdCell(s: string): string {
  return s.replace(/\|/g, '\\|').replace(/\r?\n/g, ' ');
}

export function buildMarkdownTable(items: TechItem[], h: ExportFormatHelpers): string {
  const header = '| 技術名 | 象限 | リング | 調査状況 | 票数 | タグ | 更新日 | Redmine |';
  const sep = '| --- | --- | --- | --- | ---: | --- | --- | --- |';
  const rows = items.map((it) => {
    const tags = (it.tags ?? []).map((t) => `#${t}`).join(' ');
    return `| ${escapeMdCell(it.name)} | ${escapeMdCell(h.quadrantName(it.quadrantId))} | ${escapeMdCell(h.ringName(it.ringId))} | ${escapeMdCell(h.statusLabel(it.investigationStatus))} | ${it.votes} | ${escapeMdCell(tags)} | ${h.formatDate(it.updatedOn)} | [#${it.id}](${it.redmineUrl}) |`;
  });
  return [header, sep, ...rows].join('\n');
}

function escapeCsvCell(s: string): string {
  if (/[",\r\n]/.test(s)) {
    return `"${s.replace(/"/g, '""')}"`;
  }
  return s;
}

export function downloadCsv(items: TechItem[], h: ExportFormatHelpers): void {
  const header = ['ID', '技術名', '象限', 'リング', '調査状況', 'Redmineステータス', '票数', 'タグ', '更新日', '概要', 'RedmineURL'];
  const lines = [header.map(escapeCsvCell).join(',')];
  for (const it of items) {
    lines.push(
      [
        String(it.id),
        it.name,
        h.quadrantName(it.quadrantId),
        h.ringName(it.ringId),
        h.statusLabel(it.investigationStatus),
        it.redmineStatusName,
        String(it.votes),
        (it.tags ?? []).join(';'),
        h.formatDate(it.updatedOn),
        it.summary,
        it.redmineUrl,
      ]
        .map(escapeCsvCell)
        .join(',')
    );
  }
  // Prepend UTF-8 BOM so Excel on Windows opens Japanese text cleanly.
  const blob = new Blob(['\uFEFF' + lines.join('\r\n')], { type: 'text/csv;charset=utf-8' });
  triggerDownload(blob, `tech-radar-${todayStamp()}.csv`);
}

export function buildRadarColorsYaml(theme: RadarTheme): string {
  const bgs = theme.ringBackgrounds.slice(0, 4).map((c) => `"${c}"`).join(', ');
  return [
    'server:',
    '  default_theme: "custom"',
    '  radar_colors:',
    `    ring_backgrounds: [${bgs}]`,
    `    ring_stroke: "${theme.ringStroke}"`,
    `    axis_stroke: "${theme.axisStroke}"`,
    `    label_color: "${theme.blipLabelColor}"`,
    `    investigated_fill: "${theme.investigatedFill}"`,
    `    investigated_stroke: "${theme.investigatedStroke}"`,
    `    investigating_fill: "${theme.investigatingFill}"`,
    `    investigating_stroke: "${theme.investigatingStroke}"`,
    `    uninvestigated_fill: "${theme.uninvestigatedFill}"`,
    `    uninvestigated_stroke: "${theme.uninvestigatedStroke}"`,
    `    selected_stroke: "${theme.selectedStroke}"`,
  ].join('\n');
}
