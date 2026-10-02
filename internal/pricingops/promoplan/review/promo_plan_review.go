// Package review holds the promo plan review records of pricingops's promo plan work, and the rules, stores,
// and calculations around them.
package review

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PromoPlanReviewStatus where a promo plan review is in its life cycle.
type PromoPlanReviewStatus string

const (
	PromoPlanReviewStatusPlanned    PromoPlanReviewStatus = "planned"
	PromoPlanReviewStatusScheduled  PromoPlanReviewStatus = "scheduled"
	PromoPlanReviewStatusInProgress PromoPlanReviewStatus = "in_progress"
	PromoPlanReviewStatusCompleted  PromoPlanReviewStatus = "completed"
	PromoPlanReviewStatusCancelled  PromoPlanReviewStatus = "cancelled"
)

// PromoPlanReview is one promo plan review, with what the planners need to act on it.
type PromoPlanReview struct {
	Code     string
	Label    string
	StartsAt int
	Ceiling  float64
	Locale   string
	Title    string
	Status   PromoPlanReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanReview) IsTerminal() bool {
	switch p.Status {
	case PromoPlanReviewStatusCancelled:
		return true
	}
	return false
}

func (p *PromoPlanReview) CanMoveTo(next PromoPlanReviewStatus) bool {
	switch p.Status {
	case PromoPlanReviewStatusPlanned:
		switch next {
		case PromoPlanReviewStatusScheduled, PromoPlanReviewStatusCompleted:
			return true
		}
		return false
	case PromoPlanReviewStatusScheduled:
		return next == PromoPlanReviewStatusCancelled
	case PromoPlanReviewStatusInProgress:
		switch next {
		case PromoPlanReviewStatusCompleted, PromoPlanReviewStatusCancelled:
			return true
		}
		return false
	case PromoPlanReviewStatusCompleted:
		return next == PromoPlanReviewStatusCancelled
	}
	return false
}

func (p *PromoPlanReview) MoveTo(next PromoPlanReviewStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan review %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PromoPlanReview) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Label)
}

func (p *PromoPlanReview) ProjectedTotal() float64 {
	return math.Round((p.Ceiling-float64(p.StartsAt))*100) / 100
}

func (p *PromoPlanReview) Copy() *PromoPlanReview {
	return &PromoPlanReview{
		Code:     p.Code,
		Label:    p.Label,
		StartsAt: p.StartsAt,
		Ceiling:  p.Ceiling,
		Locale:   p.Locale,
		Title:    p.Title,
		Status:   p.Status,
	}
}

func (p *PromoPlanReview) GroupKey() string {
	return text.Normalize(p.Locale)
}

// NewPromoPlanReview starts a promo plan review in status planned.
func NewPromoPlanReview(code string, label string) *PromoPlanReview {
	return &PromoPlanReview{
		Code:     code,
		Label:    label,
		StartsAt: 0,
		Ceiling:  0.0,
		Locale:   "",
		Title:    "",
		Status:   PromoPlanReviewStatusPlanned,
	}
}

// PromoPlanReviewRule is a rule a promo plan review must pass. Check returns its problems, or none.
type PromoPlanReviewRule interface {
	Check(item *PromoPlanReview) []string
}

type PromoPlanReviewAllowedCodeRule struct {
	Allowed []string
}

var _ PromoPlanReviewRule = (*PromoPlanReviewAllowedCodeRule)(nil)

func (p *PromoPlanReviewAllowedCodeRule) Check(item *PromoPlanReview) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is above maximum", item.Code)}
	}
	return []string{}
}

type PromoPlanReviewCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ PromoPlanReviewRule = (*PromoPlanReviewCeilingRangeRule)(nil)

func (p *PromoPlanReviewCeilingRangeRule) Check(item *PromoPlanReview) []string {
	value := item.Ceiling
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PromoPlanReviewCodeLengthRule struct {
	MaxLength int
}

var _ PromoPlanReviewRule = (*PromoPlanReviewCodeLengthRule)(nil)

func (p *PromoPlanReviewCodeLengthRule) Check(item *PromoPlanReview) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PromoPlanReviewValidator runs every rule of a promo plan review.
type PromoPlanReviewValidator struct {
	Rules []PromoPlanReviewRule
}

func (p *PromoPlanReviewValidator) Validate(item *PromoPlanReview) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PromoPlanReviewValidator) RequireValid(item *PromoPlanReview) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanReviewValidator) ValidateAll(items []*PromoPlanReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanReviewValidator() *PromoPlanReviewValidator {
	return &PromoPlanReviewValidator{
		Rules: []PromoPlanReviewRule{
			&PromoPlanReviewAllowedCodeRule{Allowed: []string{"manual", "capped", "capped"}},
			&PromoPlanReviewCeilingRangeRule{Min: 9.7, Max: 2266.5},
			&PromoPlanReviewCodeLengthRule{MaxLength: 80},
		},
	}
}

// PromoPlanReviewStore keeps promo plan reviews by code.
type PromoPlanReviewStore interface {
	Find(code string) (*PromoPlanReview, bool)
	Save(item *PromoPlanReview)
	Remove(code string) bool
	List() []*PromoPlanReview
}

// MemoryPromoPlanReviewStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanReviewStore struct {
	Items map[string]*PromoPlanReview
	Order []string
}

var _ PromoPlanReviewStore = (*MemoryPromoPlanReviewStore)(nil)

func (m *MemoryPromoPlanReviewStore) Find(code string) (*PromoPlanReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanReviewStore) Save(item *PromoPlanReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanReviewStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanReviewStore) List() []*PromoPlanReview {
	out := []*PromoPlanReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanReviewStore() PromoPlanReviewStore {
	return &MemoryPromoPlanReviewStore{Items: map[string]*PromoPlanReview{}, Order: []string{}}
}

// CachedPromoPlanReviewStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanReviewStore struct {
	Inner  PromoPlanReviewStore
	Cache  *cache.TTLCache[*PromoPlanReview]
	Hits   int
	Misses int
}

var _ PromoPlanReviewStore = (*CachedPromoPlanReviewStore)(nil)

func (c *CachedPromoPlanReviewStore) Find(code string) (*PromoPlanReview, bool) {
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

func (c *CachedPromoPlanReviewStore) Save(item *PromoPlanReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanReviewStore) List() []*PromoPlanReview {
	return c.Inner.List()
}

func NewCachedPromoPlanReviewStore(inner PromoPlanReviewStore, ttl int, clockValue clock.Clock) PromoPlanReviewStore {
	return &CachedPromoPlanReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanReview](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanReviewQuery selects promo plan reviews. Empty fields match all.
type PromoPlanReviewQuery struct {
	Locale     string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (p *PromoPlanReviewQuery) Matches(item *PromoPlanReview) bool {
	if p.Locale != "" && text.Normalize(item.Locale) != text.Normalize(p.Locale) {
		return false
	}
	if item.Ceiling < p.MinCeiling {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanReviewQuery) Apply(items []*PromoPlanReview) []*PromoPlanReview {
	matched := collections.Filter(items, func(candidate *PromoPlanReview) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanReviews(store PromoPlanReviewStore, query *PromoPlanReviewQuery) []*PromoPlanReview {
	return query.Apply(store.List())
}

// PromoPlanReviewFactor is one step of the promo plan review calculation.
type PromoPlanReviewFactor interface {
	Describe() string
	Adjust(item *PromoPlanReview, value float64) float64
}

type LocalePromoPlanReviewAdjuster struct {
	Factors map[string]float64
}

var _ PromoPlanReviewFactor = (*LocalePromoPlanReviewAdjuster)(nil)

func (l *LocalePromoPlanReviewAdjuster) Describe() string {
	return "by locale"
}

func (l *LocalePromoPlanReviewAdjuster) Adjust(item *PromoPlanReview, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumPromoPlanReviewAdjuster struct {
	Minimum float64
}

var _ PromoPlanReviewFactor = (*MinimumPromoPlanReviewAdjuster)(nil)

func (m *MinimumPromoPlanReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPromoPlanReviewAdjuster) Adjust(item *PromoPlanReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingPromoPlanReviewAdjuster struct {
	Step float64
}

var _ PromoPlanReviewFactor = (*RoundingPromoPlanReviewAdjuster)(nil)

func (r *RoundingPromoPlanReviewAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPromoPlanReviewAdjuster) Adjust(item *PromoPlanReview, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PromoPlanReviewStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ PromoPlanReviewFactor = (*PromoPlanReviewStartsAtOffsetAdjuster)(nil)

func (p *PromoPlanReviewStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", p.Weight)
}

func (p *PromoPlanReviewStartsAtOffsetAdjuster) Adjust(item *PromoPlanReview, value float64) float64 {
	return value + float64(item.StartsAt)*p.Weight
}

// PromoPlanReviewEngine runs the promo plan review steps in order and keeps a trace of each.
type PromoPlanReviewEngine struct {
	Steps   []PromoPlanReviewFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PromoPlanReviewEngine) Price(item *PromoPlanReview) float64 {
	current := item.ProjectedTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PromoPlanReviewEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PromoPlanReviewEngine) EvaluateAll(items []*PromoPlanReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPromoPlanReviewEngine() *PromoPlanReviewEngine {
	return &PromoPlanReviewEngine{
		Steps: []PromoPlanReviewFactor{
			&LocalePromoPlanReviewAdjuster{
				Factors: map[string]float64{"west": 0.73, "retail": 0.87, "south": 1.29},
			},
			&MinimumPromoPlanReviewAdjuster{Minimum: 8.0},
			&RoundingPromoPlanReviewAdjuster{Step: 0.1},
			&PromoPlanReviewStartsAtOffsetAdjuster{Weight: 1.7},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 39661.2,
	}
}

// PromoPlanReviewReport totals of promo plan reviews by locale.
type PromoPlanReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PromoPlanReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PromoPlanReviewReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPromoPlanReviewReport(title string, items []*PromoPlanReview, clockValue clock.Clock) *PromoPlanReviewReport {
	groups := collections.GroupBy(items, func(entry *PromoPlanReview) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PromoPlanReview) float64 { return entry.ProjectedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &PromoPlanReviewReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PromoPlanReviewDesk moves promo plan reviews through their life cycle and keeps a journal of what it did.
type PromoPlanReviewDesk struct {
	Store     PromoPlanReviewStore
	Validator *PromoPlanReviewValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PromoPlanReviewEngine
}

func (p *PromoPlanReviewDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PromoPlanReviewDesk) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan review %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PromoPlanReviewStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PromoPlanReviewDesk) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan review %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PromoPlanReviewStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PromoPlanReviewDesk) Quote(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("promo plan review %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PromoPlanReviewDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPromoPlanReviewDesk(store PromoPlanReviewStore, clockValue clock.Clock) *PromoPlanReviewDesk {
	return &PromoPlanReviewDesk{
		Store:     store,
		Validator: DefaultPromoPlanReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPromoPlanReviewEngine(),
	}
}

// ProbePromoPlanReview runs the default retry policy against a probe that succeeds late.
func ProbePromoPlanReview() int {
	policy := retry.DefaultPolicy("promo-plan-review")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergePromoPlanReviewLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PromoPlanReviewBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizePromoPlanReviewCode puts a promo plan review code in its canonical PPR- form.
func NormalizePromoPlanReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PPR-") {
		return clean
	}
	return fmt.Sprintf("PPR-%v", strings.ReplaceAll(clean, " ", "-"))
}
