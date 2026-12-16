package model

import "time"

// InvestigationStatus represents the investigation state of a technology item.
type InvestigationStatus string

const (
	StatusUninvestigated InvestigationStatus = "uninvestigated"
	StatusInvestigating  InvestigationStatus = "investigating"
	StatusInvestigated   InvestigationStatus = "investigated"
)

// QuadrantMeta describes a quadrant shown on the technology radar.
type QuadrantMeta struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// RingMeta describes a ring (adoption phase) from inner to outer.
type RingMeta struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// StatusMeta describes an investigation status badge/shape.
type StatusMeta struct {
	ID    InvestigationStatus `json:"id"`
	Label string              `json:"label"`
}

// Movement indicates how a technology moved on the radar recently.
type Movement string

const (
	MovementNone Movement = "none"
	MovementNew  Movement = "new"
	MovementUp   Movement = "up"
	MovementDown Movement = "down"
)

// TechItem represents a single technology entry mapped from a Redmine issue.
type TechItem struct {
	ID                  int                 `json:"id"`
	Name                string              `json:"name"`
	Summary             string              `json:"summary"`
	QuadrantID          string              `json:"quadrantId"`
	RingID              string              `json:"ringId"`
	InvestigationStatus InvestigationStatus `json:"investigationStatus"`
	RedmineStatusName   string              `json:"redmineStatusName"`
	Tags                []string            `json:"tags,omitempty"`
	Movement            Movement            `json:"movement"`
	Votes               int                 `json:"votes"`
	CreatedOn           time.Time           `json:"createdOn"`
	UpdatedOn           time.Time           `json:"updatedOn"`
	IsNew               bool                `json:"isNew"`
	IsRecentlyUpdated   bool                `json:"isRecentlyUpdated"`
	Archived            bool                `json:"archived"`
	RedmineURL          string              `json:"redmineUrl"`
}

// Journal represents a Redmine issue comment / update note.
type Journal struct {
	ID        int       `json:"id"`
	Author    string    `json:"author"`
	Notes     string    `json:"notes"`
	CreatedOn time.Time `json:"createdOn"`
}

// Attachment represents a file attached to a Redmine issue.
type Attachment struct {
	ID          int       `json:"id"`
	Filename    string    `json:"filename"`
	Filesize    int64     `json:"filesize"`
	ContentType string    `json:"contentType,omitempty"`
	Description string    `json:"description,omitempty"`
	Author      string    `json:"author,omitempty"`
	CreatedOn   time.Time `json:"createdOn"`
	URL         string    `json:"url"`
}

// RelatedItem represents a Redmine issue relation linked to a technology item.
type RelatedItem struct {
	ID                  int                 `json:"id"`
	RelationType        string              `json:"relationType"`
	Name                string              `json:"name,omitempty"`
	RingID              string              `json:"ringId,omitempty"`
	InvestigationStatus InvestigationStatus `json:"investigationStatus,omitempty"`
	InRadar             bool                `json:"inRadar"`
	RedmineURL          string              `json:"redmineUrl"`
}

// TechItemDetail includes full ticket description, journal notes, attachments, and relations.
type TechItemDetail struct {
	TechItem
	Description string        `json:"description"`
	Author      string        `json:"author,omitempty"`
	AssignedTo  string        `json:"assignedTo,omitempty"`
	Journals    []Journal     `json:"journals"`
	Attachments []Attachment  `json:"attachments"`
	Relations   []RelatedItem `json:"relations"`
}

// RadarColors allows customizing the SVG radar color palette via config.yaml.
type RadarColors struct {
	RingBackgrounds       []string `json:"ringBackgrounds,omitempty" yaml:"ring_backgrounds"`
	RingStroke            string   `json:"ringStroke,omitempty" yaml:"ring_stroke"`
	AxisStroke            string   `json:"axisStroke,omitempty" yaml:"axis_stroke"`
	LabelColor            string   `json:"labelColor,omitempty" yaml:"label_color"`
	InvestigatedFill      string   `json:"investigatedFill,omitempty" yaml:"investigated_fill"`
	InvestigatedStroke    string   `json:"investigatedStroke,omitempty" yaml:"investigated_stroke"`
	InvestigatingFill     string   `json:"investigatingFill,omitempty" yaml:"investigating_fill"`
	InvestigatingStroke   string   `json:"investigatingStroke,omitempty" yaml:"investigating_stroke"`
	UninvestigatedFill    string   `json:"uninvestigatedFill,omitempty" yaml:"uninvestigated_fill"`
	UninvestigatedStroke  string   `json:"uninvestigatedStroke,omitempty" yaml:"uninvestigated_stroke"`
	SelectedStroke        string   `json:"selectedStroke,omitempty" yaml:"selected_stroke"`
}

// RedmineSkillMeta holds non-secret Redmine mapping IDs so the downloaded SKILL.md
// can call Redmine REST API directly using the user's personal REDMINE_API_KEY.
type RedmineSkillMeta struct {
	BaseURL               string            `json:"baseUrl"`
	ProjectID             string            `json:"projectId"`
	TrackerID             int               `json:"trackerId"`
	CreateDefaultStatusID int               `json:"createDefaultStatusId"`
	QuadrantSource        string            `json:"quadrantSource"`
	QuadrantFieldID       int               `json:"quadrantFieldId,omitempty"`
	RingFieldID           int               `json:"ringFieldId,omitempty"`
	TagsFieldID           int               `json:"tagsFieldId,omitempty"`
	QuadrantValues        map[string]string `json:"quadrantValues,omitempty"`
	RingValues            map[string]string `json:"ringValues,omitempty"`
	StatusIDs             map[string][]int  `json:"statusIds,omitempty"`
}

// RadarPayload is returned by GET /api/radar.
type RadarPayload struct {
	Title          string            `json:"title"`
	Nickname       string            `json:"nickname,omitempty"`
	Icon           string            `json:"icon,omitempty"`
	IconIsImage    bool              `json:"iconIsImage,omitempty"`
	DemoMode       bool              `json:"demoMode"`
	AllowCreate    bool              `json:"allowCreate"`
	AllowVote      bool              `json:"allowVote"`
	CurrentUser    string            `json:"currentUser,omitempty"`
	RecentDays     int               `json:"recentDays"`
	TextFormatting string            `json:"textFormatting"`
	DefaultTheme   string            `json:"defaultTheme"`
	CustomColors   *RadarColors      `json:"customColors,omitempty"`
	RedmineMeta    *RedmineSkillMeta `json:"redmineMeta,omitempty"`
	FetchedAt      time.Time         `json:"fetchedAt"`
	Quadrants      []QuadrantMeta    `json:"quadrants"`
	Rings          []RingMeta        `json:"rings"`
	Statuses       []StatusMeta      `json:"statuses"`
	Items          []TechItem        `json:"items"`
}

// VoteResponse is returned by POST /api/items/{id}/vote.
type VoteResponse struct {
	ID    int `json:"id"`
	Votes int `json:"votes"`
}

// CreateItemRequest is the payload for POST /api/items.
type CreateItemRequest struct {
	Name         string   `json:"name"`
	QuadrantID   string   `json:"quadrantId"`
	RingID       string   `json:"ringId,omitempty"`
	Status       string   `json:"status,omitempty"`
	Reason       string   `json:"reason"`
	Description  string   `json:"description,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	ReferenceURL string   `json:"referenceUrl"`
	Requester    string   `json:"requester"`
}

// MetaPayload is returned by GET /api/meta for lightweight clients and Agent Skills.
type MetaPayload struct {
	Title          string         `json:"title"`
	Nickname       string         `json:"nickname,omitempty"`
	AllowCreate    bool           `json:"allowCreate"`
	TextFormatting string         `json:"textFormatting"`
	Quadrants      []QuadrantMeta `json:"quadrants"`
	Rings          []RingMeta     `json:"rings"`
	Statuses       []StatusMeta   `json:"statuses"`
}
