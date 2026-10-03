// Package holdsummary holds the seasonal payout hold summary records of marketplace's payout hold work, and
// the rules, stores, and calculations around them.
package holdsummary

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalPayoutHoldSummaryStatus where a seasonal payout hold summary is in its life cycle.
type SeasonalPayoutHoldSummaryStatus string

const (
	SeasonalPayoutHoldSummaryStatusDraft     SeasonalPayoutHoldSummaryStatus = "draft"
	SeasonalPayoutHoldSummaryStatusPending   SeasonalPayoutHoldSummaryStatus = "pending"
	SeasonalPayoutHoldSummaryStatusActive    SeasonalPayoutHoldSummaryStatus = "active"
	SeasonalPayoutHoldSummaryStatusSuspended SeasonalPayoutHoldSummaryStatus = "suspended"
	SeasonalPayoutHoldSummaryStatusClosed    SeasonalPayoutHoldSummaryStatus = "closed"
)

// SeasonalPayoutHoldSummary is one seasonal payout hold summary, with what the planners need to act on it.
type SeasonalPayoutHoldSummary struct {
	Code        string
	Name        string
	Weight      float64
	ExternalRef string
	Margin      float64
	Status      SeasonalPayoutHoldSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalPayoutHoldSummary) IsTerminal() bool {
	switch s.Status {
	case SeasonalPayoutHoldSummaryStatusClosed:
		return true
	}
	return false
}

func (s *SeasonalPayoutHoldSummary) CanMoveTo(next SeasonalPayoutHoldSummaryStatus) bool {
	switch s.Status {
	case SeasonalPayoutHoldSummaryStatusDraft:
		switch next {
		case SeasonalPayoutHoldSummaryStatusPending, SeasonalPayoutHoldSummaryStatusActive:
			return true
		}
		return false
	case SeasonalPayoutHoldSummaryStatusPending:
		return next == SeasonalPayoutHoldSummaryStatusSuspended
	case SeasonalPayoutHoldSummaryStatusActive:
		switch next {
		case SeasonalPayoutHoldSummaryStatusSuspended, SeasonalPayoutHoldSummaryStatusClosed:
			return true
		}
		return false
	case SeasonalPayoutHoldSummaryStatusSuspended:
		return next == SeasonalPayoutHoldSummaryStatusClosed
	}
	return false
}

func (s *SeasonalPayoutHoldSummary) MoveTo(next SeasonalPayoutHoldSummaryStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal payout hold summary %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalPayoutHoldSummary) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *SeasonalPayoutHoldSummary) AdjustedTotal() float64 {
	return math.Round((s.Weight+s.Margin)*100) / 100
}

func (s *SeasonalPayoutHoldSummary) Copy() *SeasonalPayoutHoldSummary {
	return &SeasonalPayoutHoldSummary{
		Code:        s.Code,
		Name:        s.Name,
		Weight:      s.Weight,
		ExternalRef: s.ExternalRef,
		Margin:      s.Margin,
		Status:      s.Status,
	}
}

func (s *SeasonalPayoutHoldSummary) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSeasonalPayoutHoldSummary starts a seasonal payout hold summary in status draft.
func NewSeasonalPayoutHoldSummary(code string, name string) *SeasonalPayoutHoldSummary {
	return &SeasonalPayoutHoldSummary{
		Code:        code,
		Name:        name,
		Weight:      0.0,
		ExternalRef: "",
		Margin:      0.0,
		Status:      SeasonalPayoutHoldSummaryStatusDraft,
	}
}

// SeasonalPayoutHoldSummaryRule is a rule a seasonal payout hold summary must pass. Check returns its
// problems, or none.
type SeasonalPayoutHoldSummaryRule interface {
	Check(item *SeasonalPayoutHoldSummary) []string
}

type SeasonalPayoutHoldSummaryExternalRefLengthRule struct {
	MaxLength int
}

var _ SeasonalPayoutHoldSummaryRule = (*SeasonalPayoutHoldSummaryExternalRefLengthRule)(nil)

func (s *SeasonalPayoutHoldSummaryExternalRefLengthRule) Check(item *SeasonalPayoutHoldSummary) []string {
	size := len(item.ExternalRef)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalPayoutHoldSummaryNameLengthRule struct {
	MaxLength int
}

var _ SeasonalPayoutHoldSummaryRule = (*SeasonalPayoutHoldSummaryNameLengthRule)(nil)

func (s *SeasonalPayoutHoldSummaryNameLengthRule) Check(item *SeasonalPayoutHoldSummary) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalPayoutHoldSummaryAllowedCodeRule struct {
	Allowed []string
}

var _ SeasonalPayoutHoldSummaryRule = (*SeasonalPayoutHoldSummaryAllowedCodeRule)(nil)

func (s *SeasonalPayoutHoldSummaryAllowedCodeRule) Check(item *SeasonalPayoutHoldSummary) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

type SeasonalPayoutHoldSummaryMarginRangeRule struct {
	Min float64
	Max float64
}

var _ SeasonalPayoutHoldSummaryRule = (*SeasonalPayoutHoldSummaryMarginRangeRule)(nil)

func (s *SeasonalPayoutHoldSummaryMarginRangeRule) Check(item *SeasonalPayoutHoldSummary) []string {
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

type SeasonalPayoutHoldSummaryCodeLengthRule struct {
	MaxLength int
}

var _ SeasonalPayoutHoldSummaryRule = (*SeasonalPayoutHoldSummaryCodeLengthRule)(nil)

func (s *SeasonalPayoutHoldSummaryCodeLengthRule) Check(item *SeasonalPayoutHoldSummary) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SeasonalPayoutHoldSummaryValidator runs every rule of a seasonal payout hold summary.
type SeasonalPayoutHoldSummaryValidator struct {
	Rules []SeasonalPayoutHoldSummaryRule
}

func (s *SeasonalPayoutHoldSummaryValidator) Validate(item *SeasonalPayoutHoldSummary) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SeasonalPayoutHoldSummaryValidator) RequireValid(item *SeasonalPayoutHoldSummary) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalPayoutHoldSummaryValidator) ValidateAll(items []*SeasonalPayoutHoldSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalPayoutHoldSummaryValidator() *SeasonalPayoutHoldSummaryValidator {
	return &SeasonalPayoutHoldSummaryValidator{
		Rules: []SeasonalPayoutHoldSummaryRule{
			&SeasonalPayoutHoldSummaryExternalRefLengthRule{MaxLength: 255},
			&SeasonalPayoutHoldSummaryNameLengthRule{MaxLength: 80},
			&SeasonalPayoutHoldSummaryAllowedCodeRule{Allowed: []string{}},
			&SeasonalPayoutHoldSummaryMarginRangeRule{Min: 2.4, Max: 4644.2},
			&SeasonalPayoutHoldSummaryCodeLengthRule{MaxLength: 1000},
		},
	}
}

// SeasonalPayoutHoldSummaryStore keeps seasonal payout hold summaries by code.
type SeasonalPayoutHoldSummaryStore interface {
	Find(code string) (*SeasonalPayoutHoldSummary, bool)
	Save(item *SeasonalPayoutHoldSummary)
	Remove(code string) bool
	List() []*SeasonalPayoutHoldSummary
}

// MemorySeasonalPayoutHoldSummaryStore keeps records in memory, in the order they were first saved.
type MemorySeasonalPayoutHoldSummaryStore struct {
	Items map[string]*SeasonalPayoutHoldSummary
	Order []string
}

var _ SeasonalPayoutHoldSummaryStore = (*MemorySeasonalPayoutHoldSummaryStore)(nil)

func (m *MemorySeasonalPayoutHoldSummaryStore) Find(code string) (*SeasonalPayoutHoldSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalPayoutHoldSummaryStore) Save(item *SeasonalPayoutHoldSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalPayoutHoldSummaryStore) Remove(code string) bool {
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

func (m *MemorySeasonalPayoutHoldSummaryStore) List() []*SeasonalPayoutHoldSummary {
	out := []*SeasonalPayoutHoldSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalPayoutHoldSummaryStore() SeasonalPayoutHoldSummaryStore {
	return &MemorySeasonalPayoutHoldSummaryStore{
		Items: map[string]*SeasonalPayoutHoldSummary{},
		Order: []string{},
	}
}

// CachedSeasonalPayoutHoldSummaryStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalPayoutHoldSummaryStore struct {
	Inner  SeasonalPayoutHoldSummaryStore
	Cache  *cache.TTLCache[*SeasonalPayoutHoldSummary]
	Hits   int
	Misses int
}

var _ SeasonalPayoutHoldSummaryStore = (*CachedSeasonalPayoutHoldSummaryStore)(nil)

func (c *CachedSeasonalPayoutHoldSummaryStore) Find(code string) (*SeasonalPayoutHoldSummary, bool) {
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

func (c *CachedSeasonalPayoutHoldSummaryStore) Save(item *SeasonalPayoutHoldSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalPayoutHoldSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalPayoutHoldSummaryStore) List() []*SeasonalPayoutHoldSummary {
	return c.Inner.List()
}

func NewCachedSeasonalPayoutHoldSummaryStore(inner SeasonalPayoutHoldSummaryStore, ttl int, clockValue clock.Clock) SeasonalPayoutHoldSummaryStore {
	return &CachedSeasonalPayoutHoldSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalPayoutHoldSummary](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalPayoutHoldSummaryQuery selects seasonal payout hold summaries. Empty fields match all.
type SeasonalPayoutHoldSummaryQuery struct {
	Name      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (s *SeasonalPayoutHoldSummaryQuery) Matches(item *SeasonalPayoutHoldSummary) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Margin < s.MinMargin {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalPayoutHoldSummaryQuery) Apply(items []*SeasonalPayoutHoldSummary) []*SeasonalPayoutHoldSummary {
	matched := collections.Filter(items, func(candidate *SeasonalPayoutHoldSummary) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalPayoutHoldSummaries(store SeasonalPayoutHoldSummaryStore, query *SeasonalPayoutHoldSummaryQuery) []*SeasonalPayoutHoldSummary {
	return query.Apply(store.List())
}

// SeasonalPayoutHoldSummaryFactor is one step of the seasonal payout hold summary calculation.
type SeasonalPayoutHoldSummaryFactor interface {
	Describe() string
	Adjust(item *SeasonalPayoutHoldSummary, value float64) float64
}

type FlaggedSeasonalPayoutHoldSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SeasonalPayoutHoldSummaryFactor = (*FlaggedSeasonalPayoutHoldSummaryAdjuster)(nil)

func (f *FlaggedSeasonalPayoutHoldSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSeasonalPayoutHoldSummaryAdjuster) Adjust(item *SeasonalPayoutHoldSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SeasonalPayoutHoldSummaryMarginOffsetAdjuster struct {
	Weight float64
}

var _ SeasonalPayoutHoldSummaryFactor = (*SeasonalPayoutHoldSummaryMarginOffsetAdjuster)(nil)

func (s *SeasonalPayoutHoldSummaryMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", s.Weight)
}

func (s *SeasonalPayoutHoldSummaryMarginOffsetAdjuster) Adjust(item *SeasonalPayoutHoldSummary, value float64) float64 {
	return value + item.Margin*s.Weight
}

type TieredSeasonalPayoutHoldSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SeasonalPayoutHoldSummaryFactor = (*TieredSeasonalPayoutHoldSummaryAdjuster)(nil)

func (tsphsa *TieredSeasonalPayoutHoldSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsphsa.Bounds))
}

func (tsphsa *TieredSeasonalPayoutHoldSummaryAdjuster) Adjust(item *SeasonalPayoutHoldSummary, value float64) float64 {
	for index := range len(tsphsa.Bounds) {
		if value <= tsphsa.Bounds[index] && index < len(tsphsa.Rates) {
			return value * tsphsa.Rates[index]
		}
	}
	return value
}

type MinimumSeasonalPayoutHoldSummaryAdjuster struct {
	Minimum float64
}

var _ SeasonalPayoutHoldSummaryFactor = (*MinimumSeasonalPayoutHoldSummaryAdjuster)(nil)

func (m *MinimumSeasonalPayoutHoldSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSeasonalPayoutHoldSummaryAdjuster) Adjust(item *SeasonalPayoutHoldSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentSeasonalPayoutHoldSummaryAdjuster struct {
	Percent float64
}

var _ SeasonalPayoutHoldSummaryFactor = (*PercentSeasonalPayoutHoldSummaryAdjuster)(nil)

func (p *PercentSeasonalPayoutHoldSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSeasonalPayoutHoldSummaryAdjuster) Adjust(item *SeasonalPayoutHoldSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// SeasonalPayoutHoldSummaryEngine runs the seasonal payout hold summary steps in order and keeps a trace of
// each.
type SeasonalPayoutHoldSummaryEngine struct {
	Steps   []SeasonalPayoutHoldSummaryFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalPayoutHoldSummaryEngine) Evaluate(item *SeasonalPayoutHoldSummary) float64 {
	current := item.AdjustedTotal()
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

func (s *SeasonalPayoutHoldSummaryEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalPayoutHoldSummaryEngine) EvaluateAll(items []*SeasonalPayoutHoldSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSeasonalPayoutHoldSummaryEngine(flagsValue *flags.Registry) *SeasonalPayoutHoldSummaryEngine {
	return &SeasonalPayoutHoldSummaryEngine{
		Steps: []SeasonalPayoutHoldSummaryFactor{
			&FlaggedSeasonalPayoutHoldSummaryAdjuster{
				Flags:   flagsValue,
				Flag:    "seasonal-payout-hold-summary-adaptive",
				Percent: 7.8,
			},
			&SeasonalPayoutHoldSummaryMarginOffsetAdjuster{Weight: 0.42},
			&TieredSeasonalPayoutHoldSummaryAdjuster{
				Bounds: []float64{1243.0, 2119.0, 2519.0},
				Rates:  []float64{1.06, 1.06, 0.86},
			},
			&MinimumSeasonalPayoutHoldSummaryAdjuster{Minimum: 25.5},
			&PercentSeasonalPayoutHoldSummaryAdjuster{Percent: -14.0},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 51815.3,
	}
}

// SeasonalPayoutHoldSummaryView how screens and exports show a seasonal payout hold summary.
type SeasonalPayoutHoldSummaryView struct {
	CodeText        string
	NameText        string
	Weight          string
	ExternalRefText string
	MarginText      string
	StatusLabel     string
}

func ToSeasonalPayoutHoldSummaryView(item *SeasonalPayoutHoldSummary) *SeasonalPayoutHoldSummaryView {
	return &SeasonalPayoutHoldSummaryView{
		CodeText:        item.Code,
		NameText:        item.Name,
		Weight:          strconv.FormatFloat(item.Weight, 'f', 2, 64),
		ExternalRefText: item.ExternalRef,
		MarginText:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalPayoutHoldSummaryViews(items []*SeasonalPayoutHoldSummary) []*SeasonalPayoutHoldSummaryView {
	views := []*SeasonalPayoutHoldSummaryView{}
	for _, item := range items {
		views = append(views, ToSeasonalPayoutHoldSummaryView(item))
	}
	return views
}

func SumSeasonalPayoutHoldSummaryView(view *SeasonalPayoutHoldSummaryView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedWeight + parsedMargin, nil
}

func SeasonalPayoutHoldSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeSeasonalPayoutHoldSummaryCode puts a seasonal payout hold summary code in its canonical SPHS-
// form.
func NormalizeSeasonalPayoutHoldSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SPHS-") {
		return clean
	}
	return fmt.Sprintf("SPHS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeSeasonalPayoutHoldSummary runs the default retry policy against a probe that succeeds late.
func ProbeSeasonalPayoutHoldSummary() int {
	policy := retry.DefaultPolicy("seasonal-payout-hold-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifySeasonalPayoutHoldSummary names the band a seasonal payout hold summary score falls in.
func ClassifySeasonalPayoutHoldSummary(score float64) string {
	if score < 37.5 {
		return "ok"
	}
	if score < 43.6 {
		return "watch"
	}
	if score < 79.1 {
		return "critical"
	}
	return "low"
}
