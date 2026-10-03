package overrideitem

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoverCheckpointStatus where a handover checkpoint is in its life cycle.
type HandoverCheckpointStatus string

const (
	HandoverCheckpointStatusOpen     HandoverCheckpointStatus = "open"
	HandoverCheckpointStatusInReview HandoverCheckpointStatus = "in_review"
	HandoverCheckpointStatusResolved HandoverCheckpointStatus = "resolved"
	HandoverCheckpointStatusReopened HandoverCheckpointStatus = "reopened"
	HandoverCheckpointStatusArchived HandoverCheckpointStatus = "archived"
)

// HandoverCheckpoint is the record of a handover checkpoint and its current status.
type HandoverCheckpoint struct {
	Code         string
	Label        string
	TaxCode      string
	ListPrice    float64
	Checksum     string
	MarginRate   float64
	ContactEmail string
	UpdatedAt    int
	Status       HandoverCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverCheckpoint) IsTerminal() bool {
	switch h.Status {
	case HandoverCheckpointStatusArchived:
		return true
	}
	return false
}

func (h *HandoverCheckpoint) CanMoveTo(next HandoverCheckpointStatus) bool {
	switch h.Status {
	case HandoverCheckpointStatusOpen:
		switch next {
		case HandoverCheckpointStatusInReview, HandoverCheckpointStatusResolved:
			return true
		}
		return false
	case HandoverCheckpointStatusInReview:
		return next == HandoverCheckpointStatusArchived
	case HandoverCheckpointStatusResolved:
		switch next {
		case HandoverCheckpointStatusReopened, HandoverCheckpointStatusArchived:
			return true
		}
		return false
	case HandoverCheckpointStatusReopened:
		switch next {
		case HandoverCheckpointStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverCheckpoint) MoveTo(next HandoverCheckpointStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover checkpoint %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (h *HandoverCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", h.Code, h.Label)
}

func (h *HandoverCheckpoint) ProjectedExposure() float64 {
	return math.Round(float64(h.UpdatedAt)*h.ListPrice*100) / 100
}

func (h *HandoverCheckpoint) Copy() *HandoverCheckpoint {
	return &HandoverCheckpoint{
		Code:         h.Code,
		Label:        h.Label,
		TaxCode:      h.TaxCode,
		ListPrice:    h.ListPrice,
		Checksum:     h.Checksum,
		MarginRate:   h.MarginRate,
		ContactEmail: h.ContactEmail,
		UpdatedAt:    h.UpdatedAt,
		Status:       h.Status,
	}
}

func (h *HandoverCheckpoint) GroupKey() string {
	return text.Normalize(h.Label)
}

// NewHandoverCheckpoint starts a handover checkpoint in status open.
func NewHandoverCheckpoint(code string, label string) *HandoverCheckpoint {
	return &HandoverCheckpoint{
		Code:         code,
		Label:        label,
		TaxCode:      "",
		ListPrice:    0.0,
		Checksum:     "",
		MarginRate:   0.0,
		ContactEmail: "",
		UpdatedAt:    0,
		Status:       HandoverCheckpointStatusOpen,
	}
}

// HandoverCheckpointRule is a rule a handover checkpoint must pass. Check returns its problems, or none.
type HandoverCheckpointRule interface {
	Check(item *HandoverCheckpoint) []string
}

type HandoverCheckpointRequiredTaxCodeRule struct {
	Message string
}

var _ HandoverCheckpointRule = (*HandoverCheckpointRequiredTaxCodeRule)(nil)

func (h *HandoverCheckpointRequiredTaxCodeRule) Check(item *HandoverCheckpoint) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverCheckpointMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ HandoverCheckpointRule = (*HandoverCheckpointMarginRateRangeRule)(nil)

func (h *HandoverCheckpointMarginRateRangeRule) Check(item *HandoverCheckpoint) []string {
	value := item.MarginRate
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, h.Max))
	}
	return problems
}

type HandoverCheckpointCodePrefixRule struct {
	Prefix string
}

var _ HandoverCheckpointRule = (*HandoverCheckpointCodePrefixRule)(nil)

func (h *HandoverCheckpointCodePrefixRule) Check(item *HandoverCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

type HandoverCheckpointLabelLengthRule struct {
	MaxLength int
}

var _ HandoverCheckpointRule = (*HandoverCheckpointLabelLengthRule)(nil)

func (h *HandoverCheckpointLabelLengthRule) Check(item *HandoverCheckpoint) []string {
	size := len(item.Label)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

// HandoverCheckpointValidator runs every rule of a handover checkpoint.
type HandoverCheckpointValidator struct {
	Rules []HandoverCheckpointRule
}

func (h *HandoverCheckpointValidator) Validate(item *HandoverCheckpoint) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoverCheckpointValidator) RequireValid(item *HandoverCheckpoint) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverCheckpointValidator) ValidateAll(items []*HandoverCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverCheckpointValidator() *HandoverCheckpointValidator {
	return &HandoverCheckpointValidator{
		Rules: []HandoverCheckpointRule{
			&HandoverCheckpointRequiredTaxCodeRule{Message: "handover checkpoint needs this field"},
			&HandoverCheckpointMarginRateRangeRule{Min: 3.4, Max: 3712.3},
			&HandoverCheckpointCodePrefixRule{Prefix: "OPS"},
			&HandoverCheckpointLabelLengthRule{MaxLength: 64},
		},
	}
}

// HandoverCheckpointModifier is one step of the handover checkpoint calculation.
type HandoverCheckpointModifier interface {
	Describe() string
	Adjust(item *HandoverCheckpoint, value float64) float64
}

type TieredHandoverCheckpointAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoverCheckpointModifier = (*TieredHandoverCheckpointAdjuster)(nil)

func (thca *TieredHandoverCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thca.Bounds))
}

func (thca *TieredHandoverCheckpointAdjuster) Adjust(item *HandoverCheckpoint, value float64) float64 {
	for index := range len(thca.Bounds) {
		if value <= thca.Bounds[index] && index < len(thca.Rates) {
			return value * thca.Rates[index]
		}
	}
	return value
}

type LabelHandoverCheckpointAdjuster struct {
	Factors map[string]float64
}

var _ HandoverCheckpointModifier = (*LabelHandoverCheckpointAdjuster)(nil)

func (l *LabelHandoverCheckpointAdjuster) Describe() string {
	return "by label"
}

func (l *LabelHandoverCheckpointAdjuster) Adjust(item *HandoverCheckpoint, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedHandoverCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ HandoverCheckpointModifier = (*FlaggedHandoverCheckpointAdjuster)(nil)

func (f *FlaggedHandoverCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedHandoverCheckpointAdjuster) Adjust(item *HandoverCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// HandoverCheckpointEngine runs the handover checkpoint steps in order and keeps a trace of each.
type HandoverCheckpointEngine struct {
	Steps   []HandoverCheckpointModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoverCheckpointEngine) Evaluate(item *HandoverCheckpoint) float64 {
	current := item.ProjectedExposure()
	h.Trace = []string{}
	for _, step := range h.Steps {
		next := step.Adjust(item, current)
		h.Trace = append(h.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, h.Floor, h.Ceiling)
}

func (h *HandoverCheckpointEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoverCheckpointEngine) EvaluateAll(items []*HandoverCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Evaluate(item)
	}
	return results
}

func DefaultHandoverCheckpointEngine(flagsValue *flags.Registry) *HandoverCheckpointEngine {
	return &HandoverCheckpointEngine{
		Steps: []HandoverCheckpointModifier{
			&TieredHandoverCheckpointAdjuster{
				Bounds: []float64{2383.0, 2725.0, 9808.0},
				Rates:  []float64{0.86, 1.19, 0.99},
			},
			&LabelHandoverCheckpointAdjuster{Factors: map[string]float64{"east": 1.01}},
			&FlaggedHandoverCheckpointAdjuster{
				Flags:   flagsValue,
				Flag:    "handover-checkpoint-primary",
				Percent: -9.0,
			},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 90960.0,
	}
}

// HandoverCheckpointView how screens and exports show a handover checkpoint.
type HandoverCheckpointView struct {
	Code           string
	Label          string
	TaxCode        string
	ListPrice      string
	Checksum       string
	MarginRateText string
	ContactEmail   string
	UpdatedAt      string
	StatusLabel    string
}

func ToHandoverCheckpointView(item *HandoverCheckpoint) *HandoverCheckpointView {
	return &HandoverCheckpointView{
		Code:           text.Truncate(item.Code, 80),
		Label:          item.Label,
		TaxCode:        item.TaxCode,
		ListPrice:      strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Checksum:       item.Checksum,
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		ContactEmail:   text.Truncate(item.ContactEmail, 120),
		UpdatedAt:      strconv.Itoa(item.UpdatedAt),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToHandoverCheckpointViews(items []*HandoverCheckpoint) []*HandoverCheckpointView {
	views := []*HandoverCheckpointView{}
	for _, item := range items {
		views = append(views, ToHandoverCheckpointView(item))
	}
	return views
}

func SumHandoverCheckpointView(view *HandoverCheckpointView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedListPrice + parsedMarginRate + float64(parsedUpdatedAt), nil
}

func HandoverCheckpointSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func MergeHandoverCheckpointLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func HandoverCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
