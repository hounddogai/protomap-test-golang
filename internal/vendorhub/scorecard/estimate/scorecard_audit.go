package estimate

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

// ScorecardAuditStatus where a scorecard audit is in its life cycle.
type ScorecardAuditStatus string

const (
	ScorecardAuditStatusRequested ScorecardAuditStatus = "requested"
	ScorecardAuditStatusGranted   ScorecardAuditStatus = "granted"
	ScorecardAuditStatusRevoked   ScorecardAuditStatus = "revoked"
	ScorecardAuditStatusExpired   ScorecardAuditStatus = "expired"
)

// ScorecardAudit is a scorecard audit as the scorecard team keeps it.
type ScorecardAudit struct {
	Code     string
	Name     string
	Margin   float64
	Active   bool
	Tags     []string
	Category string
	Cost     float64
	Budget   float64
	TaxCode  string
	Phone    string
	Status   ScorecardAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardAudit) IsTerminal() bool {
	switch s.Status {
	case ScorecardAuditStatusExpired:
		return true
	}
	return false
}

func (s *ScorecardAudit) CanMoveTo(next ScorecardAuditStatus) bool {
	switch s.Status {
	case ScorecardAuditStatusRequested:
		switch next {
		case ScorecardAuditStatusGranted:
			return true
		}
		return false
	case ScorecardAuditStatusGranted:
		return next == ScorecardAuditStatusExpired
	case ScorecardAuditStatusRevoked:
		switch next {
		case ScorecardAuditStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *ScorecardAudit) MoveTo(next ScorecardAuditStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard audit %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardAudit) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *ScorecardAudit) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ScorecardAudit) NetVolume() float64 {
	return math.Round((s.Margin-s.Budget)*100) / 100
}

func (s *ScorecardAudit) Copy() *ScorecardAudit {
	return &ScorecardAudit{
		Code:     s.Code,
		Name:     s.Name,
		Margin:   s.Margin,
		Active:   s.Active,
		Tags:     s.Tags,
		Category: s.Category,
		Cost:     s.Cost,
		Budget:   s.Budget,
		TaxCode:  s.TaxCode,
		Phone:    s.Phone,
		Status:   s.Status,
	}
}

func (s *ScorecardAudit) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewScorecardAudit starts a scorecard audit in status requested.
func NewScorecardAudit(code string, name string) *ScorecardAudit {
	return &ScorecardAudit{
		Code:     code,
		Name:     name,
		Margin:   0.0,
		Active:   false,
		Tags:     []string{},
		Category: "",
		Cost:     0.0,
		Budget:   0.0,
		TaxCode:  "",
		Phone:    "",
		Status:   ScorecardAuditStatusRequested,
	}
}

// ScorecardAuditRule is a rule a scorecard audit must pass. Check returns its problems, or none.
type ScorecardAuditRule interface {
	Check(item *ScorecardAudit) []string
}

type ScorecardAuditAllowedNameRule struct {
	Allowed []string
}

var _ ScorecardAuditRule = (*ScorecardAuditAllowedNameRule)(nil)

func (s *ScorecardAuditAllowedNameRule) Check(item *ScorecardAudit) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is expired", item.Name)}
	}
	return []string{}
}

type ScorecardAuditTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ ScorecardAuditRule = (*ScorecardAuditTagsLimitRule)(nil)

func (s *ScorecardAuditTagsLimitRule) Check(item *ScorecardAudit) []string {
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

type ScorecardAuditMarginRangeRule struct {
	Min float64
	Max float64
}

var _ ScorecardAuditRule = (*ScorecardAuditMarginRangeRule)(nil)

func (s *ScorecardAuditMarginRangeRule) Check(item *ScorecardAudit) []string {
	value := item.Margin
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, s.Max))
	}
	return problems
}

type ScorecardAuditRequiredCategoryRule struct {
	Message string
}

var _ ScorecardAuditRule = (*ScorecardAuditRequiredCategoryRule)(nil)

func (s *ScorecardAuditRequiredCategoryRule) Check(item *ScorecardAudit) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardAuditCodeLengthRule struct {
	MaxLength int
}

var _ ScorecardAuditRule = (*ScorecardAuditCodeLengthRule)(nil)

func (s *ScorecardAuditCodeLengthRule) Check(item *ScorecardAudit) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardAuditTaxCodeLengthRule struct {
	MaxLength int
}

var _ ScorecardAuditRule = (*ScorecardAuditTaxCodeLengthRule)(nil)

func (s *ScorecardAuditTaxCodeLengthRule) Check(item *ScorecardAudit) []string {
	size := len(item.TaxCode)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScorecardAuditValidator runs every rule of a scorecard audit.
type ScorecardAuditValidator struct {
	Rules []ScorecardAuditRule
}

func (s *ScorecardAuditValidator) Validate(item *ScorecardAudit) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScorecardAuditValidator) RequireValid(item *ScorecardAudit) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardAuditValidator) ValidateAll(items []*ScorecardAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardAuditValidator() *ScorecardAuditValidator {
	return &ScorecardAuditValidator{
		Rules: []ScorecardAuditRule{
			&ScorecardAuditAllowedNameRule{Allowed: []string{"scheduled", "capped"}},
			&ScorecardAuditTagsLimitRule{MaxCount: 80, Banned: []string{"pending"}},
			&ScorecardAuditMarginRangeRule{Min: 8.9, Max: 3994.8},
			&ScorecardAuditRequiredCategoryRule{Message: "scorecard audit needs this field"},
			&ScorecardAuditCodeLengthRule{MaxLength: 3600},
			&ScorecardAuditTaxCodeLengthRule{MaxLength: 255},
		},
	}
}

// ScorecardAuditAdjuster is one step of the scorecard audit calculation.
type ScorecardAuditAdjuster interface {
	Describe() string
	Adjust(item *ScorecardAudit, value float64) float64
}

type PercentScorecardAuditAdjuster struct {
	Percent float64
}

var _ ScorecardAuditAdjuster = (*PercentScorecardAuditAdjuster)(nil)

func (p *PercentScorecardAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScorecardAuditAdjuster) Adjust(item *ScorecardAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CategoryScorecardAuditAdjuster struct {
	Factors map[string]float64
}

var _ ScorecardAuditAdjuster = (*CategoryScorecardAuditAdjuster)(nil)

func (c *CategoryScorecardAuditAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryScorecardAuditAdjuster) Adjust(item *ScorecardAudit, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapScorecardAuditAdjuster struct {
	Cap float64
}

var _ ScorecardAuditAdjuster = (*CapScorecardAuditAdjuster)(nil)

func (c *CapScorecardAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScorecardAuditAdjuster) Adjust(item *ScorecardAudit, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedScorecardAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScorecardAuditAdjuster = (*FlaggedScorecardAuditAdjuster)(nil)

func (f *FlaggedScorecardAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScorecardAuditAdjuster) Adjust(item *ScorecardAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ScorecardAuditEngine runs the scorecard audit steps in order and keeps a trace of each.
type ScorecardAuditEngine struct {
	Steps   []ScorecardAuditAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardAuditEngine) Compute(item *ScorecardAudit) float64 {
	current := item.NetVolume()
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

func (s *ScorecardAuditEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardAuditEngine) EvaluateAll(items []*ScorecardAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultScorecardAuditEngine(flagsValue *flags.Registry) *ScorecardAuditEngine {
	return &ScorecardAuditEngine{
		Steps: []ScorecardAuditAdjuster{
			&PercentScorecardAuditAdjuster{Percent: -23.9},
			&CategoryScorecardAuditAdjuster{Factors: map[string]float64{"central": 1.32, "online": 0.85}},
			&CapScorecardAuditAdjuster{Cap: 37557.0},
			&FlaggedScorecardAuditAdjuster{Flags: flagsValue, Flag: "scorecard-audit-seasonal", Percent: 7.0},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 28262.1,
	}
}

// ScorecardAuditView how screens and exports show a scorecard audit.
type ScorecardAuditView struct {
	Code        string
	NameText    string
	Margin      string
	Active      string
	Category    string
	Cost        string
	Budget      string
	TaxCode     string
	Phone       string
	StatusLabel string
}

func ToScorecardAuditView(item *ScorecardAudit) *ScorecardAuditView {
	return &ScorecardAuditView{
		Code:        item.Code,
		NameText:    item.Name,
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Active:      fmt.Sprintf("%v", item.Active),
		Category:    text.Truncate(item.Category, 40),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		TaxCode:     item.TaxCode,
		Phone:       item.Phone,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardAuditViews(items []*ScorecardAudit) []*ScorecardAuditView {
	views := []*ScorecardAuditView{}
	for _, item := range items {
		views = append(views, ToScorecardAuditView(item))
	}
	return views
}

func SumScorecardAuditView(view *ScorecardAuditView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedMargin + parsedCost + parsedBudget, nil
}

// ScorecardAuditReport totals of scorecard audits by category.
type ScorecardAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScorecardAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScorecardAuditReport) Render() string {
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

func BuildScorecardAuditReport(title string, items []*ScorecardAudit, clockValue clock.Clock) *ScorecardAuditReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &ScorecardAuditReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func ScorecardAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.88
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyScorecardAudit names the band a scorecard audit score falls in.
func ClassifyScorecardAudit(score float64) string {
	if score < 7.2 {
		return "low"
	}
	if score < 89.6 {
		return "high"
	}
	return "ok"
}

func ScorecardAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeScorecardAuditCode puts a scorecard audit code in its canonical SA- form.
func NormalizeScorecardAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SA-") {
		return clean
	}
	return fmt.Sprintf("SA-%v", strings.ReplaceAll(clean, " ", "-"))
}
