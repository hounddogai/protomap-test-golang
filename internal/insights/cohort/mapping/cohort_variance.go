package mapping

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

// CohortVarianceStatus where a cohort variance is in its life cycle.
type CohortVarianceStatus string

const (
	CohortVarianceStatusPlanned    CohortVarianceStatus = "planned"
	CohortVarianceStatusScheduled  CohortVarianceStatus = "scheduled"
	CohortVarianceStatusInProgress CohortVarianceStatus = "in_progress"
	CohortVarianceStatusCompleted  CohortVarianceStatus = "completed"
	CohortVarianceStatusCancelled  CohortVarianceStatus = "cancelled"
)

// CohortVariance is the record of a cohort variance and its current status.
type CohortVariance struct {
	Code      string
	Name      string
	Minimum   float64
	CreatedAt int
	Unit      string
	Timezone  string
	Version   int
	Status    CohortVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortVariance) IsTerminal() bool {
	switch c.Status {
	case CohortVarianceStatusCancelled:
		return true
	}
	return false
}

func (c *CohortVariance) CanMoveTo(next CohortVarianceStatus) bool {
	switch c.Status {
	case CohortVarianceStatusPlanned:
		return next == CohortVarianceStatusInProgress
	case CohortVarianceStatusScheduled:
		return next == CohortVarianceStatusCompleted
	case CohortVarianceStatusInProgress:
		switch next {
		case CohortVarianceStatusCompleted:
			return true
		}
		return false
	case CohortVarianceStatusCompleted:
		switch next {
		case CohortVarianceStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CohortVariance) MoveTo(next CohortVarianceStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort variance %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.CreatedAt = int(time.Now().Unix())
	c.Version += 1
	return nil
}

func (c *CohortVariance) Label() string {
	return fmt.Sprintf("%v %v", "cohort variance", c.Code)
}

func (c *CohortVariance) AdjustedValue() float64 {
	return math.Round((c.Minimum-float64(c.Version))*100) / 100
}

func (c *CohortVariance) Copy() *CohortVariance {
	return &CohortVariance{
		Code:      c.Code,
		Name:      c.Name,
		Minimum:   c.Minimum,
		CreatedAt: c.CreatedAt,
		Unit:      c.Unit,
		Timezone:  c.Timezone,
		Version:   c.Version,
		Status:    c.Status,
	}
}

func (c *CohortVariance) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCohortVariance starts a cohort variance in status planned.
func NewCohortVariance(code string, name string) *CohortVariance {
	return &CohortVariance{
		Code:      code,
		Name:      name,
		Minimum:   0.0,
		CreatedAt: 0,
		Unit:      "",
		Timezone:  "",
		Version:   0,
		Status:    CohortVarianceStatusPlanned,
	}
}

// CohortVarianceRule is a rule a cohort variance must pass. Check returns its problems, or none.
type CohortVarianceRule interface {
	Check(item *CohortVariance) []string
}

type CohortVarianceTimezoneLengthRule struct {
	MaxLength int
}

var _ CohortVarianceRule = (*CohortVarianceTimezoneLengthRule)(nil)

func (c *CohortVarianceTimezoneLengthRule) Check(item *CohortVariance) []string {
	size := len(item.Timezone)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortVarianceAllowedTimezoneRule struct {
	Allowed []string
}

var _ CohortVarianceRule = (*CohortVarianceAllowedTimezoneRule)(nil)

func (c *CohortVarianceAllowedTimezoneRule) Check(item *CohortVariance) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Timezone)) {
		return []string{fmt.Sprintf("timezone %v is not allowed", item.Timezone)}
	}
	return []string{}
}

type CohortVarianceRequiredUnitRule struct {
	Message string
}

var _ CohortVarianceRule = (*CohortVarianceRequiredUnitRule)(nil)

func (c *CohortVarianceRequiredUnitRule) Check(item *CohortVariance) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortVarianceVersionRangeRule struct {
	Min int
	Max int
}

var _ CohortVarianceRule = (*CohortVarianceVersionRangeRule)(nil)

func (c *CohortVarianceVersionRangeRule) Check(item *CohortVariance) []string {
	value := item.Version
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, c.Max))
	}
	return problems
}

// CohortVarianceValidator runs every rule of a cohort variance.
type CohortVarianceValidator struct {
	Rules []CohortVarianceRule
}

func (c *CohortVarianceValidator) Validate(item *CohortVariance) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CohortVarianceValidator) RequireValid(item *CohortVariance) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortVarianceValidator) ValidateAll(items []*CohortVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortVarianceValidator() *CohortVarianceValidator {
	return &CohortVarianceValidator{
		Rules: []CohortVarianceRule{
			&CohortVarianceTimezoneLengthRule{MaxLength: 64},
			&CohortVarianceAllowedTimezoneRule{Allowed: []string{"adaptive", "seasonal", "default"}},
			&CohortVarianceRequiredUnitRule{Message: "cohort variance needs a value"},
			&CohortVarianceVersionRangeRule{Min: 255, Max: 3600},
		},
	}
}

// CohortVarianceStore keeps cohort variances by code.
type CohortVarianceStore interface {
	Find(code string) (*CohortVariance, bool)
	Save(item *CohortVariance)
	Remove(code string) bool
	List() []*CohortVariance
}

// MemoryCohortVarianceStore keeps records in memory, in the order they were first saved.
type MemoryCohortVarianceStore struct {
	Items map[string]*CohortVariance
	Order []string
}

var _ CohortVarianceStore = (*MemoryCohortVarianceStore)(nil)

func (m *MemoryCohortVarianceStore) Find(code string) (*CohortVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortVarianceStore) Save(item *CohortVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortVarianceStore) Remove(code string) bool {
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

func (m *MemoryCohortVarianceStore) List() []*CohortVariance {
	out := []*CohortVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortVarianceStore() CohortVarianceStore {
	return &MemoryCohortVarianceStore{Items: map[string]*CohortVariance{}, Order: []string{}}
}

// CachedCohortVarianceStore serves reads from a short-lived cache in front of another store.
type CachedCohortVarianceStore struct {
	Inner  CohortVarianceStore
	Cache  *cache.TTLCache[*CohortVariance]
	Hits   int
	Misses int
}

var _ CohortVarianceStore = (*CachedCohortVarianceStore)(nil)

func (c *CachedCohortVarianceStore) Find(code string) (*CohortVariance, bool) {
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

func (c *CachedCohortVarianceStore) Save(item *CohortVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortVarianceStore) List() []*CohortVariance {
	return c.Inner.List()
}

func NewCachedCohortVarianceStore(inner CohortVarianceStore, ttl int, clockValue clock.Clock) CohortVarianceStore {
	return &CachedCohortVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortVariance](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortVarianceQuery selects cohort variances. Empty fields match all.
type CohortVarianceQuery struct {
	Unit         string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (c *CohortVarianceQuery) Matches(item *CohortVariance) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
		return false
	}
	if item.CreatedAt < c.MinCreatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortVarianceQuery) Apply(items []*CohortVariance) []*CohortVariance {
	matched := collections.Filter(items, func(candidate *CohortVariance) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortVariances(store CohortVarianceStore, query *CohortVarianceQuery) []*CohortVariance {
	return query.Apply(store.List())
}

// CohortVarianceReport totals of cohort variances by unit.
type CohortVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CohortVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CohortVarianceReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCohortVarianceReport(title string, items []*CohortVariance, clockValue clock.Clock) *CohortVarianceReport {
	groups := collections.GroupBy(items, func(entry *CohortVariance) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CohortVariance) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &CohortVarianceReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyCohortVariance names the band a cohort variance score falls in.
func ClassifyCohortVariance(score float64) string {
	if score < 35.3 {
		return "high"
	}
	if score < 78.1 {
		return "minimal"
	}
	if score < 83.1 {
		return "low"
	}
	if score < 88.7 {
		return "critical"
	}
	return "watch"
}

// NormalizeCohortVarianceCode puts a cohort variance code in its canonical CV- form.
func NormalizeCohortVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CV-") {
		return clean
	}
	return fmt.Sprintf("CV-%v", strings.ReplaceAll(clean, " ", "-"))
}
