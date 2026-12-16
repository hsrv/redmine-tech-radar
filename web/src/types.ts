export type InvestigationStatus = 'uninvestigated' | 'investigating' | 'investigated';
export type TextFormatting = 'auto' | 'markdown' | 'textile';
export type Movement = 'none' | 'new' | 'up' | 'down';

export interface RadarColors {
  ringBackgrounds?: string[];
  ringStroke?: string;
  axisStroke?: string;
  labelColor?: string;
  investigatedFill?: string;
  investigatedStroke?: string;
  investigatingFill?: string;
  investigatingStroke?: string;
  uninvestigatedFill?: string;
  uninvestigatedStroke?: string;
  selectedStroke?: string;
}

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
  movement: Movement;
  votes: number;
  createdOn: string;
  updatedOn: string;
  isNew: boolean;
  isRecentlyUpdated: boolean;
  archived: boolean;
  redmineUrl: string;
}

export interface Journal {
  id: number;
  author: string;
  notes: string;
  createdOn: string;
}

export interface Attachment {
  id: number;
  filename: string;
  filesize: number;
  contentType?: string;
  description?: string;
  author?: string;
  createdOn: string;
  url: string;
}

export interface RelatedItem {
  id: number;
  relationType: string;
  name?: string;
  ringId?: string;
  investigationStatus?: InvestigationStatus;
  inRadar: boolean;
  redmineUrl: string;
}

export interface TechItemDetail extends TechItem {
  description: string;
  author?: string;
  assignedTo?: string;
  journals: Journal[];
  attachments: Attachment[];
  relations: RelatedItem[];
}

export interface RedmineSkillMeta {
  baseUrl: string;
  projectId: string;
  trackerId: number;
  createDefaultStatusId: number;
  quadrantSource: string;
  quadrantFieldId?: number;
  ringFieldId?: number;
  tagsFieldId?: number;
  quadrantValues?: Record<string, string>;
  ringValues?: Record<string, string>;
  statusIds?: Record<string, number[]>;
}

export interface RadarPayload {
  title: string;
  nickname?: string;
  icon?: string;
  iconIsImage?: boolean;
  demoMode: boolean;
  allowCreate: boolean;
  allowVote: boolean;
  currentUser?: string;
  recentDays: number;
  textFormatting: TextFormatting;
  defaultTheme: string;
  customColors?: RadarColors;
  redmineMeta?: RedmineSkillMeta;
  fetchedAt: string;
  quadrants: QuadrantMeta[];
  rings: RingMeta[];
  statuses: StatusMeta[];
  items: TechItem[];
}

export interface VoteResponse {
  id: number;
  votes: number;
}

export interface CreateItemInput {
  name: string;
  quadrantId: string;
  reason: string;
  referenceUrl: string;
  requester: string;
}
