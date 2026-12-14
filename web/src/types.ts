export type InvestigationStatus = 'uninvestigated' | 'investigating' | 'investigated';

export interface QuadrantMeta {
  id: string;
  name: string;
}

export interface RingMeta {
  id: string;
  name: string;
  description?: string;
}

export interface StatusMeta {
  id: InvestigationStatus;
  label: string;
}

export interface TechItem {
  id: number;
  name: string;
  summary: string;
  quadrantId: string;
  ringId: string;
  investigationStatus: InvestigationStatus;
  redmineStatusName: string;
  tags?: string[];
  updatedOn: string;
  redmineUrl: string;
}

export interface Journal {
  id: number;
  author: string;
  notes: string;
  createdOn: string;
}

export interface TechItemDetail extends TechItem {
  description: string;
  author?: string;
  assignedTo?: string;
  journals: Journal[];
}

export interface RadarPayload {
  title: string;
  demoMode: boolean;
  allowCreate: boolean;
  fetchedAt: string;
  quadrants: QuadrantMeta[];
  rings: RingMeta[];
  statuses: StatusMeta[];
  items: TechItem[];
}

export interface CreateItemInput {
  name: string;
  quadrantId: string;
  reason: string;
  referenceUrl: string;
  requester: string;
}
