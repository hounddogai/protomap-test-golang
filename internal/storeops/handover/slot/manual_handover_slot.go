// Package slot holds the manual handover slot records of storeops's handover work, and the rules, stores, and
// calculations around them.
package slot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualHandoverSlotStatus where a manual handover slot is in its life cycle.
type ManualHandoverSlotStatus string

const (
	ManualHandoverSlotStatusIdle     ManualHandoverSlotStatus = "idle"
	ManualHandoverSlotStatusWarming  ManualHandoverSlotStatus = "warming"
	ManualHandoverSlotStatusReady    ManualHandoverSlotStatus = "ready"
	ManualHandoverSlotStatusDraining ManualHandoverSlotStatus = "draining"
	ManualHandoverSlotStatusStopped  ManualHandoverSlotStatus = "stopped"
)

// ManualHandoverSlot is one manual handover slot, with what the planners need to act on it.
type ManualHandoverSlot struct {
	Code     string
	Label    string
	Budget   float64
	Phone    string
	Name     string
	Checksum string
	Reviewer string
	Source   string
	Status   ManualHandoverSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualHandoverSlot) IsTerminal() bool {
	switch m.Status {
	case ManualHandoverSlotStatusStopped:
		return true
	}
	return false
}

func (m *ManualHandoverSlot) CanMoveTo(next ManualHandoverSlotStatus) bool {
	switch m.Status {
	case ManualHandoverSlotStatusIdle:
		switch next {
		case ManualHandoverSlotStatusWarming, ManualHandoverSlotStatusDraining:
			return true
		}
		return false
	case ManualHandoverSlotStatusWarming:
		switch next {
		case ManualHandoverSlotStatusReady, ManualHandoverSlotStatusStopped:
			return true
		}
		return false
	case ManualHandoverSlotStatusReady:
		switch next {
		case ManualHandoverSlotStatusStopped:
			return true
		}
		return false
	case ManualHandoverSlotStatusDraining:
		return next == ManualHandoverSlotStatusStopped
	}
	return false
}

func (m *ManualHandoverSlot) MoveTo(next ManualHandoverSlotStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual handover slot %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualHandoverSlot) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", m.Code, m.Label)
}

func (m *ManualHandoverSlot) MeasuredValue() float64 {
	return m.Budget
}

func (m *ManualHandoverSlot) Copy() *ManualHandoverSlot {
	return &ManualHandoverSlot{
		Code:     m.Code,
		Label:    m.Label,
		Budget:   m.Budget,
		Phone:    m.Phone,
		Name:     m.Name,
		Checksum: m.Checksum,
		Reviewer: m.Reviewer,
		Source:   m.Source,
		Status:   m.Status,
	}
}

func (m *ManualHandoverSlot) GroupKey() string {
	return text.Normalize(m.Source)
}

// NewManualHandoverSlot starts a manual handover slot in status idle.
func NewManualHandoverSlot(code string, label string) *ManualHandoverSlot {
	return &ManualHandoverSlot{
		Code:     code,
		Label:    label,
		Budget:   0.0,
		Phone:    "",
		Name:     "",
		Checksum: "",
		Reviewer: "",
		Source:   "",
		Status:   ManualHandoverSlotStatusIdle,
	}
}

// ManualHandoverSlotRule is a rule a manual handover slot must pass. Check returns its problems, or none.
type ManualHandoverSlotRule interface {
	Check(item *ManualHandoverSlot) []string
}

type ManualHandoverSlotPhoneLengthRule struct {
	MaxLength int
}

var _ ManualHandoverSlotRule = (*ManualHandoverSlotPhoneLengthRule)(nil)

func (m *ManualHandoverSlotPhoneLengthRule) Check(item *ManualHandoverSlot) []string {
	size := len(item.Phone)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualHandoverSlotCodeLengthRule struct {
	MaxLength int
}

var _ ManualHandoverSlotRule = (*ManualHandoverSlotCodeLengthRule)(nil)

func (m *ManualHandoverSlotCodeLengthRule) Check(item *ManualHandoverSlot) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualHandoverSlotRequiredNameRule struct {
	Message string
}

var _ ManualHandoverSlotRule = (*ManualHandoverSlotRequiredNameRule)(nil)

func (m *ManualHandoverSlotRequiredNameRule) Check(item *ManualHandoverSlot) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualHandoverSlotRequiredPhoneRule struct {
	Message string
}

var _ ManualHandoverSlotRule = (*ManualHandoverSlotRequiredPhoneRule)(nil)

func (m *ManualHandoverSlotRequiredPhoneRule) Check(item *ManualHandoverSlot) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// ManualHandoverSlotValidator runs every rule of a manual handover slot.
type ManualHandoverSlotValidator struct {
	Rules []ManualHandoverSlotRule
}

func (m *ManualHandoverSlotValidator) Validate(item *ManualHandoverSlot) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualHandoverSlotValidator) RequireValid(item *ManualHandoverSlot) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualHandoverSlotValidator) ValidateAll(items []*ManualHandoverSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualHandoverSlotValidator() *ManualHandoverSlotValidator {
	return &ManualHandoverSlotValidator{
		Rules: []ManualHandoverSlotRule{
			&ManualHandoverSlotPhoneLengthRule{MaxLength: 3600},
			&ManualHandoverSlotCodeLengthRule{MaxLength: 3600},
			&ManualHandoverSlotRequiredNameRule{Message: "manual handover slot needs an entry"},
			&ManualHandoverSlotRequiredPhoneRule{Message: "manual handover slot needs a value"},
		},
	}
}

// ManualHandoverSlotFactor is one step of the manual handover slot calculation.
type ManualHandoverSlotFactor interface {
	Describe() string
	Adjust(item *ManualHandoverSlot, value float64) float64
}

type MinimumManualHandoverSlotAdjuster struct {
	Minimum float64
}

var _ ManualHandoverSlotFactor = (*MinimumManualHandoverSlotAdjuster)(nil)

func (m *MinimumManualHandoverSlotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumManualHandoverSlotAdjuster) Adjust(item *ManualHandoverSlot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ManualHandoverSlotBudgetOffsetAdjuster struct {
	Weight float64
}

var _ ManualHandoverSlotFactor = (*ManualHandoverSlotBudgetOffsetAdjuster)(nil)

func (m *ManualHandoverSlotBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", m.Weight)
}

func (m *ManualHandoverSlotBudgetOffsetAdjuster) Adjust(item *ManualHandoverSlot, value float64) float64 {
	return value + item.Budget*m.Weight
}

type FlaggedManualHandoverSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualHandoverSlotFactor = (*FlaggedManualHandoverSlotAdjuster)(nil)

func (f *FlaggedManualHandoverSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualHandoverSlotAdjuster) Adjust(item *ManualHandoverSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapManualHandoverSlotAdjuster struct {
	Cap float64
}

var _ ManualHandoverSlotFactor = (*CapManualHandoverSlotAdjuster)(nil)

func (c *CapManualHandoverSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualHandoverSlotAdjuster) Adjust(item *ManualHandoverSlot, value float64) float64 {
	return min(value, c.Cap)
}

// ManualHandoverSlotEngine runs the manual handover slot steps in order and keeps a trace of each.
type ManualHandoverSlotEngine struct {
	Steps   []ManualHandoverSlotFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualHandoverSlotEngine) Compute(item *ManualHandoverSlot) float64 {
	current := item.MeasuredValue()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *ManualHandoverSlotEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualHandoverSlotEngine) EvaluateAll(items []*ManualHandoverSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Compute(item)
	}
	return results
}

func DefaultManualHandoverSlotEngine(flagsValue *flags.Registry) *ManualHandoverSlotEngine {
	return &ManualHandoverSlotEngine{
		Steps: []ManualHandoverSlotFactor{
			&MinimumManualHandoverSlotAdjuster{Minimum: 36.9},
			&ManualHandoverSlotBudgetOffsetAdjuster{Weight: 1.04},
			&FlaggedManualHandoverSlotAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-handover-slot-tiered",
				Percent: 9.3,
			},
			&CapManualHandoverSlotAdjuster{Cap: 29424.0},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 95779.1,
	}
}

// ManualHandoverSlotView how screens and exports show a manual handover slot.
type ManualHandoverSlotView struct {
	Code        string
	LabelText   string
	Budget      string
	Phone       string
	NameText    string
	Checksum    string
	Reviewer    string
	Source      string
	StatusLabel string
}

func ToManualHandoverSlotView(item *ManualHandoverSlot) *ManualHandoverSlotView {
	return &ManualHandoverSlotView{
		Code:        item.Code,
		LabelText:   item.Label,
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Phone:       item.Phone,
		NameText:    item.Name,
		Checksum:    item.Checksum,
		Reviewer:    item.Reviewer,
		Source:      item.Source,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToManualHandoverSlotViews(items []*ManualHandoverSlot) []*ManualHandoverSlotView {
	views := []*ManualHandoverSlotView{}
	for _, item := range items {
		views = append(views, ToManualHandoverSlotView(item))
	}
	return views
}

func SumManualHandoverSlotView(view *ManualHandoverSlotView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedBudget, nil
}

func ManualHandoverSlotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// NormalizeManualHandoverSlotCode puts a manual handover slot code in its canonical MHS- form.
func NormalizeManualHandoverSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MHS-") {
		return clean
	}
	return fmt.Sprintf("MHS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ManualHandoverSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.8
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeManualHandoverSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
