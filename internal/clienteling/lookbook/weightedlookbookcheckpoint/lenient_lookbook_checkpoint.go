// Package weightedlookbookcheckpoint holds the lenient lookbook checkpoint records of clienteling's lookbook
// work, and the rules, stores, and calculations around them.
package weightedlookbookcheckpoint

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientLookbookCheckpointStatus where a lenient lookbook checkpoint is in its life cycle.
type LenientLookbookCheckpointStatus string

const (
	LenientLookbookCheckpointStatusOpen     LenientLookbookCheckpointStatus = "open"
	LenientLookbookCheckpointStatusInReview LenientLookbookCheckpointStatus = "in_review"
	LenientLookbookCheckpointStatusResolved LenientLookbookCheckpointStatus = "resolved"
	LenientLookbookCheckpointStatusReopened LenientLookbookCheckpointStatus = "reopened"
	LenientLookbookCheckpointStatusArchived LenientLookbookCheckpointStatus = "archived"
)

// LenientLookbookCheckpoint is the record of a lenient lookbook checkpoint and its current status.
type LenientLookbookCheckpoint struct {
	Code       string
	Title      string
	Retries    int
	Score      float64
	Timezone   string
	Notes      string
	Category   string
	Limit      int
	Attributes map[string]string
	Status     LenientLookbookCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientLookbookCheckpoint) IsTerminal() bool {
	switch l.Status {
	case LenientLookbookCheckpointStatusArchived:
		return true
	}
	return false
}

func (l *LenientLookbookCheckpoint) CanMoveTo(next LenientLookbookCheckpointStatus) bool {
	switch l.Status {
	case LenientLookbookCheckpointStatusOpen:
		return next == LenientLookbookCheckpointStatusInReview
	case LenientLookbookCheckpointStatusInReview:
		switch next {
		case LenientLookbookCheckpointStatusReopened, LenientLookbookCheckpointStatusArchived:
			return true
		}
		return false
	case LenientLookbookCheckpointStatusResolved:
		switch next {
		case LenientLookbookCheckpointStatusReopened, LenientLookbookCheckpointStatusArchived:
			return true
		}
		return false
	case LenientLookbookCheckpointStatusReopened:
		switch next {
		case LenientLookbookCheckpointStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (l *LenientLookbookCheckpoint) MoveTo(next LenientLookbookCheckpointStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient lookbook checkpoint %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientLookbookCheckpoint) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Title)
}

func (l *LenientLookbookCheckpoint) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *LenientLookbookCheckpoint) ProjectedLoad() float64 {
	return math.Round((float64(l.Limit)-l.Score)*100) / 100
}

func (l *LenientLookbookCheckpoint) Copy() *LenientLookbookCheckpoint {
	return &LenientLookbookCheckpoint{
		Code:       l.Code,
		Title:      l.Title,
		Retries:    l.Retries,
		Score:      l.Score,
		Timezone:   l.Timezone,
		Notes:      l.Notes,
		Category:   l.Category,
		Limit:      l.Limit,
		Attributes: l.Attributes,
		Status:     l.Status,
	}
}

func (l *LenientLookbookCheckpoint) GroupKey() string {
	return text.Normalize(l.Category)
}

// NewLenientLookbookCheckpoint starts a lenient lookbook checkpoint in status open.
func NewLenientLookbookCheckpoint(code string, title string) *LenientLookbookCheckpoint {
	return &LenientLookbookCheckpoint{
		Code:       code,
		Title:      title,
		Retries:    0,
		Score:      0.0,
		Timezone:   "",
		Notes:      "",
		Category:   "",
		Limit:      0,
		Attributes: map[string]string{},
		Status:     LenientLookbookCheckpointStatusOpen,
	}
}

// ClassifyLenientLookbookCheckpoint names the band a lenient lookbook checkpoint score falls in.
func ClassifyLenientLookbookCheckpoint(score float64) string {
	if score < 41.9 {
		return "minimal"
	}
	if score < 63.9 {
		return "low"
	}
	if score < 74.9 {
		return "watch"
	}
	return "elevated"
}

// NormalizeLenientLookbookCheckpointCode puts a lenient lookbook checkpoint code in its canonical LLC- form.
func NormalizeLenientLookbookCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LLC-") {
		return clean
	}
	return fmt.Sprintf("LLC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeLenientLookbookCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeLenientLookbookCheckpoint() int {
	policy := retry.DefaultPolicy("lenient-lookbook-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func LenientLookbookCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
