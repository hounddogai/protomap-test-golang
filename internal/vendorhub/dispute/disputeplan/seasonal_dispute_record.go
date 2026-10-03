package disputeplan

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalDisputeRecordStatus where a seasonal dispute record is in its life cycle.
type SeasonalDisputeRecordStatus string

const (
	SeasonalDisputeRecordStatusDraft     SeasonalDisputeRecordStatus = "draft"
	SeasonalDisputeRecordStatusPending   SeasonalDisputeRecordStatus = "pending"
	SeasonalDisputeRecordStatusActive    SeasonalDisputeRecordStatus = "active"
	SeasonalDisputeRecordStatusSuspended SeasonalDisputeRecordStatus = "suspended"
	SeasonalDisputeRecordStatusClosed    SeasonalDisputeRecordStatus = "closed"
)

// SeasonalDisputeRecord is a seasonal dispute record. Its code is unique within a tenant.
type SeasonalDisputeRecord struct {
	Code     string
	Label    string
	Discount float64
	VendorID string
	Unit     string
	Summary  string
	SKU      string
	Tags     []string
	StartsAt int
	Rate     float64
	Status   SeasonalDisputeRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalDisputeRecord) IsTerminal() bool {
	switch s.Status {
	case SeasonalDisputeRecordStatusClosed:
		return true
	}
	return false
}

func (s *SeasonalDisputeRecord) CanMoveTo(next SeasonalDisputeRecordStatus) bool {
	switch s.Status {
	case SeasonalDisputeRecordStatusDraft:
		return next == SeasonalDisputeRecordStatusActive || next == SeasonalDisputeRecordStatusClosed
	case SeasonalDisputeRecordStatusPending:
		return next == SeasonalDisputeRecordStatusActive || next == SeasonalDisputeRecordStatusSuspended
	case SeasonalDisputeRecordStatusActive:
		return next == SeasonalDisputeRecordStatusSuspended
	case SeasonalDisputeRecordStatusSuspended:
		switch next {
		case SeasonalDisputeRecordStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalDisputeRecord) MoveTo(next SeasonalDisputeRecordStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal dispute record %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *SeasonalDisputeRecord) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *SeasonalDisputeRecord) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *SeasonalDisputeRecord) WeightedExposure() float64 {
	return math.Round(s.Discount*s.Rate*100) / 100
}

func (s *SeasonalDisputeRecord) Copy() *SeasonalDisputeRecord {
	return &SeasonalDisputeRecord{
		Code:     s.Code,
		Label:    s.Label,
		Discount: s.Discount,
		VendorID: s.VendorID,
		Unit:     s.Unit,
		Summary:  s.Summary,
		SKU:      s.SKU,
		Tags:     s.Tags,
		StartsAt: s.StartsAt,
		Rate:     s.Rate,
		Status:   s.Status,
	}
}

func (s *SeasonalDisputeRecord) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewSeasonalDisputeRecord starts a seasonal dispute record in status draft.
func NewSeasonalDisputeRecord(code string, label string) *SeasonalDisputeRecord {
	return &SeasonalDisputeRecord{
		Code:     code,
		Label:    label,
		Discount: 0.0,
		VendorID: "",
		Unit:     "",
		Summary:  "",
		SKU:      "",
		Tags:     []string{},
		StartsAt: 0,
		Rate:     0.0,
		Status:   SeasonalDisputeRecordStatusDraft,
	}
}

// SeasonalDisputeRecordRule is a rule a seasonal dispute record must pass. Check returns its problems, or
// none.
type SeasonalDisputeRecordRule interface {
	Check(item *SeasonalDisputeRecord) []string
}

type SeasonalDisputeRecordDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ SeasonalDisputeRecordRule = (*SeasonalDisputeRecordDiscountRangeRule)(nil)

func (s *SeasonalDisputeRecordDiscountRangeRule) Check(item *SeasonalDisputeRecord) []string {
	value := item.Discount
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, s.Max))
	}
	return problems
}

type SeasonalDisputeRecordRequiredVendorIDRule struct {
	Message string
}

var _ SeasonalDisputeRecordRule = (*SeasonalDisputeRecordRequiredVendorIDRule)(nil)

func (s *SeasonalDisputeRecordRequiredVendorIDRule) Check(item *SeasonalDisputeRecord) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalDisputeRecordTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ SeasonalDisputeRecordRule = (*SeasonalDisputeRecordTagsLimitRule)(nil)

func (s *SeasonalDisputeRecordTagsLimitRule) Check(item *SeasonalDisputeRecord) []string {
	problems := []string{}
	if len(item.Tags) > s.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), s.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(s.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type SeasonalDisputeRecordCodeLengthRule struct {
	MaxLength int
}

var _ SeasonalDisputeRecordRule = (*SeasonalDisputeRecordCodeLengthRule)(nil)

func (s *SeasonalDisputeRecordCodeLengthRule) Check(item *SeasonalDisputeRecord) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalDisputeRecordVendorIDLengthRule struct {
	MaxLength int
}

var _ SeasonalDisputeRecordRule = (*SeasonalDisputeRecordVendorIDLengthRule)(nil)

func (s *SeasonalDisputeRecordVendorIDLengthRule) Check(item *SeasonalDisputeRecord) []string {
	size := len(item.VendorID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SeasonalDisputeRecordValidator runs every rule of a seasonal dispute record.
type SeasonalDisputeRecordValidator struct {
	Rules []SeasonalDisputeRecordRule
}

func (s *SeasonalDisputeRecordValidator) Validate(item *SeasonalDisputeRecord) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SeasonalDisputeRecordValidator) RequireValid(item *SeasonalDisputeRecord) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalDisputeRecordValidator) ValidateAll(items []*SeasonalDisputeRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalDisputeRecordValidator() *SeasonalDisputeRecordValidator {
	return &SeasonalDisputeRecordValidator{
		Rules: []SeasonalDisputeRecordRule{
			&SeasonalDisputeRecordDiscountRangeRule{Min: 7.3, Max: 4239.0},
			&SeasonalDisputeRecordRequiredVendorIDRule{Message: "seasonal dispute record needs an entry"},
			&SeasonalDisputeRecordTagsLimitRule{MaxCount: 86400, Banned: []string{}},
			&SeasonalDisputeRecordCodeLengthRule{MaxLength: 255},
			&SeasonalDisputeRecordVendorIDLengthRule{MaxLength: 32},
		},
	}
}

// SeasonalDisputeRecordFactor is one step of the seasonal dispute record calculation.
type SeasonalDisputeRecordFactor interface {
	Describe() string
	Adjust(item *SeasonalDisputeRecord, value float64) float64
}

type FlaggedSeasonalDisputeRecordAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SeasonalDisputeRecordFactor = (*FlaggedSeasonalDisputeRecordAdjuster)(nil)

func (f *FlaggedSeasonalDisputeRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSeasonalDisputeRecordAdjuster) Adjust(item *SeasonalDisputeRecord, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumSeasonalDisputeRecordAdjuster struct {
	Minimum float64
}

var _ SeasonalDisputeRecordFactor = (*MinimumSeasonalDisputeRecordAdjuster)(nil)

func (m *MinimumSeasonalDisputeRecordAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSeasonalDisputeRecordAdjuster) Adjust(item *SeasonalDisputeRecord, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapSeasonalDisputeRecordAdjuster struct {
	Cap float64
}

var _ SeasonalDisputeRecordFactor = (*CapSeasonalDisputeRecordAdjuster)(nil)

func (c *CapSeasonalDisputeRecordAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSeasonalDisputeRecordAdjuster) Adjust(item *SeasonalDisputeRecord, value float64) float64 {
	return min(value, c.Cap)
}

type TieredSeasonalDisputeRecordAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SeasonalDisputeRecordFactor = (*TieredSeasonalDisputeRecordAdjuster)(nil)

func (tsdra *TieredSeasonalDisputeRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsdra.Bounds))
}

func (tsdra *TieredSeasonalDisputeRecordAdjuster) Adjust(item *SeasonalDisputeRecord, value float64) float64 {
	for index := range len(tsdra.Bounds) {
		if value <= tsdra.Bounds[index] && index < len(tsdra.Rates) {
			return value * tsdra.Rates[index]
		}
	}
	return value
}

// SeasonalDisputeRecordEngine runs the seasonal dispute record steps in order and keeps a trace of each.
type SeasonalDisputeRecordEngine struct {
	Steps   []SeasonalDisputeRecordFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalDisputeRecordEngine) Evaluate(item *SeasonalDisputeRecord) float64 {
	current := item.WeightedExposure()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SeasonalDisputeRecordEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalDisputeRecordEngine) EvaluateAll(items []*SeasonalDisputeRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSeasonalDisputeRecordEngine(flagsValue *flags.Registry) *SeasonalDisputeRecordEngine {
	return &SeasonalDisputeRecordEngine{
		Steps: []SeasonalDisputeRecordFactor{
			&FlaggedSeasonalDisputeRecordAdjuster{
				Flags:   flagsValue,
				Flag:    "seasonal-dispute-record-seasonal",
				Percent: -1.1,
			},
			&MinimumSeasonalDisputeRecordAdjuster{Minimum: 2.5},
			&CapSeasonalDisputeRecordAdjuster{Cap: 2830.0},
			&TieredSeasonalDisputeRecordAdjuster{
				Bounds: []float64{1754.0, 1805.0, 1967.0, 2055.0},
				Rates:  []float64{1.1, 1.13, 0.87, 0.91},
			},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 86126.0,
	}
}

// SeasonalDisputeRecordView how screens and exports show a seasonal dispute record.
type SeasonalDisputeRecordView struct {
	Code         string
	Label        string
	Discount     string
	VendorID     string
	Unit         string
	Summary      string
	SKU          string
	StartsAtText string
	RateText     string
	StatusLabel  string
}

func ToSeasonalDisputeRecordView(item *SeasonalDisputeRecord) *SeasonalDisputeRecordView {
	return &SeasonalDisputeRecordView{
		Code:         text.Truncate(item.Code, 64),
		Label:        item.Label,
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		VendorID:     item.VendorID,
		Unit:         text.Truncate(item.Unit, 64),
		Summary:      item.Summary,
		SKU:          text.Truncate(item.SKU, 40),
		StartsAtText: strconv.Itoa(item.StartsAt),
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalDisputeRecordViews(items []*SeasonalDisputeRecord) []*SeasonalDisputeRecordView {
	views := []*SeasonalDisputeRecordView{}
	for _, item := range items {
		views = append(views, ToSeasonalDisputeRecordView(item))
	}
	return views
}

func SumSeasonalDisputeRecordView(view *SeasonalDisputeRecordView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedDiscount + float64(parsedStartsAt) + parsedRate, nil
}

// SeasonalDisputeRecordReport totals of seasonal dispute records by unit.
type SeasonalDisputeRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalDisputeRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalDisputeRecordReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildSeasonalDisputeRecordReport(title string, items []*SeasonalDisputeRecord, clockValue clock.Clock) *SeasonalDisputeRecordReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &SeasonalDisputeRecordReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeSeasonalDisputeRecord runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalDisputeRecord() int {
	policy := retry.DefaultPolicy("seasonal-dispute-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// SeasonalDisputeRecordBudgetFit counts how many amounts fit in a budget of 98610.0, in order.
func SeasonalDisputeRecordBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 98610.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
