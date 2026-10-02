package plan

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingFeeCycleStatus where a pending fee cycle is in its life cycle.
type PendingFeeCycleStatus string

const (
	PendingFeeCycleStatusCreated   PendingFeeCycleStatus = "created"
	PendingFeeCycleStatusValidated PendingFeeCycleStatus = "validated"
	PendingFeeCycleStatusPublished PendingFeeCycleStatus = "published"
	PendingFeeCycleStatusRetired   PendingFeeCycleStatus = "retired"
)

// PendingFeeCycle is a pending fee cycle. Its code is unique within a tenant.
type PendingFeeCycle struct {
	Code       string
	Title      string
	MarginRate float64
	VendorID   string
	Notes      string
	Attempts   int
	OwnerID    string
	Status     PendingFeeCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingFeeCycle) IsTerminal() bool {
	switch p.Status {
	case PendingFeeCycleStatusRetired:
		return true
	}
	return false
}

func (p *PendingFeeCycle) CanMoveTo(next PendingFeeCycleStatus) bool {
	switch p.Status {
	case PendingFeeCycleStatusCreated:
		return next == PendingFeeCycleStatusValidated || next == PendingFeeCycleStatusRetired
	case PendingFeeCycleStatusValidated:
		switch next {
		case PendingFeeCycleStatusPublished, PendingFeeCycleStatusRetired:
			return true
		}
		return false
	case PendingFeeCycleStatusPublished:
		switch next {
		case PendingFeeCycleStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PendingFeeCycle) MoveTo(next PendingFeeCycleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending fee cycle %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingFeeCycle) Label() string {
	return fmt.Sprintf("%v %v", "pending fee cycle", p.Code)
}

func (p *PendingFeeCycle) WeightedExposure() float64 {
	return math.Round((float64(p.Attempts)+p.MarginRate)*100) / 100
}

func (p *PendingFeeCycle) Copy() *PendingFeeCycle {
	return &PendingFeeCycle{
		Code:       p.Code,
		Title:      p.Title,
		MarginRate: p.MarginRate,
		VendorID:   p.VendorID,
		Notes:      p.Notes,
		Attempts:   p.Attempts,
		OwnerID:    p.OwnerID,
		Status:     p.Status,
	}
}

func (p *PendingFeeCycle) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPendingFeeCycle starts a pending fee cycle in status created.
func NewPendingFeeCycle(code string, title string) *PendingFeeCycle {
	return &PendingFeeCycle{
		Code:       code,
		Title:      title,
		MarginRate: 0.0,
		VendorID:   "",
		Notes:      "",
		Attempts:   0,
		OwnerID:    "",
		Status:     PendingFeeCycleStatusCreated,
	}
}

// PendingFeeCycleRule is a rule a pending fee cycle must pass. Check returns its problems, or none.
type PendingFeeCycleRule interface {
	Check(item *PendingFeeCycle) []string
}

type PendingFeeCycleCodeLengthRule struct {
	MaxLength int
}

var _ PendingFeeCycleRule = (*PendingFeeCycleCodeLengthRule)(nil)

func (p *PendingFeeCycleCodeLengthRule) Check(item *PendingFeeCycle) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingFeeCycleCodePrefixRule struct {
	Prefix string
}

var _ PendingFeeCycleRule = (*PendingFeeCycleCodePrefixRule)(nil)

func (p *PendingFeeCycleCodePrefixRule) Check(item *PendingFeeCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PendingFeeCycleAttemptsRangeRule struct {
	Min int
	Max int
}

var _ PendingFeeCycleRule = (*PendingFeeCycleAttemptsRangeRule)(nil)

func (p *PendingFeeCycleAttemptsRangeRule) Check(item *PendingFeeCycle) []string {
	value := item.Attempts
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PendingFeeCycleValidator runs every rule of a pending fee cycle.
type PendingFeeCycleValidator struct {
	Rules []PendingFeeCycleRule
}

func (p *PendingFeeCycleValidator) Validate(item *PendingFeeCycle) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PendingFeeCycleValidator) RequireValid(item *PendingFeeCycle) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingFeeCycleValidator) ValidateAll(items []*PendingFeeCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingFeeCycleValidator() *PendingFeeCycleValidator {
	return &PendingFeeCycleValidator{
		Rules: []PendingFeeCycleRule{
			&PendingFeeCycleCodeLengthRule{MaxLength: 16},
			&PendingFeeCycleCodePrefixRule{Prefix: "ACM"},
			&PendingFeeCycleAttemptsRangeRule{Min: 32, Max: 64},
		},
	}
}

// PendingFeeCycleView how screens and exports show a pending fee cycle.
type PendingFeeCycleView struct {
	CodeText    string
	Title       string
	MarginRate  string
	VendorID    string
	Notes       string
	Attempts    string
	OwnerIDText string
	StatusLabel string
}

func ToPendingFeeCycleView(item *PendingFeeCycle) *PendingFeeCycleView {
	return &PendingFeeCycleView{
		CodeText:    text.Truncate(item.Code, 80),
		Title:       text.Truncate(item.Title, 40),
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		VendorID:    item.VendorID,
		Notes:       item.Notes,
		Attempts:    strconv.Itoa(item.Attempts),
		OwnerIDText: text.Truncate(item.OwnerID, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPendingFeeCycleViews(items []*PendingFeeCycle) []*PendingFeeCycleView {
	views := []*PendingFeeCycleView{}
	for _, item := range items {
		views = append(views, ToPendingFeeCycleView(item))
	}
	return views
}

func SumPendingFeeCycleView(view *PendingFeeCycleView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return parsedMarginRate + float64(parsedAttempts), nil
}

// PendingFeeCycleBudgetFit counts how many amounts fit in a budget of 8651.0, in order.
func PendingFeeCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 8651.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePendingFeeCycleCode puts a pending fee cycle code in its canonical PFC- form.
func NormalizePendingFeeCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PFC-") {
		return clean
	}
	return fmt.Sprintf("PFC-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergePendingFeeCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
