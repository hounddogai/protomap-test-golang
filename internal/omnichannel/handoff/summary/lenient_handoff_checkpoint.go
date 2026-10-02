package summary

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientHandoffCheckpointStatus where a lenient handoff checkpoint is in its life cycle.
type LenientHandoffCheckpointStatus string

const (
	LenientHandoffCheckpointStatusIdle     LenientHandoffCheckpointStatus = "idle"
	LenientHandoffCheckpointStatusWarming  LenientHandoffCheckpointStatus = "warming"
	LenientHandoffCheckpointStatusReady    LenientHandoffCheckpointStatus = "ready"
	LenientHandoffCheckpointStatusDraining LenientHandoffCheckpointStatus = "draining"
	LenientHandoffCheckpointStatusStopped  LenientHandoffCheckpointStatus = "stopped"
)

// LenientHandoffCheckpoint is the record of a lenient handoff checkpoint and its current status.
type LenientHandoffCheckpoint struct {
	Code        string
	Title       string
	Attributes  map[string]string
	Reviewer    string
	Description string
	Amount      float64
	Status      LenientHandoffCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientHandoffCheckpoint) IsTerminal() bool {
	switch l.Status {
	case LenientHandoffCheckpointStatusStopped:
		return true
	}
	return false
}

func (l *LenientHandoffCheckpoint) CanMoveTo(next LenientHandoffCheckpointStatus) bool {
	switch l.Status {
	case LenientHandoffCheckpointStatusIdle:
		switch next {
		case LenientHandoffCheckpointStatusWarming, LenientHandoffCheckpointStatusReady:
			return true
		}
		return false
	case LenientHandoffCheckpointStatusWarming:
		switch next {
		case LenientHandoffCheckpointStatusStopped:
			return true
		}
		return false
	case LenientHandoffCheckpointStatusReady:
		switch next {
		case LenientHandoffCheckpointStatusStopped:
			return true
		}
		return false
	case LenientHandoffCheckpointStatusDraining:
		return next == LenientHandoffCheckpointStatusStopped
	}
	return false
}

func (l *LenientHandoffCheckpoint) MoveTo(next LenientHandoffCheckpointStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient handoff checkpoint %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientHandoffCheckpoint) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Title)
}

func (l *LenientHandoffCheckpoint) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *LenientHandoffCheckpoint) MeasuredValue() float64 {
	return l.Amount
}

func (l *LenientHandoffCheckpoint) Copy() *LenientHandoffCheckpoint {
	return &LenientHandoffCheckpoint{
		Code:        l.Code,
		Title:       l.Title,
		Attributes:  l.Attributes,
		Reviewer:    l.Reviewer,
		Description: l.Description,
		Amount:      l.Amount,
		Status:      l.Status,
	}
}

func (l *LenientHandoffCheckpoint) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLenientHandoffCheckpoint starts a lenient handoff checkpoint in status idle.
func NewLenientHandoffCheckpoint(code string, title string) *LenientHandoffCheckpoint {
	return &LenientHandoffCheckpoint{
		Code:        code,
		Title:       title,
		Attributes:  map[string]string{},
		Reviewer:    "",
		Description: "",
		Amount:      0.0,
		Status:      LenientHandoffCheckpointStatusIdle,
	}
}

// LenientHandoffCheckpointRule is a rule a lenient handoff checkpoint must pass. Check returns its problems,
// or none.
type LenientHandoffCheckpointRule interface {
	Check(item *LenientHandoffCheckpoint) []string
}

type LenientHandoffCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ LenientHandoffCheckpointRule = (*LenientHandoffCheckpointCodeLengthRule)(nil)

func (l *LenientHandoffCheckpointCodeLengthRule) Check(item *LenientHandoffCheckpoint) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientHandoffCheckpointRequiredCodeRule struct {
	Message string
}

var _ LenientHandoffCheckpointRule = (*LenientHandoffCheckpointRequiredCodeRule)(nil)

func (l *LenientHandoffCheckpointRequiredCodeRule) Check(item *LenientHandoffCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientHandoffCheckpointCodePrefixRule struct {
	Prefix string
}

var _ LenientHandoffCheckpointRule = (*LenientHandoffCheckpointCodePrefixRule)(nil)

func (l *LenientHandoffCheckpointCodePrefixRule) Check(item *LenientHandoffCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// LenientHandoffCheckpointValidator runs every rule of a lenient handoff checkpoint.
type LenientHandoffCheckpointValidator struct {
	Rules []LenientHandoffCheckpointRule
}

func (l *LenientHandoffCheckpointValidator) Validate(item *LenientHandoffCheckpoint) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (l *LenientHandoffCheckpointValidator) RequireValid(item *LenientHandoffCheckpoint) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientHandoffCheckpointValidator) ValidateAll(items []*LenientHandoffCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientHandoffCheckpointValidator() *LenientHandoffCheckpointValidator {
	return &LenientHandoffCheckpointValidator{
		Rules: []LenientHandoffCheckpointRule{
			&LenientHandoffCheckpointCodeLengthRule{MaxLength: 120},
			&LenientHandoffCheckpointRequiredCodeRule{Message: "lenient handoff checkpoint needs a value"},
			&LenientHandoffCheckpointCodePrefixRule{Prefix: "Q"},
		},
	}
}

// LenientHandoffCheckpointView how screens and exports show a lenient handoff checkpoint.
type LenientHandoffCheckpointView struct {
	Code        string
	Title       string
	Reviewer    string
	Description string
	Amount      string
	StatusLabel string
}

func ToLenientHandoffCheckpointView(item *LenientHandoffCheckpoint) *LenientHandoffCheckpointView {
	return &LenientHandoffCheckpointView{
		Code:        text.Truncate(item.Code, 40),
		Title:       item.Title,
		Reviewer:    item.Reviewer,
		Description: text.Truncate(item.Description, 80),
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLenientHandoffCheckpointViews(items []*LenientHandoffCheckpoint) []*LenientHandoffCheckpointView {
	views := []*LenientHandoffCheckpointView{}
	for _, item := range items {
		views = append(views, ToLenientHandoffCheckpointView(item))
	}
	return views
}

func SumLenientHandoffCheckpointView(view *LenientHandoffCheckpointView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// NormalizeLenientHandoffCheckpointCode puts a lenient handoff checkpoint code in its canonical LHC- form.
func NormalizeLenientHandoffCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LHC-") {
		return clean
	}
	return fmt.Sprintf("LHC-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeLenientHandoffCheckpointLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
