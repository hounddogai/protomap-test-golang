package cycle

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedSafetyStockScoreStatus where a batched safety stock score is in its life cycle.
type BatchedSafetyStockScoreStatus string

const (
	BatchedSafetyStockScoreStatusRequested BatchedSafetyStockScoreStatus = "requested"
	BatchedSafetyStockScoreStatusGranted   BatchedSafetyStockScoreStatus = "granted"
	BatchedSafetyStockScoreStatusRevoked   BatchedSafetyStockScoreStatus = "revoked"
	BatchedSafetyStockScoreStatusExpired   BatchedSafetyStockScoreStatus = "expired"
)

// BatchedSafetyStockScore is the record of a batched safety stock score and its current status.
type BatchedSafetyStockScore struct {
	Code         string
	Label        string
	DiscountRate float64
	Priority     int
	Aisle        string
	Pinned       bool
	Status       BatchedSafetyStockScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedSafetyStockScore) IsTerminal() bool {
	switch b.Status {
	case BatchedSafetyStockScoreStatusExpired:
		return true
	}
	return false
}

func (b *BatchedSafetyStockScore) CanMoveTo(next BatchedSafetyStockScoreStatus) bool {
	switch b.Status {
	case BatchedSafetyStockScoreStatusRequested:
		return next == BatchedSafetyStockScoreStatusGranted
	case BatchedSafetyStockScoreStatusGranted:
		switch next {
		case BatchedSafetyStockScoreStatusRevoked, BatchedSafetyStockScoreStatusExpired:
			return true
		}
		return false
	case BatchedSafetyStockScoreStatusRevoked:
		switch next {
		case BatchedSafetyStockScoreStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedSafetyStockScore) MoveTo(next BatchedSafetyStockScoreStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched safety stock score %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedSafetyStockScore) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Label)
}

func (b *BatchedSafetyStockScore) WeightedVolume() float64 {
	return math.Round(b.DiscountRate*float64(b.Priority)*100) / 100
}

func (b *BatchedSafetyStockScore) Copy() *BatchedSafetyStockScore {
	return &BatchedSafetyStockScore{
		Code:         b.Code,
		Label:        b.Label,
		DiscountRate: b.DiscountRate,
		Priority:     b.Priority,
		Aisle:        b.Aisle,
		Pinned:       b.Pinned,
		Status:       b.Status,
	}
}

func (b *BatchedSafetyStockScore) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBatchedSafetyStockScore starts a batched safety stock score in status requested.
func NewBatchedSafetyStockScore(code string, label string) *BatchedSafetyStockScore {
	return &BatchedSafetyStockScore{
		Code:         code,
		Label:        label,
		DiscountRate: 0.0,
		Priority:     0,
		Aisle:        "",
		Pinned:       false,
		Status:       BatchedSafetyStockScoreStatusRequested,
	}
}

// BatchedSafetyStockScoreRule is a rule a batched safety stock score must pass. Check returns its problems,
// or none.
type BatchedSafetyStockScoreRule interface {
	Check(item *BatchedSafetyStockScore) []string
}

type BatchedSafetyStockScoreRequiredLabelRule struct {
	Message string
}

var _ BatchedSafetyStockScoreRule = (*BatchedSafetyStockScoreRequiredLabelRule)(nil)

func (b *BatchedSafetyStockScoreRequiredLabelRule) Check(item *BatchedSafetyStockScore) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedSafetyStockScoreAllowedLabelRule struct {
	Allowed []string
}

var _ BatchedSafetyStockScoreRule = (*BatchedSafetyStockScoreAllowedLabelRule)(nil)

func (b *BatchedSafetyStockScoreAllowedLabelRule) Check(item *BatchedSafetyStockScore) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is not allowed", item.Label)}
	}
	return []string{}
}

type BatchedSafetyStockScoreRequiredCodeRule struct {
	Message string
}

var _ BatchedSafetyStockScoreRule = (*BatchedSafetyStockScoreRequiredCodeRule)(nil)

func (b *BatchedSafetyStockScoreRequiredCodeRule) Check(item *BatchedSafetyStockScore) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BatchedSafetyStockScoreCodeLengthRule struct {
	MaxLength int
}

var _ BatchedSafetyStockScoreRule = (*BatchedSafetyStockScoreCodeLengthRule)(nil)

func (b *BatchedSafetyStockScoreCodeLengthRule) Check(item *BatchedSafetyStockScore) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BatchedSafetyStockScorePriorityRangeRule struct {
	Min int
	Max int
}

var _ BatchedSafetyStockScoreRule = (*BatchedSafetyStockScorePriorityRangeRule)(nil)

func (b *BatchedSafetyStockScorePriorityRangeRule) Check(item *BatchedSafetyStockScore) []string {
	value := item.Priority
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, b.Max))
	}
	return problems
}

type BatchedSafetyStockScorePinnedGuardRule struct {
	Limit float64
}

var _ BatchedSafetyStockScoreRule = (*BatchedSafetyStockScorePinnedGuardRule)(nil)

func (b *BatchedSafetyStockScorePinnedGuardRule) Check(item *BatchedSafetyStockScore) []string {
	if item.Pinned && item.DiscountRate > b.Limit {
		return []string{fmt.Sprintf("discount rate %v exceeds %v while pinned", item.DiscountRate, b.Limit)}
	}
	return []string{}
}

// BatchedSafetyStockScoreValidator runs every rule of a batched safety stock score.
type BatchedSafetyStockScoreValidator struct {
	Rules []BatchedSafetyStockScoreRule
}

func (b *BatchedSafetyStockScoreValidator) Validate(item *BatchedSafetyStockScore) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BatchedSafetyStockScoreValidator) RequireValid(item *BatchedSafetyStockScore) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BatchedSafetyStockScoreValidator) ValidateAll(items []*BatchedSafetyStockScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBatchedSafetyStockScoreValidator() *BatchedSafetyStockScoreValidator {
	return &BatchedSafetyStockScoreValidator{
		Rules: []BatchedSafetyStockScoreRule{
			&BatchedSafetyStockScoreRequiredLabelRule{Message: "batched safety stock score needs a value"},
			&BatchedSafetyStockScoreAllowedLabelRule{Allowed: []string{}},
			&BatchedSafetyStockScoreRequiredCodeRule{Message: "batched safety stock score needs a value"},
			&BatchedSafetyStockScoreCodeLengthRule{MaxLength: 86400},
			&BatchedSafetyStockScorePriorityRangeRule{Min: 120, Max: 1000},
			&BatchedSafetyStockScorePinnedGuardRule{Limit: 8.6},
		},
	}
}

// BatchedSafetyStockScoreModifier is one step of the batched safety stock score calculation.
type BatchedSafetyStockScoreModifier interface {
	Describe() string
	Adjust(item *BatchedSafetyStockScore, value float64) float64
}

type TieredBatchedSafetyStockScoreAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BatchedSafetyStockScoreModifier = (*TieredBatchedSafetyStockScoreAdjuster)(nil)

func (tbsssa *TieredBatchedSafetyStockScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbsssa.Bounds))
}

func (tbsssa *TieredBatchedSafetyStockScoreAdjuster) Adjust(item *BatchedSafetyStockScore, value float64) float64 {
	for index := range len(tbsssa.Bounds) {
		if value <= tbsssa.Bounds[index] && index < len(tbsssa.Rates) {
			return value * tbsssa.Rates[index]
		}
	}
	return value
}

type FlaggedBatchedSafetyStockScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BatchedSafetyStockScoreModifier = (*FlaggedBatchedSafetyStockScoreAdjuster)(nil)

func (f *FlaggedBatchedSafetyStockScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBatchedSafetyStockScoreAdjuster) Adjust(item *BatchedSafetyStockScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapBatchedSafetyStockScoreAdjuster struct {
	Cap float64
}

var _ BatchedSafetyStockScoreModifier = (*CapBatchedSafetyStockScoreAdjuster)(nil)

func (c *CapBatchedSafetyStockScoreAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBatchedSafetyStockScoreAdjuster) Adjust(item *BatchedSafetyStockScore, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumBatchedSafetyStockScoreAdjuster struct {
	Minimum float64
}

var _ BatchedSafetyStockScoreModifier = (*MinimumBatchedSafetyStockScoreAdjuster)(nil)

func (m *MinimumBatchedSafetyStockScoreAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBatchedSafetyStockScoreAdjuster) Adjust(item *BatchedSafetyStockScore, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type BatchedSafetyStockScorePriorityOffsetAdjuster struct {
	Weight float64
}

var _ BatchedSafetyStockScoreModifier = (*BatchedSafetyStockScorePriorityOffsetAdjuster)(nil)

func (b *BatchedSafetyStockScorePriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", b.Weight)
}

func (b *BatchedSafetyStockScorePriorityOffsetAdjuster) Adjust(item *BatchedSafetyStockScore, value float64) float64 {
	return value + float64(item.Priority)*b.Weight
}

type LabelBatchedSafetyStockScoreAdjuster struct {
	Factors map[string]float64
}

var _ BatchedSafetyStockScoreModifier = (*LabelBatchedSafetyStockScoreAdjuster)(nil)

func (l *LabelBatchedSafetyStockScoreAdjuster) Describe() string {
	return "by label"
}

func (l *LabelBatchedSafetyStockScoreAdjuster) Adjust(item *BatchedSafetyStockScore, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// BatchedSafetyStockScoreEngine runs the batched safety stock score steps in order and keeps a trace of each.
type BatchedSafetyStockScoreEngine struct {
	Steps   []BatchedSafetyStockScoreModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedSafetyStockScoreEngine) Run(item *BatchedSafetyStockScore) float64 {
	current := item.WeightedVolume()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BatchedSafetyStockScoreEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedSafetyStockScoreEngine) EvaluateAll(items []*BatchedSafetyStockScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBatchedSafetyStockScoreEngine(flagsValue *flags.Registry) *BatchedSafetyStockScoreEngine {
	return &BatchedSafetyStockScoreEngine{
		Steps: []BatchedSafetyStockScoreModifier{
			&TieredBatchedSafetyStockScoreAdjuster{
				Bounds: []float64{587.0, 6631.0},
				Rates:  []float64{0.98, 0.86},
			},
			&FlaggedBatchedSafetyStockScoreAdjuster{
				Flags:   flagsValue,
				Flag:    "batched-safety-stock-score-capped",
				Percent: -0.2,
			},
			&CapBatchedSafetyStockScoreAdjuster{Cap: 4100.0},
			&MinimumBatchedSafetyStockScoreAdjuster{Minimum: 28.4},
			&BatchedSafetyStockScorePriorityOffsetAdjuster{Weight: 0.46},
			&LabelBatchedSafetyStockScoreAdjuster{Factors: map[string]float64{"south": 1.15, "east": 1.04}},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 38088.5,
	}
}

// BatchedSafetyStockScoreView how screens and exports show a batched safety stock score.
type BatchedSafetyStockScoreView struct {
	CodeText     string
	Label        string
	DiscountRate string
	PriorityText string
	AisleText    string
	PinnedText   string
	StatusLabel  string
}

func ToBatchedSafetyStockScoreView(item *BatchedSafetyStockScore) *BatchedSafetyStockScoreView {
	return &BatchedSafetyStockScoreView{
		CodeText:     item.Code,
		Label:        text.Truncate(item.Label, 40),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		PriorityText: strconv.Itoa(item.Priority),
		AisleText:    item.Aisle,
		PinnedText:   fmt.Sprintf("%v", item.Pinned),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedSafetyStockScoreViews(items []*BatchedSafetyStockScore) []*BatchedSafetyStockScoreView {
	views := []*BatchedSafetyStockScoreView{}
	for _, item := range items {
		views = append(views, ToBatchedSafetyStockScoreView(item))
	}
	return views
}

func SumBatchedSafetyStockScoreView(view *BatchedSafetyStockScoreView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return parsedDiscountRate + float64(parsedPriority), nil
}

func BatchedSafetyStockScoreWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.45
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func BatchedSafetyStockScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func BatchedSafetyStockScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
