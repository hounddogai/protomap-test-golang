package manifest

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewEntryStatus where a range review entry is in its life cycle.
type RangeReviewEntryStatus string

const (
	RangeReviewEntryStatusDraft     RangeReviewEntryStatus = "draft"
	RangeReviewEntryStatusPending   RangeReviewEntryStatus = "pending"
	RangeReviewEntryStatusActive    RangeReviewEntryStatus = "active"
	RangeReviewEntryStatusSuspended RangeReviewEntryStatus = "suspended"
	RangeReviewEntryStatusClosed    RangeReviewEntryStatus = "closed"
)

// RangeReviewEntry is a range review entry. Its code is unique within a tenant.
type RangeReviewEntry struct {
	Code       string
	Label      string
	OwnerID    string
	Notes      string
	BasketSize int
	Margin     float64
	Maximum    float64
	Quantity   int
	Status     RangeReviewEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewEntry) IsTerminal() bool {
	switch r.Status {
	case RangeReviewEntryStatusClosed:
		return true
	}
	return false
}

func (r *RangeReviewEntry) CanMoveTo(next RangeReviewEntryStatus) bool {
	switch r.Status {
	case RangeReviewEntryStatusDraft:
		return next == RangeReviewEntryStatusPending || next == RangeReviewEntryStatusActive
	case RangeReviewEntryStatusPending:
		switch next {
		case RangeReviewEntryStatusSuspended, RangeReviewEntryStatusClosed:
			return true
		}
		return false
	case RangeReviewEntryStatusActive:
		return next == RangeReviewEntryStatusSuspended || next == RangeReviewEntryStatusClosed
	case RangeReviewEntryStatusSuspended:
		switch next {
		case RangeReviewEntryStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *RangeReviewEntry) MoveTo(next RangeReviewEntryStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review entry %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewEntry) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "range review entry", r.Code)
}

func (r *RangeReviewEntry) NetExposure() float64 {
	return math.Round(r.Margin*r.Maximum*100) / 100
}

func (r *RangeReviewEntry) Copy() *RangeReviewEntry {
	return &RangeReviewEntry{
		Code:       r.Code,
		Label:      r.Label,
		OwnerID:    r.OwnerID,
		Notes:      r.Notes,
		BasketSize: r.BasketSize,
		Margin:     r.Margin,
		Maximum:    r.Maximum,
		Quantity:   r.Quantity,
		Status:     r.Status,
	}
}

func (r *RangeReviewEntry) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRangeReviewEntry starts a range review entry in status draft.
func NewRangeReviewEntry(code string, label string) *RangeReviewEntry {
	return &RangeReviewEntry{
		Code:       code,
		Label:      label,
		OwnerID:    "",
		Notes:      "",
		BasketSize: 0,
		Margin:     0.0,
		Maximum:    0.0,
		Quantity:   0,
		Status:     RangeReviewEntryStatusDraft,
	}
}

// RangeReviewEntryRule is a rule a range review entry must pass. Check returns its problems, or none.
type RangeReviewEntryRule interface {
	Check(item *RangeReviewEntry) []string
}

type RangeReviewEntryQuantityRangeRule struct {
	Min int
	Max int
}

var _ RangeReviewEntryRule = (*RangeReviewEntryQuantityRangeRule)(nil)

func (r *RangeReviewEntryQuantityRangeRule) Check(item *RangeReviewEntry) []string {
	value := item.Quantity
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, r.Max))
	}
	return problems
}

type RangeReviewEntryCodePrefixRule struct {
	Prefix string
}

var _ RangeReviewEntryRule = (*RangeReviewEntryCodePrefixRule)(nil)

func (r *RangeReviewEntryCodePrefixRule) Check(item *RangeReviewEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RangeReviewEntryOwnerIDLengthRule struct {
	MaxLength int
}

var _ RangeReviewEntryRule = (*RangeReviewEntryOwnerIDLengthRule)(nil)

func (r *RangeReviewEntryOwnerIDLengthRule) Check(item *RangeReviewEntry) []string {
	size := len(item.OwnerID)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewEntryNotesLengthRule struct {
	MaxLength int
}

var _ RangeReviewEntryRule = (*RangeReviewEntryNotesLengthRule)(nil)

func (r *RangeReviewEntryNotesLengthRule) Check(item *RangeReviewEntry) []string {
	size := len(item.Notes)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RangeReviewEntryValidator runs every rule of a range review entry.
type RangeReviewEntryValidator struct {
	Rules []RangeReviewEntryRule
}

func (r *RangeReviewEntryValidator) Validate(item *RangeReviewEntry) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewEntryValidator) RequireValid(item *RangeReviewEntry) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewEntryValidator) ValidateAll(items []*RangeReviewEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewEntryValidator() *RangeReviewEntryValidator {
	return &RangeReviewEntryValidator{
		Rules: []RangeReviewEntryRule{
			&RangeReviewEntryQuantityRangeRule{Min: 255, Max: 1000},
			&RangeReviewEntryCodePrefixRule{Prefix: "ACM"},
			&RangeReviewEntryOwnerIDLengthRule{MaxLength: 64},
			&RangeReviewEntryNotesLengthRule{MaxLength: 80},
		},
	}
}

// RangeReviewEntryView how screens and exports show a range review entry.
type RangeReviewEntryView struct {
	Code        string
	Label       string
	OwnerIDText string
	Notes       string
	BasketSize  string
	Margin      string
	Maximum     string
	Quantity    string
	StatusLabel string
}

func ToRangeReviewEntryView(item *RangeReviewEntry) *RangeReviewEntryView {
	return &RangeReviewEntryView{
		Code:        item.Code,
		Label:       item.Label,
		OwnerIDText: text.Truncate(item.OwnerID, 80),
		Notes:       item.Notes,
		BasketSize:  strconv.Itoa(item.BasketSize),
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Quantity:    strconv.Itoa(item.Quantity),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewEntryViews(items []*RangeReviewEntry) []*RangeReviewEntryView {
	views := []*RangeReviewEntryView{}
	for _, item := range items {
		views = append(views, ToRangeReviewEntryView(item))
	}
	return views
}

func SumRangeReviewEntryView(view *RangeReviewEntryView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return float64(parsedBasketSize) + parsedMargin + parsedMaximum, nil
}

func RangeReviewEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func RangeReviewEntryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.18
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func RangeReviewEntryBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
