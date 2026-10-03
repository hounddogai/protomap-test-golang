package snapshot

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

// PriceLadderPlanStatus where a price ladder plan is in its life cycle.
type PriceLadderPlanStatus string

const (
	PriceLadderPlanStatusNew     PriceLadderPlanStatus = "new"
	PriceLadderPlanStatusQueued  PriceLadderPlanStatus = "queued"
	PriceLadderPlanStatusRunning PriceLadderPlanStatus = "running"
	PriceLadderPlanStatusDone    PriceLadderPlanStatus = "done"
	PriceLadderPlanStatusFailed  PriceLadderPlanStatus = "failed"
)

// PriceLadderPlan is a price ladder plan. Its code is unique within a tenant.
type PriceLadderPlan struct {
	Code     string
	Title    string
	Country  string
	Rate     float64
	Visible  bool
	Source   string
	Currency string
	OwnerID  string
	Score    float64
	Status   PriceLadderPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderPlan) IsTerminal() bool {
	switch p.Status {
	case PriceLadderPlanStatusFailed:
		return true
	}
	return false
}

func (p *PriceLadderPlan) CanMoveTo(next PriceLadderPlanStatus) bool {
	switch p.Status {
	case PriceLadderPlanStatusNew:
		switch next {
		case PriceLadderPlanStatusQueued, PriceLadderPlanStatusFailed:
			return true
		}
		return false
	case PriceLadderPlanStatusQueued:
		switch next {
		case PriceLadderPlanStatusRunning, PriceLadderPlanStatusDone:
			return true
		}
		return false
	case PriceLadderPlanStatusRunning:
		return next == PriceLadderPlanStatusFailed
	case PriceLadderPlanStatusDone:
		switch next {
		case PriceLadderPlanStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PriceLadderPlan) MoveTo(next PriceLadderPlanStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder plan %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceLadderPlan) Label() string {
	return fmt.Sprintf("%v %v", "price ladder plan", p.Code)
}

func (p *PriceLadderPlan) ProjectedExposure() float64 {
	return math.Round((p.Score-p.Rate)*100) / 100
}

func (p *PriceLadderPlan) Copy() *PriceLadderPlan {
	return &PriceLadderPlan{
		Code:     p.Code,
		Title:    p.Title,
		Country:  p.Country,
		Rate:     p.Rate,
		Visible:  p.Visible,
		Source:   p.Source,
		Currency: p.Currency,
		OwnerID:  p.OwnerID,
		Score:    p.Score,
		Status:   p.Status,
	}
}

func (p *PriceLadderPlan) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPriceLadderPlan starts a price ladder plan in status new.
func NewPriceLadderPlan(code string, title string) *PriceLadderPlan {
	return &PriceLadderPlan{
		Code:     code,
		Title:    title,
		Country:  "",
		Rate:     0.0,
		Visible:  false,
		Source:   "",
		Currency: "",
		OwnerID:  "",
		Score:    0.0,
		Status:   PriceLadderPlanStatusNew,
	}
}

// PriceLadderPlanRule is a rule a price ladder plan must pass. Check returns its problems, or none.
type PriceLadderPlanRule interface {
	Check(item *PriceLadderPlan) []string
}

type PriceLadderPlanCodePrefixRule struct {
	Prefix string
}

var _ PriceLadderPlanRule = (*PriceLadderPlanCodePrefixRule)(nil)

func (p *PriceLadderPlanCodePrefixRule) Check(item *PriceLadderPlan) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PriceLadderPlanRequiredCountryRule struct {
	Message string
}

var _ PriceLadderPlanRule = (*PriceLadderPlanRequiredCountryRule)(nil)

func (p *PriceLadderPlanRequiredCountryRule) Check(item *PriceLadderPlan) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderPlanScoreRangeRule struct {
	Min float64
	Max float64
}

var _ PriceLadderPlanRule = (*PriceLadderPlanScoreRangeRule)(nil)

func (p *PriceLadderPlanScoreRangeRule) Check(item *PriceLadderPlan) []string {
	value := item.Score
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PriceLadderPlanValidator runs every rule of a price ladder plan.
type PriceLadderPlanValidator struct {
	Rules []PriceLadderPlanRule
}

func (p *PriceLadderPlanValidator) Validate(item *PriceLadderPlan) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceLadderPlanValidator) RequireValid(item *PriceLadderPlan) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderPlanValidator) ValidateAll(items []*PriceLadderPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderPlanValidator() *PriceLadderPlanValidator {
	return &PriceLadderPlanValidator{
		Rules: []PriceLadderPlanRule{
			&PriceLadderPlanCodePrefixRule{Prefix: "X"},
			&PriceLadderPlanRequiredCountryRule{Message: "price ladder plan needs an entry"},
			&PriceLadderPlanScoreRangeRule{Min: 5.2, Max: 4430.6},
		},
	}
}

// PriceLadderPlanStore keeps price ladder plans by code.
type PriceLadderPlanStore interface {
	Find(code string) (*PriceLadderPlan, bool)
	Save(item *PriceLadderPlan)
	Remove(code string) bool
	List() []*PriceLadderPlan
}

// MemoryPriceLadderPlanStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderPlanStore struct {
	Items map[string]*PriceLadderPlan
	Order []string
}

var _ PriceLadderPlanStore = (*MemoryPriceLadderPlanStore)(nil)

func (m *MemoryPriceLadderPlanStore) Find(code string) (*PriceLadderPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderPlanStore) Save(item *PriceLadderPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderPlanStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderPlanStore) List() []*PriceLadderPlan {
	out := []*PriceLadderPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderPlanStore() PriceLadderPlanStore {
	return &MemoryPriceLadderPlanStore{Items: map[string]*PriceLadderPlan{}, Order: []string{}}
}

// CachedPriceLadderPlanStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderPlanStore struct {
	Inner  PriceLadderPlanStore
	Cache  *cache.TTLCache[*PriceLadderPlan]
	Hits   int
	Misses int
}

var _ PriceLadderPlanStore = (*CachedPriceLadderPlanStore)(nil)

func (c *CachedPriceLadderPlanStore) Find(code string) (*PriceLadderPlan, bool) {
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

func (c *CachedPriceLadderPlanStore) Save(item *PriceLadderPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderPlanStore) List() []*PriceLadderPlan {
	return c.Inner.List()
}

func NewCachedPriceLadderPlanStore(inner PriceLadderPlanStore, ttl int, clockValue clock.Clock) PriceLadderPlanStore {
	return &CachedPriceLadderPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderPlan](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderPlanQuery selects price ladder plans. Empty fields match all.
type PriceLadderPlanQuery struct {
	Country  string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (p *PriceLadderPlanQuery) Matches(item *PriceLadderPlan) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.Rate < p.MinRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceLadderPlanQuery) Apply(items []*PriceLadderPlan) []*PriceLadderPlan {
	matched := collections.Filter(items, func(candidate *PriceLadderPlan) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderPlans(store PriceLadderPlanStore, query *PriceLadderPlanQuery) []*PriceLadderPlan {
	return query.Apply(store.List())
}

// PriceLadderPlanReport totals of price ladder plans by country.
type PriceLadderPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceLadderPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceLadderPlanReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"country", "count", "total", "share"})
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

func BuildPriceLadderPlanReport(title string, items []*PriceLadderPlan, clockValue clock.Clock) *PriceLadderPlanReport {
	groups := collections.GroupBy(items, func(entry *PriceLadderPlan) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceLadderPlan) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceLadderPlanReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func PriceLadderPlanSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func MergePriceLadderPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
