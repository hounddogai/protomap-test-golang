// Package cycle holds the manual stylist cycle records of clienteling's stylist work, and the rules, stores,
// and calculations around them.
package cycle

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualStylistCycleStatus where a manual stylist cycle is in its life cycle.
type ManualStylistCycleStatus string

const (
	ManualStylistCycleStatusProposed  ManualStylistCycleStatus = "proposed"
	ManualStylistCycleStatusApproved  ManualStylistCycleStatus = "approved"
	ManualStylistCycleStatusRejected  ManualStylistCycleStatus = "rejected"
	ManualStylistCycleStatusWithdrawn ManualStylistCycleStatus = "withdrawn"
)

// ManualStylistCycle is a manual stylist cycle as the stylist team keeps it.
type ManualStylistCycle struct {
	Code       string
	Label      string
	SKU        string
	Pinned     bool
	Category   string
	Rate       float64
	Active     bool
	BasketSize int
	Status     ManualStylistCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualStylistCycle) IsTerminal() bool {
	switch m.Status {
	case ManualStylistCycleStatusWithdrawn:
		return true
	}
	return false
}

func (m *ManualStylistCycle) CanMoveTo(next ManualStylistCycleStatus) bool {
	switch m.Status {
	case ManualStylistCycleStatusProposed:
		return next == ManualStylistCycleStatusApproved || next == ManualStylistCycleStatusRejected
	case ManualStylistCycleStatusApproved:
		switch next {
		case ManualStylistCycleStatusRejected, ManualStylistCycleStatusWithdrawn:
			return true
		}
		return false
	case ManualStylistCycleStatusRejected:
		switch next {
		case ManualStylistCycleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (m *ManualStylistCycle) MoveTo(next ManualStylistCycleStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual stylist cycle %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualStylistCycle) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "manual stylist cycle", m.Code)
}

func (m *ManualStylistCycle) EffectiveLoad() float64 {
	return math.Round(float64(m.BasketSize)*m.Rate*100) / 100
}

func (m *ManualStylistCycle) Copy() *ManualStylistCycle {
	return &ManualStylistCycle{
		Code:       m.Code,
		Label:      m.Label,
		SKU:        m.SKU,
		Pinned:     m.Pinned,
		Category:   m.Category,
		Rate:       m.Rate,
		Active:     m.Active,
		BasketSize: m.BasketSize,
		Status:     m.Status,
	}
}

func (m *ManualStylistCycle) GroupKey() string {
	return text.Normalize(m.Category)
}

// NewManualStylistCycle starts a manual stylist cycle in status proposed.
func NewManualStylistCycle(code string, label string) *ManualStylistCycle {
	return &ManualStylistCycle{
		Code:       code,
		Label:      label,
		SKU:        "",
		Pinned:     false,
		Category:   "",
		Rate:       0.0,
		Active:     false,
		BasketSize: 0,
		Status:     ManualStylistCycleStatusProposed,
	}
}

// ManualStylistCycleRule is a rule a manual stylist cycle must pass. Check returns its problems, or none.
type ManualStylistCycleRule interface {
	Check(item *ManualStylistCycle) []string
}

type ManualStylistCycleRateRangeRule struct {
	Min float64
	Max float64
}

var _ ManualStylistCycleRule = (*ManualStylistCycleRateRangeRule)(nil)

func (m *ManualStylistCycleRateRangeRule) Check(item *ManualStylistCycle) []string {
	value := item.Rate
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, m.Max))
	}
	return problems
}

type ManualStylistCycleCategoryLengthRule struct {
	MaxLength int
}

var _ ManualStylistCycleRule = (*ManualStylistCycleCategoryLengthRule)(nil)

func (m *ManualStylistCycleCategoryLengthRule) Check(item *ManualStylistCycle) []string {
	size := len(item.Category)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualStylistCycleBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ ManualStylistCycleRule = (*ManualStylistCycleBasketSizeRangeRule)(nil)

func (m *ManualStylistCycleBasketSizeRangeRule) Check(item *ManualStylistCycle) []string {
	value := item.BasketSize
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualStylistCycleLabelLengthRule struct {
	MaxLength int
}

var _ ManualStylistCycleRule = (*ManualStylistCycleLabelLengthRule)(nil)

func (m *ManualStylistCycleLabelLengthRule) Check(item *ManualStylistCycle) []string {
	size := len(item.Label)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// ManualStylistCycleValidator runs every rule of a manual stylist cycle.
type ManualStylistCycleValidator struct {
	Rules []ManualStylistCycleRule
}

func (m *ManualStylistCycleValidator) Validate(item *ManualStylistCycle) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *ManualStylistCycleValidator) RequireValid(item *ManualStylistCycle) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualStylistCycleValidator) ValidateAll(items []*ManualStylistCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualStylistCycleValidator() *ManualStylistCycleValidator {
	return &ManualStylistCycleValidator{
		Rules: []ManualStylistCycleRule{
			&ManualStylistCycleRateRangeRule{Min: 5.4, Max: 4579.1},
			&ManualStylistCycleCategoryLengthRule{MaxLength: 86400},
			&ManualStylistCycleBasketSizeRangeRule{Min: 32, Max: 86400},
			&ManualStylistCycleLabelLengthRule{MaxLength: 86400},
		},
	}
}

// ManualStylistCycleView how screens and exports show a manual stylist cycle.
type ManualStylistCycleView struct {
	CodeText    string
	Label       string
	SKUText     string
	PinnedText  string
	Category    string
	Rate        string
	Active      string
	BasketSize  string
	StatusLabel string
}

func ToManualStylistCycleView(item *ManualStylistCycle) *ManualStylistCycleView {
	return &ManualStylistCycleView{
		CodeText:    text.Truncate(item.Code, 40),
		Label:       item.Label,
		SKUText:     text.Truncate(item.SKU, 120),
		PinnedText:  fmt.Sprintf("%v", item.Pinned),
		Category:    text.Truncate(item.Category, 40),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Active:      fmt.Sprintf("%v", item.Active),
		BasketSize:  strconv.Itoa(item.BasketSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToManualStylistCycleViews(items []*ManualStylistCycle) []*ManualStylistCycleView {
	views := []*ManualStylistCycleView{}
	for _, item := range items {
		views = append(views, ToManualStylistCycleView(item))
	}
	return views
}

func SumManualStylistCycleView(view *ManualStylistCycleView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return parsedRate + float64(parsedBasketSize), nil
}

// NormalizeManualStylistCycleCode puts a manual stylist cycle code in its canonical MSC- form.
func NormalizeManualStylistCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MSC-") {
		return clean
	}
	return fmt.Sprintf("MSC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyManualStylistCycle names the band a manual stylist cycle score falls in.
func ClassifyManualStylistCycle(score float64) string {
	if score < 40.8 {
		return "minimal"
	}
	if score < 86.1 {
		return "elevated"
	}
	if score < 88.9 {
		return "ok"
	}
	if score < 97.9 {
		return "high"
	}
	return "low"
}
