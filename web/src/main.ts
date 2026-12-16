import './style.css';
import { createItem, fetchItemDetail, fetchRadar, refreshRadarCache, voteItem } from './api';
import { buildMarkdownTable, buildRadarColorsYaml, downloadCsv, downloadRadarPng, downloadRadarSvg, downloadSearchSkillMarkdown, downloadSkillMarkdown } from './export';
import { detectInitialLang, getMessages, saveLang, type Lang, type Messages } from './i18n';
import { escapeHtml, renderSafeMarkup } from './markdown';
import { renderRadarSvg } from './radarSvg';
import { RADAR_THEMES, resolveRadarTheme, type RadarTheme } from './themes';
import type { InvestigationStatus, Movement, RadarPayload, TechItem, TechItemDetail } from './types';

const THEME_STORAGE_KEY = 'redmine-tech-radar-theme';
const UI_THEME_STORAGE_KEY = 'redmine-tech-radar-ui-theme';
const VOTED_STORAGE_KEY = 'redmine-tech-radar-voted-ids';

type SortOrder = 'updated' | 'votes' | 'name';
type UiTheme = 'light' | 'dark';

interface AppState {
  data: RadarPayload | null;
  loading: boolean;
  error: string | null;
  lang: Lang;
  uiTheme: UiTheme;
  query: string;
  statusFilter: InvestigationStatus | 'all';
  quadrantFilter: string;
  ringFilter: string;
  tagFilter: string;
  sortOrder: SortOrder;
  showArchived: boolean;
  themeId: string;
  liveThemeOverride: RadarTheme | null;
  colorPickerOpen: boolean;
  menuOpen: boolean;
  zoomedQuadrantId: string | null;
  selectedId: number | null;
  selectedDetail: TechItemDetail | null;
  detailLoading: boolean;
  votingId: number | null;
  votedIds: Set<number>;
  createModalOpen: boolean;
  createMode: 'pain' | 'tech';
  createError: string | null;
  creating: boolean;
}

function detectInitialUiTheme(): UiTheme {
  try {
    const saved = localStorage.getItem(UI_THEME_STORAGE_KEY);
    if (saved === 'dark' || saved === 'light') return saved;
  } catch {
    // ignore
  }
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
}

function applyUiTheme(uiTheme: UiTheme): void {
  document.documentElement.dataset.uiTheme = uiTheme;
  try {
    localStorage.setItem(UI_THEME_STORAGE_KEY, uiTheme);
  } catch {
    // ignore
  }
}

function loadVotedIds(): Set<number> {
  try {
    const raw = localStorage.getItem(VOTED_STORAGE_KEY);
    if (!raw) return new Set();
    const arr = JSON.parse(raw);
    if (Array.isArray(arr)) {
      return new Set(arr.filter((v): v is number => typeof v === 'number'));
    }
  } catch {
    // ignore
  }
  return new Set();
}

function saveVotedIds(ids: Set<number>): void {
  try {
    localStorage.setItem(VOTED_STORAGE_KEY, JSON.stringify([...ids]));
  } catch {
    // ignore
  }
}

function parseInitialURLParams(): {
  query: string;
  status: InvestigationStatus | 'all';
  quadrant: string;
  ring: string;
  tag: string;
  itemId: number | null;
} {
  const params = new URLSearchParams(window.location.search);
  const rawStatus = params.get('status') ?? 'all';
  const status: InvestigationStatus | 'all' =
    rawStatus === 'investigated' || rawStatus === 'investigating' || rawStatus === 'uninvestigated'
      ? rawStatus
      : 'all';
  const rawItem = Number(params.get('item'));
  return {
    query: params.get('q') ?? '',
    status,
    quadrant: params.get('quadrant') ?? 'all',
    ring: params.get('ring') ?? 'all',
    tag: params.get('tag') ?? 'all',
    itemId: Number.isInteger(rawItem) && rawItem > 0 ? rawItem : null,
  };
}

const initialParams = parseInitialURLParams();

const state: AppState = {
  data: null,
  loading: true,
  error: null,
  lang: detectInitialLang(),
  uiTheme: detectInitialUiTheme(),
  query: initialParams.query,
  statusFilter: initialParams.status,
  quadrantFilter: initialParams.quadrant,
  ringFilter: initialParams.ring,
  tagFilter: initialParams.tag,
  sortOrder: 'updated',
  showArchived: false,
  themeId: localStorage.getItem(THEME_STORAGE_KEY) || '',
  liveThemeOverride: null,
  colorPickerOpen: false,
  menuOpen: false,
  zoomedQuadrantId: initialParams.quadrant !== 'all' ? initialParams.quadrant : null,
  selectedId: null,
  selectedDetail: null,
  detailLoading: false,
  votingId: null,
  votedIds: loadVotedIds(),
  createModalOpen: false,
  createMode: 'pain',
  createError: null,
  creating: false,
};

applyUiTheme(state.uiTheme);
document.documentElement.lang = state.lang;

const appRoot = document.getElementById('app')!;
let toastTimer: number | null = null;
let detailRequestSeq = 0;

function msg(): Messages {
  return getMessages(state.lang);
}

function showToast(text: string): void {
  const el = document.getElementById('app-toast')!;
  el.textContent = text;
  el.classList.add('is-visible');
  if (toastTimer !== null) window.clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => {
    el.classList.remove('is-visible');
    toastTimer = null;
  }, 1800);
}

function syncUrlParams(push = false): void {
  const params = new URLSearchParams();
  if (state.query.trim()) params.set('q', state.query.trim());
  if (state.statusFilter !== 'all') params.set('status', state.statusFilter);
  if (state.quadrantFilter !== 'all') params.set('quadrant', state.quadrantFilter);
  if (state.ringFilter !== 'all') params.set('ring', state.ringFilter);
  if (state.tagFilter !== 'all') params.set('tag', state.tagFilter);
  if (state.selectedId !== null) params.set('item', String(state.selectedId));

  const qs = params.toString();
  const nextUrl = `${window.location.pathname}${qs ? '?' + qs : ''}`;
  if (push) {
    window.history.pushState({ itemId: state.selectedId }, '', nextUrl);
  } else {
    window.history.replaceState({ itemId: state.selectedId }, '', nextUrl);
  }
}

function normalizeText(s: string): string {
  return s.toLowerCase().replace(/[\s\-_./()（）]+/g, '');
}

function getActiveItems(): TechItem[] {
  return (state.data?.items ?? []).filter((i) => !i.archived);
}

function getArchivedItems(): TechItem[] {
  return (state.data?.items ?? []).filter((i) => i.archived);
}

function getAllTags(): string[] {
  if (!state.data) return [];
  const set = new Set<string>();
  for (const item of state.data.items) {
    if (item.archived && !state.showArchived) continue;
    for (const t of item.tags ?? []) {
      set.add(t);
    }
  }
  return [...set].sort((a, b) => a.localeCompare(b));
}

function matchesSearchAndFilters(item: TechItem, ignoreStatusForArchive = false): boolean {
  const q = state.query.trim().toLowerCase();
  const qNorm = normalizeText(q);

  if (!ignoreStatusForArchive && state.statusFilter !== 'all' && item.investigationStatus !== state.statusFilter) {
    return false;
  }
  if (state.quadrantFilter !== 'all' && item.quadrantId !== state.quadrantFilter) {
    return false;
  }
  if (state.ringFilter !== 'all' && item.ringId !== state.ringFilter) {
    return false;
  }
  if (state.tagFilter !== 'all' && !(item.tags ?? []).includes(state.tagFilter)) {
    return false;
  }
  if (q) {
    const hay = `${item.name} ${item.summary} ${(item.tags ?? []).join(' ')}`.toLowerCase();
    const nameNorm = normalizeText(item.name);
    if (!hay.includes(q) && (!qNorm || !nameNorm.includes(qNorm))) {
      return false;
    }
  }
  return true;
}

function sortItems(list: TechItem[]): TechItem[] {
  if (state.sortOrder === 'votes') {
    list.sort((a, b) => b.votes - a.votes || b.updatedOn.localeCompare(a.updatedOn));
  } else if (state.sortOrder === 'name') {
    list.sort((a, b) => a.name.localeCompare(b.name));
  } else {
    list.sort((a, b) => b.updatedOn.localeCompare(a.updatedOn));
  }
  return list;
}

function getFilteredItems(): TechItem[] {
  return sortItems(getActiveItems().filter((item) => matchesSearchAndFilters(item, false)));
}

function getMatchedArchivedItems(): TechItem[] {
  const hasQuery = state.query.trim().length > 0;
  if (!state.showArchived && !hasQuery) return [];
  return sortItems(getArchivedItems().filter((item) => matchesSearchAndFilters(item, true)));
}

function findPotentialDuplicates(inputName: string): TechItem[] {
  if (!state.data) return [];
  const norm = normalizeText(inputName.trim());
  if (norm.length < 2) return [];

  return state.data.items
    .filter((it) => {
      const itemNorm = normalizeText(it.name);
      return itemNorm.includes(norm) || norm.includes(itemNorm);
    })
    .slice(0, 5);
}

function statusLabel(status: InvestigationStatus): string {
  const m = msg();
  if (state.lang === 'en') {
    if (status === 'investigated') return m.statusInvestigated;
    if (status === 'investigating') return m.statusInvestigating;
    return m.statusUninvestigated;
  }
  const found = state.data?.statuses.find((s) => s.id === status);
  if (found) return found.label;
  if (status === 'investigated') return m.statusInvestigated;
  if (status === 'investigating') return m.statusInvestigating;
  return m.statusUninvestigated;
}

function themeDisplayName(id: string): string {
  const m = msg();
  switch (id) {
    case 'custom':
      return m.themeCustom;
    case 'ocean':
      return m.themeOcean;
    case 'forest':
      return m.themeForest;
    case 'monochrome':
      return m.themeMonochrome;
    case 'dark':
      return m.themeDark;
    case 'default':
    default:
      return m.themeDefault;
  }
}

function ringName(ringId: string): string {
  return state.data?.rings.find((r) => r.id === ringId)?.name ?? ringId;
}

function quadrantName(quadrantId: string): string {
  return state.data?.quadrants.find((q) => q.id === quadrantId)?.name ?? quadrantId;
}

function formatDate(iso: string): string {
  if (!iso) return '-';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '-';
  const locale = state.lang === 'ja' ? 'ja-JP' : 'en-US';
  return d.toLocaleDateString(locale, { year: 'numeric', month: '2-digit', day: '2-digit' });
}

function movementBadgeHtml(m: Movement, isNew: boolean, isRecentlyUpdated: boolean): string {
  const t = msg();
  const parts: string[] = [];
  if (isNew || m === 'new') {
    parts.push('<span class="badge-new">NEW</span>');
  } else if (isRecentlyUpdated) {
    parts.push('<span class="badge-updated">UPDATED</span>');
  }
  if (m === 'up') {
    parts.push(`<span class="badge-up" title="${escapeHtml(t.moveUp)}">▲${escapeHtml(t.moveUp)}</span>`);
  } else if (m === 'down') {
    parts.push(`<span class="badge-down" title="${escapeHtml(t.moveDown)}">▼${escapeHtml(t.moveDown)}</span>`);
  }
  return parts.join(' ');
}

function highlightRadarBlip(id: number | null): void {
  document.querySelectorAll<SVGGElement>('.radar-blip').forEach((g) => {
    g.classList.toggle('is-hovered', id !== null && Number(g.dataset.blipId) === id);
  });
}

function buildShell(): void {
  appRoot.innerHTML = `
    <header class="app-header">
      <div class="header-left">
        <span class="brand-mark" id="brand-mark" aria-hidden="true">◎</span>
        <h1 class="app-title" id="app-title">Redmine Tech Radar</h1>
        <span class="demo-badge" id="demo-badge" style="display:none">DEMO</span>
        <div class="header-progress" id="header-progress" style="display:none"></div>
        <span class="user-pill" id="current-user-pill" style="display:none"></span>
      </div>
      <div class="header-actions">
        <div class="menu-wrap">
          <button class="btn" id="btn-menu" type="button" aria-haspopup="true" aria-expanded="false">
            <span id="btn-menu-label"></span>
            <span class="muted" aria-hidden="true">▾</span>
          </button>
          <div class="menu-popover" id="menu-popover" role="menu">
            <div class="menu-group">
              <div class="menu-section-label" id="menu-sec-export"></div>
              <div class="menu-grid-2">
                <button class="menu-tile" id="btn-export-png" type="button" role="menuitem"></button>
                <button class="menu-tile" id="btn-export-svg" type="button" role="menuitem"></button>
                <button class="menu-tile" id="btn-export-md" type="button" role="menuitem"></button>
                <button class="menu-tile" id="btn-export-csv" type="button" role="menuitem"></button>
              </div>
            </div>
            <div class="menu-divider"></div>
            <div class="menu-group">
              <div class="menu-section-label" id="menu-sec-skill"></div>
              <div class="menu-grid-2">
                <button class="menu-tile" id="btn-get-search-skill" type="button" role="menuitem"></button>
                <button class="menu-tile" id="btn-get-skill" type="button" role="menuitem"></button>
              </div>
            </div>
            <div class="menu-divider"></div>
            <div class="menu-group">
              <div class="menu-section-label" id="menu-sec-display"></div>
              <div class="menu-row">
                <span id="lbl-appearance"></span>
                <div class="menu-seg">
                  <button class="menu-seg-btn" id="btn-ui-light" type="button"></button>
                  <button class="menu-seg-btn" id="btn-ui-dark" type="button"></button>
                </div>
              </div>
              <div class="menu-row">
                <span id="lbl-language"></span>
                <div class="menu-seg">
                  <button class="menu-seg-btn" id="btn-lang-ja" type="button">日本語</button>
                  <button class="menu-seg-btn" id="btn-lang-en" type="button">EN</button>
                </div>
              </div>
              <div class="menu-row">
                <span id="theme-picker-label"></span>
                <div class="menu-palette-ctrl">
                  <select id="theme-select"></select>
                  <button class="btn btn-sm" id="btn-toggle-picker" type="button"></button>
                </div>
              </div>
            </div>
            <div class="menu-divider"></div>
            <button class="menu-reload-btn" id="btn-refresh" type="button" role="menuitem"></button>
          </div>
        </div>
        <button class="btn btn-primary" id="btn-open-create" type="button" style="display:none"></button>
      </div>
    </header>

    <div id="global-error" style="max-width:1480px;margin:8px auto 0;padding:0 28px;display:none"></div>

    <main class="layout">
      <aside class="sidebar">
        <input
          id="search-input"
          class="search-input"
          type="search"
          autocomplete="off"
        />
        <div class="quick-presets" id="quick-presets"></div>
        <div class="status-chips" id="status-chips"></div>
        <div class="filter-strip">
          <select id="quadrant-filter" class="select-pill"></select>
          <select id="ring-filter" class="select-pill"></select>
        </div>
        <div class="filter-strip">
          <select id="tag-filter" class="select-pill"></select>
          <select id="sort-select" class="select-pill"></select>
        </div>
        <div class="list-meta">
          <span class="list-meta-left">
            <span id="result-count"></span>
            <button type="button" class="btn-clear-filters" id="btn-clear-filters" style="display:none"></button>
          </span>
          <span id="fetched-at"></span>
        </div>
        <div class="archive-toggle-row" id="archive-toggle-row" style="display:none">
          <label class="archive-toggle-label">
            <input type="checkbox" id="chk-show-archived" />
            <span id="lbl-show-archived"></span>
          </label>
        </div>
        <div class="item-list" id="item-list"></div>
      </aside>

      <section class="radar-stage">
        <div class="stage-header">
          <div id="zoom-controls"></div>
          <div class="legend-items" id="legend-items">
            <span class="legend-item"><span class="legend-dot circle" id="legend-dot-investigated"></span><span id="legend-text-investigated"></span></span>
            <span class="legend-item"><span class="legend-dot diamond" id="legend-dot-investigating"></span><span id="legend-text-investigating"></span></span>
            <span class="legend-item"><span class="legend-dot hollow" id="legend-dot-uninvestigated"></span><span id="legend-text-uninvestigated"></span></span>
          </div>
        </div>

        <div id="color-picker-panel" class="color-picker-panel" style="display:none"></div>
        <div class="radar-canvas" id="radar-canvas"></div>
      </section>
    </main>

    <div class="tooltip" id="radar-tooltip"></div>
    <div class="toast" id="app-toast" role="status" aria-live="polite"></div>

    <div class="drawer-backdrop" id="detail-drawer-backdrop">
      <div class="drawer" role="dialog" aria-modal="true" aria-labelledby="drawer-title">
        <div class="drawer-header">
          <div>
            <h2 id="drawer-title" style="margin:0;font-size:1.15rem"></h2>
            <div id="drawer-subtitle" class="muted" style="font-size:0.78rem;margin-top:3px"></div>
          </div>
          <div style="display:flex;gap:6px;align-items:center">
            <button class="btn btn-sm" id="btn-copy-link" type="button"></button>
            <button class="btn btn-sm" id="btn-close-drawer" type="button"></button>
          </div>
        </div>
        <div class="drawer-body" id="drawer-body"></div>
        <div class="drawer-footer">
          <div id="drawer-vote-slot"></div>
          <a id="drawer-redmine-link" class="btn btn-primary" href="#" target="_blank" rel="noopener noreferrer"></a>
        </div>
      </div>
    </div>

    <div class="modal-backdrop" id="create-modal-backdrop">
      <div class="modal" role="dialog" aria-modal="true" aria-labelledby="create-modal-title">
        <div class="modal-header">
          <h2 id="create-modal-title" style="margin:0;font-size:1.05rem"></h2>
          <button class="btn btn-sm" id="btn-close-modal" type="button"></button>
        </div>
        <form class="modal-body" id="create-form">
          <div class="create-mode-tabs" role="tablist">
            <button type="button" class="create-mode-tab is-active" id="tab-create-pain" role="tab" aria-selected="true"></button>
            <button type="button" class="create-mode-tab" id="tab-create-tech" role="tab" aria-selected="false"></button>
          </div>
          <div id="create-error" class="error-banner" style="display:none"></div>
          <div class="form-field" id="field-wrap-reason">
            <label for="input-reason" id="lbl-reason"></label>
            <textarea id="input-reason" name="reason" rows="3" maxlength="2000"></textarea>
          </div>
          <div class="form-field" id="field-wrap-tech-name">
            <label for="input-tech-name" id="lbl-tech-name"></label>
            <input id="input-tech-name" name="name" type="text" maxlength="120" />
          </div>
          <div id="dup-warning-box" class="dup-warning" style="display:none"></div>
          <div class="form-field">
            <label for="input-quadrant" id="lbl-quadrant"></label>
            <select id="input-quadrant" name="quadrantId"></select>
          </div>
          <div class="form-field">
            <label for="input-ref-url" id="lbl-ref-url"></label>
            <input id="input-ref-url" name="referenceUrl" type="url" maxlength="500" placeholder="https://..." />
          </div>
          <div class="form-field">
            <label for="input-requester" id="lbl-requester"></label>
            <input id="input-requester" name="requester" type="text" maxlength="60" />
          </div>
          <div style="display:flex;justify-content:flex-end;gap:8px;margin-top:4px">
            <button class="btn" id="btn-cancel-create" type="button"></button>
            <button class="btn btn-primary" id="btn-submit-create" type="submit"></button>
          </div>
        </form>
      </div>
    </div>
  `;

  applyStaticTranslations();
  bindEvents();
}

function applyStaticTranslations(): void {
  const t = msg();
  document.documentElement.lang = state.lang;

  document.getElementById('btn-menu-label')!.textContent = t.menuBtn;
  document.getElementById('menu-sec-export')!.textContent = t.menuSectionExport;
  document.getElementById('menu-sec-skill')!.textContent = t.menuSectionSkill;
  document.getElementById('menu-sec-display')!.textContent = t.menuSectionDisplay;
  document.getElementById('lbl-appearance')!.textContent = t.appearanceLabel;
  document.getElementById('lbl-language')!.textContent = t.languageLabel;

  const btnLight = document.getElementById('btn-ui-light')!;
  const btnDark = document.getElementById('btn-ui-dark')!;
  btnLight.textContent = t.uiThemeLight;
  btnDark.textContent = t.uiThemeDark;
  btnLight.classList.toggle('is-active', state.uiTheme === 'light');
  btnDark.classList.toggle('is-active', state.uiTheme === 'dark');

  document.getElementById('btn-lang-ja')!.classList.toggle('is-active', state.lang === 'ja');
  document.getElementById('btn-lang-en')!.classList.toggle('is-active', state.lang === 'en');

  document.getElementById('btn-get-search-skill')!.textContent = t.skillSearchShort;
  document.getElementById('btn-get-skill')!.textContent = t.skillSubmitShort;
  document.getElementById('btn-refresh')!.textContent = t.refresh;
  document.getElementById('btn-open-create')!.textContent = t.newRequest;

  const searchInput = document.getElementById('search-input') as HTMLInputElement;
  searchInput.placeholder = t.searchPlaceholder;

  const sortSelect = document.getElementById('sort-select') as HTMLSelectElement;
  sortSelect.innerHTML = `
    <option value="updated"${state.sortOrder === 'updated' ? ' selected' : ''}>${escapeHtml(t.sortUpdated)}</option>
    <option value="votes"${state.sortOrder === 'votes' ? ' selected' : ''}>${escapeHtml(t.sortVotes)}</option>
    <option value="name"${state.sortOrder === 'name' ? ' selected' : ''}>${escapeHtml(t.sortName)}</option>
  `;

  document.getElementById('legend-text-investigated')!.textContent = statusLabel('investigated');
  document.getElementById('legend-text-investigating')!.textContent = statusLabel('investigating');
  document.getElementById('legend-text-uninvestigated')!.textContent = statusLabel('uninvestigated');

  document.getElementById('theme-picker-label')!.textContent = t.paletteLabel;
  document.getElementById('btn-toggle-picker')!.textContent = t.customizeShort;
  document.getElementById('btn-export-svg')!.textContent = t.exportSvgShort;
  document.getElementById('btn-export-png')!.textContent = t.exportPngShort;
  document.getElementById('btn-export-md')!.textContent = t.exportMdShort;
  document.getElementById('btn-export-csv')!.textContent = t.exportCsvShort;

  document.getElementById('btn-copy-link')!.textContent = t.copyUrl;
  document.getElementById('btn-close-drawer')!.textContent = t.close;
  document.getElementById('drawer-redmine-link')!.textContent = t.openInRedmine;

  document.getElementById('create-modal-title')!.textContent = t.modalCreateTitle;
  document.getElementById('tab-create-pain')!.textContent = t.createTabPain;
  document.getElementById('tab-create-tech')!.textContent = t.createTabTech;
  document.getElementById('btn-close-modal')!.textContent = t.close;
  (document.getElementById('input-tech-name') as HTMLInputElement).placeholder = t.fieldTechNamePh;
  document.getElementById('lbl-quadrant')!.textContent = t.fieldQuadrant;
  (document.getElementById('input-reason') as HTMLTextAreaElement).placeholder = t.fieldReasonPh;
  document.getElementById('lbl-ref-url')!.textContent = t.fieldRefUrl;
  document.getElementById('lbl-requester')!.textContent = t.fieldRequester;
  (document.getElementById('input-requester') as HTMLInputElement).placeholder = t.fieldRequesterPh;
  document.getElementById('btn-cancel-create')!.textContent = t.cancel;
  document.getElementById('btn-submit-create')!.textContent = state.creating ? t.submittingCreate : t.submitCreate;
  applyCreateModeUI();
}

function setMenuOpen(open: boolean): void {
  state.menuOpen = open;
  if (open) showTooltip(null);
  const pop = document.getElementById('menu-popover')!;
  const btn = document.getElementById('btn-menu')!;
  pop.classList.toggle('is-open', open);
  btn.setAttribute('aria-expanded', String(open));
}

function bindEvents(): void {
  document.getElementById('btn-menu')!.addEventListener('click', (e) => {
    e.stopPropagation();
    setMenuOpen(!state.menuOpen);
  });
  document.getElementById('menu-popover')!.addEventListener('click', (e) => {
    e.stopPropagation();
  });
  document.addEventListener('click', () => {
    if (state.menuOpen) setMenuOpen(false);
  });
  document.getElementById('radar-canvas')!.addEventListener('mouseleave', () => showTooltip(null));
  window.addEventListener('scroll', () => showTooltip(null), { passive: true });
  window.addEventListener('blur', () => showTooltip(null));

  const switchLang = (next: Lang) => {
    if (state.lang === next) return;
    state.lang = next;
    saveLang(state.lang);
    applyStaticTranslations();
    renderContent();
    renderDrawer();
  };
  document.getElementById('btn-lang-ja')!.addEventListener('click', () => switchLang('ja'));
  document.getElementById('btn-lang-en')!.addEventListener('click', () => switchLang('en'));

  const switchUiTheme = (next: UiTheme) => {
    if (state.uiTheme === next) return;
    state.uiTheme = next;
    applyUiTheme(state.uiTheme);
    if (!state.themeId || state.themeId === 'default' || state.themeId === 'dark') {
      state.themeId = state.uiTheme === 'dark' ? 'dark' : 'default';
      state.liveThemeOverride = null;
      localStorage.setItem(THEME_STORAGE_KEY, state.themeId);
    }
    applyStaticTranslations();
    renderContent();
  };
  document.getElementById('btn-ui-light')!.addEventListener('click', () => switchUiTheme('light'));
  document.getElementById('btn-ui-dark')!.addEventListener('click', () => switchUiTheme('dark'));

  document.getElementById('btn-get-search-skill')!.addEventListener('click', () => {
    setMenuOpen(false);
    if (state.data) {
      downloadSearchSkillMarkdown(state.data);
      showToast('redmine-tech-radar-search.zip');
    }
  });

  document.getElementById('btn-get-skill')!.addEventListener('click', () => {
    setMenuOpen(false);
    if (state.data) {
      downloadSkillMarkdown(state.data);
      showToast('redmine-tech-radar-submit.zip');
    }
  });

  const searchInput = document.getElementById('search-input') as HTMLInputElement;
  searchInput.value = state.query;
  searchInput.addEventListener('input', () => {
    state.query = searchInput.value;
    syncUrlParams();
    renderContent();
  });

  const qSelect = document.getElementById('quadrant-filter') as HTMLSelectElement;
  qSelect.addEventListener('change', () => {
    state.quadrantFilter = qSelect.value;
    state.zoomedQuadrantId = qSelect.value === 'all' ? null : qSelect.value;
    syncUrlParams();
    renderContent();
  });

  document.getElementById('btn-clear-filters')!.addEventListener('click', () => {
    state.query = '';
    state.statusFilter = 'all';
    state.quadrantFilter = 'all';
    state.ringFilter = 'all';
    state.tagFilter = 'all';
    state.zoomedQuadrantId = null;
    (document.getElementById('search-input') as HTMLInputElement).value = '';
    syncUrlParams();
    renderContent();
  });

  window.addEventListener('popstate', () => {
    const params = parseInitialURLParams();
    if (params.itemId === null) {
      if (state.selectedId !== null) closeDrawer(false);
      return;
    }
    if (params.itemId !== state.selectedId) {
      const target = state.data?.items.find((i) => i.id === params.itemId);
      if (target) void selectItem(target, false);
    }
  });

  const rSelect = document.getElementById('ring-filter') as HTMLSelectElement;
  rSelect.addEventListener('change', () => {
    state.ringFilter = rSelect.value;
    syncUrlParams();
    renderContent();
  });

  const tagSelect = document.getElementById('tag-filter') as HTMLSelectElement;
  tagSelect.addEventListener('change', () => {
    state.tagFilter = tagSelect.value;
    syncUrlParams();
    renderContent();
  });

  const sortSelect = document.getElementById('sort-select') as HTMLSelectElement;
  sortSelect.addEventListener('change', () => {
    state.sortOrder = sortSelect.value as SortOrder;
    renderContent();
  });

  const chkArchived = document.getElementById('chk-show-archived') as HTMLInputElement;
  chkArchived.addEventListener('change', () => {
    state.showArchived = chkArchived.checked;
    if (state.tagFilter !== 'all' && !getAllTags().includes(state.tagFilter)) {
      state.tagFilter = 'all';
      syncUrlParams();
    }
    renderContent();
  });

  const themeSelect = document.getElementById('theme-select') as HTMLSelectElement;
  themeSelect.addEventListener('change', () => {
    state.themeId = themeSelect.value;
    state.liveThemeOverride = null;
    localStorage.setItem(THEME_STORAGE_KEY, state.themeId);
    renderContent();
  });

  document.getElementById('btn-toggle-picker')!.addEventListener('click', () => {
    setMenuOpen(false);
    state.colorPickerOpen = !state.colorPickerOpen;
    if (state.colorPickerOpen && !state.liveThemeOverride) {
      const base = getActiveTheme();
      state.liveThemeOverride = { ...base, ringBackgrounds: [...base.ringBackgrounds] };
    }
    renderContent();
  });

  const buildExportOpts = () => {
    const t = msg();
    return {
      title: state.data?.nickname || state.data?.title || 'IT Trend Tech Radar',
      subtitle: state.zoomedQuadrantId ? quadrantName(state.zoomedQuadrantId) : undefined,
      theme: getActiveTheme(),
      statusLabels: {
        investigated: statusLabel('investigated'),
        investigating: statusLabel('investigating'),
        uninvestigated: statusLabel('uninvestigated'),
      },
      movementLabels: {
        up: t.moveUp,
        down: t.moveDown,
        newLabel: t.moveNew,
      },
    };
  };

  document.getElementById('btn-export-svg')!.addEventListener('click', () => {
    setMenuOpen(false);
    const svg = document.querySelector<SVGSVGElement>('#radar-canvas svg');
    if (svg) downloadRadarSvg(svg, buildExportOpts());
  });

  document.getElementById('btn-export-png')!.addEventListener('click', async () => {
    setMenuOpen(false);
    const svg = document.querySelector<SVGSVGElement>('#radar-canvas svg');
    if (!svg) return;
    showToast(msg().exportPngGenerating);
    try {
      await downloadRadarPng(svg, buildExportOpts());
    } catch (e) {
      state.error = e instanceof Error ? e.message : 'PNG export failed';
      renderContent();
    }
  });

  document.getElementById('btn-export-md')!.addEventListener('click', async () => {
    setMenuOpen(false);
    const t = msg();
    const md = buildMarkdownTable(getFilteredItems(), {
      quadrantName,
      ringName,
      statusLabel,
      formatDate,
      mdHeaders: t.mdHeaders,
      csvHeaders: t.csvHeaders,
    });
    try {
      await navigator.clipboard.writeText(md);
      showToast(t.copied);
    } catch {
      showToast(t.copyFailed);
    }
  });

  document.getElementById('btn-export-csv')!.addEventListener('click', () => {
    setMenuOpen(false);
    const t = msg();
    downloadCsv(getFilteredItems(), {
      quadrantName,
      ringName,
      statusLabel,
      formatDate,
      mdHeaders: t.mdHeaders,
      csvHeaders: t.csvHeaders,
    });
  });

  document.getElementById('btn-refresh')!.addEventListener('click', async () => {
    if (state.loading) return;
    setMenuOpen(false);
    const btn = document.getElementById('btn-refresh') as HTMLButtonElement;
    btn.disabled = true;
    try {
      await refreshRadarCache();
      await loadRadarData();
    } catch (e) {
      state.error = e instanceof Error ? e.message : 'Refresh failed';
      renderContent();
    } finally {
      btn.disabled = false;
    }
  });

  document.getElementById('btn-open-create')!.addEventListener('click', () => {
    openCreateModal(state.query.trim());
  });

  document.getElementById('btn-copy-link')!.addEventListener('click', async () => {
    const t = msg();
    try {
      await navigator.clipboard.writeText(window.location.href);
      showToast(t.copied);
    } catch {
      showToast(t.copyFailed);
    }
  });

  document.getElementById('btn-close-drawer')!.addEventListener('click', () => closeDrawer());
  document.getElementById('detail-drawer-backdrop')!.addEventListener('click', (e) => {
    if (e.target === e.currentTarget) closeDrawer();
  });

  document.getElementById('btn-close-modal')!.addEventListener('click', closeCreateModal);
  document.getElementById('btn-cancel-create')!.addEventListener('click', closeCreateModal);
  document.getElementById('create-modal-backdrop')!.addEventListener('click', (e) => {
    if (e.target === e.currentTarget) closeCreateModal();
  });

  const nameInput = document.getElementById('input-tech-name') as HTMLInputElement;
  nameInput.addEventListener('input', () => updateDuplicateHint(nameInput.value));

  document.getElementById('tab-create-pain')!.addEventListener('click', () => {
    state.createMode = 'pain';
    applyCreateModeUI();
    (document.getElementById('input-reason') as HTMLTextAreaElement).focus();
  });
  document.getElementById('tab-create-tech')!.addEventListener('click', () => {
    state.createMode = 'tech';
    applyCreateModeUI();
    nameInput.focus();
  });

  const createForm = document.getElementById('create-form') as HTMLFormElement;
  createForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    if (state.creating) return;

    const fd = new FormData(createForm);
    let techName = String(fd.get('name') ?? '').trim();
    const reasonText = String(fd.get('reason') ?? '').trim();
    if (!techName && state.createMode === 'pain' && reasonText) {
      const firstLine = reasonText.split(/\r?\n/)[0].trim();
      const short = [...firstLine].slice(0, 36).join('');
      techName = msg().painSubjectPrefix + short + ([...firstLine].length > 36 ? '…' : '');
    }

    state.creating = true;
    state.createError = null;
    updateCreateModalUI();

    try {
      const created = await createItem({
        name: techName,
        quadrantId: String(fd.get('quadrantId') ?? ''),
        reason: reasonText,
        referenceUrl: String(fd.get('referenceUrl') ?? '').trim(),
        requester: String(fd.get('requester') ?? '').trim(),
      });
      closeCreateModal();
      createForm.reset();
      await loadRadarData();
      await selectItem(created);
    } catch (err) {
      state.createError = err instanceof Error ? err.message : 'Failed to create issue';
      updateCreateModalUI();
    } finally {
      state.creating = false;
      updateCreateModalUI();
    }
  });

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      if (state.menuOpen) setMenuOpen(false);
      else if (state.createModalOpen) closeCreateModal();
      else if (state.selectedId !== null) closeDrawer();
    }
  });
}

function applyCreateModeUI(): void {
  const t = msg();
  const isPain = state.createMode === 'pain';
  const tabPain = document.getElementById('tab-create-pain');
  const tabTech = document.getElementById('tab-create-tech');
  if (tabPain && tabTech) {
    tabPain.classList.toggle('is-active', isPain);
    tabTech.classList.toggle('is-active', !isPain);
    tabPain.setAttribute('aria-selected', String(isPain));
    tabTech.setAttribute('aria-selected', String(!isPain));
  }

  const nameInput = document.getElementById('input-tech-name') as HTMLInputElement | null;
  const reasonInput = document.getElementById('input-reason') as HTMLTextAreaElement | null;
  const lblName = document.getElementById('lbl-tech-name');
  const lblReason = document.getElementById('lbl-reason');
  const wrapName = document.getElementById('field-wrap-tech-name');
  const wrapReason = document.getElementById('field-wrap-reason');
  const dupBox = document.getElementById('dup-warning-box');
  const form = document.getElementById('create-form');
  const errEl = document.getElementById('create-error');

  if (nameInput && reasonInput && lblName && lblReason) {
    nameInput.required = !isPain;
    reasonInput.required = isPain;
    lblName.textContent = isPain ? t.fieldTechNameOpt : t.fieldTechName;
    lblReason.textContent = isPain ? t.fieldReasonReq : t.fieldReason;
  }

  // Place the primary field first in DOM order depending on the selected tab.
  if (form && errEl && wrapName && wrapReason && dupBox) {
    if (isPain) {
      errEl.after(wrapReason, wrapName, dupBox);
    } else {
      errEl.after(wrapName, dupBox, wrapReason);
    }
  }
}

function openCreateModal(prefillName = ''): void {
  showTooltip(null);
  setMenuOpen(false);
  state.createModalOpen = true;
  state.createMode = prefillName ? 'tech' : 'pain';
  state.createError = null;

  const qSelect = document.getElementById('input-quadrant') as HTMLSelectElement;
  qSelect.innerHTML = (state.data?.quadrants ?? [])
    .map((q) => `<option value="${escapeHtml(q.id)}">${escapeHtml(q.name)}</option>`)
    .join('');

  const nameInput = document.getElementById('input-tech-name') as HTMLInputElement;
  const reasonInput = document.getElementById('input-reason') as HTMLTextAreaElement;
  if (prefillName) {
    nameInput.value = prefillName;
  }

  const reqInput = document.getElementById('input-requester') as HTMLInputElement;
  if (!reqInput.value && state.data?.currentUser) {
    reqInput.value = state.data.currentUser;
  }

  applyCreateModeUI();
  updateDuplicateHint(nameInput.value);
  updateCreateModalUI();
  setTimeout(() => (state.createMode === 'pain' ? reasonInput.focus() : nameInput.focus()), 30);
}

function closeCreateModal(): void {
  state.createModalOpen = false;
  state.createError = null;
  updateCreateModalUI();
}

function updateCreateModalUI(): void {
  const t = msg();
  const backdrop = document.getElementById('create-modal-backdrop')!;
  backdrop.classList.toggle('is-open', state.createModalOpen);

  const errEl = document.getElementById('create-error')!;
  if (state.createError) {
    errEl.textContent = state.createError;
    errEl.style.display = 'block';
  } else {
    errEl.style.display = 'none';
  }

  const submitBtn = document.getElementById('btn-submit-create') as HTMLButtonElement;
  submitBtn.disabled = state.creating;
  submitBtn.textContent = state.creating ? t.submittingCreate : t.submitCreate;
}

function updateDuplicateHint(inputVal: string): void {
  const t = msg();
  const box = document.getElementById('dup-warning-box')!;
  const matches = findPotentialDuplicates(inputVal);
  if (matches.length === 0) {
    box.style.display = 'none';
    box.innerHTML = '';
    return;
  }
  box.style.display = 'block';
  box.innerHTML = `
    <strong>${escapeHtml(t.dupWarningTitle)}</strong>
    <div class="dup-list">
      ${matches
        .map(
          (m) => `
          <button type="button" class="dup-link" data-dup-id="${m.id}">
            <span>${escapeHtml(m.name)}</span>
            <span class="status-badge status-${m.investigationStatus}">${escapeHtml(statusLabel(m.investigationStatus))}</span>
          </button>`
        )
        .join('')}
    </div>
  `;
  box.querySelectorAll<HTMLButtonElement>('[data-dup-id]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const id = Number(btn.dataset.dupId);
      const item = state.data?.items.find((i) => i.id === id);
      if (item) {
        closeCreateModal();
        void selectItem(item);
      }
    });
  });
}

async function handleVote(item: TechItem): Promise<void> {
  if (!state.data?.allowVote || state.votingId !== null || state.votedIds.has(item.id)) return;
  state.votingId = item.id;
  renderDrawer();
  try {
    const res = await voteItem(item.id);
    state.votedIds.add(item.id);
    if (!state.data.demoMode) {
      saveVotedIds(state.votedIds);
    }
    const target = state.data.items.find((i) => i.id === item.id);
    if (target) target.votes = res.votes;
    if (state.selectedDetail && state.selectedDetail.id === item.id) {
      state.selectedDetail.votes = res.votes;
    }
    showToast(msg().votedToast(res.votes));
    renderContent();
  } catch (e) {
    state.error = e instanceof Error ? e.message : 'Vote failed';
    renderContent();
  } finally {
    state.votingId = null;
    renderDrawer();
  }
}

async function selectItem(item: TechItem, pushHistory = true): Promise<void> {
  showTooltip(null);
  setMenuOpen(false);
  const prevId = state.selectedId;
  const reqSeq = ++detailRequestSeq;
  state.selectedId = item.id;
  state.selectedDetail = null;
  state.detailLoading = true;
  syncUrlParams(pushHistory && prevId !== item.id);
  renderContent();
  renderDrawer();
  document
    .querySelector<HTMLElement>(`#item-list [data-item-id="${item.id}"]`)
    ?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });

  try {
    const detail = await fetchItemDetail(item.id);
    if (reqSeq !== detailRequestSeq || state.selectedId !== item.id) return;
    state.selectedDetail = detail;
  } catch {
    if (reqSeq !== detailRequestSeq || state.selectedId !== item.id) return;
    state.selectedDetail = {
      ...item,
      description: item.summary,
      journals: [],
      attachments: [],
      relations: [],
    };
  } finally {
    if (reqSeq !== detailRequestSeq || state.selectedId !== item.id) return;
    state.detailLoading = false;
    renderDrawer();
  }
}

function closeDrawer(syncUrl = true): void {
  detailRequestSeq++;
  state.selectedId = null;
  state.selectedDetail = null;
  state.detailLoading = false;
  if (syncUrl) syncUrlParams();
  renderContent();
  renderDrawer();
}

function renderDrawer(): void {
  const t = msg();
  const backdrop = document.getElementById('detail-drawer-backdrop')!;
  if (state.selectedId === null) {
    backdrop.classList.remove('is-open');
    return;
  }
  backdrop.classList.add('is-open');

  const item = state.selectedDetail ?? state.data?.items.find((i) => i.id === state.selectedId);
  if (!item) return;

  document.getElementById('drawer-title')!.textContent = item.name;
  document.getElementById('drawer-subtitle')!.textContent = t.ticketMeta(item.id, formatDate(item.updatedOn));

  const link = document.getElementById('drawer-redmine-link') as HTMLAnchorElement;
  link.href = item.redmineUrl;

  const voteSlot = document.getElementById('drawer-vote-slot')!;
  if (state.data?.allowVote) {
    const voted = state.votedIds.has(item.id);
    const busy = state.votingId === item.id;
    voteSlot.innerHTML = `
      <button type="button" class="vote-btn${voted ? ' is-voted' : ''}" id="btn-drawer-vote" ${voted || busy ? 'disabled' : ''}>
        ${escapeHtml(voted ? t.votedBtn(item.votes) : t.voteBtn(item.votes))}
      </button>
    `;
    document.getElementById('btn-drawer-vote')?.addEventListener('click', () => void handleVote(item));
  } else {
    voteSlot.innerHTML = `<span class="muted" style="font-size:0.78rem">${escapeHtml(t.editOnRedmineHint)}</span>`;
  }

  const body = document.getElementById('drawer-body')!;
  if (state.detailLoading) {
    body.innerHTML = `<p class="muted">${escapeHtml(t.loadingDetail)}</p>`;
    return;
  }

  const detail = state.selectedDetail;
  const format = state.data?.textFormatting ?? 'auto';
  const tagsHtml = (item.tags ?? [])
    .map((tag) => `<button type="button" class="tag-pill" data-drawer-tag="${escapeHtml(tag)}">#${escapeHtml(tag)}</button>`)
    .join('');

  const journalsHtml =
    detail && detail.journals.length > 0
      ? `
        <div class="journals-section">
          <h3 style="margin:0 0 10px;font-size:0.92rem">${escapeHtml(t.journalsTitle(detail.journals.length))}</h3>
          ${detail.journals
            .map(
              (j) => `
              <div class="journal-card">
                <div class="journal-meta">
                  <strong>${escapeHtml(j.author || t.unknownAuthor)}</strong>
                  <span>${escapeHtml(formatDate(j.createdOn))}</span>
                </div>
                <div class="md-content">${renderSafeMarkup(j.notes, format, detail.attachments)}</div>
              </div>`
            )
            .join('')}
        </div>`
      : '';

  const attachmentsHtml =
    detail && detail.attachments && detail.attachments.length > 0
      ? `
        <div class="attachments-section">
          <h3 style="margin:0 0 8px;font-size:0.92rem">${escapeHtml(t.attachmentsTitle(detail.attachments.length))}</h3>
          ${detail.attachments
            .map(
              (a) => `
              <a class="attachment-item" href="${escapeHtml(a.url)}" target="_blank" rel="noopener noreferrer">
                <div>
                  <div style="font-weight:600">${escapeHtml(a.filename)}</div>
                  ${a.description ? `<div class="attachment-meta">${escapeHtml(a.description)}</div>` : ''}
                </div>
                <div class="attachment-meta" style="text-align:right;white-space:nowrap">
                  <div>${escapeHtml(formatFileSize(a.filesize))}</div>
                  <div>${escapeHtml(a.author || '')}</div>
                </div>
              </a>`
            )
            .join('')}
        </div>`
      : '';

  const relationsHtml =
    detail && detail.relations && detail.relations.length > 0
      ? `
        <div class="attachments-section">
          <h3 style="margin:0 0 8px;font-size:0.92rem">${escapeHtml(t.relationsTitle(detail.relations.length))}</h3>
          ${detail.relations
            .map((rel) => {
              const titleText = rel.name ? `#${rel.id} ${rel.name}` : `#${rel.id}`;
              if (rel.inRadar) {
                return `
                  <button type="button" class="attachment-item" style="width:100%;text-align:left;cursor:pointer" data-rel-radar-id="${rel.id}">
                    <div>
                      <div style="font-weight:600">${escapeHtml(titleText)}</div>
                      <div class="attachment-meta">${escapeHtml(rel.relationType || 'relates')} · ${escapeHtml(t.relationInRadar)}</div>
                    </div>
                    <div style="display:flex;gap:6px;align-items:center">
                      ${rel.ringId ? `<span class="ring-pill">${escapeHtml(ringName(rel.ringId))}</span>` : ''}
                      ${rel.investigationStatus ? `<span class="status-badge status-${rel.investigationStatus}">${escapeHtml(statusLabel(rel.investigationStatus))}</span>` : ''}
                    </div>
                  </button>`;
              }
              return `
                <a class="attachment-item" href="${escapeHtml(rel.redmineUrl)}" target="_blank" rel="noopener noreferrer">
                  <div>
                    <div style="font-weight:600">${escapeHtml(titleText)}</div>
                    <div class="attachment-meta">${escapeHtml(rel.relationType || 'relates')} · ${escapeHtml(t.relationExternal)}</div>
                  </div>
                  <span class="attachment-meta">↗</span>
                </a>`;
            })
            .join('')}
        </div>`
      : '';

  body.innerHTML = `
    <div class="meta-grid">
      ${item.archived ? `<span class="badge-archived">${escapeHtml(t.archivedBadge)}</span>` : ''}
      <span class="status-badge status-${item.investigationStatus}">${escapeHtml(statusLabel(item.investigationStatus))} (${escapeHtml(item.redmineStatusName)})</span>
      <span class="ring-pill">${escapeHtml(ringName(item.ringId))}</span>
      <span class="ring-pill">${escapeHtml(quadrantName(item.quadrantId))}</span>
      ${movementBadgeHtml(item.movement, item.isNew, item.isRecentlyUpdated)}
      ${detail?.assignedTo ? `<span class="ring-pill">${escapeHtml(t.assignee(detail.assignedTo))}</span>` : ''}
      ${tagsHtml}
    </div>
    <div class="md-content">${renderSafeMarkup(detail?.description ?? item.summary, format, detail?.attachments)}</div>
    ${attachmentsHtml}
    ${relationsHtml}
    ${journalsHtml}
  `;

  body.querySelectorAll<HTMLButtonElement>('[data-drawer-tag]').forEach((btn) => {
    btn.addEventListener('click', () => {
      state.tagFilter = btn.dataset.drawerTag ?? 'all';
      closeDrawer();
    });
  });

  body.querySelectorAll<HTMLButtonElement>('[data-rel-radar-id]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const targetId = Number(btn.dataset.relRadarId);
      const targetItem = state.data?.items.find((i) => i.id === targetId);
      if (targetItem) void selectItem(targetItem);
    });
  });
}

function showTooltip(item: TechItem | null, event?: MouseEvent): void {
  const tip = document.getElementById('radar-tooltip')!;
  if (!item || !event || state.menuOpen || state.createModalOpen || state.selectedId !== null) {
    tip.classList.remove('is-visible');
    return;
  }
  const t = msg();
  const moveStr =
    item.movement === 'up'
      ? ` · ▲${t.moveUp}`
      : item.movement === 'down'
      ? ` · ▼${t.moveDown}`
      : item.isNew
      ? ' · NEW'
      : '';
  const voteStr = item.votes > 0 ? ` · ${t.tooltipVotes(item.votes)}` : '';
  tip.innerHTML = `
    <div class="tooltip-title">${escapeHtml(item.name)}</div>
    <div class="tooltip-sub">${escapeHtml(ringName(item.ringId))} · ${escapeHtml(statusLabel(item.investigationStatus))}${escapeHtml(moveStr)}${escapeHtml(voteStr)}</div>
  `;
  tip.classList.add('is-visible');
  const tipW = tip.offsetWidth || 220;
  const tipH = tip.offsetHeight || 56;
  const margin = 12;
  let left = event.clientX + 14;
  let top = event.clientY + 14;
  if (left + tipW > window.innerWidth - margin) {
    left = Math.max(margin, event.clientX - tipW - 14);
  }
  if (top + tipH > window.innerHeight - margin) {
    top = Math.max(margin, event.clientY - tipH - 14);
  }
  tip.style.left = `${left}px`;
  tip.style.top = `${top}px`;
}

function renderHeaderProgress(): void {
  const el = document.getElementById('header-progress')!;
  const active = getActiveItems();
  if (!state.data || active.length === 0) {
    el.style.display = 'none';
    return;
  }
  const t = msg();
  const total = active.length;
  const done = active.filter((i) => i.investigationStatus === 'investigated').length;
  const wip = active.filter((i) => i.investigationStatus === 'investigating').length;
  const donePct = Math.round((done / total) * 100);
  const wipPct = Math.round((wip / total) * 100);

  el.style.display = 'inline-flex';
  el.innerHTML = `
    <span><strong>${total}</strong></span>
    <span class="progress-track">
      <span class="progress-seg-done" style="width:${donePct}%"></span>
      <span class="progress-seg-wip" style="width:${wipPct}%"></span>
    </span>
    <span>${escapeHtml(t.summaryRate(donePct))}</span>
  `;
}

function renderFilters(): void {
  if (!state.data) return;
  const t = msg();
  const active = getActiveItems();

  const counts = {
    all: active.length,
    investigated: active.filter((i) => i.investigationStatus === 'investigated').length,
    investigating: active.filter((i) => i.investigationStatus === 'investigating').length,
    uninvestigated: active.filter((i) => i.investigationStatus === 'uninvestigated').length,
  };

  const chipsEl = document.getElementById('status-chips')!;
  const presetsEl = document.getElementById('quick-presets')!;
  const primaryRing = state.data.rings[0];
  const isAdoptPreset = Boolean(primaryRing && state.ringFilter === primaryRing.id && state.statusFilter === 'all');
  const isHotPreset = state.statusFilter === 'uninvestigated' && state.sortOrder === 'votes' && state.ringFilter === 'all';
  presetsEl.innerHTML = `
    ${
      primaryRing
        ? `<button type="button" class="preset-btn${isAdoptPreset ? ' is-active' : ''}" id="preset-adopt">${escapeHtml(t.presetAdoptOnly(primaryRing.name))}</button>`
        : ''
    }
    <button type="button" class="preset-btn${isHotPreset ? ' is-active' : ''}" id="preset-hot-uninvestigated">${escapeHtml(t.presetHotUninvestigated)}</button>
  `;
  document.getElementById('preset-adopt')?.addEventListener('click', () => {
    if (!primaryRing) return;
    if (isAdoptPreset) {
      state.ringFilter = 'all';
    } else {
      state.ringFilter = primaryRing.id;
      state.statusFilter = 'all';
    }
    syncUrlParams();
    renderContent();
  });
  document.getElementById('preset-hot-uninvestigated')?.addEventListener('click', () => {
    if (isHotPreset) {
      state.statusFilter = 'all';
      state.sortOrder = 'updated';
    } else {
      state.statusFilter = 'uninvestigated';
      state.ringFilter = 'all';
      state.sortOrder = 'votes';
    }
    const sortEl = document.getElementById('sort-select') as HTMLSelectElement | null;
    if (sortEl) sortEl.value = state.sortOrder;
    syncUrlParams();
    renderContent();
  });
  const chipDefs: Array<{ id: InvestigationStatus | 'all'; label: string; count: number }> = [
    { id: 'all', label: t.all, count: counts.all },
    { id: 'investigated', label: statusLabel('investigated'), count: counts.investigated },
    { id: 'investigating', label: statusLabel('investigating'), count: counts.investigating },
    { id: 'uninvestigated', label: statusLabel('uninvestigated'), count: counts.uninvestigated },
  ];

  chipsEl.innerHTML = chipDefs
    .map(
      (c) => `
      <button type="button" class="chip${state.statusFilter === c.id ? ' is-active' : ''}" data-status="${c.id}">
        ${escapeHtml(c.label)} <span>${c.count}</span>
      </button>`
    )
    .join('');

  chipsEl.querySelectorAll<HTMLButtonElement>('[data-status]').forEach((btn) => {
    btn.addEventListener('click', () => {
      state.statusFilter = btn.dataset.status as InvestigationStatus | 'all';
      syncUrlParams();
      renderContent();
    });
  });

  const qSelect = document.getElementById('quadrant-filter') as HTMLSelectElement;
  qSelect.innerHTML =
    `<option value="all">${escapeHtml(t.allQuadrants)}</option>` +
    state.data.quadrants
      .map((q) => `<option value="${escapeHtml(q.id)}"${state.quadrantFilter === q.id ? ' selected' : ''}>${escapeHtml(q.name)}</option>`)
      .join('');

  const rSelect = document.getElementById('ring-filter') as HTMLSelectElement;
  rSelect.innerHTML =
    `<option value="all">${escapeHtml(t.allRings)}</option>` +
    state.data.rings
      .map((r) => `<option value="${escapeHtml(r.id)}"${state.ringFilter === r.id ? ' selected' : ''}>${escapeHtml(r.name)}</option>`)
      .join('');

  const allTags = getAllTags();
  if (state.tagFilter !== 'all' && !allTags.includes(state.tagFilter)) {
    state.tagFilter = 'all';
    syncUrlParams();
  }
  const tagSelect = document.getElementById('tag-filter') as HTMLSelectElement;
  tagSelect.innerHTML =
    `<option value="all">${escapeHtml(t.allTags(allTags.length))}</option>` +
    allTags
      .map((tag) => `<option value="${escapeHtml(tag)}"${state.tagFilter === tag ? ' selected' : ''}>#${escapeHtml(tag)}</option>`)
      .join('');
}

function renderContent(): void {
  const t = msg();
  const errBanner = document.getElementById('global-error')!;
  if (state.error) {
    errBanner.style.display = 'block';
    errBanner.innerHTML = `<div class="error-banner" style="display:flex;justify-content:space-between;align-items:center;gap:12px"><span>${escapeHtml(state.error)}</span><button type="button" class="btn btn-sm" id="btn-dismiss-error" aria-label="${escapeHtml(t.close)}">✕</button></div>`;
    document.getElementById('btn-dismiss-error')?.addEventListener('click', () => {
      state.error = null;
      renderContent();
    });
  } else {
    errBanner.style.display = 'none';
    errBanner.innerHTML = '';
  }

  if (!state.data) {
    if (state.loading) {
      document.getElementById('radar-canvas')!.innerHTML = `<div class="empty-box" style="margin:auto"><p class="muted">${escapeHtml(t.loadingDetail)}</p></div>`;
      document.getElementById('item-list')!.innerHTML = `<div class="empty-box"><p class="muted">${escapeHtml(t.loadingDetail)}</p></div>`;
    }
    return;
  }

  const displayTitle = state.data.nickname || state.data.title;
  document.title = displayTitle;
  const titleEl = document.getElementById('app-title')!;
  titleEl.textContent = displayTitle;
  if (state.data.nickname && state.data.nickname !== state.data.title) {
    titleEl.title = state.data.title;
  } else {
    titleEl.removeAttribute('title');
  }

  const brandEl = document.getElementById('brand-mark')!;
  if (state.data.icon) {
    if (state.data.iconIsImage) {
      brandEl.classList.add('is-image');
      brandEl.innerHTML = `<img src="${escapeHtml(state.data.icon)}" alt="" />`;
    } else {
      brandEl.classList.remove('is-image');
      brandEl.textContent = state.data.icon;
    }
  } else {
    brandEl.classList.remove('is-image');
    brandEl.textContent = '◎';
  }
  document.getElementById('demo-badge')!.style.display = state.data.demoMode ? 'inline-block' : 'none';
  document.getElementById('btn-open-create')!.style.display = state.data.allowCreate ? 'inline-flex' : 'none';

  const userPill = document.getElementById('current-user-pill')!;
  if (state.data.currentUser) {
    userPill.textContent = `${t.userPrefix} ${state.data.currentUser}`;
    userPill.style.display = 'inline-block';
  } else {
    userPill.style.display = 'none';
  }

  renderHeaderProgress();
  renderFilters();

  const activeItems = getActiveItems();
  const archivedAll = getArchivedItems();
  const filtered = getFilteredItems();
  const matchedArchived = getMatchedArchivedItems();
  const matchedIds = new Set(filtered.map((i) => i.id));
  const locale = state.lang === 'ja' ? 'ja-JP' : 'en-US';

  document.getElementById('result-count')!.textContent = t.showingCount(filtered.length, activeItems.length);
  const clearBtn = document.getElementById('btn-clear-filters')!;
  const hasFilters =
    state.query.trim() !== '' ||
    state.statusFilter !== 'all' ||
    state.quadrantFilter !== 'all' ||
    state.ringFilter !== 'all' ||
    state.tagFilter !== 'all' ||
    state.zoomedQuadrantId !== null;
  clearBtn.textContent = t.clearFilters;
  clearBtn.style.display = hasFilters ? 'inline-block' : 'none';
  document.getElementById('fetched-at')!.textContent = t.fetchedAt(new Date(state.data.fetchedAt).toLocaleTimeString(locale));

  const archRow = document.getElementById('archive-toggle-row')!;
  archRow.style.display = 'flex';
  (document.getElementById('chk-show-archived') as HTMLInputElement).checked = state.showArchived;
  document.getElementById('lbl-show-archived')!.textContent = t.showArchived(archivedAll.length);

  const listEl = document.getElementById('item-list')!;
  const renderRow = (item: TechItem) => `
    <button type="button" class="item-row${item.archived ? ' is-archived' : ''}${state.selectedId === item.id ? ' is-selected' : ''}" data-item-id="${item.id}">
      <span class="row-dot ${item.investigationStatus}" title="${escapeHtml(statusLabel(item.investigationStatus))}"></span>
      <div class="row-main">
        <div class="item-row-top">
          <span class="item-name">${escapeHtml(item.name)}</span>
          <span class="row-badges">
            ${item.votes > 0 ? `<span class="vote-pill" title="${escapeHtml(t.tooltipVotes(item.votes))}">👀 ${item.votes}</span>` : ''}
            ${item.archived ? `<span class="badge-archived">${escapeHtml(t.archivedBadge)}</span>` : `<span class="ring-pill">${escapeHtml(ringName(item.ringId))}</span>`}
          </span>
        </div>
        <p class="item-summary">${escapeHtml(item.summary || t.noSummary)}</p>
      </div>
    </button>`;

  if (filtered.length === 0 && matchedArchived.length === 0) {
    listEl.innerHTML = `
      <div class="empty-box">
        <p>${escapeHtml(state.query.trim() ? t.notFoundForQuery(state.query.trim()) : t.noMatch)}</p>
        ${
          state.data.allowCreate
            ? `<button type="button" class="btn btn-primary" id="btn-empty-create">${escapeHtml(t.createFromEmpty(state.query.trim() || t.newTechFallback))}</button>`
            : ''
        }
      </div>
    `;
    const emptyBtn = document.getElementById('btn-empty-create');
    if (emptyBtn) {
      emptyBtn.addEventListener('click', () => openCreateModal(state.query.trim()));
    }
  } else {
    let html = filtered.map(renderRow).join('');
    if (matchedArchived.length > 0) {
      const archTitle = state.query.trim()
        ? t.archivedMatchesTitle(matchedArchived.length)
        : t.archivedListTitle(matchedArchived.length);
      html += `<div class="archive-divider">${escapeHtml(archTitle)}</div>`;
      html += matchedArchived.map(renderRow).join('');
    }
    listEl.innerHTML = html;

    listEl.querySelectorAll<HTMLButtonElement>('[data-item-id]').forEach((row) => {
      const id = Number(row.dataset.itemId);
      row.addEventListener('mouseenter', () => highlightRadarBlip(id));
      row.addEventListener('mouseleave', () => highlightRadarBlip(null));
      row.addEventListener('click', () => {
        const item = state.data?.items.find((i) => i.id === id);
        if (item) void selectItem(item);
      });
    });
  }

  const activeTheme = getActiveTheme();

  const themeSelect = document.getElementById('theme-select') as HTMLSelectElement;
  const themeIds = state.data.customColors ? ['custom', ...RADAR_THEMES.map((th) => th.id)] : RADAR_THEMES.map((th) => th.id);
  const baseThemeId = getBaseThemeId();
  themeSelect.innerHTML = themeIds
    .map((id) => `<option value="${escapeHtml(id)}"${baseThemeId === id ? ' selected' : ''}>${escapeHtml(themeDisplayName(id))}</option>`)
    .join('');

  const zoomEl = document.getElementById('zoom-controls')!;
  zoomEl.innerHTML = `
    <div class="zoom-tabs" role="tablist">
      <button type="button" class="zoom-tab${state.zoomedQuadrantId === null ? ' is-active' : ''}" data-zoom-id="">${escapeHtml(t.all)}</button>
      ${state.data.quadrants
        .map(
          (q) => `
          <button type="button" class="zoom-tab${state.zoomedQuadrantId === q.id ? ' is-active' : ''}" data-zoom-id="${escapeHtml(q.id)}">
            ${escapeHtml(q.name)}
          </button>`
        )
        .join('')}
    </div>
  `;
  zoomEl.querySelectorAll<HTMLButtonElement>('[data-zoom-id]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const id = btn.dataset.zoomId || null;
      const nextZoom = state.zoomedQuadrantId === id ? null : id;
      state.zoomedQuadrantId = nextZoom;
      state.quadrantFilter = nextZoom ?? 'all';
      syncUrlParams();
      renderContent();
    });
  });

  renderColorPicker(activeTheme);

  const dotInv = document.getElementById('legend-dot-investigated');
  if (dotInv) dotInv.style.background = activeTheme.investigatedFill;
  const dotIng = document.getElementById('legend-dot-investigating');
  if (dotIng) dotIng.style.background = activeTheme.investigatingFill;
  const dotUn = document.getElementById('legend-dot-uninvestigated');
  if (dotUn) {
    dotUn.style.background = activeTheme.uninvestigatedFill;
    dotUn.style.borderColor = activeTheme.uninvestigatedStroke;
  }

  renderRadarSvg(document.getElementById('radar-canvas')!, {
    quadrants: state.data.quadrants,
    rings: state.data.rings,
    allItems: activeItems,
    matchedIds,
    selectedId: state.selectedId,
    zoomedQuadrantId: state.zoomedQuadrantId,
    theme: activeTheme,
    onSelect: (item) => void selectItem(item),
    onHover: showTooltip,
    onToggleZoom: (qid) => {
      state.zoomedQuadrantId = qid;
      state.quadrantFilter = qid ?? 'all';
      syncUrlParams();
      renderContent();
    },
  });
}

function getBaseThemeId(): string {
  if (state.themeId) return state.themeId;
  if (state.data?.customColors) return 'custom';
  if (state.uiTheme === 'dark' && (!state.data?.defaultTheme || state.data.defaultTheme === 'default')) {
    return 'dark';
  }
  return state.data?.defaultTheme || 'default';
}

function getActiveTheme(): RadarTheme {
  if (state.liveThemeOverride) return state.liveThemeOverride;
  return resolveRadarTheme(getBaseThemeId(), state.data?.customColors);
}

function formatFileSize(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function renderColorPicker(theme: RadarTheme): void {
  const t = msg();
  const panel = document.getElementById('color-picker-panel')!;
  if (!state.colorPickerOpen) {
    panel.style.display = 'none';
    return;
  }
  panel.style.display = 'block';

  const yamlText = buildRadarColorsYaml(theme);
  const fields: Array<{ key: string; label: string; value: string }> = [
    { key: 'ring0', label: t.pickerRing1, value: theme.ringBackgrounds[0] || '#e6f0fb' },
    { key: 'ring1', label: t.pickerRing2, value: theme.ringBackgrounds[1] || '#eff5fc' },
    { key: 'ring2', label: t.pickerRing3, value: theme.ringBackgrounds[2] || '#f6f9fd' },
    { key: 'ring3', label: t.pickerRing4, value: theme.ringBackgrounds[3] || '#fbfcfe' },
    { key: 'ringStroke', label: t.pickerRingStroke, value: theme.ringStroke },
    { key: 'axisStroke', label: t.pickerAxisStroke, value: theme.axisStroke },
    { key: 'blipLabelColor', label: t.pickerLabelColor, value: theme.blipLabelColor },
    { key: 'investigatedFill', label: t.pickerInvestigated, value: theme.investigatedFill },
    { key: 'investigatingFill', label: t.pickerInvestigating, value: theme.investigatingFill },
    { key: 'uninvestigatedStroke', label: t.pickerUninvestigated, value: theme.uninvestigatedStroke },
  ];

  panel.innerHTML = `
    <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap">
      <strong style="font-size:0.84rem">${escapeHtml(t.pickerTitle)}</strong>
      <div class="toolbar-group">
        <button type="button" class="btn btn-sm" id="btn-picker-reset">${escapeHtml(t.pickerReset)}</button>
        <button type="button" class="btn btn-sm btn-primary" id="btn-picker-copy">${escapeHtml(t.pickerCopyYaml)}</button>
        <button type="button" class="btn btn-sm" id="btn-picker-close">${escapeHtml(t.close)}</button>
      </div>
    </div>
    <div class="color-grid">
      ${fields
        .map(
          (f) => `
          <label class="color-item">
            <span>${escapeHtml(f.label)}</span>
            <input type="color" data-color-key="${f.key}" value="${escapeHtml(f.value)}" />
          </label>`
        )
        .join('')}
    </div>
    <textarea class="yaml-preview" readonly>${escapeHtml(yamlText)}</textarea>
  `;

  panel.querySelectorAll<HTMLInputElement>('input[data-color-key]').forEach((inp) => {
    inp.addEventListener('input', () => {
      if (!state.liveThemeOverride) {
        state.liveThemeOverride = { ...theme, ringBackgrounds: [...theme.ringBackgrounds] };
      }
      const k = inp.dataset.colorKey!;
      const val = inp.value;
      if (k.startsWith('ring') && k.length === 5) {
        const idx = Number(k.slice(4));
        state.liveThemeOverride.ringBackgrounds[idx] = val;
      } else if (k === 'blipLabelColor') {
        state.liveThemeOverride.blipLabelColor = val;
        state.liveThemeOverride.ringLabelColor = val;
        state.liveThemeOverride.quadrantLabelColor = val;
      } else {
        (state.liveThemeOverride as unknown as Record<string, string>)[k] = val;
      }
      // Update YAML preview, legend dots, and radar SVG in-place without rebuilding
      // the color picker DOM (so dragging the OS color picker does not lose focus).
      const activeTheme = getActiveTheme();
      const yamlEl = panel.querySelector<HTMLTextAreaElement>('.yaml-preview');
      if (yamlEl) yamlEl.value = buildRadarColorsYaml(activeTheme);
      const dotInv = document.getElementById('legend-dot-investigated');
      if (dotInv) dotInv.style.background = activeTheme.investigatedFill;
      const dotIng = document.getElementById('legend-dot-investigating');
      if (dotIng) dotIng.style.background = activeTheme.investigatingFill;
      const dotUn = document.getElementById('legend-dot-uninvestigated');
      if (dotUn) {
        dotUn.style.background = activeTheme.uninvestigatedFill;
        dotUn.style.borderColor = activeTheme.uninvestigatedStroke;
      }
      if (state.data) {
        const activeItems = getActiveItems();
        const matchedIds = new Set(getFilteredItems().map((i) => i.id));
        renderRadarSvg(document.getElementById('radar-canvas')!, {
          quadrants: state.data.quadrants,
          rings: state.data.rings,
          allItems: activeItems,
          matchedIds,
          selectedId: state.selectedId,
          zoomedQuadrantId: state.zoomedQuadrantId,
          theme: activeTheme,
          onSelect: (item) => void selectItem(item),
          onHover: showTooltip,
          onToggleZoom: (qid) => {
            state.zoomedQuadrantId = qid;
            renderContent();
          },
        });
      }
    });
  });

  document.getElementById('btn-picker-reset')?.addEventListener('click', () => {
    state.liveThemeOverride = null;
    renderContent();
  });

  document.getElementById('btn-picker-close')?.addEventListener('click', () => {
    state.colorPickerOpen = false;
    renderContent();
  });

  document.getElementById('btn-picker-copy')?.addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText(buildRadarColorsYaml(getActiveTheme()));
      showToast(msg().copied);
    } catch {
      showToast(msg().copyFailed);
    }
  });
}

async function loadRadarData(openInitialItem = false): Promise<void> {
  state.loading = true;
  state.error = null;
  if (!state.data) renderContent();
  try {
    state.data = await fetchRadar();
    if (openInitialItem && state.data.demoMode) {
      // Keep demo votes session-local so restarting demo always allows re-testing voting.
      state.votedIds = new Set();
    }
    applyStaticTranslations();
    renderContent();
    if (openInitialItem && initialParams.itemId !== null) {
      const found = state.data.items.find((i) => i.id === initialParams.itemId);
      if (found) {
        await selectItem(found, false);
      }
    }
  } catch (e) {
    state.error = e instanceof Error ? e.message : 'Failed to load data';
    renderContent();
  } finally {
    state.loading = false;
  }
}

buildShell();
void loadRadarData(true);
