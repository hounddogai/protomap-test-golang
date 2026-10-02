package rollup

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedPayoutHoldAllocationStatus where a batched payout hold allocation is in its life cycle.
type BatchedPayoutHoldAllocationStatus string

const (
	BatchedPayoutHoldAllocationStatusNew     BatchedPayoutHoldAllocationStatus = "new"
	BatchedPayoutHoldAllocationStatusQueued  BatchedPayoutHoldAllocationStatus = "queued"
	BatchedPayoutHoldAllocationStatusRunning BatchedPayoutHoldAllocationStatus = "running"
	BatchedPayoutHoldAllocationStatusDone    BatchedPayoutHoldAllocationStatus = "done"
	BatchedPayoutHoldAllocationStatusFailed  BatchedPayoutHoldAllocationStatus = "failed"
)

// BatchedPayoutHoldAllocation is the record of a batched payout hold allocation and its current status.
type BatchedPayoutHoldAllocation struct {
	Code       string
	Name       string
	Maximum    float64
	Unit       string
	Visible    bool
	Attributes map[string]string
	Label      string
	Phone      string
	Status     BatchedPayoutHoldAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedPayoutHoldAllocation) IsTerminal() bool {
	switch b.Status {
	case BatchedPayoutHoldAllocationStatusFailed:
		return true
	}
	return false
}

func (b *BatchedPayoutHoldAllocation) CanMoveTo(next BatchedPayoutHoldAllocationStatus) bool {
	switch b.Status {
	case BatchedPayoutHoldAllocationStatusNew:
		switch next {
		case BatchedPayoutHoldAllocationStatusQueued:
			return true
		}
		return false
	case BatchedPayoutHoldAllocationStatusQueued:
		switch next {
		case BatchedPayoutHoldAllocationStatusFailed:
			return true
		}
		return false
	case BatchedPayoutHoldAllocationStatusRunning:
		return next == BatchedPayoutHoldAllocationStatusDone || next == BatchedPayoutHoldAllocationStatusFailed
	case BatchedPayoutHoldAllocationStatusDone:
		return next == BatchedPayoutHoldAllocationStatusFailed
	}
	return false
}

func (b *BatchedPayoutHoldAllocation) MoveTo(next BatchedPayoutHoldAllocationStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched payout hold allocation %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedPayoutHoldAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "batched payout hold allocation", b.Code)
}

func (b *BatchedPayoutHoldAllocation) Attribute(key string, fallback string) string {
	found, ok := b.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (b *BatchedPayoutHoldAllocation) MeasuredValue() float64 {
	return b.Maximum
}

func (b *BatchedPayoutHoldAllocation) Copy() *BatchedPayoutHoldAllocation {
	return &BatchedPayoutHoldAllocation{
		Code:       b.Code,
		Name:       b.Name,
		Maximum:    b.Maximum,
		Unit:       b.Unit,
		Visible:    b.Visible,
		Attributes: b.Attributes,
		Label:      b.Label,
		Phone:      b.Phone,
		Status:     b.Status,
	}
}

func (b *BatchedPayoutHoldAllocation) GroupKey() string {
	return text.Normalize(b.Unit)
}

// NewBatchedPayoutHoldAllocation starts a batched payout hold allocation in status new.
func NewBatchedPayoutHoldAllocation(code string, name string) *BatchedPayoutHoldAllocation {
	return &BatchedPayoutHoldAllocation{
		Code:       code,
		Name:       name,
		Maximum:    0.0,
		Unit:       "",
		Visible:    false,
		Attributes: map[string]string{},
		Label:      "",
		Phone:      "",
		Status:     BatchedPayoutHoldAllocationStatusNew,
	}
}

// BatchedPayoutHoldAllocationRule is a rule a batched payout hold allocation must pass. Check returns its
// problems, or none.
type BatchedPayoutHoldAllocationRule interface {
	Check(item *BatchedPayoutHoldAllocation) []string
}

type BatchedPayoutHoldAllocationVisibleGuardRule struct {
	Limit float64
}

var _ BatchedPayoutHoldAllocationRule = (*BatchedPayoutHoldAllocationVisibleGuardRule)(nil)

func (b *BatchedPayoutHoldAllocationVisibleGuardRule) Check(item *BatchedPayoutHoldAllocation) []string {
	if item.Visible && item.Maximum > b.Limit {
		return []string{fmt.Sprintf("maximum %v exceeds %v while visible", item.Maximum, b.Limit)}
	}
	return []string{}
}

type BatchedPayoutHoldAllocationRequiredCodeRule struct {
	Message string
}

var _ BatchedPayoutHoldAllocationRule = (*BatchedPayoutHoldAllocationRequiredCodeRule)(nil)

func (b *BatchedPayoutHoldAllocationRequiredCodeRule) Check(item *BatchedPayoutHoldAllocation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedPayoutHoldAllocationAllowedLabelRule struct {
	Allowed []string
}

var _ BatchedPayoutHoldAllocationRule = (*BatchedPayoutHoldAllocationAllowedLabelRule)(nil)

func (b *BatchedPayoutHoldAllocationAllowedLabelRule) Check(item *BatchedPayoutHoldAllocation) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is too long", item.Label)}
	}
	return []string{}
}

type BatchedPayoutHoldAllocationLabelLengthRule struct {
	MaxLength int
}

var _ BatchedPayoutHoldAllocationRule = (*BatchedPayoutHoldAllocationLabelLengthRule)(nil)

func (b *BatchedPayoutHoldAllocationLabelLengthRule) Check(item *BatchedPayoutHoldAllocation) []string {
	size := len(item.Label)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BatchedPayoutHoldAllocationValidator runs every rule of a batched payout hold allocation.
type BatchedPayoutHoldAllocationValidator struct {
	Rules []BatchedPayoutHoldAllocationRule
}

func (b *BatchedPayoutHoldAllocationValidator) Validate(item *BatchedPayoutHoldAllocation) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedPayoutHoldAllocationValidator) RequireValid(item *BatchedPayoutHoldAllocation) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedPayoutHoldAllocationValidator) ValidateAll(items []*BatchedPayoutHoldAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedPayoutHoldAllocationValidator() *BatchedPayoutHoldAllocationValidator {
	return &BatchedPayoutHoldAllocationValidator{
		Rules: []BatchedPayoutHoldAllocationRule{
			&BatchedPayoutHoldAllocationVisibleGuardRule{Limit: 7.7},
			&BatchedPayoutHoldAllocationRequiredCodeRule{
				Message: "batched payout hold allocation needs this field",
			},
			&BatchedPayoutHoldAllocationAllowedLabelRule{Allowed: []string{"capped", "rolling", "fallback"}},
			&BatchedPayoutHoldAllocationLabelLengthRule{MaxLength: 1000},
		},
	}
}

// BatchedPayoutHoldAllocationFactor is one step of the batched payout hold allocation calculation.
type BatchedPayoutHoldAllocationFactor interface {
	Describe() string
	Adjust(item *BatchedPayoutHoldAllocation, value float64) float64
}

type MinimumBatchedPayoutHoldAllocationAdjuster struct {
	Minimum float64
}

var _ BatchedPayoutHoldAllocationFactor = (*MinimumBatchedPayoutHoldAllocationAdjuster)(nil)

func (m *MinimumBatchedPayoutHoldAllocationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBatchedPayoutHoldAllocationAdjuster) Adjust(item *BatchedPayoutHoldAllocation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentBatchedPayoutHoldAllocationAdjuster struct {
	Percent float64
}

var _ BatchedPayoutHoldAllocationFactor = (*PercentBatchedPayoutHoldAllocationAdjuster)(nil)

func (p *PercentBatchedPayoutHoldAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBatchedPayoutHoldAllocationAdjuster) Adjust(item *BatchedPayoutHoldAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapBatchedPayoutHoldAllocationAdjuster struct {
	Cap float64
}

var _ BatchedPayoutHoldAllocationFactor = (*CapBatchedPayoutHoldAllocationAdjuster)(nil)

func (c *CapBatchedPayoutHoldAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBatchedPayoutHoldAllocationAdjuster) Adjust(item *BatchedPayoutHoldAllocation, value float64) float64 {
	return min(value, c.Cap)
}

// BatchedPayoutHoldAllocationEngine runs the batched payout hold allocation steps in order and keeps a trace
// of each.
type BatchedPayoutHoldAllocationEngine struct {
	Steps   []BatchedPayoutHoldAllocationFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedPayoutHoldAllocationEngine) Compute(item *BatchedPayoutHoldAllocation) float64 {
	current := item.MeasuredValue()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BatchedPayoutHoldAllocationEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedPayoutHoldAllocationEngine) EvaluateAll(items []*BatchedPayoutHoldAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Compute(item)
	}
	return results
}

func DefaultBatchedPayoutHoldAllocationEngine() *BatchedPayoutHoldAllocationEngine {
	return &BatchedPayoutHoldAllocationEngine{
		Steps: []BatchedPayoutHoldAllocationFactor{
			&MinimumBatchedPayoutHoldAllocationAdjuster{Minimum: 9.3},
			&PercentBatchedPayoutHoldAllocationAdjuster{Percent: -4.0},
			&CapBatchedPayoutHoldAllocationAdjuster{Cap: 38013.0},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 70167.1,
	}
}

// BatchedPayoutHoldAllocationView how screens and exports show a batched payout hold allocation.
type BatchedPayoutHoldAllocationView struct {
	Code        string
	NameText    string
	Maximum     string
	Unit        string
	Visible     string
	Label       string
	Phone       string
	StatusLabel string
}

func ToBatchedPayoutHoldAllocationView(item *BatchedPayoutHoldAllocation) *BatchedPayoutHoldAllocationView {
	return &BatchedPayoutHoldAllocationView{
		Code:        item.Code,
		NameText:    item.Name,
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Unit:        item.Unit,
		Visible:     fmt.Sprintf("%v", item.Visible),
		Label:       item.Label,
		Phone:       item.Phone,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedPayoutHoldAllocationViews(items []*BatchedPayoutHoldAllocation) []*BatchedPayoutHoldAllocationView {
	views := []*BatchedPayoutHoldAllocationView{}
	for _, item := range items {
		views = append(views, ToBatchedPayoutHoldAllocationView(item))
	}
	return views
}

func SumBatchedPayoutHoldAllocationView(view *BatchedPayoutHoldAllocationView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedMaximum, nil
}

// ClassifyBatchedPayoutHoldAllocation names the band a batched payout hold allocation score falls in.
func ClassifyBatchedPayoutHoldAllocation(score float64) string {
	if score < 64.2 {
		return "high"
	}
	if score < 82.8 {
		return "medium"
	}
	return "critical"
}

// NormalizeBatchedPayoutHoldAllocationCode puts a batched payout hold allocation code in its canonical BPHA-
// form.
func NormalizeBatchedPayoutHoldAllocationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BPHA-") {
		return clean
	}
	return fmt.Sprintf("BPHA-%v", strings.ReplaceAll(clean, " ", "-"))
}
