package proposal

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierBatchStatus where a seller tier batch is in its life cycle.
type SellerTierBatchStatus string

const (
	SellerTierBatchStatusNew     SellerTierBatchStatus = "new"
	SellerTierBatchStatusQueued  SellerTierBatchStatus = "queued"
	SellerTierBatchStatusRunning SellerTierBatchStatus = "running"
	SellerTierBatchStatusDone    SellerTierBatchStatus = "done"
	SellerTierBatchStatusFailed  SellerTierBatchStatus = "failed"
)

// SellerTierBatch is a seller tier batch. Its code is unique within a tenant.
type SellerTierBatch struct {
	Code        string
	Title       string
	Priority    int
	ExternalRef string
	Reviewer    string
	Archived    bool
	Status      SellerTierBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierBatch) IsTerminal() bool {
	switch s.Status {
	case SellerTierBatchStatusFailed:
		return true
	}
	return false
}

func (s *SellerTierBatch) CanMoveTo(next SellerTierBatchStatus) bool {
	switch s.Status {
	case SellerTierBatchStatusNew:
		switch next {
		case SellerTierBatchStatusQueued, SellerTierBatchStatusFailed:
			return true
		}
		return false
	case SellerTierBatchStatusQueued:
		return next == SellerTierBatchStatusRunning || next == SellerTierBatchStatusFailed
	case SellerTierBatchStatusRunning:
		return next == SellerTierBatchStatusDone || next == SellerTierBatchStatusFailed
	case SellerTierBatchStatusDone:
		return next == SellerTierBatchStatusFailed
	}
	return false
}

func (s *SellerTierBatch) MoveTo(next SellerTierBatchStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier batch %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SellerTierBatch) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *SellerTierBatch) MeasuredValue() float64 {
	return float64(s.Priority)
}

func (s *SellerTierBatch) Copy() *SellerTierBatch {
	return &SellerTierBatch{
		Code:        s.Code,
		Title:       s.Title,
		Priority:    s.Priority,
		ExternalRef: s.ExternalRef,
		Reviewer:    s.Reviewer,
		Archived:    s.Archived,
		Status:      s.Status,
	}
}

func (s *SellerTierBatch) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSellerTierBatch starts a seller tier batch in status new.
func NewSellerTierBatch(code string, title string) *SellerTierBatch {
	return &SellerTierBatch{
		Code:        code,
		Title:       title,
		Priority:    0,
		ExternalRef: "",
		Reviewer:    "",
		Archived:    false,
		Status:      SellerTierBatchStatusNew,
	}
}

// SellerTierBatchRule is a rule a seller tier batch must pass. Check returns its problems, or none.
type SellerTierBatchRule interface {
	Check(item *SellerTierBatch) []string
}

type SellerTierBatchRequiredExternalRefRule struct {
	Message string
}

var _ SellerTierBatchRule = (*SellerTierBatchRequiredExternalRefRule)(nil)

func (s *SellerTierBatchRequiredExternalRefRule) Check(item *SellerTierBatch) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierBatchRequiredTitleRule struct {
	Message string
}

var _ SellerTierBatchRule = (*SellerTierBatchRequiredTitleRule)(nil)

func (s *SellerTierBatchRequiredTitleRule) Check(item *SellerTierBatch) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierBatchTitleLengthRule struct {
	MaxLength int
}

var _ SellerTierBatchRule = (*SellerTierBatchTitleLengthRule)(nil)

func (s *SellerTierBatchTitleLengthRule) Check(item *SellerTierBatch) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierBatchExternalRefLengthRule struct {
	MaxLength int
}

var _ SellerTierBatchRule = (*SellerTierBatchExternalRefLengthRule)(nil)

func (s *SellerTierBatchExternalRefLengthRule) Check(item *SellerTierBatch) []string {
	size := len(item.ExternalRef)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierBatchCodeLengthRule struct {
	MaxLength int
}

var _ SellerTierBatchRule = (*SellerTierBatchCodeLengthRule)(nil)

func (s *SellerTierBatchCodeLengthRule) Check(item *SellerTierBatch) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SellerTierBatchValidator runs every rule of a seller tier batch.
type SellerTierBatchValidator struct {
	Rules []SellerTierBatchRule
}

func (s *SellerTierBatchValidator) Validate(item *SellerTierBatch) []string {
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

func (s *SellerTierBatchValidator) RequireValid(item *SellerTierBatch) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierBatchValidator) ValidateAll(items []*SellerTierBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierBatchValidator() *SellerTierBatchValidator {
	return &SellerTierBatchValidator{
		Rules: []SellerTierBatchRule{
			&SellerTierBatchRequiredExternalRefRule{Message: "seller tier batch needs a value"},
			&SellerTierBatchRequiredTitleRule{Message: "seller tier batch needs a value"},
			&SellerTierBatchTitleLengthRule{MaxLength: 120},
			&SellerTierBatchExternalRefLengthRule{MaxLength: 120},
			&SellerTierBatchCodeLengthRule{MaxLength: 64},
		},
	}
}

// SellerTierBatchStore keeps seller tier batches by code.
type SellerTierBatchStore interface {
	Find(code string) (*SellerTierBatch, bool)
	Save(item *SellerTierBatch)
	Remove(code string) bool
	List() []*SellerTierBatch
}

// MemorySellerTierBatchStore keeps records in memory, in the order they were first saved.
type MemorySellerTierBatchStore struct {
	Items map[string]*SellerTierBatch
	Order []string
}

var _ SellerTierBatchStore = (*MemorySellerTierBatchStore)(nil)

func (m *MemorySellerTierBatchStore) Find(code string) (*SellerTierBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierBatchStore) Save(item *SellerTierBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierBatchStore) Remove(code string) bool {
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

func (m *MemorySellerTierBatchStore) List() []*SellerTierBatch {
	out := []*SellerTierBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierBatchStore() SellerTierBatchStore {
	return &MemorySellerTierBatchStore{Items: map[string]*SellerTierBatch{}, Order: []string{}}
}

// CachedSellerTierBatchStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierBatchStore struct {
	Inner  SellerTierBatchStore
	Cache  *cache.TTLCache[*SellerTierBatch]
	Hits   int
	Misses int
}

var _ SellerTierBatchStore = (*CachedSellerTierBatchStore)(nil)

func (c *CachedSellerTierBatchStore) Find(code string) (*SellerTierBatch, bool) {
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

func (c *CachedSellerTierBatchStore) Save(item *SellerTierBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierBatchStore) List() []*SellerTierBatch {
	return c.Inner.List()
}

func NewCachedSellerTierBatchStore(inner SellerTierBatchStore, ttl int, clockValue clock.Clock) SellerTierBatchStore {
	return &CachedSellerTierBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierBatch](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierBatchQuery selects seller tier batches. Empty fields match all.
type SellerTierBatchQuery struct {
	Title       string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (s *SellerTierBatchQuery) Matches(item *SellerTierBatch) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Priority < s.MinPriority {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierBatchQuery) Apply(items []*SellerTierBatch) []*SellerTierBatch {
	matched := collections.Filter(items, func(candidate *SellerTierBatch) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierBatches(store SellerTierBatchStore, query *SellerTierBatchQuery) []*SellerTierBatch {
	return query.Apply(store.List())
}

// SellerTierBatchAdjuster is one step of the seller tier batch calculation.
type SellerTierBatchAdjuster interface {
	Describe() string
	Adjust(item *SellerTierBatch, value float64) float64
}

type TieredSellerTierBatchAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SellerTierBatchAdjuster = (*TieredSellerTierBatchAdjuster)(nil)

func (tstba *TieredSellerTierBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tstba.Bounds))
}

func (tstba *TieredSellerTierBatchAdjuster) Adjust(item *SellerTierBatch, value float64) float64 {
	for index := range len(tstba.Bounds) {
		if value <= tstba.Bounds[index] && index < len(tstba.Rates) {
			return value * tstba.Rates[index]
		}
	}
	return value
}

type MinimumSellerTierBatchAdjuster struct {
	Minimum float64
}

var _ SellerTierBatchAdjuster = (*MinimumSellerTierBatchAdjuster)(nil)

func (m *MinimumSellerTierBatchAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSellerTierBatchAdjuster) Adjust(item *SellerTierBatch, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TitleSellerTierBatchAdjuster struct {
	Factors map[string]float64
}

var _ SellerTierBatchAdjuster = (*TitleSellerTierBatchAdjuster)(nil)

func (tstba *TitleSellerTierBatchAdjuster) Describe() string {
	return "by title"
}

func (tstba *TitleSellerTierBatchAdjuster) Adjust(item *SellerTierBatch, value float64) float64 {
	factor, ok := tstba.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapSellerTierBatchAdjuster struct {
	Cap float64
}

var _ SellerTierBatchAdjuster = (*CapSellerTierBatchAdjuster)(nil)

func (c *CapSellerTierBatchAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierBatchAdjuster) Adjust(item *SellerTierBatch, value float64) float64 {
	return min(value, c.Cap)
}

// SellerTierBatchEngine runs the seller tier batch steps in order and keeps a trace of each.
type SellerTierBatchEngine struct {
	Steps   []SellerTierBatchAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierBatchEngine) Compute(item *SellerTierBatch) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SellerTierBatchEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierBatchEngine) EvaluateAll(items []*SellerTierBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSellerTierBatchEngine() *SellerTierBatchEngine {
	return &SellerTierBatchEngine{
		Steps: []SellerTierBatchAdjuster{
			&TieredSellerTierBatchAdjuster{
				Bounds: []float64{1895.0, 3752.0, 5472.0, 6973.0},
				Rates:  []float64{1.0, 0.99, 1.07, 0.82},
			},
			&MinimumSellerTierBatchAdjuster{Minimum: 27.7},
			&TitleSellerTierBatchAdjuster{
				Factors: map[string]float64{"retail": 0.78, "east": 1.12, "west": 0.94},
			},
			&CapSellerTierBatchAdjuster{Cap: 2799.0},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 12899.4,
	}
}

// SellerTierBatchReport totals of seller tier batches by title.
type SellerTierBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SellerTierBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SellerTierBatchReport) Render() string {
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

func BuildSellerTierBatchReport(title string, items []*SellerTierBatch, clockValue clock.Clock) *SellerTierBatchReport {
	groups := collections.GroupBy(items, func(entry *SellerTierBatch) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SellerTierBatch) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &SellerTierBatchReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// SellerTierBatchBudgetFit counts how many amounts fit in a budget of 46410.0, in order.
func SellerTierBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 46410.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SellerTierBatchWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.87
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeSellerTierBatchCode puts a seller tier batch code in its canonical STB- form.
func NormalizeSellerTierBatchCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "STB-") {
		return clean
	}
	return fmt.Sprintf("STB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeSellerTierBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
