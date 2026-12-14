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
	UpdatedOn           time.Time           `json:"updatedOn"`
	RedmineURL          string              `json:"redmineUrl"`
}

// Journal represents a Redmine issue comment / update note.
type Journal struct {
	ID        int       `json:"id"`
	Author    string    `json:"author"`
	Notes     string    `json:"notes"`
	CreatedOn time.Time `json:"createdOn"`
}

// TechItemDetail includes full ticket description and journal notes.
type TechItemDetail struct {
	TechItem
	Description string    `json:"description"`
	Author      string    `json:"author,omitempty"`
	AssignedTo  string    `json:"assignedTo,omitempty"`
	Journals    []Journal `json:"journals"`
}

// RadarPayload is returned by GET /api/radar.
type RadarPayload struct {
	Title       string         `json:"title"`
	DemoMode    bool           `json:"demoMode"`
	AllowCreate bool           `json:"allowCreate"`
	FetchedAt   time.Time      `json:"fetchedAt"`
	Quadrants   []QuadrantMeta `json:"quadrants"`
	Rings       []RingMeta     `json:"rings"`
	Statuses    []StatusMeta   `json:"statuses"`
	Items       []TechItem     `json:"items"`
}

// CreateItemRequest is the payload for POST /api/items.
type CreateItemRequest struct {
	Name         string `json:"name"`
	QuadrantID   string `json:"quadrantId"`
	Reason       string `json:"reason"`
	ReferenceURL string `json:"referenceUrl"`
	Requester    string `json:"requester"`
}
