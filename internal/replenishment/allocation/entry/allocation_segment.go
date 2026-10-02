package entry

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationSegmentStatus where a allocation segment is in its life cycle.
type AllocationSegmentStatus string

const (
	AllocationSegmentStatusCreated   AllocationSegmentStatus = "created"
	AllocationSegmentStatusValidated AllocationSegmentStatus = "validated"
	AllocationSegmentStatusPublished AllocationSegmentStatus = "published"
	AllocationSegmentStatusRetired   AllocationSegmentStatus = "retired"
)

// AllocationSegment is one allocation segment, with what the planners need to act on it.
type AllocationSegment struct {
	Code     string
	Name     string
	VendorID string
	Notes    string
	Checksum string
	Score    float64
	Quantity int
	Status   AllocationSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationSegment) IsTerminal() bool {
	switch a.Status {
	case AllocationSegmentStatusRetired:
		return true
	}
	return false
}

func (a *AllocationSegment) CanMoveTo(next AllocationSegmentStatus) bool {
	switch a.Status {
	case AllocationSegmentStatusCreated:
		return next == AllocationSegmentStatusValidated || next == AllocationSegmentStatusPublished
	case AllocationSegmentStatusValidated:
		switch next {
		case AllocationSegmentStatusPublished, AllocationSegmentStatusRetired:
			return true
		}
		return false
	case AllocationSegmentStatusPublished:
		switch next {
		case AllocationSegmentStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationSegment) MoveTo(next AllocationSegmentStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation segment %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationSegment) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Name)
}

func (a *AllocationSegment) ProjectedTotal() float64 {
	return math.Round(a.Score*float64(a.Quantity)*100) / 100
}

func (a *AllocationSegment) Copy() *AllocationSegment {
	return &AllocationSegment{
		Code:     a.Code,
		Name:     a.Name,
		VendorID: a.VendorID,
		Notes:    a.Notes,
		Checksum: a.Checksum,
		Score:    a.Score,
		Quantity: a.Quantity,
		Status:   a.Status,
	}
}

func (a *AllocationSegment) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAllocationSegment starts a allocation segment in status created.
func NewAllocationSegment(code string, name string) *AllocationSegment {
	return &AllocationSegment{
		Code:     code,
		Name:     name,
		VendorID: "",
		Notes:    "",
		Checksum: "",
		Score:    0.0,
		Quantity: 0,
		Status:   AllocationSegmentStatusCreated,
	}
}

// AllocationSegmentRule is a rule a allocation segment must pass. Check returns its problems, or none.
type AllocationSegmentRule interface {
	Check(item *AllocationSegment) []string
}

type AllocationSegmentCodePrefixRule struct {
	Prefix string
}

var _ AllocationSegmentRule = (*AllocationSegmentCodePrefixRule)(nil)

func (a *AllocationSegmentCodePrefixRule) Check(item *AllocationSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AllocationSegmentScoreRangeRule struct {
	Min float64
	Max float64
}

var _ AllocationSegmentRule = (*AllocationSegmentScoreRangeRule)(nil)

func (a *AllocationSegmentScoreRangeRule) Check(item *AllocationSegment) []string {
	value := item.Score
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, a.Max))
	}
	return problems
}

type AllocationSegmentQuantityRangeRule struct {
	Min int
	Max int
}

var _ AllocationSegmentRule = (*AllocationSegmentQuantityRangeRule)(nil)

func (a *AllocationSegmentQuantityRangeRule) Check(item *AllocationSegment) []string {
	value := item.Quantity
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, a.Max))
	}
	return problems
}

type AllocationSegmentRequiredNameRule struct {
	Message string
}

var _ AllocationSegmentRule = (*AllocationSegmentRequiredNameRule)(nil)

func (a *AllocationSegmentRequiredNameRule) Check(item *AllocationSegment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationSegmentRequiredNotesRule struct {
	Message string
}

var _ AllocationSegmentRule = (*AllocationSegmentRequiredNotesRule)(nil)

func (a *AllocationSegmentRequiredNotesRule) Check(item *AllocationSegment) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AllocationSegmentValidator runs every rule of a allocation segment.
type AllocationSegmentValidator struct {
	Rules []AllocationSegmentRule
}

func (a *AllocationSegmentValidator) Validate(item *AllocationSegment) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AllocationSegmentValidator) RequireValid(item *AllocationSegment) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationSegmentValidator) ValidateAll(items []*AllocationSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationSegmentValidator() *AllocationSegmentValidator {
	return &AllocationSegmentValidator{
		Rules: []AllocationSegmentRule{
			&AllocationSegmentCodePrefixRule{Prefix: "REF"},
			&AllocationSegmentScoreRangeRule{Min: 2.8, Max: 2430.4},
			&AllocationSegmentQuantityRangeRule{Min: 80, Max: 255},
			&AllocationSegmentRequiredNameRule{Message: "allocation segment needs this field"},
			&AllocationSegmentRequiredNotesRule{Message: "allocation segment needs a value"},
		},
	}
}

// AllocationSegmentView how screens and exports show a allocation segment.
type AllocationSegmentView struct {
	Code         string
	Name         string
	VendorIDText string
	Notes        string
	Checksum     string
	ScoreText    string
	QuantityText string
	StatusLabel  string
}

func ToAllocationSegmentView(item *AllocationSegment) *AllocationSegmentView {
	return &AllocationSegmentView{
		Code:         item.Code,
		Name:         item.Name,
		VendorIDText: item.VendorID,
		Notes:        text.Truncate(item.Notes, 64),
		Checksum:     item.Checksum,
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		QuantityText: strconv.Itoa(item.Quantity),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationSegmentViews(items []*AllocationSegment) []*AllocationSegmentView {
	views := []*AllocationSegmentView{}
	for _, item := range items {
		views = append(views, ToAllocationSegmentView(item))
	}
	return views
}

func SumAllocationSegmentView(view *AllocationSegmentView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return parsedScore + float64(parsedQuantity), nil
}

// AllocationSegmentBudgetFit counts how many amounts fit in a budget of 70478.0, in order.
func AllocationSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 70478.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyAllocationSegment names the band a allocation segment score falls in.
func ClassifyAllocationSegment(score float64) string {
	if score < 35.7 {
		return "high"
	}
	if score < 86.9 {
		return "watch"
	}
	return "ok"
}
