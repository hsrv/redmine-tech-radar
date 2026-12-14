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

function serializeStandaloneSvg(svgEl: SVGSVGElement): { xml: string; width: number; height: number } {
  const clone = svgEl.cloneNode(true) as SVGSVGElement;
  clone.setAttribute('xmlns', 'http://www.w3.org/2000/svg');

  const vb = svgEl.viewBox?.baseVal;
  const vbW = vb && vb.width > 0 ? vb.width : 760;
  const vbH = vb && vb.height > 0 ? vb.height : 760;
  const scale = 1520 / Math.max(vbW, vbH);
  const outW = Math.round(vbW * scale);
  const outH = Math.round(vbH * scale);

  clone.setAttribute('width', String(outW));
  clone.setAttribute('height', String(outH));

  return {
    xml: new XMLSerializer().serializeToString(clone),
    width: outW,
    height: outH,
  };
}

function utf8ToBase64(str: string): string {
  const bytes = new TextEncoder().encode(str);
  let binary = '';
  for (let i = 0; i < bytes.length; i++) {
    binary += String.fromCharCode(bytes[i]);
  }
  return btoa(binary);
}

export function downloadRadarSvg(svgEl: SVGSVGElement): void {
  const { xml } = serializeStandaloneSvg(svgEl);
  const fullXml = '<?xml version="1.0" encoding="UTF-8"?>\n' + xml;
  const blob = new Blob([fullXml], { type: 'image/svg+xml;charset=utf-8' });
  triggerDownload(blob, `tech-radar-${todayStamp()}.svg`);
}

export async function downloadRadarPng(svgEl: SVGSVGElement, bgColor: string): Promise<void> {
  const { xml, width, height } = serializeStandaloneSvg(svgEl);
  // Use data:image/svg+xml;base64 so strict CSP (img-src 'self' data:) never blocks image loading.
  const dataUrl = `data:image/svg+xml;base64,${utf8ToBase64(xml)}`;

  const img = await new Promise<HTMLImageElement>((resolve, reject) => {
    const i = new Image();
    i.onload = () => resolve(i);
    i.onerror = () => reject(new Error('SVGのPNG変換に失敗しました'));
    i.src = dataUrl;
  });

  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error('Canvas 2D コンテキストが利用できません');

  ctx.fillStyle = bgColor || '#ffffff';
  ctx.fillRect(0, 0, width, height);
  ctx.drawImage(img, 0, 0, width, height);

  const pngBlob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/png'));
  if (!pngBlob) throw new Error('PNGデータの生成に失敗しました');
  triggerDownload(pngBlob, `tech-radar-${todayStamp()}.png`);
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
