import type { RadarColors } from './types';

export interface RadarTheme {
  id: string;
  label: string;
  canvasBg: string;
  ringBackgrounds: string[];
  ringStroke: string;
  axisStroke: string;
  ringLabelColor: string;
  quadrantLabelColor: string;
  blipLabelColor: string;
  blipLabelHalo: string;
  investigatedFill: string;
  investigatedStroke: string;
  investigatingFill: string;
  investigatingStroke: string;
  uninvestigatedFill: string;
  uninvestigatedStroke: string;
  selectedStroke: string;
}

export const RADAR_THEMES: RadarTheme[] = [
  {
    id: 'default',
    label: 'スタンダード',
    canvasBg: '#ffffff',
    ringBackgrounds: ['#dbeafe', '#e2e8f0', '#f1f5f9', '#f8fafc', '#f8fafc', '#ffffff'],
    ringStroke: '#cbd5e1',
    axisStroke: '#94a3b8',
    ringLabelColor: '#475569',
    quadrantLabelColor: '#1e293b',
    blipLabelColor: '#0f172a',
    blipLabelHalo: '#ffffff',
    investigatedFill: '#10b981',
    investigatedStroke: '#065f46',
    investigatingFill: '#f59e0b',
    investigatingStroke: '#92400e',
    uninvestigatedFill: '#ffffff',
    uninvestigatedStroke: '#64748b',
    selectedStroke: '#2563eb',
  },
  {
    id: 'ocean',
    label: 'オーシャンブルー',
    canvasBg: '#f0f9ff',
    ringBackgrounds: ['#bae6fd', '#e0f2fe', '#f0f9ff', '#f8fafc', '#ffffff', '#ffffff'],
    ringStroke: '#7dd3fc',
    axisStroke: '#0284c7',
    ringLabelColor: '#0369a1',
    quadrantLabelColor: '#0c4a6e',
    blipLabelColor: '#0c4a6e',
    blipLabelHalo: '#f0f9ff',
    investigatedFill: '#0d9488',
    investigatedStroke: '#115e59',
    investigatingFill: '#f97316',
    investigatingStroke: '#9a3412',
    uninvestigatedFill: '#ffffff',
    uninvestigatedStroke: '#0369a1',
    selectedStroke: '#1d4ed8',
  },
  {
    id: 'forest',
    label: 'フォレストグリーン',
    canvasBg: '#f7fee7',
    ringBackgrounds: ['#bbf7d0', '#dcfce7', '#f0fdf4', '#f7fee7', '#ffffff', '#ffffff'],
    ringStroke: '#86efac',
    axisStroke: '#15803d',
    ringLabelColor: '#166534',
    quadrantLabelColor: '#14532d',
    blipLabelColor: '#14532d',
    blipLabelHalo: '#f7fee7',
    investigatedFill: '#16a34a',
    investigatedStroke: '#14532d',
    investigatingFill: '#eab308',
    investigatingStroke: '#854d0e',
    uninvestigatedFill: '#ffffff',
    uninvestigatedStroke: '#4d7c0f',
    selectedStroke: '#0f766e',
  },
  {
    id: 'monochrome',
    label: 'モノクローム',
    canvasBg: '#ffffff',
    ringBackgrounds: ['#d4d4d8', '#e4e4e7', '#f4f4f5', '#fafafa', '#ffffff', '#ffffff'],
    ringStroke: '#a1a1aa',
    axisStroke: '#52525b',
    ringLabelColor: '#3f3f46',
    quadrantLabelColor: '#18181b',
    blipLabelColor: '#18181b',
    blipLabelHalo: '#ffffff',
    investigatedFill: '#18181b',
    investigatedStroke: '#09090b',
    investigatingFill: '#71717a',
    investigatingStroke: '#27272a',
    uninvestigatedFill: '#ffffff',
    uninvestigatedStroke: '#52525b',
    selectedStroke: '#2563eb',
  },
  {
    id: 'dark',
    label: 'ダークスレート',
    canvasBg: '#0f172a',
    ringBackgrounds: ['#1e3a5f', '#1e293b', '#172033', '#0f172a', '#0b1120', '#090d16'],
    ringStroke: '#334155',
    axisStroke: '#64748b',
    ringLabelColor: '#94a3b8',
    quadrantLabelColor: '#e2e8f0',
    blipLabelColor: '#f8fafc',
    blipLabelHalo: '#0f172a',
    investigatedFill: '#34d399',
    investigatedStroke: '#a7f3d0',
    investigatingFill: '#fbbf24',
    investigatingStroke: '#fef3c7',
    uninvestigatedFill: '#0f172a',
    uninvestigatedStroke: '#94a3b8',
    selectedStroke: '#38bdf8',
  },
];

export function resolveRadarTheme(themeId: string, custom?: RadarColors): RadarTheme {
  const base = RADAR_THEMES.find((t) => t.id === themeId) ?? RADAR_THEMES[0];
  if (!custom || themeId !== 'custom') {
    return base;
  }
  return {
    ...base,
    id: 'custom',
    label: 'カスタム（設定ファイル）',
    ringBackgrounds:
      custom.ringBackgrounds && custom.ringBackgrounds.length > 0
        ? custom.ringBackgrounds
        : base.ringBackgrounds,
    ringStroke: custom.ringStroke || base.ringStroke,
    axisStroke: custom.axisStroke || base.axisStroke,
    ringLabelColor: custom.labelColor || base.ringLabelColor,
    quadrantLabelColor: custom.labelColor || base.quadrantLabelColor,
    blipLabelColor: custom.labelColor || base.blipLabelColor,
    investigatedFill: custom.investigatedFill || base.investigatedFill,
    investigatedStroke: custom.investigatedStroke || base.investigatedStroke,
    investigatingFill: custom.investigatingFill || base.investigatingFill,
    investigatingStroke: custom.investigatingStroke || base.investigatingStroke,
    uninvestigatedFill: custom.uninvestigatedFill || base.uninvestigatedFill,
    uninvestigatedStroke: custom.uninvestigatedStroke || base.uninvestigatedStroke,
    selectedStroke: custom.selectedStroke || base.selectedStroke,
  };
}
