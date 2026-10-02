package recorditem

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScorecardCheckpointStatus where a scorecard checkpoint is in its life cycle.
type ScorecardCheckpointStatus string

const (
	ScorecardCheckpointStatusProposed  ScorecardCheckpointStatus = "proposed"
	ScorecardCheckpointStatusApproved  ScorecardCheckpointStatus = "approved"
	ScorecardCheckpointStatusRejected  ScorecardCheckpointStatus = "rejected"
	ScorecardCheckpointStatusWithdrawn ScorecardCheckpointStatus = "withdrawn"
)

// ScorecardCheckpoint is the record of a scorecard checkpoint and its current status.
type ScorecardCheckpoint struct {
	Code      string
	Title     string
	Active    bool
	Tags      []string
	UnitPrice float64
	Unit      string
	Score     float64
	Locale    string
	Limit     int
	Priority  int
	ListPrice float64
	Status    ScorecardCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardCheckpoint) IsTerminal() bool {
	switch s.Status {
	case ScorecardCheckpointStatusWithdrawn:
		return true
	}
	return false
}

func (s *ScorecardCheckpoint) CanMoveTo(next ScorecardCheckpointStatus) bool {
	switch s.Status {
	case ScorecardCheckpointStatusProposed:
		return next == ScorecardCheckpointStatusApproved
	case ScorecardCheckpointStatusApproved:
		return next == ScorecardCheckpointStatusWithdrawn
	case ScorecardCheckpointStatusRejected:
		return next == ScorecardCheckpointStatusWithdrawn
	}
	return false
}

func (s *ScorecardCheckpoint) MoveTo(next ScorecardCheckpointStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard checkpoint %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardCheckpoint) Label() string {
	return fmt.Sprintf("%v %v", "scorecard checkpoint", s.Code)
}

func (s *ScorecardCheckpoint) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ScorecardCheckpoint) EffectiveVolume() float64 {
	return math.Round((float64(s.Limit)-s.Score)*100) / 100
}

func (s *ScorecardCheckpoint) Copy() *ScorecardCheckpoint {
	return &ScorecardCheckpoint{
		Code:      s.Code,
		Title:     s.Title,
		Active:    s.Active,
		Tags:      s.Tags,
		UnitPrice: s.UnitPrice,
		Unit:      s.Unit,
		Score:     s.Score,
		Locale:    s.Locale,
		Limit:     s.Limit,
		Priority:  s.Priority,
		ListPrice: s.ListPrice,
		Status:    s.Status,
	}
}

func (s *ScorecardCheckpoint) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewScorecardCheckpoint starts a scorecard checkpoint in status proposed.
func NewScorecardCheckpoint(code string, title string) *ScorecardCheckpoint {
	return &ScorecardCheckpoint{
		Code:      code,
		Title:     title,
		Active:    false,
		Tags:      []string{},
		UnitPrice: 0.0,
		Unit:      "",
		Score:     0.0,
		Locale:    "",
		Limit:     0,
		Priority:  0,
		ListPrice: 0.0,
		Status:    ScorecardCheckpointStatusProposed,
	}
}

// ScorecardCheckpointRule is a rule a scorecard checkpoint must pass. Check returns its problems, or none.
type ScorecardCheckpointRule interface {
	Check(item *ScorecardCheckpoint) []string
}

type ScorecardCheckpointScoreRangeRule struct {
	Min float64
	Max float64
}

var _ ScorecardCheckpointRule = (*ScorecardCheckpointScoreRangeRule)(nil)

func (s *ScorecardCheckpointScoreRangeRule) Check(item *ScorecardCheckpoint) []string {
	value := item.Score
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScorecardCheckpointRequiredUnitRule struct {
	Message string
}

var _ ScorecardCheckpointRule = (*ScorecardCheckpointRequiredUnitRule)(nil)

func (s *ScorecardCheckpointRequiredUnitRule) Check(item *ScorecardCheckpoint) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardCheckpointLimitRangeRule struct {
	Min int
	Max int
}

var _ ScorecardCheckpointRule = (*ScorecardCheckpointLimitRangeRule)(nil)

func (s *ScorecardCheckpointLimitRangeRule) Check(item *ScorecardCheckpoint) []string {
	value := item.Limit
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScorecardCheckpointRequiredTitleRule struct {
	Message string
}

var _ ScorecardCheckpointRule = (*ScorecardCheckpointRequiredTitleRule)(nil)

func (s *ScorecardCheckpointRequiredTitleRule) Check(item *ScorecardCheckpoint) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ ScorecardCheckpointRule = (*ScorecardCheckpointCodeLengthRule)(nil)

func (s *ScorecardCheckpointCodeLengthRule) Check(item *ScorecardCheckpoint) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScorecardCheckpointValidator runs every rule of a scorecard checkpoint.
type ScorecardCheckpointValidator struct {
	Rules []ScorecardCheckpointRule
}

func (s *ScorecardCheckpointValidator) Validate(item *ScorecardCheckpoint) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScorecardCheckpointValidator) RequireValid(item *ScorecardCheckpoint) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardCheckpointValidator) ValidateAll(items []*ScorecardCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardCheckpointValidator() *ScorecardCheckpointValidator {
	return &ScorecardCheckpointValidator{
		Rules: []ScorecardCheckpointRule{
			&ScorecardCheckpointScoreRangeRule{Min: 2.7, Max: 2031.0},
			&ScorecardCheckpointRequiredUnitRule{Message: "scorecard checkpoint needs an entry"},
			&ScorecardCheckpointLimitRangeRule{Min: 32, Max: 80},
			&ScorecardCheckpointRequiredTitleRule{Message: "scorecard checkpoint needs this field"},
			&ScorecardCheckpointCodeLengthRule{MaxLength: 1000},
		},
	}
}

// ScorecardCheckpointView how screens and exports show a scorecard checkpoint.
type ScorecardCheckpointView struct {
	CodeText      string
	Title         string
	Active        string
	UnitPriceText string
	Unit          string
	ScoreText     string
	Locale        string
	Limit         string
	PriorityText  string
	ListPriceText string
	StatusLabel   string
}

func ToScorecardCheckpointView(item *ScorecardCheckpoint) *ScorecardCheckpointView {
	return &ScorecardCheckpointView{
		CodeText:      item.Code,
		Title:         item.Title,
		Active:        fmt.Sprintf("%v", item.Active),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Unit:          item.Unit,
		ScoreText:     strconv.FormatFloat(item.Score, 'f', 2, 64),
		Locale:        item.Locale,
		Limit:         strconv.Itoa(item.Limit),
		PriorityText:  strconv.Itoa(item.Priority),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardCheckpointViews(items []*ScorecardCheckpoint) []*ScorecardCheckpointView {
	views := []*ScorecardCheckpointView{}
	for _, item := range items {
		views = append(views, ToScorecardCheckpointView(item))
	}
	return views
}

func SumScorecardCheckpointView(view *ScorecardCheckpointView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedUnitPrice + parsedScore + float64(parsedLimit), nil
}

// ScorecardCheckpointReport totals of scorecard checkpoints by unit.
type ScorecardCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScorecardCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScorecardCheckpointReport) Render() string {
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

func BuildScorecardCheckpointReport(title string, items []*ScorecardCheckpoint, clockValue clock.Clock) *ScorecardCheckpointReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveVolume()
		counts[key] += 1
	}
	return &ScorecardCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeScorecardCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeScorecardCheckpoint() int {
	policy := retry.DefaultPolicy("scorecard-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeScorecardCheckpointCode puts a scorecard checkpoint code in its canonical SC- form.
func NormalizeScorecardCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SC-") {
		return clean
	}
	return fmt.Sprintf("SC-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ScorecardCheckpointSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
