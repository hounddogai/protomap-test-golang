package overrideitem

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffAssignmentStatus where a handoff assignment is in its life cycle.
type HandoffAssignmentStatus string

const (
	HandoffAssignmentStatusIdle     HandoffAssignmentStatus = "idle"
	HandoffAssignmentStatusWarming  HandoffAssignmentStatus = "warming"
	HandoffAssignmentStatusReady    HandoffAssignmentStatus = "ready"
	HandoffAssignmentStatusDraining HandoffAssignmentStatus = "draining"
	HandoffAssignmentStatusStopped  HandoffAssignmentStatus = "stopped"
)

// HandoffAssignment is a handoff assignment. Its code is unique within a tenant.
type HandoffAssignment struct {
	Code            string
	Label           string
	ExpiresAt       int
	Amount          float64
	Pinned          bool
	Active          bool
	Locale          string
	DurationMinutes int
	Title           string
	Budget          float64
	Archived        bool
	Status          HandoffAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffAssignment) IsTerminal() bool {
	switch h.Status {
	case HandoffAssignmentStatusStopped:
		return true
	}
	return false
}

func (h *HandoffAssignment) CanMoveTo(next HandoffAssignmentStatus) bool {
	switch h.Status {
	case HandoffAssignmentStatusIdle:
		return next == HandoffAssignmentStatusWarming || next == HandoffAssignmentStatusStopped
	case HandoffAssignmentStatusWarming:
		switch next {
		case HandoffAssignmentStatusReady:
			return true
		}
		return false
	case HandoffAssignmentStatusReady:
		return next == HandoffAssignmentStatusDraining || next == HandoffAssignmentStatusStopped
	case HandoffAssignmentStatusDraining:
		switch next {
		case HandoffAssignmentStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffAssignment) MoveTo(next HandoffAssignmentStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff assignment %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (h *HandoffAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "handoff assignment", h.Code)
}

func (h *HandoffAssignment) AdjustedVolume() float64 {
	return math.Round(h.Amount*h.Budget*100) / 100
}

func (h *HandoffAssignment) Copy() *HandoffAssignment {
	return &HandoffAssignment{
		Code:            h.Code,
		Label:           h.Label,
		ExpiresAt:       h.ExpiresAt,
		Amount:          h.Amount,
		Pinned:          h.Pinned,
		Active:          h.Active,
		Locale:          h.Locale,
		DurationMinutes: h.DurationMinutes,
		Title:           h.Title,
		Budget:          h.Budget,
		Archived:        h.Archived,
		Status:          h.Status,
	}
}

func (h *HandoffAssignment) GroupKey() string {
	return text.Normalize(h.Locale)
}

// NewHandoffAssignment starts a handoff assignment in status idle.
func NewHandoffAssignment(code string, label string) *HandoffAssignment {
	return &HandoffAssignment{
		Code:            code,
		Label:           label,
		ExpiresAt:       0,
		Amount:          0.0,
		Pinned:          false,
		Active:          false,
		Locale:          "",
		DurationMinutes: 0,
		Title:           "",
		Budget:          0.0,
		Archived:        false,
		Status:          HandoffAssignmentStatusIdle,
	}
}

// HandoffAssignmentRule is a rule a handoff assignment must pass. Check returns its problems, or none.
type HandoffAssignmentRule interface {
	Check(item *HandoffAssignment) []string
}

type HandoffAssignmentCodePrefixRule struct {
	Prefix string
}

var _ HandoffAssignmentRule = (*HandoffAssignmentCodePrefixRule)(nil)

func (h *HandoffAssignmentCodePrefixRule) Check(item *HandoffAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

type HandoffAssignmentRequiredLocaleRule struct {
	Message string
}

var _ HandoffAssignmentRule = (*HandoffAssignmentRequiredLocaleRule)(nil)

func (h *HandoffAssignmentRequiredLocaleRule) Check(item *HandoffAssignment) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffAssignmentExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ HandoffAssignmentRule = (*HandoffAssignmentExpiresAtRangeRule)(nil)

func (h *HandoffAssignmentExpiresAtRangeRule) Check(item *HandoffAssignment) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, h.Max))
	}
	return problems
}

type HandoffAssignmentAllowedTitleRule struct {
	Allowed []string
}

var _ HandoffAssignmentRule = (*HandoffAssignmentAllowedTitleRule)(nil)

func (h *HandoffAssignmentAllowedTitleRule) Check(item *HandoffAssignment) []string {
	if len(h.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(h.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is out of range", item.Title)}
	}
	return []string{}
}

type HandoffAssignmentCodeLengthRule struct {
	MaxLength int
}

var _ HandoffAssignmentRule = (*HandoffAssignmentCodeLengthRule)(nil)

func (h *HandoffAssignmentCodeLengthRule) Check(item *HandoffAssignment) []string {
	size := len(item.Code)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffAssignmentRequiredTitleRule struct {
	Message string
}

var _ HandoffAssignmentRule = (*HandoffAssignmentRequiredTitleRule)(nil)

func (h *HandoffAssignmentRequiredTitleRule) Check(item *HandoffAssignment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{h.Message}
	}
	return []string{}
}

// HandoffAssignmentValidator runs every rule of a handoff assignment.
type HandoffAssignmentValidator struct {
	Rules []HandoffAssignmentRule
}

func (h *HandoffAssignmentValidator) Validate(item *HandoffAssignment) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoffAssignmentValidator) RequireValid(item *HandoffAssignment) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffAssignmentValidator) ValidateAll(items []*HandoffAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffAssignmentValidator() *HandoffAssignmentValidator {
	return &HandoffAssignmentValidator{
		Rules: []HandoffAssignmentRule{
			&HandoffAssignmentCodePrefixRule{Prefix: "X"},
			&HandoffAssignmentRequiredLocaleRule{Message: "handoff assignment needs an entry"},
			&HandoffAssignmentExpiresAtRangeRule{Min: 64, Max: 3600},
			&HandoffAssignmentAllowedTitleRule{Allowed: []string{}},
			&HandoffAssignmentCodeLengthRule{MaxLength: 255},
			&HandoffAssignmentRequiredTitleRule{Message: "handoff assignment needs an entry"},
		},
	}
}

// NormalizeHandoffAssignmentCode puts a handoff assignment code in its canonical HA- form.
func NormalizeHandoffAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HA-") {
		return clean
	}
	return fmt.Sprintf("HA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func HandoffAssignmentBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MergeHandoffAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func HandoffAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.87
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
