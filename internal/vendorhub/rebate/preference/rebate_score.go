package preference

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RebateScoreStatus where a rebate score is in its life cycle.
type RebateScoreStatus string

const (
	RebateScoreStatusOpen     RebateScoreStatus = "open"
	RebateScoreStatusInReview RebateScoreStatus = "in_review"
	RebateScoreStatusResolved RebateScoreStatus = "resolved"
	RebateScoreStatusReopened RebateScoreStatus = "reopened"
	RebateScoreStatusArchived RebateScoreStatus = "archived"
)

// RebateScore is one rebate score, with what the planners need to act on it.
type RebateScore struct {
	Code      string
	Title     string
	Pinned    bool
	Amount    float64
	UpdatedAt int
	BatchSize int
	Cost      float64
	Status    RebateScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateScore) IsTerminal() bool {
	switch r.Status {
	case RebateScoreStatusArchived:
		return true
	}
	return false
}

func (r *RebateScore) CanMoveTo(next RebateScoreStatus) bool {
	switch r.Status {
	case RebateScoreStatusOpen:
		return next == RebateScoreStatusReopened || next == RebateScoreStatusArchived
	case RebateScoreStatusInReview:
		return next == RebateScoreStatusReopened
	case RebateScoreStatusResolved:
		return next == RebateScoreStatusReopened || next == RebateScoreStatusArchived
	case RebateScoreStatusReopened:
		switch next {
		case RebateScoreStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (r *RebateScore) MoveTo(next RebateScoreStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate score %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *RebateScore) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Title)
}

func (r *RebateScore) WeightedVolume() float64 {
	return math.Round(r.Cost*float64(r.UpdatedAt)*100) / 100
}

func (r *RebateScore) Copy() *RebateScore {
	return &RebateScore{
		Code:      r.Code,
		Title:     r.Title,
		Pinned:    r.Pinned,
		Amount:    r.Amount,
		UpdatedAt: r.UpdatedAt,
		BatchSize: r.BatchSize,
		Cost:      r.Cost,
		Status:    r.Status,
	}
}

func (r *RebateScore) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRebateScore starts a rebate score in status open.
func NewRebateScore(code string, title string) *RebateScore {
	return &RebateScore{
		Code:      code,
		Title:     title,
		Pinned:    false,
		Amount:    0.0,
		UpdatedAt: 0,
		BatchSize: 0,
		Cost:      0.0,
		Status:    RebateScoreStatusOpen,
	}
}

// RebateScoreRule is a rule a rebate score must pass. Check returns its problems, or none.
type RebateScoreRule interface {
	Check(item *RebateScore) []string
}

type RebateScoreCodePrefixRule struct {
	Prefix string
}

var _ RebateScoreRule = (*RebateScoreCodePrefixRule)(nil)

func (r *RebateScoreCodePrefixRule) Check(item *RebateScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RebateScoreTitleLengthRule struct {
	MaxLength int
}

var _ RebateScoreRule = (*RebateScoreTitleLengthRule)(nil)

func (r *RebateScoreTitleLengthRule) Check(item *RebateScore) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RebateScorePinnedGuardRule struct {
	Limit float64
}

var _ RebateScoreRule = (*RebateScorePinnedGuardRule)(nil)

func (r *RebateScorePinnedGuardRule) Check(item *RebateScore) []string {
	if item.Pinned && item.Amount > r.Limit {
		return []string{fmt.Sprintf("amount %v exceeds %v while pinned", item.Amount, r.Limit)}
	}
	return []string{}
}

type RebateScoreUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ RebateScoreRule = (*RebateScoreUpdatedAtRangeRule)(nil)

func (r *RebateScoreUpdatedAtRangeRule) Check(item *RebateScore) []string {
	value := item.UpdatedAt
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RebateScoreValidator runs every rule of a rebate score.
type RebateScoreValidator struct {
	Rules []RebateScoreRule
}

func (r *RebateScoreValidator) Validate(item *RebateScore) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RebateScoreValidator) RequireValid(item *RebateScore) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateScoreValidator) ValidateAll(items []*RebateScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateScoreValidator() *RebateScoreValidator {
	return &RebateScoreValidator{
		Rules: []RebateScoreRule{
			&RebateScoreCodePrefixRule{Prefix: "Q"},
			&RebateScoreTitleLengthRule{MaxLength: 32},
			&RebateScorePinnedGuardRule{Limit: 2.7},
			&RebateScoreUpdatedAtRangeRule{Min: 255, Max: 1000},
		},
	}
}

// RebateScoreStore keeps rebate scores by code.
type RebateScoreStore interface {
	Find(code string) (*RebateScore, bool)
	Save(item *RebateScore)
	Remove(code string) bool
	List() []*RebateScore
}

// MemoryRebateScoreStore keeps records in memory, in the order they were first saved.
type MemoryRebateScoreStore struct {
	Items map[string]*RebateScore
	Order []string
}

var _ RebateScoreStore = (*MemoryRebateScoreStore)(nil)

func (m *MemoryRebateScoreStore) Find(code string) (*RebateScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateScoreStore) Save(item *RebateScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateScoreStore) Remove(code string) bool {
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

func (m *MemoryRebateScoreStore) List() []*RebateScore {
	out := []*RebateScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateScoreStore() RebateScoreStore {
	return &MemoryRebateScoreStore{Items: map[string]*RebateScore{}, Order: []string{}}
}

// CachedRebateScoreStore serves reads from a short-lived cache in front of another store.
type CachedRebateScoreStore struct {
	Inner  RebateScoreStore
	Cache  *cache.TTLCache[*RebateScore]
	Hits   int
	Misses int
}

var _ RebateScoreStore = (*CachedRebateScoreStore)(nil)

func (c *CachedRebateScoreStore) Find(code string) (*RebateScore, bool) {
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

func (c *CachedRebateScoreStore) Save(item *RebateScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateScoreStore) List() []*RebateScore {
	return c.Inner.List()
}

func NewCachedRebateScoreStore(inner RebateScoreStore, ttl int, clockValue clock.Clock) RebateScoreStore {
	return &CachedRebateScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateScore](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateScoreQuery selects rebate scores. Empty fields match all.
type RebateScoreQuery struct {
	Title        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (r *RebateScoreQuery) Matches(item *RebateScore) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.UpdatedAt < r.MinUpdatedAt {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateScoreQuery) Apply(items []*RebateScore) []*RebateScore {
	matched := collections.Filter(items, func(candidate *RebateScore) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateScores(store RebateScoreStore, query *RebateScoreQuery) []*RebateScore {
	return query.Apply(store.List())
}

// RebateScoreFactor is one step of the rebate score calculation.
type RebateScoreFactor interface {
	Describe() string
	Adjust(item *RebateScore, value float64) float64
}

type TieredRebateScoreAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RebateScoreFactor = (*TieredRebateScoreAdjuster)(nil)

func (trsa *TieredRebateScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trsa.Bounds))
}

func (trsa *TieredRebateScoreAdjuster) Adjust(item *RebateScore, value float64) float64 {
	for index := range len(trsa.Bounds) {
		if value <= trsa.Bounds[index] && index < len(trsa.Rates) {
			return value * trsa.Rates[index]
		}
	}
	return value
}

type TitleRebateScoreAdjuster struct {
	Factors map[string]float64
}

var _ RebateScoreFactor = (*TitleRebateScoreAdjuster)(nil)

func (trsa *TitleRebateScoreAdjuster) Describe() string {
	return "by title"
}

func (trsa *TitleRebateScoreAdjuster) Adjust(item *RebateScore, value float64) float64 {
	factor, ok := trsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedRebateScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RebateScoreFactor = (*FlaggedRebateScoreAdjuster)(nil)

func (f *FlaggedRebateScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRebateScoreAdjuster) Adjust(item *RebateScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RebateScoreBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ RebateScoreFactor = (*RebateScoreBatchSizeOffsetAdjuster)(nil)

func (r *RebateScoreBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", r.Weight)
}

func (r *RebateScoreBatchSizeOffsetAdjuster) Adjust(item *RebateScore, value float64) float64 {
	return value + float64(item.BatchSize)*r.Weight
}

type PercentRebateScoreAdjuster struct {
	Percent float64
}

var _ RebateScoreFactor = (*PercentRebateScoreAdjuster)(nil)

func (p *PercentRebateScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRebateScoreAdjuster) Adjust(item *RebateScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingRebateScoreAdjuster struct {
	Step float64
}

var _ RebateScoreFactor = (*RoundingRebateScoreAdjuster)(nil)

func (r *RoundingRebateScoreAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRebateScoreAdjuster) Adjust(item *RebateScore, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// RebateScoreEngine runs the rebate score steps in order and keeps a trace of each.
type RebateScoreEngine struct {
	Steps   []RebateScoreFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateScoreEngine) Evaluate(item *RebateScore) float64 {
	current := item.WeightedVolume()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RebateScoreEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateScoreEngine) EvaluateAll(items []*RebateScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRebateScoreEngine(flagsValue *flags.Registry) *RebateScoreEngine {
	return &RebateScoreEngine{
		Steps: []RebateScoreFactor{
			&TieredRebateScoreAdjuster{Bounds: []float64{5223.0, 6556.0}, Rates: []float64{0.9, 1.14}},
			&TitleRebateScoreAdjuster{
				Factors: map[string]float64{"online": 0.89, "south": 0.75, "retail": 0.73},
			},
			&FlaggedRebateScoreAdjuster{Flags: flagsValue, Flag: "rebate-score-default", Percent: 4.0},
			&RebateScoreBatchSizeOffsetAdjuster{Weight: 0.42},
			&PercentRebateScoreAdjuster{Percent: -2.4},
			&RoundingRebateScoreAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 67989.9,
	}
}

// RebateScoreView how screens and exports show a rebate score.
type RebateScoreView struct {
	Code          string
	Title         string
	PinnedText    string
	AmountText    string
	UpdatedAtText string
	BatchSizeText string
	CostText      string
	StatusLabel   string
}

func ToRebateScoreView(item *RebateScore) *RebateScoreView {
	return &RebateScoreView{
		Code:          text.Truncate(item.Code, 80),
		Title:         text.Truncate(item.Title, 64),
		PinnedText:    fmt.Sprintf("%v", item.Pinned),
		AmountText:    strconv.FormatFloat(item.Amount, 'f', 2, 64),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		BatchSizeText: strconv.Itoa(item.BatchSize),
		CostText:      strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRebateScoreViews(items []*RebateScore) []*RebateScoreView {
	views := []*RebateScoreView{}
	for _, item := range items {
		views = append(views, ToRebateScoreView(item))
	}
	return views
}

func SumRebateScoreView(view *RebateScoreView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return parsedAmount + float64(parsedUpdatedAt) + float64(parsedBatchSize), nil
}

// RebateScoreReport totals of rebate scores by title.
type RebateScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateScoreReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRebateScoreReport(title string, items []*RebateScore, clockValue clock.Clock) *RebateScoreReport {
	groups := collections.GroupBy(items, func(entry *RebateScore) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RebateScore) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &RebateScoreReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RebateScoreWorkflow moves rebate scores through their life cycle and keeps a journal of what it did.
type RebateScoreWorkflow struct {
	Store     RebateScoreStore
	Validator *RebateScoreValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RebateScoreEngine
}

func (r *RebateScoreWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RebateScoreWorkflow) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate score %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RebateScoreStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (r *RebateScoreWorkflow) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate score %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RebateScoreStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (r *RebateScoreWorkflow) Estimate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rebate score %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RebateScoreWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRebateScoreWorkflow(store RebateScoreStore, clockValue clock.Clock, flagsValue *flags.Registry) *RebateScoreWorkflow {
	return &RebateScoreWorkflow{
		Store:     store,
		Validator: DefaultRebateScoreValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRebateScoreEngine(flagsValue),
	}
}

// ClassifyRebateScore names the band a rebate score score falls in.
func ClassifyRebateScore(score float64) string {
	if score < 21.8 {
		return "minimal"
	}
	if score < 43.7 {
		return "critical"
	}
	if score < 72.9 {
		return "watch"
	}
	if score < 91.8 {
		return "low"
	}
	return "medium"
}

func MergeRebateScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
