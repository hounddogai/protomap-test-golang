package exception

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingReconciliationScoreStatus where a rolling reconciliation score is in its life cycle.
type RollingReconciliationScoreStatus string

const (
	RollingReconciliationScoreStatusDraft     RollingReconciliationScoreStatus = "draft"
	RollingReconciliationScoreStatusPending   RollingReconciliationScoreStatus = "pending"
	RollingReconciliationScoreStatusActive    RollingReconciliationScoreStatus = "active"
	RollingReconciliationScoreStatusSuspended RollingReconciliationScoreStatus = "suspended"
	RollingReconciliationScoreStatusClosed    RollingReconciliationScoreStatus = "closed"
)

// RollingReconciliationScore is a rolling reconciliation score. Its code is unique within a tenant.
type RollingReconciliationScore struct {
	Code      string
	Title     string
	Amount    float64
	ExpiresAt int
	Capacity  int
	Tags      []string
	Status    RollingReconciliationScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingReconciliationScore) IsTerminal() bool {
	switch r.Status {
	case RollingReconciliationScoreStatusClosed:
		return true
	}
	return false
}

func (r *RollingReconciliationScore) CanMoveTo(next RollingReconciliationScoreStatus) bool {
	switch r.Status {
	case RollingReconciliationScoreStatusDraft:
		return next == RollingReconciliationScoreStatusClosed
	case RollingReconciliationScoreStatusPending:
		switch next {
		case RollingReconciliationScoreStatusSuspended:
			return true
		}
		return false
	case RollingReconciliationScoreStatusActive:
		return next == RollingReconciliationScoreStatusSuspended || next == RollingReconciliationScoreStatusClosed
	case RollingReconciliationScoreStatusSuspended:
		switch next {
		case RollingReconciliationScoreStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *RollingReconciliationScore) MoveTo(next RollingReconciliationScoreStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling reconciliation score %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (r *RollingReconciliationScore) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Title)
}

func (r *RollingReconciliationScore) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RollingReconciliationScore) EffectiveExposure() float64 {
	return math.Round((r.Amount+float64(r.Capacity))*100) / 100
}

func (r *RollingReconciliationScore) Copy() *RollingReconciliationScore {
	return &RollingReconciliationScore{
		Code:      r.Code,
		Title:     r.Title,
		Amount:    r.Amount,
		ExpiresAt: r.ExpiresAt,
		Capacity:  r.Capacity,
		Tags:      r.Tags,
		Status:    r.Status,
	}
}

func (r *RollingReconciliationScore) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRollingReconciliationScore starts a rolling reconciliation score in status draft.
func NewRollingReconciliationScore(code string, title string) *RollingReconciliationScore {
	return &RollingReconciliationScore{
		Code:      code,
		Title:     title,
		Amount:    0.0,
		ExpiresAt: 0,
		Capacity:  0,
		Tags:      []string{},
		Status:    RollingReconciliationScoreStatusDraft,
	}
}

// RollingReconciliationScoreRule is a rule a rolling reconciliation score must pass. Check returns its
// problems, or none.
type RollingReconciliationScoreRule interface {
	Check(item *RollingReconciliationScore) []string
}

type RollingReconciliationScoreAllowedTitleRule struct {
	Allowed []string
}

var _ RollingReconciliationScoreRule = (*RollingReconciliationScoreAllowedTitleRule)(nil)

func (r *RollingReconciliationScoreAllowedTitleRule) Check(item *RollingReconciliationScore) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is missing", item.Title)}
	}
	return []string{}
}

type RollingReconciliationScoreCapacityRangeRule struct {
	Min int
	Max int
}

var _ RollingReconciliationScoreRule = (*RollingReconciliationScoreCapacityRangeRule)(nil)

func (r *RollingReconciliationScoreCapacityRangeRule) Check(item *RollingReconciliationScore) []string {
	value := item.Capacity
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingReconciliationScoreCodeLengthRule struct {
	MaxLength int
}

var _ RollingReconciliationScoreRule = (*RollingReconciliationScoreCodeLengthRule)(nil)

func (r *RollingReconciliationScoreCodeLengthRule) Check(item *RollingReconciliationScore) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingReconciliationScoreRequiredTitleRule struct {
	Message string
}

var _ RollingReconciliationScoreRule = (*RollingReconciliationScoreRequiredTitleRule)(nil)

func (r *RollingReconciliationScoreRequiredTitleRule) Check(item *RollingReconciliationScore) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingReconciliationScoreExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ RollingReconciliationScoreRule = (*RollingReconciliationScoreExpiresAtRangeRule)(nil)

func (r *RollingReconciliationScoreExpiresAtRangeRule) Check(item *RollingReconciliationScore) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, r.Max))
	}
	return problems
}

// RollingReconciliationScoreValidator runs every rule of a rolling reconciliation score.
type RollingReconciliationScoreValidator struct {
	Rules []RollingReconciliationScoreRule
}

func (r *RollingReconciliationScoreValidator) Validate(item *RollingReconciliationScore) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingReconciliationScoreValidator) RequireValid(item *RollingReconciliationScore) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingReconciliationScoreValidator) ValidateAll(items []*RollingReconciliationScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingReconciliationScoreValidator() *RollingReconciliationScoreValidator {
	return &RollingReconciliationScoreValidator{
		Rules: []RollingReconciliationScoreRule{
			&RollingReconciliationScoreAllowedTitleRule{Allowed: []string{"weighted", "lenient", "strict"}},
			&RollingReconciliationScoreCapacityRangeRule{Min: 255, Max: 3600},
			&RollingReconciliationScoreCodeLengthRule{MaxLength: 64},
			&RollingReconciliationScoreRequiredTitleRule{Message: "rolling reconciliation score needs an entry"},
			&RollingReconciliationScoreExpiresAtRangeRule{Min: 80, Max: 3600},
		},
	}
}

// RollingReconciliationScoreStore keeps rolling reconciliation scores by code.
type RollingReconciliationScoreStore interface {
	Find(code string) (*RollingReconciliationScore, bool)
	Save(item *RollingReconciliationScore)
	Remove(code string) bool
	List() []*RollingReconciliationScore
}

// MemoryRollingReconciliationScoreStore keeps records in memory, in the order they were first saved.
type MemoryRollingReconciliationScoreStore struct {
	Items map[string]*RollingReconciliationScore
	Order []string
}

var _ RollingReconciliationScoreStore = (*MemoryRollingReconciliationScoreStore)(nil)

func (m *MemoryRollingReconciliationScoreStore) Find(code string) (*RollingReconciliationScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingReconciliationScoreStore) Save(item *RollingReconciliationScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingReconciliationScoreStore) Remove(code string) bool {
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

func (m *MemoryRollingReconciliationScoreStore) List() []*RollingReconciliationScore {
	out := []*RollingReconciliationScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingReconciliationScoreStore() RollingReconciliationScoreStore {
	return &MemoryRollingReconciliationScoreStore{
		Items: map[string]*RollingReconciliationScore{},
		Order: []string{},
	}
}

// CachedRollingReconciliationScoreStore serves reads from a short-lived cache in front of another store.
type CachedRollingReconciliationScoreStore struct {
	Inner  RollingReconciliationScoreStore
	Cache  *cache.TTLCache[*RollingReconciliationScore]
	Hits   int
	Misses int
}

var _ RollingReconciliationScoreStore = (*CachedRollingReconciliationScoreStore)(nil)

func (c *CachedRollingReconciliationScoreStore) Find(code string) (*RollingReconciliationScore, bool) {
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

func (c *CachedRollingReconciliationScoreStore) Save(item *RollingReconciliationScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingReconciliationScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingReconciliationScoreStore) List() []*RollingReconciliationScore {
	return c.Inner.List()
}

func NewCachedRollingReconciliationScoreStore(inner RollingReconciliationScoreStore, ttl int, clockValue clock.Clock) RollingReconciliationScoreStore {
	return &CachedRollingReconciliationScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingReconciliationScore](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingReconciliationScoreQuery selects rolling reconciliation scores. Empty fields match all.
type RollingReconciliationScoreQuery struct {
	Title       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (r *RollingReconciliationScoreQuery) Matches(item *RollingReconciliationScore) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Capacity < r.MinCapacity {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingReconciliationScoreQuery) Apply(items []*RollingReconciliationScore) []*RollingReconciliationScore {
	matched := collections.Filter(items, func(candidate *RollingReconciliationScore) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingReconciliationScores(store RollingReconciliationScoreStore, query *RollingReconciliationScoreQuery) []*RollingReconciliationScore {
	return query.Apply(store.List())
}

// RollingReconciliationScoreFactor is one step of the rolling reconciliation score calculation.
type RollingReconciliationScoreFactor interface {
	Describe() string
	Adjust(item *RollingReconciliationScore, value float64) float64
}

type TitleRollingReconciliationScoreAdjuster struct {
	Factors map[string]float64
}

var _ RollingReconciliationScoreFactor = (*TitleRollingReconciliationScoreAdjuster)(nil)

func (trrsa *TitleRollingReconciliationScoreAdjuster) Describe() string {
	return "by title"
}

func (trrsa *TitleRollingReconciliationScoreAdjuster) Adjust(item *RollingReconciliationScore, value float64) float64 {
	factor, ok := trrsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingRollingReconciliationScoreAdjuster struct {
	Step float64
}

var _ RollingReconciliationScoreFactor = (*RoundingRollingReconciliationScoreAdjuster)(nil)

func (r *RoundingRollingReconciliationScoreAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRollingReconciliationScoreAdjuster) Adjust(item *RollingReconciliationScore, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type RollingReconciliationScoreCapacityOffsetAdjuster struct {
	Weight float64
}

var _ RollingReconciliationScoreFactor = (*RollingReconciliationScoreCapacityOffsetAdjuster)(nil)

func (r *RollingReconciliationScoreCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", r.Weight)
}

func (r *RollingReconciliationScoreCapacityOffsetAdjuster) Adjust(item *RollingReconciliationScore, value float64) float64 {
	return value + float64(item.Capacity)*r.Weight
}

type MinimumRollingReconciliationScoreAdjuster struct {
	Minimum float64
}

var _ RollingReconciliationScoreFactor = (*MinimumRollingReconciliationScoreAdjuster)(nil)

func (m *MinimumRollingReconciliationScoreAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRollingReconciliationScoreAdjuster) Adjust(item *RollingReconciliationScore, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentRollingReconciliationScoreAdjuster struct {
	Percent float64
}

var _ RollingReconciliationScoreFactor = (*PercentRollingReconciliationScoreAdjuster)(nil)

func (p *PercentRollingReconciliationScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRollingReconciliationScoreAdjuster) Adjust(item *RollingReconciliationScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredRollingReconciliationScoreAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingReconciliationScoreFactor = (*TieredRollingReconciliationScoreAdjuster)(nil)

func (trrsa *TieredRollingReconciliationScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trrsa.Bounds))
}

func (trrsa *TieredRollingReconciliationScoreAdjuster) Adjust(item *RollingReconciliationScore, value float64) float64 {
	for index := range len(trrsa.Bounds) {
		if value <= trrsa.Bounds[index] && index < len(trrsa.Rates) {
			return value * trrsa.Rates[index]
		}
	}
	return value
}

// RollingReconciliationScoreEngine runs the rolling reconciliation score steps in order and keeps a trace of
// each.
type RollingReconciliationScoreEngine struct {
	Steps   []RollingReconciliationScoreFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingReconciliationScoreEngine) Price(item *RollingReconciliationScore) float64 {
	current := item.EffectiveExposure()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RollingReconciliationScoreEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingReconciliationScoreEngine) EvaluateAll(items []*RollingReconciliationScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRollingReconciliationScoreEngine() *RollingReconciliationScoreEngine {
	return &RollingReconciliationScoreEngine{
		Steps: []RollingReconciliationScoreFactor{
			&TitleRollingReconciliationScoreAdjuster{Factors: map[string]float64{"west": 1.39, "online": 1.17}},
			&RoundingRollingReconciliationScoreAdjuster{Step: 0.1},
			&RollingReconciliationScoreCapacityOffsetAdjuster{Weight: 1.7},
			&MinimumRollingReconciliationScoreAdjuster{Minimum: 18.6},
			&PercentRollingReconciliationScoreAdjuster{Percent: 9.7},
			&TieredRollingReconciliationScoreAdjuster{
				Bounds: []float64{2078.0, 5668.0, 6191.0},
				Rates:  []float64{1.04, 1.09, 1.15},
			},
		},
		Trace:   []string{},
		Floor:   1.4,
		Ceiling: 72607.0,
	}
}

// RollingReconciliationScoreView how screens and exports show a rolling reconciliation score.
type RollingReconciliationScoreView struct {
	Code          string
	Title         string
	Amount        string
	ExpiresAtText string
	Capacity      string
	StatusLabel   string
}

func ToRollingReconciliationScoreView(item *RollingReconciliationScore) *RollingReconciliationScoreView {
	return &RollingReconciliationScoreView{
		Code:          item.Code,
		Title:         item.Title,
		Amount:        strconv.FormatFloat(item.Amount, 'f', 2, 64),
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		Capacity:      strconv.Itoa(item.Capacity),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRollingReconciliationScoreViews(items []*RollingReconciliationScore) []*RollingReconciliationScoreView {
	views := []*RollingReconciliationScoreView{}
	for _, item := range items {
		views = append(views, ToRollingReconciliationScoreView(item))
	}
	return views
}

func SumRollingReconciliationScoreView(view *RollingReconciliationScoreView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return parsedAmount + float64(parsedExpiresAt) + float64(parsedCapacity), nil
}

// RollingReconciliationScoreReport totals of rolling reconciliation scores by title.
type RollingReconciliationScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingReconciliationScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingReconciliationScoreReport) Render() string {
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

func BuildRollingReconciliationScoreReport(title string, items []*RollingReconciliationScore, clockValue clock.Clock) *RollingReconciliationScoreReport {
	groups := collections.GroupBy(items, func(entry *RollingReconciliationScore) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RollingReconciliationScore) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &RollingReconciliationScoreReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RollingReconciliationScoreService moves rolling reconciliation scores through their life cycle and keeps a
// journal of what it did.
type RollingReconciliationScoreService struct {
	Store     RollingReconciliationScoreStore
	Validator *RollingReconciliationScoreValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RollingReconciliationScoreEngine
}

func (r *RollingReconciliationScoreService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingReconciliationScoreService) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling reconciliation score %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingReconciliationScoreStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (r *RollingReconciliationScoreService) Finish(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling reconciliation score %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingReconciliationScoreStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (r *RollingReconciliationScoreService) Quote(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rolling reconciliation score %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RollingReconciliationScoreService) Scan(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewRollingReconciliationScoreService(store RollingReconciliationScoreStore, clockValue clock.Clock) *RollingReconciliationScoreService {
	return &RollingReconciliationScoreService{
		Store:     store,
		Validator: DefaultRollingReconciliationScoreValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRollingReconciliationScoreEngine(),
	}
}

// ClassifyRollingReconciliationScore names the band a rolling reconciliation score score falls in.
func ClassifyRollingReconciliationScore(score float64) string {
	if score < 34.7 {
		return "minimal"
	}
	if score < 51.2 {
		return "ok"
	}
	return "elevated"
}

// NormalizeRollingReconciliationScoreCode puts a rolling reconciliation score code in its canonical RRS-
// form.
func NormalizeRollingReconciliationScoreCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RRS-") {
		return clean
	}
	return fmt.Sprintf("RRS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// RollingReconciliationScoreBudgetFit counts how many amounts fit in a budget of 52663.0, in order.
func RollingReconciliationScoreBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 52663.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
