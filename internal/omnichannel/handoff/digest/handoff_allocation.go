package digest

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffAllocationStatus where a handoff allocation is in its life cycle.
type HandoffAllocationStatus string

const (
	HandoffAllocationStatusRequested HandoffAllocationStatus = "requested"
	HandoffAllocationStatusGranted   HandoffAllocationStatus = "granted"
	HandoffAllocationStatusRevoked   HandoffAllocationStatus = "revoked"
	HandoffAllocationStatusExpired   HandoffAllocationStatus = "expired"
)

// HandoffAllocation is the record of a handoff allocation and its current status.
type HandoffAllocation struct {
	Code     string
	Title    string
	StoreID  string
	Locale   string
	Checksum string
	Reviewer string
	EndsAt   int
	Status   HandoffAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffAllocation) IsTerminal() bool {
	switch h.Status {
	case HandoffAllocationStatusExpired:
		return true
	}
	return false
}

func (h *HandoffAllocation) CanMoveTo(next HandoffAllocationStatus) bool {
	switch h.Status {
	case HandoffAllocationStatusRequested:
		return next == HandoffAllocationStatusGranted || next == HandoffAllocationStatusExpired
	case HandoffAllocationStatusGranted:
		switch next {
		case HandoffAllocationStatusRevoked:
			return true
		}
		return false
	case HandoffAllocationStatusRevoked:
		switch next {
		case HandoffAllocationStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffAllocation) MoveTo(next HandoffAllocationStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff allocation %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.EndsAt = int(time.Now().Unix())
	return nil
}

func (h *HandoffAllocation) Label() string {
	return fmt.Sprintf("%v %v", "handoff allocation", h.Code)
}

func (h *HandoffAllocation) MeasuredValue() float64 {
	return float64(h.EndsAt)
}

func (h *HandoffAllocation) Copy() *HandoffAllocation {
	return &HandoffAllocation{
		Code:     h.Code,
		Title:    h.Title,
		StoreID:  h.StoreID,
		Locale:   h.Locale,
		Checksum: h.Checksum,
		Reviewer: h.Reviewer,
		EndsAt:   h.EndsAt,
		Status:   h.Status,
	}
}

func (h *HandoffAllocation) GroupKey() string {
	return text.Normalize(h.Locale)
}

// NewHandoffAllocation starts a handoff allocation in status requested.
func NewHandoffAllocation(code string, title string) *HandoffAllocation {
	return &HandoffAllocation{
		Code:     code,
		Title:    title,
		StoreID:  "",
		Locale:   "",
		Checksum: "",
		Reviewer: "",
		EndsAt:   0,
		Status:   HandoffAllocationStatusRequested,
	}
}

// HandoffAllocationRule is a rule a handoff allocation must pass. Check returns its problems, or none.
type HandoffAllocationRule interface {
	Check(item *HandoffAllocation) []string
}

type HandoffAllocationLocaleLengthRule struct {
	MaxLength int
}

var _ HandoffAllocationRule = (*HandoffAllocationLocaleLengthRule)(nil)

func (h *HandoffAllocationLocaleLengthRule) Check(item *HandoffAllocation) []string {
	size := len(item.Locale)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffAllocationCodeLengthRule struct {
	MaxLength int
}

var _ HandoffAllocationRule = (*HandoffAllocationCodeLengthRule)(nil)

func (h *HandoffAllocationCodeLengthRule) Check(item *HandoffAllocation) []string {
	size := len(item.Code)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffAllocationRequiredStoreIDRule struct {
	Message string
}

var _ HandoffAllocationRule = (*HandoffAllocationRequiredStoreIDRule)(nil)

func (h *HandoffAllocationRequiredStoreIDRule) Check(item *HandoffAllocation) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffAllocationRequiredLocaleRule struct {
	Message string
}

var _ HandoffAllocationRule = (*HandoffAllocationRequiredLocaleRule)(nil)

func (h *HandoffAllocationRequiredLocaleRule) Check(item *HandoffAllocation) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{h.Message}
	}
	return []string{}
}

// HandoffAllocationValidator runs every rule of a handoff allocation.
type HandoffAllocationValidator struct {
	Rules []HandoffAllocationRule
}

func (h *HandoffAllocationValidator) Validate(item *HandoffAllocation) []string {
	problems := []string{}
	for _, rule := range h.Rules {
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

func (h *HandoffAllocationValidator) RequireValid(item *HandoffAllocation) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffAllocationValidator) ValidateAll(items []*HandoffAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffAllocationValidator() *HandoffAllocationValidator {
	return &HandoffAllocationValidator{
		Rules: []HandoffAllocationRule{
			&HandoffAllocationLocaleLengthRule{MaxLength: 64},
			&HandoffAllocationCodeLengthRule{MaxLength: 255},
			&HandoffAllocationRequiredStoreIDRule{Message: "handoff allocation needs this field"},
			&HandoffAllocationRequiredLocaleRule{Message: "handoff allocation needs this field"},
		},
	}
}

// HandoffAllocationModifier is one step of the handoff allocation calculation.
type HandoffAllocationModifier interface {
	Describe() string
	Adjust(item *HandoffAllocation, value float64) float64
}

type TieredHandoffAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffAllocationModifier = (*TieredHandoffAllocationAdjuster)(nil)

func (thaa *TieredHandoffAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thaa.Bounds))
}

func (thaa *TieredHandoffAllocationAdjuster) Adjust(item *HandoffAllocation, value float64) float64 {
	for index := range len(thaa.Bounds) {
		if value <= thaa.Bounds[index] && index < len(thaa.Rates) {
			return value * thaa.Rates[index]
		}
	}
	return value
}

type FlaggedHandoffAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ HandoffAllocationModifier = (*FlaggedHandoffAllocationAdjuster)(nil)

func (f *FlaggedHandoffAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedHandoffAllocationAdjuster) Adjust(item *HandoffAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LocaleHandoffAllocationAdjuster struct {
	Factors map[string]float64
}

var _ HandoffAllocationModifier = (*LocaleHandoffAllocationAdjuster)(nil)

func (l *LocaleHandoffAllocationAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleHandoffAllocationAdjuster) Adjust(item *HandoffAllocation, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapHandoffAllocationAdjuster struct {
	Cap float64
}

var _ HandoffAllocationModifier = (*CapHandoffAllocationAdjuster)(nil)

func (c *CapHandoffAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoffAllocationAdjuster) Adjust(item *HandoffAllocation, value float64) float64 {
	return min(value, c.Cap)
}

// HandoffAllocationEngine runs the handoff allocation steps in order and keeps a trace of each.
type HandoffAllocationEngine struct {
	Steps   []HandoffAllocationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffAllocationEngine) Compute(item *HandoffAllocation) float64 {
	current := item.MeasuredValue()
	h.Trace = []string{}
	for index := range len(h.Steps) {
		step := h.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			h.Trace = append(h.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < h.Floor {
		return h.Floor
	}
	if current > h.Ceiling {
		return h.Ceiling
	}
	return current
}

func (h *HandoffAllocationEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffAllocationEngine) EvaluateAll(items []*HandoffAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Compute(item)
	}
	return results
}

func DefaultHandoffAllocationEngine(flagsValue *flags.Registry) *HandoffAllocationEngine {
	return &HandoffAllocationEngine{
		Steps: []HandoffAllocationModifier{
			&TieredHandoffAllocationAdjuster{Bounds: []float64{4007.0, 4764.0}, Rates: []float64{0.99, 0.85}},
			&FlaggedHandoffAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "handoff-allocation-tiered",
				Percent: -0.6,
			},
			&LocaleHandoffAllocationAdjuster{
				Factors: map[string]float64{"online": 1.2, "central": 1.39, "north": 0.76},
			},
			&CapHandoffAllocationAdjuster{Cap: 9370.0},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 6215.0,
	}
}

// HandoffAllocationView how screens and exports show a handoff allocation.
type HandoffAllocationView struct {
	Code        string
	TitleText   string
	StoreIDText string
	LocaleText  string
	Checksum    string
	Reviewer    string
	EndsAt      string
	StatusLabel string
}

func ToHandoffAllocationView(item *HandoffAllocation) *HandoffAllocationView {
	return &HandoffAllocationView{
		Code:        item.Code,
		TitleText:   item.Title,
		StoreIDText: text.Truncate(item.StoreID, 40),
		LocaleText:  text.Truncate(item.Locale, 80),
		Checksum:    item.Checksum,
		Reviewer:    item.Reviewer,
		EndsAt:      strconv.Itoa(item.EndsAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToHandoffAllocationViews(items []*HandoffAllocation) []*HandoffAllocationView {
	views := []*HandoffAllocationView{}
	for _, item := range items {
		views = append(views, ToHandoffAllocationView(item))
	}
	return views
}

func SumHandoffAllocationView(view *HandoffAllocationView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedEndsAt), nil
}

func HandoffAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func HandoffAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.98
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
