import type { CreateItemInput, RadarPayload, TechItem, TechItemDetail, VoteResponse } from './types';

async function requestJSON<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    headers: {
      Accept: 'application/json',
      ...(init?.body ? { 'Content-Type': 'application/json' } : {}),
    },
    ...init,
  });

  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const msg = typeof data?.error === 'string' ? data.error : `HTTP ${res.status}`;
    throw new Error(msg);
  }
  return data as T;
}

export function fetchRadar(): Promise<RadarPayload> {
  return requestJSON<RadarPayload>('./api/radar');
}

export function fetchItemDetail(id: number): Promise<TechItemDetail> {
  return requestJSON<TechItemDetail>(`./api/items/${id}`);
}

export function createItem(input: CreateItemInput): Promise<TechItem> {
  return requestJSON<TechItem>('./api/items', {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export function refreshRadarCache(): Promise<{ status: string }> {
  return requestJSON<{ status: string }>('./api/refresh', {
    method: 'POST',
  });
}

export function voteItem(id: number): Promise<VoteResponse> {
  return requestJSON<VoteResponse>(`./api/items/${id}/vote`, {
    method: 'POST',
  });
}
