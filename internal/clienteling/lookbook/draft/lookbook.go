package draft

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookPolicyStatus where a lookbook policy is in its life cycle.
type LookbookPolicyStatus string

const (
	LookbookPolicyStatusPlanned    LookbookPolicyStatus = "planned"
	LookbookPolicyStatusScheduled  LookbookPolicyStatus = "scheduled"
	LookbookPolicyStatusInProgress LookbookPolicyStatus = "in_progress"
	LookbookPolicyStatusCompleted  LookbookPolicyStatus = "completed"
	LookbookPolicyStatusCancelled  LookbookPolicyStatus = "cancelled"
)

// LookbookPolicy is one lookbook policy, with what the planners need to act on it.
type LookbookPolicy struct {
	Code        string
	Name        string
	Attributes  map[string]string
	Priority    int
	Title       string
	Notes       string
	Approved    bool
	ExternalRef string
	CreatedAt   int
	Budget      float64
	Capacity    int
	Status      LookbookPolicyStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookPolicy) IsTerminal() bool {
	switch l.Status {
	case LookbookPolicyStatusCancelled:
		return true
	}
	return false
}

func (l *LookbookPolicy) CanMoveTo(next LookbookPolicyStatus) bool {
	switch l.Status {
	case LookbookPolicyStatusPlanned:
		return next == LookbookPolicyStatusInProgress || next == LookbookPolicyStatusCancelled
	case LookbookPolicyStatusScheduled:
		switch next {
		case LookbookPolicyStatusInProgress, LookbookPolicyStatusCompleted:
			return true
		}
		return false
	case LookbookPolicyStatusInProgress:
		return next == LookbookPolicyStatusCancelled
	case LookbookPolicyStatusCompleted:
		return next == LookbookPolicyStatusCancelled
	}
	return false
}

func (l *LookbookPolicy) MoveTo(next LookbookPolicyStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook policy %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.CreatedAt = int(time.Now().Unix())
	return nil
}

func (l *LookbookPolicy) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Name)
}

func (l *LookbookPolicy) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *LookbookPolicy) EffectiveExposure() float64 {
	return math.Round((l.Budget-float64(l.Capacity))*100) / 100
}

func (l *LookbookPolicy) Copy() *LookbookPolicy {
	return &LookbookPolicy{
		Code:        l.Code,
		Name:        l.Name,
		Attributes:  l.Attributes,
		Priority:    l.Priority,
		Title:       l.Title,
		Notes:       l.Notes,
		Approved:    l.Approved,
		ExternalRef: l.ExternalRef,
		CreatedAt:   l.CreatedAt,
		Budget:      l.Budget,
		Capacity:    l.Capacity,
		Status:      l.Status,
	}
}

func (l *LookbookPolicy) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLookbookPolicy starts a lookbook policy in status planned.
func NewLookbookPolicy(code string, name string) *LookbookPolicy {
	return &LookbookPolicy{
		Code:        code,
		Name:        name,
		Attributes:  map[string]string{},
		Priority:    0,
		Title:       "",
		Notes:       "",
		Approved:    false,
		ExternalRef: "",
		CreatedAt:   0,
		Budget:      0.0,
		Capacity:    0,
		Status:      LookbookPolicyStatusPlanned,
	}
}
