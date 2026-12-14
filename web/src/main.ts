import './style.css';
import { createItem, fetchItemDetail, fetchRadar, refreshRadarCache } from './api';
import { escapeHtml, renderSafeMarkup } from './markdown';
import { renderRadarSvg } from './radarSvg';
import { RADAR_THEMES, resolveRadarTheme } from './themes';
import type { InvestigationStatus, RadarPayload, TechItem, TechItemDetail } from './types';

const THEME_STORAGE_KEY = 'redmine-tech-radar-theme';

interface AppState {
  data: RadarPayload | null;
  loading: boolean;
  error: string | null;
  query: string;
  statusFilter: InvestigationStatus | 'all';
  quadrantFilter: string;
  ringFilter: string;
  themeId: string;
  selectedId: number | null;
  selectedDetail: TechItemDetail | null;
  detailLoading: boolean;
  createModalOpen: boolean;
  createError: string | null;
  creating: boolean;
}

const state: AppState = {
  data: null,
  loading: true,
  error: null,
  query: '',
  statusFilter: 'all',
  quadrantFilter: 'all',
  ringFilter: 'all',
  themeId: localStorage.getItem(THEME_STORAGE_KEY) || '',
  selectedId: null,
  selectedDetail: null,
  detailLoading: false,
  createModalOpen: false,
  createError: null,
  creating: false,
};

const appRoot = document.getElementById('app')!;

function normalizeText(s: string): string {
  return s.toLowerCase().replace(/[\s\-_./()（）]+/g, '');
}

function getFilteredItems(): TechItem[] {
  if (!state.data) return [];
  const q = state.query.trim().toLowerCase();
  const qNorm = normalizeText(q);

  return state.data.items.filter((item) => {
    if (state.statusFilter !== 'all' && item.investigationStatus !== state.statusFilter) {
      return false;
    }
    if (state.quadrantFilter !== 'all' && item.quadrantId !== state.quadrantFilter) {
      return false;
    }
    if (state.ringFilter !== 'all' && item.ringId !== state.ringFilter) {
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
  });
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
  const found = state.data?.statuses.find((s) => s.id === status);
  if (found) return found.label;
  if (status === 'investigated') return '調査済み';
  if (status === 'investigating') return '調査中';
  return '未調査';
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
  return d.toLocaleDateString('ja-JP', { year: 'numeric', month: '2-digit', day: '2-digit' });
}

function buildShell(): void {
  appRoot.innerHTML = `
    <header class="app-header">
      <div class="header-left">
        <h1 class="app-title" id="app-title">Redmine Tech Radar</h1>
        <span class="demo-badge" id="demo-badge" style="display:none">DEMO MODE</span>
      </div>
      <div class="header-actions">
        <button class="btn" id="btn-refresh" type="button">最新に更新</button>
        <button class="btn btn-primary" id="btn-open-create" type="button" style="display:none">+ 調査リクエスト</button>
      </div>
    </header>

    <div id="global-error" style="max-width:1440px;margin:12px auto 0;padding:0 24px;display:none"></div>

    <main class="layout">
      <aside class="card sidebar">
        <input
          id="search-input"
          class="search-input"
          type="search"
          placeholder="技術名・キーワードで調査済みか確認..."
          autocomplete="off"
        />
        <div class="status-chips" id="status-chips"></div>
        <div class="filter-row">
          <select id="quadrant-filter" class="select-input" aria-label="象限フィルタ"></select>
          <select id="ring-filter" class="select-input" aria-label="リングフィルタ"></select>
        </div>
        <div class="list-meta">
          <span id="result-count">読み込み中...</span>
          <span id="fetched-at"></span>
        </div>
        <div class="item-list" id="item-list"></div>
      </aside>

      <section class="card radar-panel">
        <div class="legend-bar">
          <div class="legend-items" id="legend-items">
            <span class="legend-item"><span class="legend-dot circle" id="legend-dot-investigated"></span>調査済み</span>
            <span class="legend-item"><span class="legend-dot diamond" id="legend-dot-investigating"></span>調査中</span>
            <span class="legend-item"><span class="legend-dot hollow" id="legend-dot-uninvestigated"></span>未調査</span>
          </div>
          <label class="theme-picker">
            <span>色味:</span>
            <select id="theme-select" aria-label="レーダーカラーテーマ"></select>
          </label>
        </div>
        <div class="radar-canvas" id="radar-canvas"></div>
      </section>
    </main>

    <div class="tooltip" id="radar-tooltip"></div>

    <div class="drawer-backdrop" id="detail-drawer-backdrop">
      <div class="drawer" role="dialog" aria-modal="true" aria-labelledby="drawer-title">
        <div class="drawer-header">
          <div>
            <h2 id="drawer-title" style="margin:0;font-size:1.15rem"></h2>
            <div id="drawer-subtitle" class="muted" style="font-size:0.8rem;margin-top:2px"></div>
          </div>
          <button class="btn" id="btn-close-drawer" type="button">閉じる</button>
        </div>
        <div class="drawer-body" id="drawer-body"></div>
        <div class="drawer-footer">
          <span class="muted" style="font-size:0.78rem">評価・調査結果の編集はRedmine上で行ってください</span>
          <a id="drawer-redmine-link" class="btn btn-primary" href="#" target="_blank" rel="noopener noreferrer">Redmineで開く</a>
        </div>
      </div>
    </div>

    <div class="modal-backdrop" id="create-modal-backdrop">
      <div class="modal" role="dialog" aria-modal="true" aria-labelledby="create-modal-title">
        <div class="modal-header">
          <h2 id="create-modal-title" style="margin:0;font-size:1.05rem">調査リクエストを起票</h2>
          <button class="btn" id="btn-close-modal" type="button">閉じる</button>
        </div>
        <form class="modal-body" id="create-form">
          <div id="create-error" class="error-banner" style="display:none"></div>
          <div class="form-field">
            <label for="input-tech-name">技術名 *</label>
            <input id="input-tech-name" name="name" type="text" required maxlength="120" placeholder="例: Bun, OpenTelemetry, HTMX" />
          </div>
          <div id="dup-warning-box" class="dup-warning" style="display:none"></div>
          <div class="form-field">
            <label for="input-quadrant">カテゴリ（象限）</label>
            <select id="input-quadrant" name="quadrantId"></select>
          </div>
          <div class="form-field">
            <label for="input-reason">調査したい理由・背景</label>
            <textarea id="input-reason" name="reason" rows="3" maxlength="2000" placeholder="どんな課題解決や案件適用を想定しているか"></textarea>
          </div>
          <div class="form-field">
            <label for="input-ref-url">参考URL（任意）</label>
            <input id="input-ref-url" name="referenceUrl" type="url" maxlength="500" placeholder="https://..." />
          </div>
          <div class="form-field">
            <label for="input-requester">リクエスト者名（任意）</label>
            <input id="input-requester" name="requester" type="text" maxlength="60" placeholder="例: 山田" />
          </div>
          <div style="display:flex;justify-content:flex-end;gap:8px;margin-top:4px">
            <button class="btn" id="btn-cancel-create" type="button">キャンセル</button>
            <button class="btn btn-primary" id="btn-submit-create" type="submit">Redmineに起票する</button>
          </div>
        </form>
      </div>
    </div>
  `;

  bindEvents();
}

function bindEvents(): void {
  const searchInput = document.getElementById('search-input') as HTMLInputElement;
  searchInput.addEventListener('input', () => {
    state.query = searchInput.value;
    renderContent();
  });

  const qSelect = document.getElementById('quadrant-filter') as HTMLSelectElement;
  qSelect.addEventListener('change', () => {
    state.quadrantFilter = qSelect.value;
    renderContent();
  });

  const rSelect = document.getElementById('ring-filter') as HTMLSelectElement;
  rSelect.addEventListener('change', () => {
    state.ringFilter = rSelect.value;
    renderContent();
  });

  const themeSelect = document.getElementById('theme-select') as HTMLSelectElement;
  themeSelect.addEventListener('change', () => {
    state.themeId = themeSelect.value;
    localStorage.setItem(THEME_STORAGE_KEY, state.themeId);
    renderContent();
  });

  document.getElementById('btn-refresh')!.addEventListener('click', async () => {
    try {
      await refreshRadarCache();
      await loadRadarData();
    } catch (e) {
      state.error = e instanceof Error ? e.message : '更新に失敗しました';
      renderContent();
    }
  });

  document.getElementById('btn-open-create')!.addEventListener('click', () => {
    openCreateModal(state.query.trim());
  });

  document.getElementById('btn-close-drawer')!.addEventListener('click', closeDrawer);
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

  const createForm = document.getElementById('create-form') as HTMLFormElement;
  createForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    if (state.creating) return;

    const fd = new FormData(createForm);
    state.creating = true;
    state.createError = null;
    updateCreateModalUI();

    try {
      const created = await createItem({
        name: String(fd.get('name') ?? '').trim(),
        quadrantId: String(fd.get('quadrantId') ?? ''),
        reason: String(fd.get('reason') ?? '').trim(),
        referenceUrl: String(fd.get('referenceUrl') ?? '').trim(),
        requester: String(fd.get('requester') ?? '').trim(),
      });
      closeCreateModal();
      createForm.reset();
      await loadRadarData();
      await selectItem(created);
    } catch (err) {
      state.createError = err instanceof Error ? err.message : '起票に失敗しました';
      updateCreateModalUI();
    } finally {
      state.creating = false;
      updateCreateModalUI();
    }
  });

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      if (state.createModalOpen) closeCreateModal();
      else if (state.selectedId !== null) closeDrawer();
    }
  });
}

function openCreateModal(prefillName = ''): void {
  state.createModalOpen = true;
  state.createError = null;

  const qSelect = document.getElementById('input-quadrant') as HTMLSelectElement;
  qSelect.innerHTML = (state.data?.quadrants ?? [])
    .map((q) => `<option value="${escapeHtml(q.id)}">${escapeHtml(q.name)}</option>`)
    .join('');

  const nameInput = document.getElementById('input-tech-name') as HTMLInputElement;
  if (prefillName) {
    nameInput.value = prefillName;
  }
  updateDuplicateHint(nameInput.value);
  updateCreateModalUI();
  setTimeout(() => nameInput.focus(), 30);
}

function closeCreateModal(): void {
  state.createModalOpen = false;
  state.createError = null;
  updateCreateModalUI();
}

function updateCreateModalUI(): void {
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
  submitBtn.textContent = state.creating ? '起票中...' : 'Redmineに起票する';
}

function updateDuplicateHint(inputVal: string): void {
  const box = document.getElementById('dup-warning-box')!;
  const matches = findPotentialDuplicates(inputVal);
  if (matches.length === 0) {
    box.style.display = 'none';
    box.innerHTML = '';
    return;
  }
  box.style.display = 'block';
  box.innerHTML = `
    <strong>すでに登録されている可能性があります（クリックして詳細確認）</strong>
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

async function selectItem(item: TechItem): Promise<void> {
  state.selectedId = item.id;
  state.selectedDetail = null;
  state.detailLoading = true;
  renderContent();
  renderDrawer();

  try {
    state.selectedDetail = await fetchItemDetail(item.id);
  } catch {
    state.selectedDetail = {
      ...item,
      description: item.summary,
      journals: [],
    };
  } finally {
    state.detailLoading = false;
    renderDrawer();
  }
}

function closeDrawer(): void {
  state.selectedId = null;
  state.selectedDetail = null;
  renderContent();
  renderDrawer();
}

function renderDrawer(): void {
  const backdrop = document.getElementById('detail-drawer-backdrop')!;
  if (state.selectedId === null) {
    backdrop.classList.remove('is-open');
    return;
  }
  backdrop.classList.add('is-open');

  const item = state.selectedDetail ?? state.data?.items.find((i) => i.id === state.selectedId);
  if (!item) return;

  document.getElementById('drawer-title')!.textContent = item.name;
  document.getElementById('drawer-subtitle')!.textContent = `チケット #${item.id} ・ 更新日: ${formatDate(item.updatedOn)}`;

  const link = document.getElementById('drawer-redmine-link') as HTMLAnchorElement;
  link.href = item.redmineUrl;

  const body = document.getElementById('drawer-body')!;
  if (state.detailLoading) {
    body.innerHTML = '<p class="muted">調査結果を読み込み中...</p>';
    return;
  }

  const detail = state.selectedDetail;
  const format = state.data?.textFormatting ?? 'auto';
  const journalsHtml =
    detail && detail.journals.length > 0
      ? `
        <div class="journals-section">
          <h3 style="margin:0 0 10px;font-size:0.95rem">調査コメント・履歴 (${detail.journals.length})</h3>
          ${detail.journals
            .map(
              (j) => `
              <div class="journal-card">
                <div class="journal-meta">
                  <strong>${escapeHtml(j.author || '不明')}</strong>
                  <span>${escapeHtml(formatDate(j.createdOn))}</span>
                </div>
                <div class="md-content">${renderSafeMarkup(j.notes, format)}</div>
              </div>`
            )
            .join('')}
        </div>`
      : '';

  body.innerHTML = `
    <div class="meta-grid">
      <span class="status-badge status-${item.investigationStatus}">${escapeHtml(statusLabel(item.investigationStatus))} (${escapeHtml(item.redmineStatusName)})</span>
      <span class="ring-pill">${escapeHtml(ringName(item.ringId))}</span>
      <span class="ring-pill">${escapeHtml(quadrantName(item.quadrantId))}</span>
      ${detail?.assignedTo ? `<span class="ring-pill">担当: ${escapeHtml(detail.assignedTo)}</span>` : ''}
    </div>
    <div class="md-content">${renderSafeMarkup(detail?.description ?? item.summary, format)}</div>
    ${journalsHtml}
  `;
}

function showTooltip(item: TechItem | null, event?: MouseEvent): void {
  const tip = document.getElementById('radar-tooltip')!;
  if (!item || !event) {
    tip.classList.remove('is-visible');
    return;
  }
  tip.innerHTML = `
    <div class="tooltip-title">${escapeHtml(item.name)}</div>
    <div class="tooltip-sub">${escapeHtml(ringName(item.ringId))} ・ ${escapeHtml(statusLabel(item.investigationStatus))}</div>
  `;
  tip.style.left = `${event.clientX + 14}px`;
  tip.style.top = `${event.clientY + 14}px`;
  tip.classList.add('is-visible');
}

function renderFilters(): void {
  if (!state.data) return;

  const counts = {
    all: state.data.items.length,
    investigated: state.data.items.filter((i) => i.investigationStatus === 'investigated').length,
    investigating: state.data.items.filter((i) => i.investigationStatus === 'investigating').length,
    uninvestigated: state.data.items.filter((i) => i.investigationStatus === 'uninvestigated').length,
  };

  const chipsEl = document.getElementById('status-chips')!;
  const chipDefs: Array<{ id: InvestigationStatus | 'all'; label: string; count: number }> = [
    { id: 'all', label: 'すべて', count: counts.all },
    { id: 'investigated', label: statusLabel('investigated'), count: counts.investigated },
    { id: 'investigating', label: statusLabel('investigating'), count: counts.investigating },
    { id: 'uninvestigated', label: statusLabel('uninvestigated'), count: counts.uninvestigated },
  ];

  chipsEl.innerHTML = chipDefs
    .map(
      (c) => `
      <button type="button" class="chip${state.statusFilter === c.id ? ' is-active' : ''}" data-status="${c.id}">
        ${escapeHtml(c.label)} <span>(${c.count})</span>
      </button>`
    )
    .join('');

  chipsEl.querySelectorAll<HTMLButtonElement>('[data-status]').forEach((btn) => {
    btn.addEventListener('click', () => {
      state.statusFilter = btn.dataset.status as InvestigationStatus | 'all';
      renderContent();
    });
  });

  const qSelect = document.getElementById('quadrant-filter') as HTMLSelectElement;
  qSelect.innerHTML =
    `<option value="all">すべての象限</option>` +
    state.data.quadrants
      .map((q) => `<option value="${escapeHtml(q.id)}"${state.quadrantFilter === q.id ? ' selected' : ''}>${escapeHtml(q.name)}</option>`)
      .join('');

  const rSelect = document.getElementById('ring-filter') as HTMLSelectElement;
  rSelect.innerHTML =
    `<option value="all">すべてのリング</option>` +
    state.data.rings
      .map((r) => `<option value="${escapeHtml(r.id)}"${state.ringFilter === r.id ? ' selected' : ''}>${escapeHtml(r.name)}</option>`)
      .join('');
}

function renderContent(): void {
  const errBanner = document.getElementById('global-error')!;
  if (state.error) {
    errBanner.style.display = 'block';
    errBanner.innerHTML = `<div class="error-banner">${escapeHtml(state.error)}</div>`;
  } else {
    errBanner.style.display = 'none';
  }

  if (!state.data) return;

  document.title = state.data.title;
  document.getElementById('app-title')!.textContent = state.data.title;
  document.getElementById('demo-badge')!.style.display = state.data.demoMode ? 'inline-block' : 'none';
  document.getElementById('btn-open-create')!.style.display = state.data.allowCreate ? 'inline-flex' : 'none';

  renderFilters();

  const filtered = getFilteredItems();
  const matchedIds = new Set(filtered.map((i) => i.id));

  document.getElementById('result-count')!.textContent = `${filtered.length} / ${state.data.items.length} 件を表示`;
  document.getElementById('fetched-at')!.textContent = `取得: ${new Date(state.data.fetchedAt).toLocaleTimeString('ja-JP')}`;

  const listEl = document.getElementById('item-list')!;
  if (filtered.length === 0) {
    listEl.innerHTML = `
      <div class="empty-box">
        <p>${state.query.trim() ? `「${escapeHtml(state.query.trim())}」に一致する技術は未登録です。` : '条件に一致する技術はありません。'}</p>
        ${
          state.data.allowCreate
            ? `<button type="button" class="btn btn-primary" id="btn-empty-create">「${escapeHtml(state.query.trim() || '新しい技術')}」の調査リクエストを起票</button>`
            : ''
        }
      </div>
    `;
    const emptyBtn = document.getElementById('btn-empty-create');
    if (emptyBtn) {
      emptyBtn.addEventListener('click', () => openCreateModal(state.query.trim()));
    }
  } else {
    listEl.innerHTML = filtered
      .map(
        (item) => `
        <button type="button" class="item-row${state.selectedId === item.id ? ' is-selected' : ''}" data-item-id="${item.id}">
          <div class="item-row-top">
            <span class="item-name">${escapeHtml(item.name)}</span>
            <span class="status-badge status-${item.investigationStatus}">${escapeHtml(statusLabel(item.investigationStatus))}</span>
          </div>
          <p class="item-summary">${escapeHtml(item.summary || '概要なし')}</p>
          <div class="item-tags">
            <span class="ring-pill">${escapeHtml(ringName(item.ringId))}</span>
            <span>${escapeHtml(quadrantName(item.quadrantId))}</span>
          </div>
        </button>`
      )
      .join('');

    listEl.querySelectorAll<HTMLButtonElement>('[data-item-id]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const id = Number(btn.dataset.itemId);
        const item = state.data?.items.find((i) => i.id === id);
        if (item) void selectItem(item);
      });
    });
  }

  const activeThemeId = state.themeId || (state.data.customColors ? 'custom' : state.data.defaultTheme || 'default');
  const activeTheme = resolveRadarTheme(activeThemeId, state.data.customColors);

  const themeSelect = document.getElementById('theme-select') as HTMLSelectElement;
  const themeOptions = state.data.customColors
    ? [{ id: 'custom', label: 'カスタム（設定ファイル）' }, ...RADAR_THEMES]
    : RADAR_THEMES;
  themeSelect.innerHTML = themeOptions
    .map((t) => `<option value="${escapeHtml(t.id)}"${activeTheme.id === t.id ? ' selected' : ''}>${escapeHtml(t.label)}</option>`)
    .join('');

  // Sync legend dot colors with active radar theme.
  const dotInv = document.getElementById('legend-dot-investigated');
  if (dotInv) {
    dotInv.style.background = activeTheme.investigatedFill;
    dotInv.style.borderColor = activeTheme.investigatedStroke;
  }
  const dotIng = document.getElementById('legend-dot-investigating');
  if (dotIng) {
    dotIng.style.background = activeTheme.investigatingFill;
    dotIng.style.borderColor = activeTheme.investigatingStroke;
  }
  const dotUn = document.getElementById('legend-dot-uninvestigated');
  if (dotUn) {
    dotUn.style.background = activeTheme.uninvestigatedFill;
    dotUn.style.borderColor = activeTheme.uninvestigatedStroke;
  }

  renderRadarSvg(document.getElementById('radar-canvas')!, {
    quadrants: state.data.quadrants,
    rings: state.data.rings,
    allItems: state.data.items,
    matchedIds,
    selectedId: state.selectedId,
    theme: activeTheme,
    onSelect: (item) => void selectItem(item),
    onHover: showTooltip,
  });
}

async function loadRadarData(): Promise<void> {
  state.loading = true;
  state.error = null;
  try {
    state.data = await fetchRadar();
  } catch (e) {
    state.error = e instanceof Error ? e.message : 'データの読み込みに失敗しました';
  } finally {
    state.loading = false;
    renderContent();
  }
}

buildShell();
void loadRadarData();
