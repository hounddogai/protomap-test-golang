// Package baseline holds the journal baseline records of ledgerops's journal work, and the rules, stores, and
// calculations around them.
package baseline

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// JournalBaselineStatus where a journal baseline is in its life cycle.
type JournalBaselineStatus string

const (
	JournalBaselineStatusDraft     JournalBaselineStatus = "draft"
	JournalBaselineStatusPending   JournalBaselineStatus = "pending"
	JournalBaselineStatusActive    JournalBaselineStatus = "active"
	JournalBaselineStatusSuspended JournalBaselineStatus = "suspended"
	JournalBaselineStatusClosed    JournalBaselineStatus = "closed"
)

// JournalBaseline is the record of a journal baseline and its current status.
type JournalBaseline struct {
	Code      string
	Name      string
	Sequence  int
	ExpiresAt int
	Score     float64
	Source    string
	Cost      float64
	Status    JournalBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalBaseline) IsTerminal() bool {
	switch j.Status {
	case JournalBaselineStatusClosed:
		return true
	}
	return false
}

func (j *JournalBaseline) CanMoveTo(next JournalBaselineStatus) bool {
	switch j.Status {
	case JournalBaselineStatusDraft:
		switch next {
		case JournalBaselineStatusClosed:
			return true
		}
		return false
	case JournalBaselineStatusPending:
		return next == JournalBaselineStatusClosed
	case JournalBaselineStatusActive:
		return next == JournalBaselineStatusSuspended
	case JournalBaselineStatusSuspended:
		switch next {
		case JournalBaselineStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (j *JournalBaseline) MoveTo(next JournalBaselineStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal baseline %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	j.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (j *JournalBaseline) Label() string {
	return fmt.Sprintf("%v: %v", j.Code, j.Name)
}

func (j *JournalBaseline) ProjectedTotal() float64 {
	return math.Round((j.Cost-j.Score)*100) / 100
}

func (j *JournalBaseline) Copy() *JournalBaseline {
	return &JournalBaseline{
		Code:      j.Code,
		Name:      j.Name,
		Sequence:  j.Sequence,
		ExpiresAt: j.ExpiresAt,
		Score:     j.Score,
		Source:    j.Source,
		Cost:      j.Cost,
		Status:    j.Status,
	}
}

func (j *JournalBaseline) GroupKey() string {
	return text.Normalize(j.Source)
}

// NewJournalBaseline starts a journal baseline in status draft.
func NewJournalBaseline(code string, name string) *JournalBaseline {
	return &JournalBaseline{
		Code:      code,
		Name:      name,
		Sequence:  0,
		ExpiresAt: 0,
		Score:     0.0,
		Source:    "",
		Cost:      0.0,
		Status:    JournalBaselineStatusDraft,
	}
}

// JournalBaselineRule is a rule a journal baseline must pass. Check returns its problems, or none.
type JournalBaselineRule interface {
	Check(item *JournalBaseline) []string
}

type JournalBaselineScoreRangeRule struct {
	Min float64
	Max float64
}

var _ JournalBaselineRule = (*JournalBaselineScoreRangeRule)(nil)

func (j *JournalBaselineScoreRangeRule) Check(item *JournalBaseline) []string {
	value := item.Score
	if value < j.Min || value > j.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, j.Min, j.Max)}
	}
	return []string{}
}

type JournalBaselineExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ JournalBaselineRule = (*JournalBaselineExpiresAtRangeRule)(nil)

func (j *JournalBaselineExpiresAtRangeRule) Check(item *JournalBaseline) []string {
	value := item.ExpiresAt
	if value < j.Min || value > j.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, j.Min, j.Max)}
	}
	return []string{}
}

type JournalBaselineAllowedSourceRule struct {
	Allowed []string
}

var _ JournalBaselineRule = (*JournalBaselineAllowedSourceRule)(nil)

func (j *JournalBaselineAllowedSourceRule) Check(item *JournalBaseline) []string {
	if len(j.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(j.Allowed, text.Normalize(item.Source)) {
		return []string{fmt.Sprintf("source %v is expired", item.Source)}
	}
	return []string{}
}

type JournalBaselineSequenceRangeRule struct {
	Min int
	Max int
}

var _ JournalBaselineRule = (*JournalBaselineSequenceRangeRule)(nil)

func (j *JournalBaselineSequenceRangeRule) Check(item *JournalBaseline) []string {
	value := item.Sequence
	if value < j.Min || value > j.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, j.Min, j.Max)}
	}
	return []string{}
}

type JournalBaselineRequiredCodeRule struct {
	Message string
}

var _ JournalBaselineRule = (*JournalBaselineRequiredCodeRule)(nil)

func (j *JournalBaselineRequiredCodeRule) Check(item *JournalBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalBaselineCostRangeRule struct {
	Min float64
	Max float64
}

var _ JournalBaselineRule = (*JournalBaselineCostRangeRule)(nil)

func (j *JournalBaselineCostRangeRule) Check(item *JournalBaseline) []string {
	value := item.Cost
	if value < j.Min || value > j.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, j.Min, j.Max)}
	}
	return []string{}
}

// JournalBaselineValidator runs every rule of a journal baseline.
type JournalBaselineValidator struct {
	Rules []JournalBaselineRule
}

func (j *JournalBaselineValidator) Validate(item *JournalBaseline) []string {
	problems := []string{}
	for _, rule := range j.Rules {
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

func (j *JournalBaselineValidator) RequireValid(item *JournalBaseline) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalBaselineValidator) ValidateAll(items []*JournalBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalBaselineValidator() *JournalBaselineValidator {
	return &JournalBaselineValidator{
		Rules: []JournalBaselineRule{
			&JournalBaselineScoreRangeRule{Min: 2.2, Max: 2982.5},
			&JournalBaselineExpiresAtRangeRule{Min: 32, Max: 86400},
			&JournalBaselineAllowedSourceRule{Allowed: []string{"pending", "weighted", "legacy"}},
			&JournalBaselineSequenceRangeRule{Min: 64, Max: 3600},
			&JournalBaselineRequiredCodeRule{Message: "journal baseline needs an entry"},
			&JournalBaselineCostRangeRule{Min: 4.8, Max: 2551.7},
		},
	}
}

// JournalBaselineStore keeps journal baselines by code.
type JournalBaselineStore interface {
	Find(code string) (*JournalBaseline, bool)
	Save(item *JournalBaseline)
	Remove(code string) bool
	List() []*JournalBaseline
}

// MemoryJournalBaselineStore keeps records in memory, in the order they were first saved.
type MemoryJournalBaselineStore struct {
	Items map[string]*JournalBaseline
	Order []string
}

var _ JournalBaselineStore = (*MemoryJournalBaselineStore)(nil)

func (m *MemoryJournalBaselineStore) Find(code string) (*JournalBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalBaselineStore) Save(item *JournalBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalBaselineStore) Remove(code string) bool {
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

func (m *MemoryJournalBaselineStore) List() []*JournalBaseline {
	out := []*JournalBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalBaselineStore() JournalBaselineStore {
	return &MemoryJournalBaselineStore{Items: map[string]*JournalBaseline{}, Order: []string{}}
}

// CachedJournalBaselineStore serves reads from a short-lived cache in front of another store.
type CachedJournalBaselineStore struct {
	Inner  JournalBaselineStore
	Cache  *cache.TTLCache[*JournalBaseline]
	Hits   int
	Misses int
}

var _ JournalBaselineStore = (*CachedJournalBaselineStore)(nil)

func (c *CachedJournalBaselineStore) Find(code string) (*JournalBaseline, bool) {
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

func (c *CachedJournalBaselineStore) Save(item *JournalBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalBaselineStore) List() []*JournalBaseline {
	return c.Inner.List()
}

func NewCachedJournalBaselineStore(inner JournalBaselineStore, ttl int, clockValue clock.Clock) JournalBaselineStore {
	return &CachedJournalBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalBaseline](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalBaselineQuery selects journal baselines. Empty fields match all.
type JournalBaselineQuery struct {
	Source   string
	MinScore float64
	Statuses []string
	Limit    int
}

func (j *JournalBaselineQuery) Matches(item *JournalBaseline) bool {
	if j.Source != "" && text.Normalize(item.Source) != text.Normalize(j.Source) {
		return false
	}
	if item.Score < j.MinScore {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalBaselineQuery) Apply(items []*JournalBaseline) []*JournalBaseline {
	matched := collections.Filter(items, func(candidate *JournalBaseline) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalBaselines(store JournalBaselineStore, query *JournalBaselineQuery) []*JournalBaseline {
	return query.Apply(store.List())
}

// JournalBaselineModifier is one step of the journal baseline calculation.
type JournalBaselineModifier interface {
	Describe() string
	Adjust(item *JournalBaseline, value float64) float64
}

type JournalBaselineExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ JournalBaselineModifier = (*JournalBaselineExpiresAtOffsetAdjuster)(nil)

func (j *JournalBaselineExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", j.Weight)
}

func (j *JournalBaselineExpiresAtOffsetAdjuster) Adjust(item *JournalBaseline, value float64) float64 {
	return value + float64(item.ExpiresAt)*j.Weight
}

type CapJournalBaselineAdjuster struct {
	Cap float64
}

var _ JournalBaselineModifier = (*CapJournalBaselineAdjuster)(nil)

func (c *CapJournalBaselineAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapJournalBaselineAdjuster) Adjust(item *JournalBaseline, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumJournalBaselineAdjuster struct {
	Minimum float64
}

var _ JournalBaselineModifier = (*MinimumJournalBaselineAdjuster)(nil)

func (m *MinimumJournalBaselineAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumJournalBaselineAdjuster) Adjust(item *JournalBaseline, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentJournalBaselineAdjuster struct {
	Percent float64
}

var _ JournalBaselineModifier = (*PercentJournalBaselineAdjuster)(nil)

func (p *PercentJournalBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentJournalBaselineAdjuster) Adjust(item *JournalBaseline, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredJournalBaselineAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ JournalBaselineModifier = (*TieredJournalBaselineAdjuster)(nil)

func (tjba *TieredJournalBaselineAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tjba.Bounds))
}

func (tjba *TieredJournalBaselineAdjuster) Adjust(item *JournalBaseline, value float64) float64 {
	for index := range len(tjba.Bounds) {
		if value <= tjba.Bounds[index] && index < len(tjba.Rates) {
			return value * tjba.Rates[index]
		}
	}
	return value
}

type SourceJournalBaselineAdjuster struct {
	Factors map[string]float64
}

var _ JournalBaselineModifier = (*SourceJournalBaselineAdjuster)(nil)

func (s *SourceJournalBaselineAdjuster) Describe() string {
	return "by source"
}

func (s *SourceJournalBaselineAdjuster) Adjust(item *JournalBaseline, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// JournalBaselineEngine runs the journal baseline steps in order and keeps a trace of each.
type JournalBaselineEngine struct {
	Steps   []JournalBaselineModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (j *JournalBaselineEngine) Compute(item *JournalBaseline) float64 {
	current := item.ProjectedTotal()
	j.Trace = []string{}
	for _, step := range j.Steps {
		next := step.Adjust(item, current)
		j.Trace = append(j.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, j.Floor, j.Ceiling)
}

func (j *JournalBaselineEngine) Explain() string {
	return strings.Join(j.Trace, "\n")
}

func (j *JournalBaselineEngine) EvaluateAll(items []*JournalBaseline) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = j.Compute(item)
	}
	return results
}

func DefaultJournalBaselineEngine() *JournalBaselineEngine {
	return &JournalBaselineEngine{
		Steps: []JournalBaselineModifier{
			&JournalBaselineExpiresAtOffsetAdjuster{Weight: 0.92},
			&CapJournalBaselineAdjuster{Cap: 38163.0},
			&MinimumJournalBaselineAdjuster{Minimum: 15.1},
			&PercentJournalBaselineAdjuster{Percent: 3.0},
			&TieredJournalBaselineAdjuster{
				Bounds: []float64{633.0, 1519.0, 2133.0},
				Rates:  []float64{0.85, 0.95, 1.19},
			},
			&SourceJournalBaselineAdjuster{
				Factors: map[string]float64{"south": 1.11, "online": 1.02, "east": 1.32},
			},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 97579.6,
	}
}

// JournalBaselineView how screens and exports show a journal baseline.
type JournalBaselineView struct {
	Code          string
	Name          string
	SequenceText  string
	ExpiresAtText string
	Score         string
	Source        string
	Cost          string
	StatusLabel   string
}

func ToJournalBaselineView(item *JournalBaseline) *JournalBaselineView {
	return &JournalBaselineView{
		Code:          text.Truncate(item.Code, 80),
		Name:          text.Truncate(item.Name, 64),
		SequenceText:  strconv.Itoa(item.Sequence),
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		Score:         strconv.FormatFloat(item.Score, 'f', 2, 64),
		Source:        text.Truncate(item.Source, 80),
		Cost:          strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToJournalBaselineViews(items []*JournalBaseline) []*JournalBaselineView {
	views := []*JournalBaselineView{}
	for _, item := range items {
		views = append(views, ToJournalBaselineView(item))
	}
	return views
}

func SumJournalBaselineView(view *JournalBaselineView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedSequence) + float64(parsedExpiresAt) + parsedScore, nil
}

// JournalBaselineManager moves journal baselines through their life cycle and keeps a journal of what it did.
type JournalBaselineManager struct {
	Store     JournalBaselineStore
	Validator *JournalBaselineValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *JournalBaselineEngine
}

func (j *JournalBaselineManager) note(message string) {
	j.Journal = append(j.Journal, fmt.Sprintf("%v %v", j.Clock.Now(), message))
}

func (j *JournalBaselineManager) Submit(code string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal baseline %v not found", code)
	}
	if err := j.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(JournalBaselineStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (j *JournalBaselineManager) Complete(code string, reason string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal baseline %v not found", code)
	}
	if item.IsTerminal() {
		j.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(JournalBaselineStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (j *JournalBaselineManager) Evaluate(code string) (float64, error) {
	item, ok := j.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("journal baseline %v not found", code)
	}
	result := j.Engine.Compute(item)
	j.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (j *JournalBaselineManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range j.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := j.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		j.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewJournalBaselineManager(store JournalBaselineStore, clockValue clock.Clock) *JournalBaselineManager {
	return &JournalBaselineManager{
		Store:     store,
		Validator: DefaultJournalBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultJournalBaselineEngine(),
	}
}

// JournalBaselineBudgetFit counts how many amounts fit in a budget of 95851.0, in order.
func JournalBaselineBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 95851.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeJournalBaselineCode puts a journal baseline code in its canonical JB- form.
func NormalizeJournalBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "JB-") {
		return clean
	}
	return fmt.Sprintf("JB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func JournalBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
