package agreement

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

// SettlementOverrideStatus where a settlement override is in its life cycle.
type SettlementOverrideStatus string

const (
	SettlementOverrideStatusNew     SettlementOverrideStatus = "new"
	SettlementOverrideStatusQueued  SettlementOverrideStatus = "queued"
	SettlementOverrideStatusRunning SettlementOverrideStatus = "running"
	SettlementOverrideStatusDone    SettlementOverrideStatus = "done"
	SettlementOverrideStatusFailed  SettlementOverrideStatus = "failed"
)

// SettlementOverride is one settlement override, with what the planners need to act on it.
type SettlementOverride struct {
	Code      string
	Label     string
	CreatedAt int
	SKU       string
	Score     float64
	Visible   bool
	Status    SettlementOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementOverride) IsTerminal() bool {
	switch s.Status {
	case SettlementOverrideStatusFailed:
		return true
	}
	return false
}

func (s *SettlementOverride) CanMoveTo(next SettlementOverrideStatus) bool {
	switch s.Status {
	case SettlementOverrideStatusNew:
		switch next {
		case SettlementOverrideStatusQueued:
			return true
		}
		return false
	case SettlementOverrideStatusQueued:
		switch next {
		case SettlementOverrideStatusDone, SettlementOverrideStatusFailed:
			return true
		}
		return false
	case SettlementOverrideStatusRunning:
		switch next {
		case SettlementOverrideStatusDone:
			return true
		}
		return false
	case SettlementOverrideStatusDone:
		switch next {
		case SettlementOverrideStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *SettlementOverride) MoveTo(next SettlementOverrideStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement override %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.CreatedAt = int(time.Now().Unix())
	return nil
}

func (s *SettlementOverride) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *SettlementOverride) WeightedValue() float64 {
	return math.Round((s.Score-float64(s.CreatedAt))*100) / 100
}

func (s *SettlementOverride) Copy() *SettlementOverride {
	return &SettlementOverride{
		Code:      s.Code,
		Label:     s.Label,
		CreatedAt: s.CreatedAt,
		SKU:       s.SKU,
		Score:     s.Score,
		Visible:   s.Visible,
		Status:    s.Status,
	}
}

func (s *SettlementOverride) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSettlementOverride starts a settlement override in status new.
func NewSettlementOverride(code string, label string) *SettlementOverride {
	return &SettlementOverride{
		Code:      code,
		Label:     label,
		CreatedAt: 0,
		SKU:       "",
		Score:     0.0,
		Visible:   false,
		Status:    SettlementOverrideStatusNew,
	}
}

// SettlementOverrideRule is a rule a settlement override must pass. Check returns its problems, or none.
type SettlementOverrideRule interface {
	Check(item *SettlementOverride) []string
}

type SettlementOverrideRequiredLabelRule struct {
	Message string
}

var _ SettlementOverrideRule = (*SettlementOverrideRequiredLabelRule)(nil)

func (s *SettlementOverrideRequiredLabelRule) Check(item *SettlementOverride) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementOverrideSKULengthRule struct {
	MaxLength int
}

var _ SettlementOverrideRule = (*SettlementOverrideSKULengthRule)(nil)

func (s *SettlementOverrideSKULengthRule) Check(item *SettlementOverride) []string {
	size := len(item.SKU)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementOverrideRequiredSKURule struct {
	Message string
}

var _ SettlementOverrideRule = (*SettlementOverrideRequiredSKURule)(nil)

func (s *SettlementOverrideRequiredSKURule) Check(item *SettlementOverride) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SettlementOverrideValidator runs every rule of a settlement override.
type SettlementOverrideValidator struct {
	Rules []SettlementOverrideRule
}

func (s *SettlementOverrideValidator) Validate(item *SettlementOverride) []string {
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

func (s *SettlementOverrideValidator) RequireValid(item *SettlementOverride) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementOverrideValidator) ValidateAll(items []*SettlementOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementOverrideValidator() *SettlementOverrideValidator {
	return &SettlementOverrideValidator{
		Rules: []SettlementOverrideRule{
			&SettlementOverrideRequiredLabelRule{Message: "settlement override needs a value"},
			&SettlementOverrideSKULengthRule{MaxLength: 255},
			&SettlementOverrideRequiredSKURule{Message: "settlement override needs a value"},
		},
	}
}

// SettlementOverrideStore keeps settlement overrides by code.
type SettlementOverrideStore interface {
	Find(code string) (*SettlementOverride, bool)
	Save(item *SettlementOverride)
	Remove(code string) bool
	List() []*SettlementOverride
}

// MemorySettlementOverrideStore keeps records in memory, in the order they were first saved.
type MemorySettlementOverrideStore struct {
	Items map[string]*SettlementOverride
	Order []string
}

var _ SettlementOverrideStore = (*MemorySettlementOverrideStore)(nil)

func (m *MemorySettlementOverrideStore) Find(code string) (*SettlementOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementOverrideStore) Save(item *SettlementOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementOverrideStore) Remove(code string) bool {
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

func (m *MemorySettlementOverrideStore) List() []*SettlementOverride {
	out := []*SettlementOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementOverrideStore() SettlementOverrideStore {
	return &MemorySettlementOverrideStore{Items: map[string]*SettlementOverride{}, Order: []string{}}
}

// CachedSettlementOverrideStore serves reads from a short-lived cache in front of another store.
type CachedSettlementOverrideStore struct {
	Inner  SettlementOverrideStore
	Cache  *cache.TTLCache[*SettlementOverride]
	Hits   int
	Misses int
}

var _ SettlementOverrideStore = (*CachedSettlementOverrideStore)(nil)

func (c *CachedSettlementOverrideStore) Find(code string) (*SettlementOverride, bool) {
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

func (c *CachedSettlementOverrideStore) Save(item *SettlementOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementOverrideStore) List() []*SettlementOverride {
	return c.Inner.List()
}

func NewCachedSettlementOverrideStore(inner SettlementOverrideStore, ttl int, clockValue clock.Clock) SettlementOverrideStore {
	return &CachedSettlementOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementOverride](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementOverrideQuery selects settlement overrides. Empty fields match all.
type SettlementOverrideQuery struct {
	Label        string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (s *SettlementOverrideQuery) Matches(item *SettlementOverride) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.CreatedAt < s.MinCreatedAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementOverrideQuery) Apply(items []*SettlementOverride) []*SettlementOverride {
	matched := collections.Filter(items, func(candidate *SettlementOverride) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementOverrides(store SettlementOverrideStore, query *SettlementOverrideQuery) []*SettlementOverride {
	return query.Apply(store.List())
}

// SettlementOverrideAdjuster is one step of the settlement override calculation.
type SettlementOverrideAdjuster interface {
	Describe() string
	Adjust(item *SettlementOverride, value float64) float64
}

type PercentSettlementOverrideAdjuster struct {
	Percent float64
}

var _ SettlementOverrideAdjuster = (*PercentSettlementOverrideAdjuster)(nil)

func (p *PercentSettlementOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSettlementOverrideAdjuster) Adjust(item *SettlementOverride, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelSettlementOverrideAdjuster struct {
	Factors map[string]float64
}

var _ SettlementOverrideAdjuster = (*LabelSettlementOverrideAdjuster)(nil)

func (l *LabelSettlementOverrideAdjuster) Describe() string {
	return "by label"
}

func (l *LabelSettlementOverrideAdjuster) Adjust(item *SettlementOverride, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredSettlementOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SettlementOverrideAdjuster = (*TieredSettlementOverrideAdjuster)(nil)

func (tsoa *TieredSettlementOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsoa.Bounds))
}

func (tsoa *TieredSettlementOverrideAdjuster) Adjust(item *SettlementOverride, value float64) float64 {
	for index := range len(tsoa.Bounds) {
		if value <= tsoa.Bounds[index] && index < len(tsoa.Rates) {
			return value * tsoa.Rates[index]
		}
	}
	return value
}

type SettlementOverrideCreatedAtOffsetAdjuster struct {
	Weight float64
}

var _ SettlementOverrideAdjuster = (*SettlementOverrideCreatedAtOffsetAdjuster)(nil)

func (s *SettlementOverrideCreatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus created at times %v", s.Weight)
}

func (s *SettlementOverrideCreatedAtOffsetAdjuster) Adjust(item *SettlementOverride, value float64) float64 {
	return value + float64(item.CreatedAt)*s.Weight
}

type CapSettlementOverrideAdjuster struct {
	Cap float64
}

var _ SettlementOverrideAdjuster = (*CapSettlementOverrideAdjuster)(nil)

func (c *CapSettlementOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSettlementOverrideAdjuster) Adjust(item *SettlementOverride, value float64) float64 {
	return min(value, c.Cap)
}

// SettlementOverrideEngine runs the settlement override steps in order and keeps a trace of each.
type SettlementOverrideEngine struct {
	Steps   []SettlementOverrideAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementOverrideEngine) Evaluate(item *SettlementOverride) float64 {
	current := item.WeightedValue()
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

func (s *SettlementOverrideEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementOverrideEngine) EvaluateAll(items []*SettlementOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSettlementOverrideEngine() *SettlementOverrideEngine {
	return &SettlementOverrideEngine{
		Steps: []SettlementOverrideAdjuster{
			&PercentSettlementOverrideAdjuster{Percent: -23.4},
			&LabelSettlementOverrideAdjuster{Factors: map[string]float64{"east": 1.08}},
			&TieredSettlementOverrideAdjuster{
				Bounds: []float64{245.0, 6764.0, 7009.0},
				Rates:  []float64{0.9, 0.85, 1.1},
			},
			&SettlementOverrideCreatedAtOffsetAdjuster{Weight: 1.75},
			&CapSettlementOverrideAdjuster{Cap: 7637.0},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 54675.5,
	}
}

// SettlementOverrideReport totals of settlement overrides by label.
type SettlementOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SettlementOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SettlementOverrideReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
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

func BuildSettlementOverrideReport(title string, items []*SettlementOverride, clockValue clock.Clock) *SettlementOverrideReport {
	groups := collections.GroupBy(items, func(entry *SettlementOverride) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SettlementOverride) float64 { return entry.WeightedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &SettlementOverrideReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SettlementOverrideService moves settlement overrides through their life cycle and keeps a journal of what
// it did.
type SettlementOverrideService struct {
	Store     SettlementOverrideStore
	Validator *SettlementOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SettlementOverrideEngine
}

func (s *SettlementOverrideService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SettlementOverrideService) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement override %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SettlementOverrideStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *SettlementOverrideService) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement override %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SettlementOverrideStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *SettlementOverrideService) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("settlement override %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SettlementOverrideService) Audit(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewSettlementOverrideService(store SettlementOverrideStore, clockValue clock.Clock) *SettlementOverrideService {
	return &SettlementOverrideService{
		Store:     store,
		Validator: DefaultSettlementOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSettlementOverrideEngine(),
	}
}

// ClassifySettlementOverride names the band a settlement override score falls in.
func ClassifySettlementOverride(score float64) string {
	if score < 27.5 {
		return "elevated"
	}
	if score < 52.8 {
		return "ok"
	}
	if score < 90.8 {
		return "critical"
	}
	return "medium"
}

func SettlementOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.3
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func SettlementOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeSettlementOverrideCode puts a settlement override code in its canonical SO- form.
func NormalizeSettlementOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SO-") {
		return clean
	}
	return fmt.Sprintf("SO-%v", strings.ReplaceAll(clean, " ", "-"))
}
