// Package agreement holds the scorecard agreement records of vendorhub's scorecard work, and the rules,
// stores, and calculations around them.
package agreement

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

// ScorecardAgreementStatus where a scorecard agreement is in its life cycle.
type ScorecardAgreementStatus string

const (
	ScorecardAgreementStatusCreated   ScorecardAgreementStatus = "created"
	ScorecardAgreementStatusValidated ScorecardAgreementStatus = "validated"
	ScorecardAgreementStatusPublished ScorecardAgreementStatus = "published"
	ScorecardAgreementStatusRetired   ScorecardAgreementStatus = "retired"
)

// ScorecardAgreement is a scorecard agreement. Its code is unique within a tenant.
type ScorecardAgreement struct {
	Code         string
	Title        string
	Category     string
	Retries      int
	Description  string
	VendorID     string
	ContactEmail string
	Label        string
	Status       ScorecardAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardAgreement) IsTerminal() bool {
	switch s.Status {
	case ScorecardAgreementStatusRetired:
		return true
	}
	return false
}

func (s *ScorecardAgreement) CanMoveTo(next ScorecardAgreementStatus) bool {
	switch s.Status {
	case ScorecardAgreementStatusCreated:
		switch next {
		case ScorecardAgreementStatusRetired:
			return true
		}
		return false
	case ScorecardAgreementStatusValidated:
		switch next {
		case ScorecardAgreementStatusPublished:
			return true
		}
		return false
	case ScorecardAgreementStatusPublished:
		return next == ScorecardAgreementStatusRetired
	}
	return false
}

func (s *ScorecardAgreement) MoveTo(next ScorecardAgreementStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard agreement %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *ScorecardAgreement) MeasuredValue() float64 {
	return float64(s.Retries)
}

func (s *ScorecardAgreement) Copy() *ScorecardAgreement {
	return &ScorecardAgreement{
		Code:         s.Code,
		Title:        s.Title,
		Category:     s.Category,
		Retries:      s.Retries,
		Description:  s.Description,
		VendorID:     s.VendorID,
		ContactEmail: s.ContactEmail,
		Label:        s.Label,
		Status:       s.Status,
	}
}

func (s *ScorecardAgreement) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewScorecardAgreement starts a scorecard agreement in status created.
func NewScorecardAgreement(code string, title string) *ScorecardAgreement {
	return &ScorecardAgreement{
		Code:         code,
		Title:        title,
		Category:     "",
		Retries:      0,
		Description:  "",
		VendorID:     "",
		ContactEmail: "",
		Label:        "",
		Status:       ScorecardAgreementStatusCreated,
	}
}

// ScorecardAgreementRule is a rule a scorecard agreement must pass. Check returns its problems, or none.
type ScorecardAgreementRule interface {
	Check(item *ScorecardAgreement) []string
}

type ScorecardAgreementCategoryLengthRule struct {
	MaxLength int
}

var _ ScorecardAgreementRule = (*ScorecardAgreementCategoryLengthRule)(nil)

func (s *ScorecardAgreementCategoryLengthRule) Check(item *ScorecardAgreement) []string {
	size := len(item.Category)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardAgreementRequiredCategoryRule struct {
	Message string
}

var _ ScorecardAgreementRule = (*ScorecardAgreementRequiredCategoryRule)(nil)

func (s *ScorecardAgreementRequiredCategoryRule) Check(item *ScorecardAgreement) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardAgreementRequiredTitleRule struct {
	Message string
}

var _ ScorecardAgreementRule = (*ScorecardAgreementRequiredTitleRule)(nil)

func (s *ScorecardAgreementRequiredTitleRule) Check(item *ScorecardAgreement) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardAgreementRequiredCodeRule struct {
	Message string
}

var _ ScorecardAgreementRule = (*ScorecardAgreementRequiredCodeRule)(nil)

func (s *ScorecardAgreementRequiredCodeRule) Check(item *ScorecardAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardAgreementTitleLengthRule struct {
	MaxLength int
}

var _ ScorecardAgreementRule = (*ScorecardAgreementTitleLengthRule)(nil)

func (s *ScorecardAgreementTitleLengthRule) Check(item *ScorecardAgreement) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScorecardAgreementValidator runs every rule of a scorecard agreement.
type ScorecardAgreementValidator struct {
	Rules []ScorecardAgreementRule
}

func (s *ScorecardAgreementValidator) Validate(item *ScorecardAgreement) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScorecardAgreementValidator) RequireValid(item *ScorecardAgreement) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardAgreementValidator) ValidateAll(items []*ScorecardAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardAgreementValidator() *ScorecardAgreementValidator {
	return &ScorecardAgreementValidator{
		Rules: []ScorecardAgreementRule{
			&ScorecardAgreementCategoryLengthRule{MaxLength: 80},
			&ScorecardAgreementRequiredCategoryRule{Message: "scorecard agreement needs an entry"},
			&ScorecardAgreementRequiredTitleRule{Message: "scorecard agreement needs an entry"},
			&ScorecardAgreementRequiredCodeRule{Message: "scorecard agreement needs this field"},
			&ScorecardAgreementTitleLengthRule{MaxLength: 32},
		},
	}
}

// ScorecardAgreementStep is one step of the scorecard agreement calculation.
type ScorecardAgreementStep interface {
	Describe() string
	Adjust(item *ScorecardAgreement, value float64) float64
}

type CategoryScorecardAgreementAdjuster struct {
	Factors map[string]float64
}

var _ ScorecardAgreementStep = (*CategoryScorecardAgreementAdjuster)(nil)

func (c *CategoryScorecardAgreementAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryScorecardAgreementAdjuster) Adjust(item *ScorecardAgreement, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapScorecardAgreementAdjuster struct {
	Cap float64
}

var _ ScorecardAgreementStep = (*CapScorecardAgreementAdjuster)(nil)

func (c *CapScorecardAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScorecardAgreementAdjuster) Adjust(item *ScorecardAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedScorecardAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScorecardAgreementStep = (*FlaggedScorecardAgreementAdjuster)(nil)

func (f *FlaggedScorecardAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScorecardAgreementAdjuster) Adjust(item *ScorecardAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ScorecardAgreementRetriesOffsetAdjuster struct {
	Weight float64
}

var _ ScorecardAgreementStep = (*ScorecardAgreementRetriesOffsetAdjuster)(nil)

func (s *ScorecardAgreementRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", s.Weight)
}

func (s *ScorecardAgreementRetriesOffsetAdjuster) Adjust(item *ScorecardAgreement, value float64) float64 {
	return value + float64(item.Retries)*s.Weight
}

type PercentScorecardAgreementAdjuster struct {
	Percent float64
}

var _ ScorecardAgreementStep = (*PercentScorecardAgreementAdjuster)(nil)

func (p *PercentScorecardAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScorecardAgreementAdjuster) Adjust(item *ScorecardAgreement, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingScorecardAgreementAdjuster struct {
	Step float64
}

var _ ScorecardAgreementStep = (*RoundingScorecardAgreementAdjuster)(nil)

func (r *RoundingScorecardAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScorecardAgreementAdjuster) Adjust(item *ScorecardAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ScorecardAgreementEngine runs the scorecard agreement steps in order and keeps a trace of each.
type ScorecardAgreementEngine struct {
	Steps   []ScorecardAgreementStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardAgreementEngine) Run(item *ScorecardAgreement) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScorecardAgreementEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardAgreementEngine) EvaluateAll(items []*ScorecardAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultScorecardAgreementEngine(flagsValue *flags.Registry) *ScorecardAgreementEngine {
	return &ScorecardAgreementEngine{
		Steps: []ScorecardAgreementStep{
			&CategoryScorecardAgreementAdjuster{Factors: map[string]float64{"south": 1.29}},
			&CapScorecardAgreementAdjuster{Cap: 12362.0},
			&FlaggedScorecardAgreementAdjuster{
				Flags:   flagsValue,
				Flag:    "scorecard-agreement-rolling",
				Percent: 6.6,
			},
			&ScorecardAgreementRetriesOffsetAdjuster{Weight: 1.23},
			&PercentScorecardAgreementAdjuster{Percent: -15.4},
			&RoundingScorecardAgreementAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 22156.1,
	}
}

// ScorecardAgreementView how screens and exports show a scorecard agreement.
type ScorecardAgreementView struct {
	CodeText     string
	TitleText    string
	CategoryText string
	Retries      string
	Description  string
	VendorID     string
	ContactEmail string
	Label        string
	StatusLabel  string
}

func ToScorecardAgreementView(item *ScorecardAgreement) *ScorecardAgreementView {
	return &ScorecardAgreementView{
		CodeText:     item.Code,
		TitleText:    item.Title,
		CategoryText: item.Category,
		Retries:      strconv.Itoa(item.Retries),
		Description:  item.Description,
		VendorID:     text.Truncate(item.VendorID, 80),
		ContactEmail: item.ContactEmail,
		Label:        text.Truncate(item.Label, 120),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardAgreementViews(items []*ScorecardAgreement) []*ScorecardAgreementView {
	views := []*ScorecardAgreementView{}
	for _, item := range items {
		views = append(views, ToScorecardAgreementView(item))
	}
	return views
}

func SumScorecardAgreementView(view *ScorecardAgreementView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedRetries), nil
}

// ScorecardAgreementReport totals of scorecard agreements by category.
type ScorecardAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScorecardAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScorecardAgreementReport) Render() string {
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

func BuildScorecardAgreementReport(title string, items []*ScorecardAgreement, clockValue clock.Clock) *ScorecardAgreementReport {
	groups := collections.GroupBy(items, func(entry *ScorecardAgreement) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScorecardAgreement) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ScorecardAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ScorecardAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// ClassifyScorecardAgreement names the band a scorecard agreement score falls in.
func ClassifyScorecardAgreement(score float64) string {
	if score < 19.7 {
		return "ok"
	}
	if score < 62.5 {
		return "elevated"
	}
	return "critical"
}

func ScorecardAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.07
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
