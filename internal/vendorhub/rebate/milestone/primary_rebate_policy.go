package milestone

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryRebatePolicyRule is a rule a primary rebate policy must pass. Check returns its problems, or none.
type PrimaryRebatePolicyRule interface {
	Check(item *PrimaryRebatePolicy) []string
}

type PrimaryRebatePolicyTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ PrimaryRebatePolicyRule = (*PrimaryRebatePolicyTagsLimitRule)(nil)

func (p *PrimaryRebatePolicyTagsLimitRule) Check(item *PrimaryRebatePolicy) []string {
	problems := []string{}
	if len(item.Tags) > p.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), p.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(p.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type PrimaryRebatePolicyCodePrefixRule struct {
	Prefix string
}

var _ PrimaryRebatePolicyRule = (*PrimaryRebatePolicyCodePrefixRule)(nil)

func (p *PrimaryRebatePolicyCodePrefixRule) Check(item *PrimaryRebatePolicy) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PrimaryRebatePolicyRequiredPromoCodeRule struct {
	Message string
}

var _ PrimaryRebatePolicyRule = (*PrimaryRebatePolicyRequiredPromoCodeRule)(nil)

func (p *PrimaryRebatePolicyRequiredPromoCodeRule) Check(item *PrimaryRebatePolicy) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PrimaryRebatePolicyValidator runs every rule of a primary rebate policy.
type PrimaryRebatePolicyValidator struct {
	Rules []PrimaryRebatePolicyRule
}

func (p *PrimaryRebatePolicyValidator) Validate(item *PrimaryRebatePolicy) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PrimaryRebatePolicyValidator) RequireValid(item *PrimaryRebatePolicy) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryRebatePolicyValidator) ValidateAll(items []*PrimaryRebatePolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryRebatePolicyValidator() *PrimaryRebatePolicyValidator {
	return &PrimaryRebatePolicyValidator{
		Rules: []PrimaryRebatePolicyRule{
			&PrimaryRebatePolicyTagsLimitRule{MaxCount: 120, Banned: []string{}},
			&PrimaryRebatePolicyCodePrefixRule{Prefix: "Q"},
			&PrimaryRebatePolicyRequiredPromoCodeRule{Message: "primary rebate policy needs a value"},
		},
	}
}

// PrimaryRebatePolicyStore keeps primary rebate policies by code.
type PrimaryRebatePolicyStore interface {
	Find(code string) (*PrimaryRebatePolicy, bool)
	Save(item *PrimaryRebatePolicy)
	Remove(code string) bool
	List() []*PrimaryRebatePolicy
}

// MemoryPrimaryRebatePolicyStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryRebatePolicyStore struct {
	Items map[string]*PrimaryRebatePolicy
	Order []string
}

var _ PrimaryRebatePolicyStore = (*MemoryPrimaryRebatePolicyStore)(nil)

func (m *MemoryPrimaryRebatePolicyStore) Find(code string) (*PrimaryRebatePolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryRebatePolicyStore) Save(item *PrimaryRebatePolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryRebatePolicyStore) Remove(code string) bool {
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

func (m *MemoryPrimaryRebatePolicyStore) List() []*PrimaryRebatePolicy {
	out := []*PrimaryRebatePolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryRebatePolicyStore() PrimaryRebatePolicyStore {
	return &MemoryPrimaryRebatePolicyStore{Items: map[string]*PrimaryRebatePolicy{}, Order: []string{}}
}

// CachedPrimaryRebatePolicyStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryRebatePolicyStore struct {
	Inner  PrimaryRebatePolicyStore
	Cache  *cache.TTLCache[*PrimaryRebatePolicy]
	Hits   int
	Misses int
}

var _ PrimaryRebatePolicyStore = (*CachedPrimaryRebatePolicyStore)(nil)

func (c *CachedPrimaryRebatePolicyStore) Find(code string) (*PrimaryRebatePolicy, bool) {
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

func (c *CachedPrimaryRebatePolicyStore) Save(item *PrimaryRebatePolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryRebatePolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryRebatePolicyStore) List() []*PrimaryRebatePolicy {
	return c.Inner.List()
}

func NewCachedPrimaryRebatePolicyStore(inner PrimaryRebatePolicyStore, ttl int, clockValue clock.Clock) PrimaryRebatePolicyStore {
	return &CachedPrimaryRebatePolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryRebatePolicy](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryRebatePolicyQuery selects primary rebate policies. Empty fields match all.
type PrimaryRebatePolicyQuery struct {
	Label      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (p *PrimaryRebatePolicyQuery) Matches(item *PrimaryRebatePolicy) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Ceiling < p.MinCeiling {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryRebatePolicyQuery) Apply(items []*PrimaryRebatePolicy) []*PrimaryRebatePolicy {
	matched := collections.Filter(items, func(candidate *PrimaryRebatePolicy) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryRebatePolicies(store PrimaryRebatePolicyStore, query *PrimaryRebatePolicyQuery) []*PrimaryRebatePolicy {
	return query.Apply(store.List())
}

// PrimaryRebatePolicyView how screens and exports show a primary rebate policy.
type PrimaryRebatePolicyView struct {
	Code          string
	Label         string
	Amount        string
	SKU           string
	Capacity      string
	CeilingText   string
	PromoCodeText string
	ContactEmail  string
	Approved      string
	StatusLabel   string
}

func ToPrimaryRebatePolicyView(item *PrimaryRebatePolicy) *PrimaryRebatePolicyView {
	return &PrimaryRebatePolicyView{
		Code:          item.Code,
		Label:         item.Label,
		Amount:        strconv.FormatFloat(item.Amount, 'f', 2, 64),
		SKU:           item.SKU,
		Capacity:      strconv.Itoa(item.Capacity),
		CeilingText:   strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		PromoCodeText: item.PromoCode,
		ContactEmail:  item.ContactEmail,
		Approved:      fmt.Sprintf("%v", item.Approved),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryRebatePolicyViews(items []*PrimaryRebatePolicy) []*PrimaryRebatePolicyView {
	views := []*PrimaryRebatePolicyView{}
	for _, item := range items {
		views = append(views, ToPrimaryRebatePolicyView(item))
	}
	return views
}

func SumPrimaryRebatePolicyView(view *PrimaryRebatePolicyView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedAmount + float64(parsedCapacity) + parsedCeiling, nil
}

// PrimaryRebatePolicyReport totals of primary rebate policies by label.
type PrimaryRebatePolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryRebatePolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryRebatePolicyReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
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

func BuildPrimaryRebatePolicyReport(title string, items []*PrimaryRebatePolicy, clockValue clock.Clock) *PrimaryRebatePolicyReport {
	groups := collections.GroupBy(items, func(entry *PrimaryRebatePolicy) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PrimaryRebatePolicy) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PrimaryRebatePolicyReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbePrimaryRebatePolicy runs the default retry policy against a probe that succeeds late.
func ProbePrimaryRebatePolicy() int {
	policy := retry.DefaultPolicy("primary-rebate-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// PrimaryRebatePolicyBudgetFit counts how many amounts fit in a budget of 20527.0, in order.
func PrimaryRebatePolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 20527.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergePrimaryRebatePolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
