package mapping

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientShiftScoreStatus where a lenient shift score is in its life cycle.
type LenientShiftScoreStatus string

const (
	LenientShiftScoreStatusOpen     LenientShiftScoreStatus = "open"
	LenientShiftScoreStatusInReview LenientShiftScoreStatus = "in_review"
	LenientShiftScoreStatusResolved LenientShiftScoreStatus = "resolved"
	LenientShiftScoreStatusReopened LenientShiftScoreStatus = "reopened"
	LenientShiftScoreStatusArchived LenientShiftScoreStatus = "archived"
)

// LenientShiftScore is a lenient shift score. Its code is unique within a tenant.
type LenientShiftScore struct {
	Code            string
	Title           string
	DurationMinutes int
	Timezone        string
	Region          string
	StartsAt        int
	ReorderPoint    int
	Aisle           string
	UnitPrice       float64
	Category        string
	Active          bool
	Status          LenientShiftScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientShiftScore) IsTerminal() bool {
	switch l.Status {
	case LenientShiftScoreStatusArchived:
		return true
	}
	return false
}

func (l *LenientShiftScore) CanMoveTo(next LenientShiftScoreStatus) bool {
	switch l.Status {
	case LenientShiftScoreStatusOpen:
		switch next {
		case LenientShiftScoreStatusInReview, LenientShiftScoreStatusReopened:
			return true
		}
		return false
	case LenientShiftScoreStatusInReview:
		return next == LenientShiftScoreStatusResolved || next == LenientShiftScoreStatusArchived
	case LenientShiftScoreStatusResolved:
		switch next {
		case LenientShiftScoreStatusReopened, LenientShiftScoreStatusArchived:
			return true
		}
		return false
	case LenientShiftScoreStatusReopened:
		switch next {
		case LenientShiftScoreStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (l *LenientShiftScore) MoveTo(next LenientShiftScoreStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient shift score %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	return nil
}

func (l *LenientShiftScore) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Title)
}

func (l *LenientShiftScore) ProjectedExposure() float64 {
	return math.Round(float64(l.StartsAt)*float64(l.DurationMinutes)*100) / 100
}

func (l *LenientShiftScore) Copy() *LenientShiftScore {
	return &LenientShiftScore{
		Code:            l.Code,
		Title:           l.Title,
		DurationMinutes: l.DurationMinutes,
		Timezone:        l.Timezone,
		Region:          l.Region,
		StartsAt:        l.StartsAt,
		ReorderPoint:    l.ReorderPoint,
		Aisle:           l.Aisle,
		UnitPrice:       l.UnitPrice,
		Category:        l.Category,
		Active:          l.Active,
		Status:          l.Status,
	}
}

func (l *LenientShiftScore) GroupKey() string {
	return text.Normalize(l.Region)
}

// NewLenientShiftScore starts a lenient shift score in status open.
func NewLenientShiftScore(code string, title string) *LenientShiftScore {
	return &LenientShiftScore{
		Code:            code,
		Title:           title,
		DurationMinutes: 0,
		Timezone:        "",
		Region:          "",
		StartsAt:        0,
		ReorderPoint:    0,
		Aisle:           "",
		UnitPrice:       0.0,
		Category:        "",
		Active:          false,
		Status:          LenientShiftScoreStatusOpen,
	}
}

// LenientShiftScoreRule is a rule a lenient shift score must pass. Check returns its problems, or none.
type LenientShiftScoreRule interface {
	Check(item *LenientShiftScore) []string
}

type LenientShiftScoreReorderPointRangeRule struct {
	Min int
	Max int
}

var _ LenientShiftScoreRule = (*LenientShiftScoreReorderPointRangeRule)(nil)

func (l *LenientShiftScoreReorderPointRangeRule) Check(item *LenientShiftScore) []string {
	value := item.ReorderPoint
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LenientShiftScoreCodeLengthRule struct {
	MaxLength int
}

var _ LenientShiftScoreRule = (*LenientShiftScoreCodeLengthRule)(nil)

func (l *LenientShiftScoreCodeLengthRule) Check(item *LenientShiftScore) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientShiftScoreDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ LenientShiftScoreRule = (*LenientShiftScoreDurationMinutesRangeRule)(nil)

func (l *LenientShiftScoreDurationMinutesRangeRule) Check(item *LenientShiftScore) []string {
	value := item.DurationMinutes
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LenientShiftScoreRequiredTimezoneRule struct {
	Message string
}

var _ LenientShiftScoreRule = (*LenientShiftScoreRequiredTimezoneRule)(nil)

func (l *LenientShiftScoreRequiredTimezoneRule) Check(item *LenientShiftScore) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientShiftScoreRegionLengthRule struct {
	MaxLength int
}

var _ LenientShiftScoreRule = (*LenientShiftScoreRegionLengthRule)(nil)

func (l *LenientShiftScoreRegionLengthRule) Check(item *LenientShiftScore) []string {
	size := len(item.Region)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientShiftScoreRequiredTitleRule struct {
	Message string
}

var _ LenientShiftScoreRule = (*LenientShiftScoreRequiredTitleRule)(nil)

func (l *LenientShiftScoreRequiredTitleRule) Check(item *LenientShiftScore) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LenientShiftScoreValidator runs every rule of a lenient shift score.
type LenientShiftScoreValidator struct {
	Rules []LenientShiftScoreRule
}

func (l *LenientShiftScoreValidator) Validate(item *LenientShiftScore) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LenientShiftScoreValidator) RequireValid(item *LenientShiftScore) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientShiftScoreValidator) ValidateAll(items []*LenientShiftScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientShiftScoreValidator() *LenientShiftScoreValidator {
	return &LenientShiftScoreValidator{
		Rules: []LenientShiftScoreRule{
			&LenientShiftScoreReorderPointRangeRule{Min: 64, Max: 86400},
			&LenientShiftScoreCodeLengthRule{MaxLength: 32},
			&LenientShiftScoreDurationMinutesRangeRule{Min: 16, Max: 32},
			&LenientShiftScoreRequiredTimezoneRule{Message: "lenient shift score needs an entry"},
			&LenientShiftScoreRegionLengthRule{MaxLength: 3600},
			&LenientShiftScoreRequiredTitleRule{Message: "lenient shift score needs this field"},
		},
	}
}

// LenientShiftScoreStore keeps lenient shift scores by code.
type LenientShiftScoreStore interface {
	Find(code string) (*LenientShiftScore, bool)
	Save(item *LenientShiftScore)
	Remove(code string) bool
	List() []*LenientShiftScore
}

// MemoryLenientShiftScoreStore keeps records in memory, in the order they were first saved.
type MemoryLenientShiftScoreStore struct {
	Items map[string]*LenientShiftScore
	Order []string
}

var _ LenientShiftScoreStore = (*MemoryLenientShiftScoreStore)(nil)

func (m *MemoryLenientShiftScoreStore) Find(code string) (*LenientShiftScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientShiftScoreStore) Save(item *LenientShiftScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientShiftScoreStore) Remove(code string) bool {
	if _, ok := m.Items[code]; !ok {
		return false
	}
	delete(m.Items, code)
	kept := []string{}
	for _, existing := range m.Order {
		if existing != code {
			kept = append(kept, existing)
		}
	}
	m.Order = kept
	return true
}

func (m *MemoryLenientShiftScoreStore) List() []*LenientShiftScore {
	out := []*LenientShiftScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientShiftScoreStore() LenientShiftScoreStore {
	return &MemoryLenientShiftScoreStore{Items: map[string]*LenientShiftScore{}, Order: []string{}}
}

// CachedLenientShiftScoreStore serves reads from a short-lived cache in front of another store.
type CachedLenientShiftScoreStore struct {
	Inner  LenientShiftScoreStore
	Cache  *cache.TTLCache[*LenientShiftScore]
	Hits   int
	Misses int
}

var _ LenientShiftScoreStore = (*CachedLenientShiftScoreStore)(nil)

func (c *CachedLenientShiftScoreStore) Find(code string) (*LenientShiftScore, bool) {
	hit, ok := c.Cache.Get(code)
	if !ok {
		c.Misses += 1
		found, ok := c.Inner.Find(code)
		if !ok {
			return nil, false
		}
		c.Cache.Put(code, found)
		return found, true
	}
	c.Hits += 1
	return hit, true
}

func (c *CachedLenientShiftScoreStore) Save(item *LenientShiftScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientShiftScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientShiftScoreStore) List() []*LenientShiftScore {
	return c.Inner.List()
}

func NewCachedLenientShiftScoreStore(inner LenientShiftScoreStore, ttl int, clockValue clock.Clock) LenientShiftScoreStore {
	return &CachedLenientShiftScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientShiftScore](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientShiftScoreQuery selects lenient shift scores. Empty fields match all.
type LenientShiftScoreQuery struct {
	Region          string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (l *LenientShiftScoreQuery) Matches(item *LenientShiftScore) bool {
	if l.Region != "" && text.Normalize(item.Region) != text.Normalize(l.Region) {
		return false
	}
	if item.ReorderPoint < l.MinReorderPoint {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientShiftScoreQuery) Apply(items []*LenientShiftScore) []*LenientShiftScore {
	matched := collections.Filter(items, func(candidate *LenientShiftScore) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientShiftScores(store LenientShiftScoreStore, query *LenientShiftScoreQuery) []*LenientShiftScore {
	return query.Apply(store.List())
}

// LenientShiftScoreFactor is one step of the lenient shift score calculation.
type LenientShiftScoreFactor interface {
	Describe() string
	Adjust(item *LenientShiftScore, value float64) float64
}

type CapLenientShiftScoreAdjuster struct {
	Cap float64
}

var _ LenientShiftScoreFactor = (*CapLenientShiftScoreAdjuster)(nil)

func (c *CapLenientShiftScoreAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLenientShiftScoreAdjuster) Adjust(item *LenientShiftScore, value float64) float64 {
	return min(value, c.Cap)
}

type RegionLenientShiftScoreAdjuster struct {
	Factors map[string]float64
}

var _ LenientShiftScoreFactor = (*RegionLenientShiftScoreAdjuster)(nil)

func (r *RegionLenientShiftScoreAdjuster) Describe() string {
	return "by region"
}

func (r *RegionLenientShiftScoreAdjuster) Adjust(item *LenientShiftScore, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredLenientShiftScoreAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientShiftScoreFactor = (*TieredLenientShiftScoreAdjuster)(nil)

func (tlssa *TieredLenientShiftScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlssa.Bounds))
}

func (tlssa *TieredLenientShiftScoreAdjuster) Adjust(item *LenientShiftScore, value float64) float64 {
	for index := range len(tlssa.Bounds) {
		if value <= tlssa.Bounds[index] && index < len(tlssa.Rates) {
			return value * tlssa.Rates[index]
		}
	}
	return value
}

type MinimumLenientShiftScoreAdjuster struct {
	Minimum float64
}

var _ LenientShiftScoreFactor = (*MinimumLenientShiftScoreAdjuster)(nil)

func (m *MinimumLenientShiftScoreAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientShiftScoreAdjuster) Adjust(item *LenientShiftScore, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedLenientShiftScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LenientShiftScoreFactor = (*FlaggedLenientShiftScoreAdjuster)(nil)

func (f *FlaggedLenientShiftScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLenientShiftScoreAdjuster) Adjust(item *LenientShiftScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentLenientShiftScoreAdjuster struct {
	Percent float64
}

var _ LenientShiftScoreFactor = (*PercentLenientShiftScoreAdjuster)(nil)

func (p *PercentLenientShiftScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLenientShiftScoreAdjuster) Adjust(item *LenientShiftScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// LenientShiftScoreEngine runs the lenient shift score steps in order and keeps a trace of each.
type LenientShiftScoreEngine struct {
	Steps   []LenientShiftScoreFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientShiftScoreEngine) Price(item *LenientShiftScore) float64 {
	current := item.ProjectedExposure()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LenientShiftScoreEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientShiftScoreEngine) EvaluateAll(items []*LenientShiftScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLenientShiftScoreEngine(flagsValue *flags.Registry) *LenientShiftScoreEngine {
	return &LenientShiftScoreEngine{
		Steps: []LenientShiftScoreFactor{
			&CapLenientShiftScoreAdjuster{Cap: 4732.0},
			&RegionLenientShiftScoreAdjuster{Factors: map[string]float64{"retail": 1.23}},
			&TieredLenientShiftScoreAdjuster{
				Bounds: []float64{3276.0, 5286.0, 8179.0},
				Rates:  []float64{1.08, 0.89, 0.96},
			},
			&MinimumLenientShiftScoreAdjuster{Minimum: 13.2},
			&FlaggedLenientShiftScoreAdjuster{
				Flags:   flagsValue,
				Flag:    "lenient-shift-score-global",
				Percent: 4.1,
			},
			&PercentLenientShiftScoreAdjuster{Percent: 8.9},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 50149.2,
	}
}

// LenientShiftScoreView how screens and exports show a lenient shift score.
type LenientShiftScoreView struct {
	CodeText         string
	Title            string
	DurationMinutes  string
	Timezone         string
	Region           string
	StartsAt         string
	ReorderPointText string
	Aisle            string
	UnitPrice        string
	CategoryText     string
	Active           string
	StatusLabel      string
}

func ToLenientShiftScoreView(item *LenientShiftScore) *LenientShiftScoreView {
	return &LenientShiftScoreView{
		CodeText:         item.Code,
		Title:            text.Truncate(item.Title, 40),
		DurationMinutes:  strconv.Itoa(item.DurationMinutes),
		Timezone:         item.Timezone,
		Region:           text.Truncate(item.Region, 80),
		StartsAt:         strconv.Itoa(item.StartsAt),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		Aisle:            item.Aisle,
		UnitPrice:        strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		CategoryText:     item.Category,
		Active:           fmt.Sprintf("%v", item.Active),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToLenientShiftScoreViews(items []*LenientShiftScore) []*LenientShiftScoreView {
	views := []*LenientShiftScoreView{}
	for _, item := range items {
		views = append(views, ToLenientShiftScoreView(item))
	}
	return views
}

func SumLenientShiftScoreView(view *LenientShiftScoreView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedDurationMinutes) + float64(parsedStartsAt) + float64(parsedReorderPoint), nil
}

// ProbeLenientShiftScore runs the default retry policy against a probe that succeeds late.
func ProbeLenientShiftScore() int {
	policy := retry.DefaultPolicy("lenient-shift-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeLenientShiftScoreCode puts a lenient shift score code in its canonical LSS- form.
func NormalizeLenientShiftScoreCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LSS-") {
		return clean
	}
	return fmt.Sprintf("LSS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeLenientShiftScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LenientShiftScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
