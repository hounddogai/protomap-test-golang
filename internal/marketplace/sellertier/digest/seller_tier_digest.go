// Package digest holds the seller tier digest records of marketplace's seller tier work, and the rules,
// stores, and calculations around them.
package digest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierDigestStatus where a seller tier digest is in its life cycle.
type SellerTierDigestStatus string

const (
	SellerTierDigestStatusNew     SellerTierDigestStatus = "new"
	SellerTierDigestStatusQueued  SellerTierDigestStatus = "queued"
	SellerTierDigestStatusRunning SellerTierDigestStatus = "running"
	SellerTierDigestStatusDone    SellerTierDigestStatus = "done"
	SellerTierDigestStatusFailed  SellerTierDigestStatus = "failed"
)

// SellerTierDigest is one seller tier digest, with what the planners need to act on it.
type SellerTierDigest struct {
	Code       string
	Title      string
	Label      string
	EndsAt     int
	Attributes map[string]string
	BatchSize  int
	Status     SellerTierDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierDigest) IsTerminal() bool {
	switch s.Status {
	case SellerTierDigestStatusFailed:
		return true
	}
	return false
}

func (s *SellerTierDigest) CanMoveTo(next SellerTierDigestStatus) bool {
	switch s.Status {
	case SellerTierDigestStatusNew:
		return next == SellerTierDigestStatusDone
	case SellerTierDigestStatusQueued:
		return next == SellerTierDigestStatusFailed
	case SellerTierDigestStatusRunning:
		return next == SellerTierDigestStatusFailed
	case SellerTierDigestStatusDone:
		return next == SellerTierDigestStatusFailed
	}
	return false
}

func (s *SellerTierDigest) MoveTo(next SellerTierDigestStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier digest %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	return nil
}

func (s *SellerTierDigest) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Title)
}

func (s *SellerTierDigest) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *SellerTierDigest) NetLoad() float64 {
	return math.Round((float64(s.BatchSize)-float64(s.EndsAt))*100) / 100
}

func (s *SellerTierDigest) Copy() *SellerTierDigest {
	return &SellerTierDigest{
		Code:       s.Code,
		Title:      s.Title,
		Label:      s.Label,
		EndsAt:     s.EndsAt,
		Attributes: s.Attributes,
		BatchSize:  s.BatchSize,
		Status:     s.Status,
	}
}

func (s *SellerTierDigest) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSellerTierDigest starts a seller tier digest in status new.
func NewSellerTierDigest(code string, title string) *SellerTierDigest {
	return &SellerTierDigest{
		Code:       code,
		Title:      title,
		Label:      "",
		EndsAt:     0,
		Attributes: map[string]string{},
		BatchSize:  0,
		Status:     SellerTierDigestStatusNew,
	}
}

// SellerTierDigestRule is a rule a seller tier digest must pass. Check returns its problems, or none.
type SellerTierDigestRule interface {
	Check(item *SellerTierDigest) []string
}

type SellerTierDigestRequiredCodeRule struct {
	Message string
}

var _ SellerTierDigestRule = (*SellerTierDigestRequiredCodeRule)(nil)

func (s *SellerTierDigestRequiredCodeRule) Check(item *SellerTierDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierDigestBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ SellerTierDigestRule = (*SellerTierDigestBatchSizeRangeRule)(nil)

func (s *SellerTierDigestBatchSizeRangeRule) Check(item *SellerTierDigest) []string {
	value := item.BatchSize
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, s.Max))
	}
	return problems
}

type SellerTierDigestAllowedTitleRule struct {
	Allowed []string
}

var _ SellerTierDigestRule = (*SellerTierDigestAllowedTitleRule)(nil)

func (s *SellerTierDigestAllowedTitleRule) Check(item *SellerTierDigest) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is blocked", item.Title)}
	}
	return []string{}
}

type SellerTierDigestLabelLengthRule struct {
	MaxLength int
}

var _ SellerTierDigestRule = (*SellerTierDigestLabelLengthRule)(nil)

func (s *SellerTierDigestLabelLengthRule) Check(item *SellerTierDigest) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierDigestCodePrefixRule struct {
	Prefix string
}

var _ SellerTierDigestRule = (*SellerTierDigestCodePrefixRule)(nil)

func (s *SellerTierDigestCodePrefixRule) Check(item *SellerTierDigest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SellerTierDigestRequiredTitleRule struct {
	Message string
}

var _ SellerTierDigestRule = (*SellerTierDigestRequiredTitleRule)(nil)

func (s *SellerTierDigestRequiredTitleRule) Check(item *SellerTierDigest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SellerTierDigestValidator runs every rule of a seller tier digest.
type SellerTierDigestValidator struct {
	Rules []SellerTierDigestRule
}

func (s *SellerTierDigestValidator) Validate(item *SellerTierDigest) []string {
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

func (s *SellerTierDigestValidator) RequireValid(item *SellerTierDigest) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierDigestValidator) ValidateAll(items []*SellerTierDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierDigestValidator() *SellerTierDigestValidator {
	return &SellerTierDigestValidator{
		Rules: []SellerTierDigestRule{
			&SellerTierDigestRequiredCodeRule{Message: "seller tier digest needs a value"},
			&SellerTierDigestBatchSizeRangeRule{Min: 255, Max: 3600},
			&SellerTierDigestAllowedTitleRule{Allowed: []string{"tiered", "weighted"}},
			&SellerTierDigestLabelLengthRule{MaxLength: 64},
			&SellerTierDigestCodePrefixRule{Prefix: "REF"},
			&SellerTierDigestRequiredTitleRule{Message: "seller tier digest needs an entry"},
		},
	}
}

// SellerTierDigestFactor is one step of the seller tier digest calculation.
type SellerTierDigestFactor interface {
	Describe() string
	Adjust(item *SellerTierDigest, value float64) float64
}

type CapSellerTierDigestAdjuster struct {
	Cap float64
}

var _ SellerTierDigestFactor = (*CapSellerTierDigestAdjuster)(nil)

func (c *CapSellerTierDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierDigestAdjuster) Adjust(item *SellerTierDigest, value float64) float64 {
	return min(value, c.Cap)
}

type TitleSellerTierDigestAdjuster struct {
	Factors map[string]float64
}

var _ SellerTierDigestFactor = (*TitleSellerTierDigestAdjuster)(nil)

func (tstda *TitleSellerTierDigestAdjuster) Describe() string {
	return "by title"
}

func (tstda *TitleSellerTierDigestAdjuster) Adjust(item *SellerTierDigest, value float64) float64 {
	factor, ok := tstda.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentSellerTierDigestAdjuster struct {
	Percent float64
}

var _ SellerTierDigestFactor = (*PercentSellerTierDigestAdjuster)(nil)

func (p *PercentSellerTierDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSellerTierDigestAdjuster) Adjust(item *SellerTierDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SellerTierDigestEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ SellerTierDigestFactor = (*SellerTierDigestEndsAtOffsetAdjuster)(nil)

func (s *SellerTierDigestEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", s.Weight)
}

func (s *SellerTierDigestEndsAtOffsetAdjuster) Adjust(item *SellerTierDigest, value float64) float64 {
	return value + float64(item.EndsAt)*s.Weight
}

// SellerTierDigestEngine runs the seller tier digest steps in order and keeps a trace of each.
type SellerTierDigestEngine struct {
	Steps   []SellerTierDigestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierDigestEngine) Evaluate(item *SellerTierDigest) float64 {
	current := item.NetLoad()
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

func (s *SellerTierDigestEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierDigestEngine) EvaluateAll(items []*SellerTierDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSellerTierDigestEngine() *SellerTierDigestEngine {
	return &SellerTierDigestEngine{
		Steps: []SellerTierDigestFactor{
			&CapSellerTierDigestAdjuster{Cap: 34999.0},
			&TitleSellerTierDigestAdjuster{Factors: map[string]float64{"south": 0.71, "west": 1.3}},
			&PercentSellerTierDigestAdjuster{Percent: 13.7},
			&SellerTierDigestEndsAtOffsetAdjuster{Weight: 1.76},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 89659.5,
	}
}

// SellerTierDigestReport totals of seller tier digests by title.
type SellerTierDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SellerTierDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SellerTierDigestReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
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

func BuildSellerTierDigestReport(title string, items []*SellerTierDigest, clockValue clock.Clock) *SellerTierDigestReport {
	groups := collections.GroupBy(items, func(entry *SellerTierDigest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SellerTierDigest) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &SellerTierDigestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeSellerTierDigestCode puts a seller tier digest code in its canonical STD- form.
func NormalizeSellerTierDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "STD-") {
		return clean
	}
	return fmt.Sprintf("STD-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifySellerTierDigest names the band a seller tier digest score falls in.
func ClassifySellerTierDigest(score float64) string {
	if score < 76.4 {
		return "minimal"
	}
	if score < 81.7 {
		return "critical"
	}
	return "high"
}

func SellerTierDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
