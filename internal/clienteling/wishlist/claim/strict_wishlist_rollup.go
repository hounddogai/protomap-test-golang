package claim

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

// StrictWishlistRollupStatus where a strict wishlist rollup is in its life cycle.
type StrictWishlistRollupStatus string

const (
	StrictWishlistRollupStatusCreated   StrictWishlistRollupStatus = "created"
	StrictWishlistRollupStatusValidated StrictWishlistRollupStatus = "validated"
	StrictWishlistRollupStatusPublished StrictWishlistRollupStatus = "published"
	StrictWishlistRollupStatusRetired   StrictWishlistRollupStatus = "retired"
)

// StrictWishlistRollup is the record of a strict wishlist rollup and its current status.
type StrictWishlistRollup struct {
	Code      string
	Name      string
	BatchSize int
	Title     string
	Threshold float64
	UpdatedAt int
	ShelfCode string
	Attempts  int
	Status    StrictWishlistRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictWishlistRollup) IsTerminal() bool {
	switch s.Status {
	case StrictWishlistRollupStatusRetired:
		return true
	}
	return false
}

func (s *StrictWishlistRollup) CanMoveTo(next StrictWishlistRollupStatus) bool {
	switch s.Status {
	case StrictWishlistRollupStatusCreated:
		return next == StrictWishlistRollupStatusRetired
	case StrictWishlistRollupStatusValidated:
		switch next {
		case StrictWishlistRollupStatusPublished:
			return true
		}
		return false
	case StrictWishlistRollupStatusPublished:
		switch next {
		case StrictWishlistRollupStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *StrictWishlistRollup) MoveTo(next StrictWishlistRollupStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict wishlist rollup %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *StrictWishlistRollup) Label() string {
	return fmt.Sprintf("%v %v", "strict wishlist rollup", s.Code)
}

func (s *StrictWishlistRollup) ProjectedVolume() float64 {
	return math.Round((float64(s.Attempts)-float64(s.BatchSize))*100) / 100
}

func (s *StrictWishlistRollup) Copy() *StrictWishlistRollup {
	return &StrictWishlistRollup{
		Code:      s.Code,
		Name:      s.Name,
		BatchSize: s.BatchSize,
		Title:     s.Title,
		Threshold: s.Threshold,
		UpdatedAt: s.UpdatedAt,
		ShelfCode: s.ShelfCode,
		Attempts:  s.Attempts,
		Status:    s.Status,
	}
}

func (s *StrictWishlistRollup) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewStrictWishlistRollup starts a strict wishlist rollup in status created.
func NewStrictWishlistRollup(code string, name string) *StrictWishlistRollup {
	return &StrictWishlistRollup{
		Code:      code,
		Name:      name,
		BatchSize: 0,
		Title:     "",
		Threshold: 0.0,
		UpdatedAt: 0,
		ShelfCode: "",
		Attempts:  0,
		Status:    StrictWishlistRollupStatusCreated,
	}
}

// StrictWishlistRollupRule is a rule a strict wishlist rollup must pass. Check returns its problems, or none.
type StrictWishlistRollupRule interface {
	Check(item *StrictWishlistRollup) []string
}

type StrictWishlistRollupRequiredNameRule struct {
	Message string
}

var _ StrictWishlistRollupRule = (*StrictWishlistRollupRequiredNameRule)(nil)

func (s *StrictWishlistRollupRequiredNameRule) Check(item *StrictWishlistRollup) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictWishlistRollupThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ StrictWishlistRollupRule = (*StrictWishlistRollupThresholdRangeRule)(nil)

func (s *StrictWishlistRollupThresholdRangeRule) Check(item *StrictWishlistRollup) []string {
	value := item.Threshold
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, s.Max))
	}
	return problems
}

type StrictWishlistRollupCodePrefixRule struct {
	Prefix string
}

var _ StrictWishlistRollupRule = (*StrictWishlistRollupCodePrefixRule)(nil)

func (s *StrictWishlistRollupCodePrefixRule) Check(item *StrictWishlistRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type StrictWishlistRollupRequiredShelfCodeRule struct {
	Message string
}

var _ StrictWishlistRollupRule = (*StrictWishlistRollupRequiredShelfCodeRule)(nil)

func (s *StrictWishlistRollupRequiredShelfCodeRule) Check(item *StrictWishlistRollup) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictWishlistRollupRequiredTitleRule struct {
	Message string
}

var _ StrictWishlistRollupRule = (*StrictWishlistRollupRequiredTitleRule)(nil)

func (s *StrictWishlistRollupRequiredTitleRule) Check(item *StrictWishlistRollup) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// StrictWishlistRollupValidator runs every rule of a strict wishlist rollup.
type StrictWishlistRollupValidator struct {
	Rules []StrictWishlistRollupRule
}

func (s *StrictWishlistRollupValidator) Validate(item *StrictWishlistRollup) []string {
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

func (s *StrictWishlistRollupValidator) RequireValid(item *StrictWishlistRollup) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictWishlistRollupValidator) ValidateAll(items []*StrictWishlistRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictWishlistRollupValidator() *StrictWishlistRollupValidator {
	return &StrictWishlistRollupValidator{
		Rules: []StrictWishlistRollupRule{
			&StrictWishlistRollupRequiredNameRule{Message: "strict wishlist rollup needs an entry"},
			&StrictWishlistRollupThresholdRangeRule{Min: 1.4, Max: 1021.5},
			&StrictWishlistRollupCodePrefixRule{Prefix: "X"},
			&StrictWishlistRollupRequiredShelfCodeRule{Message: "strict wishlist rollup needs a value"},
			&StrictWishlistRollupRequiredTitleRule{Message: "strict wishlist rollup needs a value"},
		},
	}
}

// StrictWishlistRollupStore keeps strict wishlist rollups by code.
type StrictWishlistRollupStore interface {
	Find(code string) (*StrictWishlistRollup, bool)
	Save(item *StrictWishlistRollup)
	Remove(code string) bool
	List() []*StrictWishlistRollup
}

// MemoryStrictWishlistRollupStore keeps records in memory, in the order they were first saved.
type MemoryStrictWishlistRollupStore struct {
	Items map[string]*StrictWishlistRollup
	Order []string
}

var _ StrictWishlistRollupStore = (*MemoryStrictWishlistRollupStore)(nil)

func (m *MemoryStrictWishlistRollupStore) Find(code string) (*StrictWishlistRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictWishlistRollupStore) Save(item *StrictWishlistRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictWishlistRollupStore) Remove(code string) bool {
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

func (m *MemoryStrictWishlistRollupStore) List() []*StrictWishlistRollup {
	out := []*StrictWishlistRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictWishlistRollupStore() StrictWishlistRollupStore {
	return &MemoryStrictWishlistRollupStore{Items: map[string]*StrictWishlistRollup{}, Order: []string{}}
}

// CachedStrictWishlistRollupStore serves reads from a short-lived cache in front of another store.
type CachedStrictWishlistRollupStore struct {
	Inner  StrictWishlistRollupStore
	Cache  *cache.TTLCache[*StrictWishlistRollup]
	Hits   int
	Misses int
}

var _ StrictWishlistRollupStore = (*CachedStrictWishlistRollupStore)(nil)

func (c *CachedStrictWishlistRollupStore) Find(code string) (*StrictWishlistRollup, bool) {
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

func (c *CachedStrictWishlistRollupStore) Save(item *StrictWishlistRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictWishlistRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictWishlistRollupStore) List() []*StrictWishlistRollup {
	return c.Inner.List()
}

func NewCachedStrictWishlistRollupStore(inner StrictWishlistRollupStore, ttl int, clockValue clock.Clock) StrictWishlistRollupStore {
	return &CachedStrictWishlistRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictWishlistRollup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictWishlistRollupQuery selects strict wishlist rollups. Empty fields match all.
type StrictWishlistRollupQuery struct {
	Name         string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (s *StrictWishlistRollupQuery) Matches(item *StrictWishlistRollup) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.BatchSize < s.MinBatchSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictWishlistRollupQuery) Apply(items []*StrictWishlistRollup) []*StrictWishlistRollup {
	matched := collections.Filter(items, func(candidate *StrictWishlistRollup) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictWishlistRollups(store StrictWishlistRollupStore, query *StrictWishlistRollupQuery) []*StrictWishlistRollup {
	return query.Apply(store.List())
}

// StrictWishlistRollupStep is one step of the strict wishlist rollup calculation.
type StrictWishlistRollupStep interface {
	Describe() string
	Adjust(item *StrictWishlistRollup, value float64) float64
}

type MinimumStrictWishlistRollupAdjuster struct {
	Minimum float64
}

var _ StrictWishlistRollupStep = (*MinimumStrictWishlistRollupAdjuster)(nil)

func (m *MinimumStrictWishlistRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStrictWishlistRollupAdjuster) Adjust(item *StrictWishlistRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredStrictWishlistRollupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StrictWishlistRollupStep = (*TieredStrictWishlistRollupAdjuster)(nil)

func (tswra *TieredStrictWishlistRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tswra.Bounds))
}

func (tswra *TieredStrictWishlistRollupAdjuster) Adjust(item *StrictWishlistRollup, value float64) float64 {
	for index := range len(tswra.Bounds) {
		if value <= tswra.Bounds[index] && index < len(tswra.Rates) {
			return value * tswra.Rates[index]
		}
	}
	return value
}

type PercentStrictWishlistRollupAdjuster struct {
	Percent float64
}

var _ StrictWishlistRollupStep = (*PercentStrictWishlistRollupAdjuster)(nil)

func (p *PercentStrictWishlistRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStrictWishlistRollupAdjuster) Adjust(item *StrictWishlistRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// StrictWishlistRollupEngine runs the strict wishlist rollup steps in order and keeps a trace of each.
type StrictWishlistRollupEngine struct {
	Steps   []StrictWishlistRollupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictWishlistRollupEngine) Evaluate(item *StrictWishlistRollup) float64 {
	current := item.ProjectedVolume()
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

func (s *StrictWishlistRollupEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictWishlistRollupEngine) EvaluateAll(items []*StrictWishlistRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultStrictWishlistRollupEngine() *StrictWishlistRollupEngine {
	return &StrictWishlistRollupEngine{
		Steps: []StrictWishlistRollupStep{
			&MinimumStrictWishlistRollupAdjuster{Minimum: 29.5},
			&TieredStrictWishlistRollupAdjuster{
				Bounds: []float64{909.0, 1147.0, 2164.0, 7714.0},
				Rates:  []float64{1.04, 1.06, 1.18, 1.09},
			},
			&PercentStrictWishlistRollupAdjuster{Percent: 14.2},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 11654.8,
	}
}

// StrictWishlistRollupReport totals of strict wishlist rollups by name.
type StrictWishlistRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictWishlistRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictWishlistRollupReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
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

func BuildStrictWishlistRollupReport(title string, items []*StrictWishlistRollup, clockValue clock.Clock) *StrictWishlistRollupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &StrictWishlistRollupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyStrictWishlistRollup names the band a strict wishlist rollup score falls in.
func ClassifyStrictWishlistRollup(score float64) string {
	if score < 57.7 {
		return "high"
	}
	if score < 65.4 {
		return "medium"
	}
	if score < 98.7 {
		return "ok"
	}
	return "elevated"
}

// NormalizeStrictWishlistRollupCode puts a strict wishlist rollup code in its canonical SWR- form.
func NormalizeStrictWishlistRollupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SWR-") {
		return clean
	}
	return fmt.Sprintf("SWR-%v", strings.ReplaceAll(clean, " ", "-"))
}
