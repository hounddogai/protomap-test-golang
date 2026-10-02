// Package journalreview holds the pending journal review records of ledgerops's journal work, and the rules,
// stores, and calculations around them.
package journalreview

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingJournalReviewStatus where a pending journal review is in its life cycle.
type PendingJournalReviewStatus string

const (
	PendingJournalReviewStatusOpen     PendingJournalReviewStatus = "open"
	PendingJournalReviewStatusInReview PendingJournalReviewStatus = "in_review"
	PendingJournalReviewStatusResolved PendingJournalReviewStatus = "resolved"
	PendingJournalReviewStatusReopened PendingJournalReviewStatus = "reopened"
	PendingJournalReviewStatusArchived PendingJournalReviewStatus = "archived"
)

// PendingJournalReview is one pending journal review, with what the planners need to act on it.
type PendingJournalReview struct {
	Code     string
	Title    string
	SKU      string
	Discount float64
	Summary  string
	Capacity int
	Status   PendingJournalReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingJournalReview) IsTerminal() bool {
	switch p.Status {
	case PendingJournalReviewStatusArchived:
		return true
	}
	return false
}

func (p *PendingJournalReview) CanMoveTo(next PendingJournalReviewStatus) bool {
	switch p.Status {
	case PendingJournalReviewStatusOpen:
		switch next {
		case PendingJournalReviewStatusReopened:
			return true
		}
		return false
	case PendingJournalReviewStatusInReview:
		switch next {
		case PendingJournalReviewStatusReopened, PendingJournalReviewStatusArchived:
			return true
		}
		return false
	case PendingJournalReviewStatusResolved:
		switch next {
		case PendingJournalReviewStatusReopened, PendingJournalReviewStatusArchived:
			return true
		}
		return false
	case PendingJournalReviewStatusReopened:
		switch next {
		case PendingJournalReviewStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PendingJournalReview) MoveTo(next PendingJournalReviewStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending journal review %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingJournalReview) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PendingJournalReview) WeightedVolume() float64 {
	return math.Round(p.Discount*float64(p.Capacity)*100) / 100
}

func (p *PendingJournalReview) Copy() *PendingJournalReview {
	return &PendingJournalReview{
		Code:     p.Code,
		Title:    p.Title,
		SKU:      p.SKU,
		Discount: p.Discount,
		Summary:  p.Summary,
		Capacity: p.Capacity,
		Status:   p.Status,
	}
}

func (p *PendingJournalReview) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPendingJournalReview starts a pending journal review in status open.
func NewPendingJournalReview(code string, title string) *PendingJournalReview {
	return &PendingJournalReview{
		Code:     code,
		Title:    title,
		SKU:      "",
		Discount: 0.0,
		Summary:  "",
		Capacity: 0,
		Status:   PendingJournalReviewStatusOpen,
	}
}

// PendingJournalReviewRule is a rule a pending journal review must pass. Check returns its problems, or none.
type PendingJournalReviewRule interface {
	Check(item *PendingJournalReview) []string
}

type PendingJournalReviewRequiredSKURule struct {
	Message string
}

var _ PendingJournalReviewRule = (*PendingJournalReviewRequiredSKURule)(nil)

func (p *PendingJournalReviewRequiredSKURule) Check(item *PendingJournalReview) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingJournalReviewRequiredCodeRule struct {
	Message string
}

var _ PendingJournalReviewRule = (*PendingJournalReviewRequiredCodeRule)(nil)

func (p *PendingJournalReviewRequiredCodeRule) Check(item *PendingJournalReview) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingJournalReviewRequiredSummaryRule struct {
	Message string
}

var _ PendingJournalReviewRule = (*PendingJournalReviewRequiredSummaryRule)(nil)

func (p *PendingJournalReviewRequiredSummaryRule) Check(item *PendingJournalReview) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingJournalReviewCapacityRangeRule struct {
	Min int
	Max int
}

var _ PendingJournalReviewRule = (*PendingJournalReviewCapacityRangeRule)(nil)

func (p *PendingJournalReviewCapacityRangeRule) Check(item *PendingJournalReview) []string {
	value := item.Capacity
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, p.Max))
	}
	return problems
}

type PendingJournalReviewCodePrefixRule struct {
	Prefix string
}

var _ PendingJournalReviewRule = (*PendingJournalReviewCodePrefixRule)(nil)

func (p *PendingJournalReviewCodePrefixRule) Check(item *PendingJournalReview) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PendingJournalReviewCodeLengthRule struct {
	MaxLength int
}

var _ PendingJournalReviewRule = (*PendingJournalReviewCodeLengthRule)(nil)

func (p *PendingJournalReviewCodeLengthRule) Check(item *PendingJournalReview) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PendingJournalReviewValidator runs every rule of a pending journal review.
type PendingJournalReviewValidator struct {
	Rules []PendingJournalReviewRule
}

func (p *PendingJournalReviewValidator) Validate(item *PendingJournalReview) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingJournalReviewValidator) RequireValid(item *PendingJournalReview) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingJournalReviewValidator) ValidateAll(items []*PendingJournalReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingJournalReviewValidator() *PendingJournalReviewValidator {
	return &PendingJournalReviewValidator{
		Rules: []PendingJournalReviewRule{
			&PendingJournalReviewRequiredSKURule{Message: "pending journal review needs a value"},
			&PendingJournalReviewRequiredCodeRule{Message: "pending journal review needs an entry"},
			&PendingJournalReviewRequiredSummaryRule{Message: "pending journal review needs this field"},
			&PendingJournalReviewCapacityRangeRule{Min: 120, Max: 3600},
			&PendingJournalReviewCodePrefixRule{Prefix: "OPS"},
			&PendingJournalReviewCodeLengthRule{MaxLength: 1000},
		},
	}
}

// PendingJournalReviewStore keeps pending journal reviews by code.
type PendingJournalReviewStore interface {
	Find(code string) (*PendingJournalReview, bool)
	Save(item *PendingJournalReview)
	Remove(code string) bool
	List() []*PendingJournalReview
}

// MemoryPendingJournalReviewStore keeps records in memory, in the order they were first saved.
type MemoryPendingJournalReviewStore struct {
	Items map[string]*PendingJournalReview
	Order []string
}

var _ PendingJournalReviewStore = (*MemoryPendingJournalReviewStore)(nil)

func (m *MemoryPendingJournalReviewStore) Find(code string) (*PendingJournalReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingJournalReviewStore) Save(item *PendingJournalReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingJournalReviewStore) Remove(code string) bool {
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

func (m *MemoryPendingJournalReviewStore) List() []*PendingJournalReview {
	out := []*PendingJournalReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingJournalReviewStore() PendingJournalReviewStore {
	return &MemoryPendingJournalReviewStore{Items: map[string]*PendingJournalReview{}, Order: []string{}}
}

// CachedPendingJournalReviewStore serves reads from a short-lived cache in front of another store.
type CachedPendingJournalReviewStore struct {
	Inner  PendingJournalReviewStore
	Cache  *cache.TTLCache[*PendingJournalReview]
	Hits   int
	Misses int
}

var _ PendingJournalReviewStore = (*CachedPendingJournalReviewStore)(nil)

func (c *CachedPendingJournalReviewStore) Find(code string) (*PendingJournalReview, bool) {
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

func (c *CachedPendingJournalReviewStore) Save(item *PendingJournalReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingJournalReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingJournalReviewStore) List() []*PendingJournalReview {
	return c.Inner.List()
}

func NewCachedPendingJournalReviewStore(inner PendingJournalReviewStore, ttl int, clockValue clock.Clock) PendingJournalReviewStore {
	return &CachedPendingJournalReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingJournalReview](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingJournalReviewQuery selects pending journal reviews. Empty fields match all.
type PendingJournalReviewQuery struct {
	Title       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (p *PendingJournalReviewQuery) Matches(item *PendingJournalReview) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Capacity < p.MinCapacity {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingJournalReviewQuery) Apply(items []*PendingJournalReview) []*PendingJournalReview {
	matched := collections.Filter(items, func(candidate *PendingJournalReview) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingJournalReviews(store PendingJournalReviewStore, query *PendingJournalReviewQuery) []*PendingJournalReview {
	return query.Apply(store.List())
}

// PendingJournalReviewModifier is one step of the pending journal review calculation.
type PendingJournalReviewModifier interface {
	Describe() string
	Adjust(item *PendingJournalReview, value float64) float64
}

type CapPendingJournalReviewAdjuster struct {
	Cap float64
}

var _ PendingJournalReviewModifier = (*CapPendingJournalReviewAdjuster)(nil)

func (c *CapPendingJournalReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingJournalReviewAdjuster) Adjust(item *PendingJournalReview, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedPendingJournalReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingJournalReviewModifier = (*FlaggedPendingJournalReviewAdjuster)(nil)

func (f *FlaggedPendingJournalReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingJournalReviewAdjuster) Adjust(item *PendingJournalReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingPendingJournalReviewAdjuster struct {
	Step float64
}

var _ PendingJournalReviewModifier = (*RoundingPendingJournalReviewAdjuster)(nil)

func (r *RoundingPendingJournalReviewAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPendingJournalReviewAdjuster) Adjust(item *PendingJournalReview, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentPendingJournalReviewAdjuster struct {
	Percent float64
}

var _ PendingJournalReviewModifier = (*PercentPendingJournalReviewAdjuster)(nil)

func (p *PercentPendingJournalReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPendingJournalReviewAdjuster) Adjust(item *PendingJournalReview, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumPendingJournalReviewAdjuster struct {
	Minimum float64
}

var _ PendingJournalReviewModifier = (*MinimumPendingJournalReviewAdjuster)(nil)

func (m *MinimumPendingJournalReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingJournalReviewAdjuster) Adjust(item *PendingJournalReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TitlePendingJournalReviewAdjuster struct {
	Factors map[string]float64
}

var _ PendingJournalReviewModifier = (*TitlePendingJournalReviewAdjuster)(nil)

func (tpjra *TitlePendingJournalReviewAdjuster) Describe() string {
	return "by title"
}

func (tpjra *TitlePendingJournalReviewAdjuster) Adjust(item *PendingJournalReview, value float64) float64 {
	factor, ok := tpjra.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PendingJournalReviewEngine runs the pending journal review steps in order and keeps a trace of each.
type PendingJournalReviewEngine struct {
	Steps   []PendingJournalReviewModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingJournalReviewEngine) Run(item *PendingJournalReview) float64 {
	current := item.WeightedVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingJournalReviewEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingJournalReviewEngine) EvaluateAll(items []*PendingJournalReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPendingJournalReviewEngine(flagsValue *flags.Registry) *PendingJournalReviewEngine {
	return &PendingJournalReviewEngine{
		Steps: []PendingJournalReviewModifier{
			&CapPendingJournalReviewAdjuster{Cap: 14851.0},
			&FlaggedPendingJournalReviewAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-journal-review-default",
				Percent: -4.5,
			},
			&RoundingPendingJournalReviewAdjuster{Step: 0.05},
			&PercentPendingJournalReviewAdjuster{Percent: -13.5},
			&MinimumPendingJournalReviewAdjuster{Minimum: 40.0},
			&TitlePendingJournalReviewAdjuster{Factors: map[string]float64{"north": 1.1}},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 79484.5,
	}
}

// PendingJournalReviewReport totals of pending journal reviews by title.
type PendingJournalReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingJournalReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingJournalReviewReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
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

func BuildPendingJournalReviewReport(title string, items []*PendingJournalReview, clockValue clock.Clock) *PendingJournalReviewReport {
	groups := collections.GroupBy(items, func(entry *PendingJournalReview) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PendingJournalReview) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PendingJournalReviewReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PendingJournalReviewManager moves pending journal reviews through their life cycle and keeps a journal of
// what it did.
type PendingJournalReviewManager struct {
	Store     PendingJournalReviewStore
	Validator *PendingJournalReviewValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PendingJournalReviewEngine
}

func (p *PendingJournalReviewManager) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingJournalReviewManager) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending journal review %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingJournalReviewStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (p *PendingJournalReviewManager) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending journal review %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingJournalReviewStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (p *PendingJournalReviewManager) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pending journal review %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PendingJournalReviewManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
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

func NewPendingJournalReviewManager(store PendingJournalReviewStore, clockValue clock.Clock, flagsValue *flags.Registry) *PendingJournalReviewManager {
	return &PendingJournalReviewManager{
		Store:     store,
		Validator: DefaultPendingJournalReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPendingJournalReviewEngine(flagsValue),
	}
}

func PendingJournalReviewWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.76
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergePendingJournalReviewLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
