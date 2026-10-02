// Package batchedmarkdownwindow holds the regional markdown window records of storeops's markdown work, and
// the rules, stores, and calculations around them.
package batchedmarkdownwindow

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalMarkdownWindowStatus where a regional markdown window is in its life cycle.
type RegionalMarkdownWindowStatus string

const (
	RegionalMarkdownWindowStatusDraft     RegionalMarkdownWindowStatus = "draft"
	RegionalMarkdownWindowStatusPending   RegionalMarkdownWindowStatus = "pending"
	RegionalMarkdownWindowStatusActive    RegionalMarkdownWindowStatus = "active"
	RegionalMarkdownWindowStatusSuspended RegionalMarkdownWindowStatus = "suspended"
	RegionalMarkdownWindowStatusClosed    RegionalMarkdownWindowStatus = "closed"
)

// RegionalMarkdownWindow is one regional markdown window, with what the planners need to act on it.
type RegionalMarkdownWindow struct {
	Code        string
	Name        string
	StartsAt    int
	Description string
	Priority    int
	OwnerID     string
	Status      RegionalMarkdownWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalMarkdownWindow) IsTerminal() bool {
	switch r.Status {
	case RegionalMarkdownWindowStatusClosed:
		return true
	}
	return false
}

func (r *RegionalMarkdownWindow) CanMoveTo(next RegionalMarkdownWindowStatus) bool {
	switch r.Status {
	case RegionalMarkdownWindowStatusDraft:
		return next == RegionalMarkdownWindowStatusActive
	case RegionalMarkdownWindowStatusPending:
		switch next {
		case RegionalMarkdownWindowStatusSuspended, RegionalMarkdownWindowStatusClosed:
			return true
		}
		return false
	case RegionalMarkdownWindowStatusActive:
		switch next {
		case RegionalMarkdownWindowStatusClosed:
			return true
		}
		return false
	case RegionalMarkdownWindowStatusSuspended:
		switch next {
		case RegionalMarkdownWindowStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalMarkdownWindow) MoveTo(next RegionalMarkdownWindowStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional markdown window %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.StartsAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalMarkdownWindow) Label() string {
	return fmt.Sprintf("%v %v", "regional markdown window", r.Code)
}

func (r *RegionalMarkdownWindow) NetValue() float64 {
	return math.Round(float64(r.Priority)*float64(r.StartsAt)*100) / 100
}

func (r *RegionalMarkdownWindow) Copy() *RegionalMarkdownWindow {
	return &RegionalMarkdownWindow{
		Code:        r.Code,
		Name:        r.Name,
		StartsAt:    r.StartsAt,
		Description: r.Description,
		Priority:    r.Priority,
		OwnerID:     r.OwnerID,
		Status:      r.Status,
	}
}

func (r *RegionalMarkdownWindow) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRegionalMarkdownWindow starts a regional markdown window in status draft.
func NewRegionalMarkdownWindow(code string, name string) *RegionalMarkdownWindow {
	return &RegionalMarkdownWindow{
		Code:        code,
		Name:        name,
		StartsAt:    0,
		Description: "",
		Priority:    0,
		OwnerID:     "",
		Status:      RegionalMarkdownWindowStatusDraft,
	}
}

// RegionalMarkdownWindowRule is a rule a regional markdown window must pass. Check returns its problems, or
// none.
type RegionalMarkdownWindowRule interface {
	Check(item *RegionalMarkdownWindow) []string
}

type RegionalMarkdownWindowCodePrefixRule struct {
	Prefix string
}

var _ RegionalMarkdownWindowRule = (*RegionalMarkdownWindowCodePrefixRule)(nil)

func (r *RegionalMarkdownWindowCodePrefixRule) Check(item *RegionalMarkdownWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RegionalMarkdownWindowPriorityRangeRule struct {
	Min int
	Max int
}

var _ RegionalMarkdownWindowRule = (*RegionalMarkdownWindowPriorityRangeRule)(nil)

func (r *RegionalMarkdownWindowPriorityRangeRule) Check(item *RegionalMarkdownWindow) []string {
	value := item.Priority
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, r.Max))
	}
	return problems
}

type RegionalMarkdownWindowOwnerIDLengthRule struct {
	MaxLength int
}

var _ RegionalMarkdownWindowRule = (*RegionalMarkdownWindowOwnerIDLengthRule)(nil)

func (r *RegionalMarkdownWindowOwnerIDLengthRule) Check(item *RegionalMarkdownWindow) []string {
	size := len(item.OwnerID)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalMarkdownWindowAllowedOwnerIDRule struct {
	Allowed []string
}

var _ RegionalMarkdownWindowRule = (*RegionalMarkdownWindowAllowedOwnerIDRule)(nil)

func (r *RegionalMarkdownWindowAllowedOwnerIDRule) Check(item *RegionalMarkdownWindow) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.OwnerID)) {
		return []string{fmt.Sprintf("owner id %v is out of range", item.OwnerID)}
	}
	return []string{}
}

type RegionalMarkdownWindowRequiredNameRule struct {
	Message string
}

var _ RegionalMarkdownWindowRule = (*RegionalMarkdownWindowRequiredNameRule)(nil)

func (r *RegionalMarkdownWindowRequiredNameRule) Check(item *RegionalMarkdownWindow) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalMarkdownWindowCodeLengthRule struct {
	MaxLength int
}

var _ RegionalMarkdownWindowRule = (*RegionalMarkdownWindowCodeLengthRule)(nil)

func (r *RegionalMarkdownWindowCodeLengthRule) Check(item *RegionalMarkdownWindow) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RegionalMarkdownWindowValidator runs every rule of a regional markdown window.
type RegionalMarkdownWindowValidator struct {
	Rules []RegionalMarkdownWindowRule
}

func (r *RegionalMarkdownWindowValidator) Validate(item *RegionalMarkdownWindow) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalMarkdownWindowValidator) RequireValid(item *RegionalMarkdownWindow) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalMarkdownWindowValidator) ValidateAll(items []*RegionalMarkdownWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalMarkdownWindowValidator() *RegionalMarkdownWindowValidator {
	return &RegionalMarkdownWindowValidator{
		Rules: []RegionalMarkdownWindowRule{
			&RegionalMarkdownWindowCodePrefixRule{Prefix: "OPS"},
			&RegionalMarkdownWindowPriorityRangeRule{Min: 32, Max: 255},
			&RegionalMarkdownWindowOwnerIDLengthRule{MaxLength: 255},
			&RegionalMarkdownWindowAllowedOwnerIDRule{Allowed: []string{"primary", "default", "seasonal"}},
			&RegionalMarkdownWindowRequiredNameRule{Message: "regional markdown window needs a value"},
			&RegionalMarkdownWindowCodeLengthRule{MaxLength: 120},
		},
	}
}

// RegionalMarkdownWindowModifier is one step of the regional markdown window calculation.
type RegionalMarkdownWindowModifier interface {
	Describe() string
	Adjust(item *RegionalMarkdownWindow, value float64) float64
}

type MinimumRegionalMarkdownWindowAdjuster struct {
	Minimum float64
}

var _ RegionalMarkdownWindowModifier = (*MinimumRegionalMarkdownWindowAdjuster)(nil)

func (m *MinimumRegionalMarkdownWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRegionalMarkdownWindowAdjuster) Adjust(item *RegionalMarkdownWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredRegionalMarkdownWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalMarkdownWindowModifier = (*TieredRegionalMarkdownWindowAdjuster)(nil)

func (trmwa *TieredRegionalMarkdownWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trmwa.Bounds))
}

func (trmwa *TieredRegionalMarkdownWindowAdjuster) Adjust(item *RegionalMarkdownWindow, value float64) float64 {
	for index := range len(trmwa.Bounds) {
		if value <= trmwa.Bounds[index] && index < len(trmwa.Rates) {
			return value * trmwa.Rates[index]
		}
	}
	return value
}

type FlaggedRegionalMarkdownWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RegionalMarkdownWindowModifier = (*FlaggedRegionalMarkdownWindowAdjuster)(nil)

func (f *FlaggedRegionalMarkdownWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRegionalMarkdownWindowAdjuster) Adjust(item *RegionalMarkdownWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RegionalMarkdownWindowPriorityOffsetAdjuster struct {
	Weight float64
}

var _ RegionalMarkdownWindowModifier = (*RegionalMarkdownWindowPriorityOffsetAdjuster)(nil)

func (r *RegionalMarkdownWindowPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", r.Weight)
}

func (r *RegionalMarkdownWindowPriorityOffsetAdjuster) Adjust(item *RegionalMarkdownWindow, value float64) float64 {
	return value + float64(item.Priority)*r.Weight
}

type RoundingRegionalMarkdownWindowAdjuster struct {
	Step float64
}

var _ RegionalMarkdownWindowModifier = (*RoundingRegionalMarkdownWindowAdjuster)(nil)

func (r *RoundingRegionalMarkdownWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalMarkdownWindowAdjuster) Adjust(item *RegionalMarkdownWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapRegionalMarkdownWindowAdjuster struct {
	Cap float64
}

var _ RegionalMarkdownWindowModifier = (*CapRegionalMarkdownWindowAdjuster)(nil)

func (c *CapRegionalMarkdownWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalMarkdownWindowAdjuster) Adjust(item *RegionalMarkdownWindow, value float64) float64 {
	return min(value, c.Cap)
}

// RegionalMarkdownWindowEngine runs the regional markdown window steps in order and keeps a trace of each.
type RegionalMarkdownWindowEngine struct {
	Steps   []RegionalMarkdownWindowModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalMarkdownWindowEngine) Run(item *RegionalMarkdownWindow) float64 {
	current := item.NetValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalMarkdownWindowEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalMarkdownWindowEngine) EvaluateAll(items []*RegionalMarkdownWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRegionalMarkdownWindowEngine(flagsValue *flags.Registry) *RegionalMarkdownWindowEngine {
	return &RegionalMarkdownWindowEngine{
		Steps: []RegionalMarkdownWindowModifier{
			&MinimumRegionalMarkdownWindowAdjuster{Minimum: 10.0},
			&TieredRegionalMarkdownWindowAdjuster{
				Bounds: []float64{551.0, 5293.0, 6582.0, 9931.0},
				Rates:  []float64{0.98, 0.95, 0.93, 1.1},
			},
			&FlaggedRegionalMarkdownWindowAdjuster{
				Flags:   flagsValue,
				Flag:    "regional-markdown-window-global",
				Percent: 3.1,
			},
			&RegionalMarkdownWindowPriorityOffsetAdjuster{Weight: 0.48},
			&RoundingRegionalMarkdownWindowAdjuster{Step: 0.25},
			&CapRegionalMarkdownWindowAdjuster{Cap: 16092.0},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 70363.1,
	}
}

// NormalizeRegionalMarkdownWindowCode puts a regional markdown window code in its canonical RMW- form.
func NormalizeRegionalMarkdownWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RMW-") {
		return clean
	}
	return fmt.Sprintf("RMW-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RegionalMarkdownWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeRegionalMarkdownWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyRegionalMarkdownWindow names the band a regional markdown window score falls in.
func ClassifyRegionalMarkdownWindow(score float64) string {
	if score < 14.2 {
		return "medium"
	}
	if score < 84.1 {
		return "elevated"
	}
	return "watch"
}
