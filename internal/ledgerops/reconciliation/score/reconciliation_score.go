// Package score holds the reconciliation score records of ledgerops's reconciliation work, and the rules,
// stores, and calculations around them.
package score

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

// ReconciliationScoreStatus where a reconciliation score is in its life cycle.
type ReconciliationScoreStatus string

const (
	ReconciliationScoreStatusPlanned    ReconciliationScoreStatus = "planned"
	ReconciliationScoreStatusScheduled  ReconciliationScoreStatus = "scheduled"
	ReconciliationScoreStatusInProgress ReconciliationScoreStatus = "in_progress"
	ReconciliationScoreStatusCompleted  ReconciliationScoreStatus = "completed"
	ReconciliationScoreStatusCancelled  ReconciliationScoreStatus = "cancelled"
)

// ReconciliationScore is the record of a reconciliation score and its current status.
type ReconciliationScore struct {
	Code       string
	Title      string
	Tags       []string
	StoreID    string
	Attempts   int
	Maximum    float64
	Archived   bool
	CreatedAt  int
	Cost       float64
	Attributes map[string]string
	Status     ReconciliationScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationScore) IsTerminal() bool {
	switch r.Status {
	case ReconciliationScoreStatusCancelled:
		return true
	}
	return false
}

func (r *ReconciliationScore) CanMoveTo(next ReconciliationScoreStatus) bool {
	switch r.Status {
	case ReconciliationScoreStatusPlanned:
		switch next {
		case ReconciliationScoreStatusScheduled:
			return true
		}
		return false
	case ReconciliationScoreStatusScheduled:
		switch next {
		case ReconciliationScoreStatusCancelled:
			return true
		}
		return false
	case ReconciliationScoreStatusInProgress:
		return next == ReconciliationScoreStatusCompleted || next == ReconciliationScoreStatusCancelled
	case ReconciliationScoreStatusCompleted:
		return next == ReconciliationScoreStatusCancelled
	}
	return false
}

func (r *ReconciliationScore) MoveTo(next ReconciliationScoreStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation score %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.CreatedAt = int(time.Now().Unix())
	return nil
}

func (r *ReconciliationScore) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *ReconciliationScore) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *ReconciliationScore) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *ReconciliationScore) WeightedValue() float64 {
	return math.Round((r.Cost-float64(r.CreatedAt))*100) / 100
}

func (r *ReconciliationScore) Copy() *ReconciliationScore {
	return &ReconciliationScore{
		Code:       r.Code,
		Title:      r.Title,
		Tags:       r.Tags,
		StoreID:    r.StoreID,
		Attempts:   r.Attempts,
		Maximum:    r.Maximum,
		Archived:   r.Archived,
		CreatedAt:  r.CreatedAt,
		Cost:       r.Cost,
		Attributes: r.Attributes,
		Status:     r.Status,
	}
}

func (r *ReconciliationScore) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewReconciliationScore starts a reconciliation score in status planned.
func NewReconciliationScore(code string, title string) *ReconciliationScore {
	return &ReconciliationScore{
		Code:       code,
		Title:      title,
		Tags:       []string{},
		StoreID:    "",
		Attempts:   0,
		Maximum:    0.0,
		Archived:   false,
		CreatedAt:  0,
		Cost:       0.0,
		Attributes: map[string]string{},
		Status:     ReconciliationScoreStatusPlanned,
	}
}

// ReconciliationScoreRule is a rule a reconciliation score must pass. Check returns its problems, or none.
type ReconciliationScoreRule interface {
	Check(item *ReconciliationScore) []string
}

type ReconciliationScoreMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ ReconciliationScoreRule = (*ReconciliationScoreMaximumRangeRule)(nil)

func (r *ReconciliationScoreMaximumRangeRule) Check(item *ReconciliationScore) []string {
	value := item.Maximum
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, r.Max))
	}
	return problems
}

type ReconciliationScoreArchivedGuardRule struct {
	Limit int
}

var _ ReconciliationScoreRule = (*ReconciliationScoreArchivedGuardRule)(nil)

func (r *ReconciliationScoreArchivedGuardRule) Check(item *ReconciliationScore) []string {
	if item.Archived && item.Attempts > r.Limit {
		return []string{fmt.Sprintf("attempts %v exceeds %v while archived", item.Attempts, r.Limit)}
	}
	return []string{}
}

type ReconciliationScoreCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ ReconciliationScoreRule = (*ReconciliationScoreCreatedAtRangeRule)(nil)

func (r *ReconciliationScoreCreatedAtRangeRule) Check(item *ReconciliationScore) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, r.Max))
	}
	return problems
}

type ReconciliationScoreRequiredTitleRule struct {
	Message string
}

var _ ReconciliationScoreRule = (*ReconciliationScoreRequiredTitleRule)(nil)

func (r *ReconciliationScoreRequiredTitleRule) Check(item *ReconciliationScore) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// ReconciliationScoreValidator runs every rule of a reconciliation score.
type ReconciliationScoreValidator struct {
	Rules []ReconciliationScoreRule
}

func (r *ReconciliationScoreValidator) Validate(item *ReconciliationScore) []string {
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

func (r *ReconciliationScoreValidator) RequireValid(item *ReconciliationScore) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationScoreValidator) ValidateAll(items []*ReconciliationScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationScoreValidator() *ReconciliationScoreValidator {
	return &ReconciliationScoreValidator{
		Rules: []ReconciliationScoreRule{
			&ReconciliationScoreMaximumRangeRule{Min: 0.4, Max: 1939.2},
			&ReconciliationScoreArchivedGuardRule{Limit: 80},
			&ReconciliationScoreCreatedAtRangeRule{Min: 255, Max: 1000},
			&ReconciliationScoreRequiredTitleRule{Message: "reconciliation score needs this field"},
		},
	}
}

// ReconciliationScoreStore keeps reconciliation scores by code.
type ReconciliationScoreStore interface {
	Find(code string) (*ReconciliationScore, bool)
	Save(item *ReconciliationScore)
	Remove(code string) bool
	List() []*ReconciliationScore
}

// MemoryReconciliationScoreStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationScoreStore struct {
	Items map[string]*ReconciliationScore
	Order []string
}

var _ ReconciliationScoreStore = (*MemoryReconciliationScoreStore)(nil)

func (m *MemoryReconciliationScoreStore) Find(code string) (*ReconciliationScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationScoreStore) Save(item *ReconciliationScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationScoreStore) Remove(code string) bool {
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

func (m *MemoryReconciliationScoreStore) List() []*ReconciliationScore {
	out := []*ReconciliationScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationScoreStore() ReconciliationScoreStore {
	return &MemoryReconciliationScoreStore{Items: map[string]*ReconciliationScore{}, Order: []string{}}
}

// CachedReconciliationScoreStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationScoreStore struct {
	Inner  ReconciliationScoreStore
	Cache  *cache.TTLCache[*ReconciliationScore]
	Hits   int
	Misses int
}

var _ ReconciliationScoreStore = (*CachedReconciliationScoreStore)(nil)

func (c *CachedReconciliationScoreStore) Find(code string) (*ReconciliationScore, bool) {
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

func (c *CachedReconciliationScoreStore) Save(item *ReconciliationScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationScoreStore) List() []*ReconciliationScore {
	return c.Inner.List()
}

func NewCachedReconciliationScoreStore(inner ReconciliationScoreStore, ttl int, clockValue clock.Clock) ReconciliationScoreStore {
	return &CachedReconciliationScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationScore](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationScoreQuery selects reconciliation scores. Empty fields match all.
type ReconciliationScoreQuery struct {
	Title    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (r *ReconciliationScoreQuery) Matches(item *ReconciliationScore) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Cost < r.MinCost {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationScoreQuery) Apply(items []*ReconciliationScore) []*ReconciliationScore {
	matched := collections.Filter(items, func(candidate *ReconciliationScore) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationScores(store ReconciliationScoreStore, query *ReconciliationScoreQuery) []*ReconciliationScore {
	return query.Apply(store.List())
}

// ReconciliationScoreModifier is one step of the reconciliation score calculation.
type ReconciliationScoreModifier interface {
	Describe() string
	Adjust(item *ReconciliationScore, value float64) float64
}

type MinimumReconciliationScoreAdjuster struct {
	Minimum float64
}

var _ ReconciliationScoreModifier = (*MinimumReconciliationScoreAdjuster)(nil)

func (m *MinimumReconciliationScoreAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumReconciliationScoreAdjuster) Adjust(item *ReconciliationScore, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ReconciliationScoreAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ ReconciliationScoreModifier = (*ReconciliationScoreAttemptsOffsetAdjuster)(nil)

func (r *ReconciliationScoreAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", r.Weight)
}

func (r *ReconciliationScoreAttemptsOffsetAdjuster) Adjust(item *ReconciliationScore, value float64) float64 {
	return value + float64(item.Attempts)*r.Weight
}

type CapReconciliationScoreAdjuster struct {
	Cap float64
}

var _ ReconciliationScoreModifier = (*CapReconciliationScoreAdjuster)(nil)

func (c *CapReconciliationScoreAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapReconciliationScoreAdjuster) Adjust(item *ReconciliationScore, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedReconciliationScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ReconciliationScoreModifier = (*FlaggedReconciliationScoreAdjuster)(nil)

func (f *FlaggedReconciliationScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedReconciliationScoreAdjuster) Adjust(item *ReconciliationScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingReconciliationScoreAdjuster struct {
	Step float64
}

var _ ReconciliationScoreModifier = (*RoundingReconciliationScoreAdjuster)(nil)

func (r *RoundingReconciliationScoreAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingReconciliationScoreAdjuster) Adjust(item *ReconciliationScore, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentReconciliationScoreAdjuster struct {
	Percent float64
}

var _ ReconciliationScoreModifier = (*PercentReconciliationScoreAdjuster)(nil)

func (p *PercentReconciliationScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentReconciliationScoreAdjuster) Adjust(item *ReconciliationScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ReconciliationScoreEngine runs the reconciliation score steps in order and keeps a trace of each.
type ReconciliationScoreEngine struct {
	Steps   []ReconciliationScoreModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationScoreEngine) Run(item *ReconciliationScore) float64 {
	current := item.WeightedValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *ReconciliationScoreEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationScoreEngine) EvaluateAll(items []*ReconciliationScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultReconciliationScoreEngine(flagsValue *flags.Registry) *ReconciliationScoreEngine {
	return &ReconciliationScoreEngine{
		Steps: []ReconciliationScoreModifier{
			&MinimumReconciliationScoreAdjuster{Minimum: 39.9},
			&ReconciliationScoreAttemptsOffsetAdjuster{Weight: 1.95},
			&CapReconciliationScoreAdjuster{Cap: 6543.0},
			&FlaggedReconciliationScoreAdjuster{
				Flags:   flagsValue,
				Flag:    "reconciliation-score-lenient",
				Percent: 8.8,
			},
			&RoundingReconciliationScoreAdjuster{Step: 1.0},
			&PercentReconciliationScoreAdjuster{Percent: 11.4},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 44876.5,
	}
}

// ReconciliationScoreView how screens and exports show a reconciliation score.
type ReconciliationScoreView struct {
	CodeText      string
	TitleText     string
	StoreIDText   string
	AttemptsText  string
	MaximumText   string
	ArchivedText  string
	CreatedAtText string
	CostText      string
	StatusLabel   string
}

func ToReconciliationScoreView(item *ReconciliationScore) *ReconciliationScoreView {
	return &ReconciliationScoreView{
		CodeText:      item.Code,
		TitleText:     item.Title,
		StoreIDText:   item.StoreID,
		AttemptsText:  strconv.Itoa(item.Attempts),
		MaximumText:   strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		ArchivedText:  fmt.Sprintf("%v", item.Archived),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		CostText:      strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationScoreViews(items []*ReconciliationScore) []*ReconciliationScoreView {
	views := []*ReconciliationScoreView{}
	for _, item := range items {
		views = append(views, ToReconciliationScoreView(item))
	}
	return views
}

func SumReconciliationScoreView(view *ReconciliationScoreView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedAttempts) + parsedMaximum + float64(parsedCreatedAt), nil
}

// ReconciliationScoreReport totals of reconciliation scores by title.
type ReconciliationScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *ReconciliationScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *ReconciliationScoreReport) Render() string {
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

func BuildReconciliationScoreReport(title string, items []*ReconciliationScore, clockValue clock.Clock) *ReconciliationScoreReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &ReconciliationScoreReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeReconciliationScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyReconciliationScore names the band a reconciliation score score falls in.
func ClassifyReconciliationScore(scoreValue float64) string {
	if scoreValue < 13.6 {
		return "ok"
	}
	if scoreValue < 27.9 {
		return "minimal"
	}
	if scoreValue < 40.8 {
		return "critical"
	}
	if scoreValue < 65.3 {
		return "watch"
	}
	return "low"
}

func ReconciliationScoreWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.2
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
