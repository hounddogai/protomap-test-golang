package milestone

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictTaskExceptionStatus where a strict task exception is in its life cycle.
type StrictTaskExceptionStatus string

const (
	StrictTaskExceptionStatusNew     StrictTaskExceptionStatus = "new"
	StrictTaskExceptionStatusQueued  StrictTaskExceptionStatus = "queued"
	StrictTaskExceptionStatusRunning StrictTaskExceptionStatus = "running"
	StrictTaskExceptionStatusDone    StrictTaskExceptionStatus = "done"
	StrictTaskExceptionStatusFailed  StrictTaskExceptionStatus = "failed"
)

// StrictTaskException is a strict task exception. Its code is unique within a tenant.
type StrictTaskException struct {
	Code         string
	Name         string
	Discount     float64
	Aisle        string
	Priority     int
	Category     string
	Timezone     string
	Checksum     string
	StoreID      string
	Maximum      float64
	ContactEmail string
	Status       StrictTaskExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictTaskException) IsTerminal() bool {
	switch s.Status {
	case StrictTaskExceptionStatusFailed:
		return true
	}
	return false
}

func (s *StrictTaskException) CanMoveTo(next StrictTaskExceptionStatus) bool {
	switch s.Status {
	case StrictTaskExceptionStatusNew:
		return next == StrictTaskExceptionStatusRunning || next == StrictTaskExceptionStatusDone
	case StrictTaskExceptionStatusQueued:
		switch next {
		case StrictTaskExceptionStatusRunning, StrictTaskExceptionStatusFailed:
			return true
		}
		return false
	case StrictTaskExceptionStatusRunning:
		switch next {
		case StrictTaskExceptionStatusFailed:
			return true
		}
		return false
	case StrictTaskExceptionStatusDone:
		switch next {
		case StrictTaskExceptionStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *StrictTaskException) MoveTo(next StrictTaskExceptionStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict task exception %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictTaskException) Label() string {
	return fmt.Sprintf("%v %v", "strict task exception", s.Code)
}

func (s *StrictTaskException) WeightedExposure() float64 {
	return math.Round((s.Discount+s.Maximum)*100) / 100
}

func (s *StrictTaskException) Copy() *StrictTaskException {
	return &StrictTaskException{
		Code:         s.Code,
		Name:         s.Name,
		Discount:     s.Discount,
		Aisle:        s.Aisle,
		Priority:     s.Priority,
		Category:     s.Category,
		Timezone:     s.Timezone,
		Checksum:     s.Checksum,
		StoreID:      s.StoreID,
		Maximum:      s.Maximum,
		ContactEmail: s.ContactEmail,
		Status:       s.Status,
	}
}

func (s *StrictTaskException) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewStrictTaskException starts a strict task exception in status new.
func NewStrictTaskException(code string, name string) *StrictTaskException {
	return &StrictTaskException{
		Code:         code,
		Name:         name,
		Discount:     0.0,
		Aisle:        "",
		Priority:     0,
		Category:     "",
		Timezone:     "",
		Checksum:     "",
		StoreID:      "",
		Maximum:      0.0,
		ContactEmail: "",
		Status:       StrictTaskExceptionStatusNew,
	}
}

// StrictTaskExceptionRule is a rule a strict task exception must pass. Check returns its problems, or none.
type StrictTaskExceptionRule interface {
	Check(item *StrictTaskException) []string
}

type StrictTaskExceptionCodePrefixRule struct {
	Prefix string
}

var _ StrictTaskExceptionRule = (*StrictTaskExceptionCodePrefixRule)(nil)

func (s *StrictTaskExceptionCodePrefixRule) Check(item *StrictTaskException) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StrictTaskExceptionAllowedStoreIDRule struct {
	Allowed []string
}

var _ StrictTaskExceptionRule = (*StrictTaskExceptionAllowedStoreIDRule)(nil)

func (s *StrictTaskExceptionAllowedStoreIDRule) Check(item *StrictTaskException) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.StoreID)) {
		return []string{fmt.Sprintf("store id %v is too long", item.StoreID)}
	}
	return []string{}
}

type StrictTaskExceptionMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ StrictTaskExceptionRule = (*StrictTaskExceptionMaximumRangeRule)(nil)

func (s *StrictTaskExceptionMaximumRangeRule) Check(item *StrictTaskException) []string {
	value := item.Maximum
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StrictTaskExceptionRequiredNameRule struct {
	Message string
}

var _ StrictTaskExceptionRule = (*StrictTaskExceptionRequiredNameRule)(nil)

func (s *StrictTaskExceptionRequiredNameRule) Check(item *StrictTaskException) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictTaskExceptionRequiredCategoryRule struct {
	Message string
}

var _ StrictTaskExceptionRule = (*StrictTaskExceptionRequiredCategoryRule)(nil)

func (s *StrictTaskExceptionRequiredCategoryRule) Check(item *StrictTaskException) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictTaskExceptionDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ StrictTaskExceptionRule = (*StrictTaskExceptionDiscountRangeRule)(nil)

func (s *StrictTaskExceptionDiscountRangeRule) Check(item *StrictTaskException) []string {
	value := item.Discount
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// StrictTaskExceptionValidator runs every rule of a strict task exception.
type StrictTaskExceptionValidator struct {
	Rules []StrictTaskExceptionRule
}

func (s *StrictTaskExceptionValidator) Validate(item *StrictTaskException) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StrictTaskExceptionValidator) RequireValid(item *StrictTaskException) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictTaskExceptionValidator) ValidateAll(items []*StrictTaskException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictTaskExceptionValidator() *StrictTaskExceptionValidator {
	return &StrictTaskExceptionValidator{
		Rules: []StrictTaskExceptionRule{
			&StrictTaskExceptionCodePrefixRule{Prefix: "OPS"},
			&StrictTaskExceptionAllowedStoreIDRule{Allowed: []string{"strict"}},
			&StrictTaskExceptionMaximumRangeRule{Min: 4.8, Max: 3044.3},
			&StrictTaskExceptionRequiredNameRule{Message: "strict task exception needs an entry"},
			&StrictTaskExceptionRequiredCategoryRule{Message: "strict task exception needs an entry"},
			&StrictTaskExceptionDiscountRangeRule{Min: 9.4, Max: 2606.5},
		},
	}
}

// StrictTaskExceptionStep is one step of the strict task exception calculation.
type StrictTaskExceptionStep interface {
	Describe() string
	Adjust(item *StrictTaskException, value float64) float64
}

type RoundingStrictTaskExceptionAdjuster struct {
	Step float64
}

var _ StrictTaskExceptionStep = (*RoundingStrictTaskExceptionAdjuster)(nil)

func (r *RoundingStrictTaskExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStrictTaskExceptionAdjuster) Adjust(item *StrictTaskException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type StrictTaskExceptionDiscountOffsetAdjuster struct {
	Weight float64
}

var _ StrictTaskExceptionStep = (*StrictTaskExceptionDiscountOffsetAdjuster)(nil)

func (s *StrictTaskExceptionDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", s.Weight)
}

func (s *StrictTaskExceptionDiscountOffsetAdjuster) Adjust(item *StrictTaskException, value float64) float64 {
	return value + item.Discount*s.Weight
}

type CategoryStrictTaskExceptionAdjuster struct {
	Factors map[string]float64
}

var _ StrictTaskExceptionStep = (*CategoryStrictTaskExceptionAdjuster)(nil)

func (c *CategoryStrictTaskExceptionAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryStrictTaskExceptionAdjuster) Adjust(item *StrictTaskException, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedStrictTaskExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StrictTaskExceptionStep = (*FlaggedStrictTaskExceptionAdjuster)(nil)

func (f *FlaggedStrictTaskExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStrictTaskExceptionAdjuster) Adjust(item *StrictTaskException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapStrictTaskExceptionAdjuster struct {
	Cap float64
}

var _ StrictTaskExceptionStep = (*CapStrictTaskExceptionAdjuster)(nil)

func (c *CapStrictTaskExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStrictTaskExceptionAdjuster) Adjust(item *StrictTaskException, value float64) float64 {
	return min(value, c.Cap)
}

type PercentStrictTaskExceptionAdjuster struct {
	Percent float64
}

var _ StrictTaskExceptionStep = (*PercentStrictTaskExceptionAdjuster)(nil)

func (p *PercentStrictTaskExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStrictTaskExceptionAdjuster) Adjust(item *StrictTaskException, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// StrictTaskExceptionEngine runs the strict task exception steps in order and keeps a trace of each.
type StrictTaskExceptionEngine struct {
	Steps   []StrictTaskExceptionStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictTaskExceptionEngine) Compute(item *StrictTaskException) float64 {
	current := item.WeightedExposure()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StrictTaskExceptionEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictTaskExceptionEngine) EvaluateAll(items []*StrictTaskException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultStrictTaskExceptionEngine(flagsValue *flags.Registry) *StrictTaskExceptionEngine {
	return &StrictTaskExceptionEngine{
		Steps: []StrictTaskExceptionStep{
			&RoundingStrictTaskExceptionAdjuster{Step: 1.0},
			&StrictTaskExceptionDiscountOffsetAdjuster{Weight: 0.91},
			&CategoryStrictTaskExceptionAdjuster{Factors: map[string]float64{"east": 1.09}},
			&FlaggedStrictTaskExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "strict-task-exception-manual",
				Percent: 0.7,
			},
			&CapStrictTaskExceptionAdjuster{Cap: 3146.0},
			&PercentStrictTaskExceptionAdjuster{Percent: -24.0},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 32514.6,
	}
}

// StrictTaskExceptionView how screens and exports show a strict task exception.
type StrictTaskExceptionView struct {
	Code         string
	Name         string
	Discount     string
	Aisle        string
	Priority     string
	Category     string
	TimezoneText string
	Checksum     string
	StoreIDText  string
	Maximum      string
	ContactEmail string
	StatusLabel  string
}

func ToStrictTaskExceptionView(item *StrictTaskException) *StrictTaskExceptionView {
	return &StrictTaskExceptionView{
		Code:         text.Truncate(item.Code, 40),
		Name:         item.Name,
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Aisle:        text.Truncate(item.Aisle, 80),
		Priority:     strconv.Itoa(item.Priority),
		Category:     item.Category,
		TimezoneText: text.Truncate(item.Timezone, 120),
		Checksum:     text.Truncate(item.Checksum, 40),
		StoreIDText:  item.StoreID,
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		ContactEmail: text.Truncate(item.ContactEmail, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToStrictTaskExceptionViews(items []*StrictTaskException) []*StrictTaskExceptionView {
	views := []*StrictTaskExceptionView{}
	for _, item := range items {
		views = append(views, ToStrictTaskExceptionView(item))
	}
	return views
}

func SumStrictTaskExceptionView(view *StrictTaskExceptionView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedDiscount + float64(parsedPriority) + parsedMaximum, nil
}

// StrictTaskExceptionReport totals of strict task exceptions by category.
type StrictTaskExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictTaskExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictTaskExceptionReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"category", "count", "total", "share"})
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

func BuildStrictTaskExceptionReport(title string, items []*StrictTaskException, clockValue clock.Clock) *StrictTaskExceptionReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedExposure()
		counts[key] += 1
	}
	return &StrictTaskExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func StrictTaskExceptionWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeStrictTaskExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
