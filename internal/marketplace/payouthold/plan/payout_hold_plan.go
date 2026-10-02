// Package plan holds the payout hold plan records of marketplace's payout hold work, and the rules, stores,
// and calculations around them.
package plan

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

// PayoutHoldPlanStatus where a payout hold plan is in its life cycle.
type PayoutHoldPlanStatus string

const (
	PayoutHoldPlanStatusCreated   PayoutHoldPlanStatus = "created"
	PayoutHoldPlanStatusValidated PayoutHoldPlanStatus = "validated"
	PayoutHoldPlanStatusPublished PayoutHoldPlanStatus = "published"
	PayoutHoldPlanStatusRetired   PayoutHoldPlanStatus = "retired"
)

// PayoutHoldPlan is the record of a payout hold plan and its current status.
type PayoutHoldPlan struct {
	Code         string
	Name         string
	MarginRate   float64
	ContactEmail string
	Visible      bool
	Priority     int
	Rate         float64
	Segment      string
	Pinned       bool
	BasketSize   int
	Approved     bool
	Status       PayoutHoldPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldPlan) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldPlanStatusRetired:
		return true
	}
	return false
}

func (p *PayoutHoldPlan) CanMoveTo(next PayoutHoldPlanStatus) bool {
	switch p.Status {
	case PayoutHoldPlanStatusCreated:
		return next == PayoutHoldPlanStatusValidated
	case PayoutHoldPlanStatusValidated:
		switch next {
		case PayoutHoldPlanStatusPublished, PayoutHoldPlanStatusRetired:
			return true
		}
		return false
	case PayoutHoldPlanStatusPublished:
		switch next {
		case PayoutHoldPlanStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PayoutHoldPlan) MoveTo(next PayoutHoldPlanStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold plan %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PayoutHoldPlan) Label() string {
	return fmt.Sprintf("%v %v", "payout hold plan", p.Code)
}

func (p *PayoutHoldPlan) ProjectedLoad() float64 {
	return math.Round(p.MarginRate*float64(p.Priority)*100) / 100
}

func (p *PayoutHoldPlan) Copy() *PayoutHoldPlan {
	return &PayoutHoldPlan{
		Code:         p.Code,
		Name:         p.Name,
		MarginRate:   p.MarginRate,
		ContactEmail: p.ContactEmail,
		Visible:      p.Visible,
		Priority:     p.Priority,
		Rate:         p.Rate,
		Segment:      p.Segment,
		Pinned:       p.Pinned,
		BasketSize:   p.BasketSize,
		Approved:     p.Approved,
		Status:       p.Status,
	}
}

func (p *PayoutHoldPlan) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPayoutHoldPlan starts a payout hold plan in status created.
func NewPayoutHoldPlan(code string, name string) *PayoutHoldPlan {
	return &PayoutHoldPlan{
		Code:         code,
		Name:         name,
		MarginRate:   0.0,
		ContactEmail: "",
		Visible:      false,
		Priority:     0,
		Rate:         0.0,
		Segment:      "",
		Pinned:       false,
		BasketSize:   0,
		Approved:     false,
		Status:       PayoutHoldPlanStatusCreated,
	}
}

// PayoutHoldPlanRule is a rule a payout hold plan must pass. Check returns its problems, or none.
type PayoutHoldPlanRule interface {
	Check(item *PayoutHoldPlan) []string
}

type PayoutHoldPlanCodeLengthRule struct {
	MaxLength int
}

var _ PayoutHoldPlanRule = (*PayoutHoldPlanCodeLengthRule)(nil)

func (p *PayoutHoldPlanCodeLengthRule) Check(item *PayoutHoldPlan) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldPlanCodePrefixRule struct {
	Prefix string
}

var _ PayoutHoldPlanRule = (*PayoutHoldPlanCodePrefixRule)(nil)

func (p *PayoutHoldPlanCodePrefixRule) Check(item *PayoutHoldPlan) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PayoutHoldPlanBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ PayoutHoldPlanRule = (*PayoutHoldPlanBasketSizeRangeRule)(nil)

func (p *PayoutHoldPlanBasketSizeRangeRule) Check(item *PayoutHoldPlan) []string {
	value := item.BasketSize
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PayoutHoldPlanContactEmailLengthRule struct {
	MaxLength int
}

var _ PayoutHoldPlanRule = (*PayoutHoldPlanContactEmailLengthRule)(nil)

func (p *PayoutHoldPlanContactEmailLengthRule) Check(item *PayoutHoldPlan) []string {
	size := len(item.ContactEmail)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PayoutHoldPlanValidator runs every rule of a payout hold plan.
type PayoutHoldPlanValidator struct {
	Rules []PayoutHoldPlanRule
}

func (p *PayoutHoldPlanValidator) Validate(item *PayoutHoldPlan) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PayoutHoldPlanValidator) RequireValid(item *PayoutHoldPlan) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldPlanValidator) ValidateAll(items []*PayoutHoldPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldPlanValidator() *PayoutHoldPlanValidator {
	return &PayoutHoldPlanValidator{
		Rules: []PayoutHoldPlanRule{
			&PayoutHoldPlanCodeLengthRule{MaxLength: 1000},
			&PayoutHoldPlanCodePrefixRule{Prefix: "ACM"},
			&PayoutHoldPlanBasketSizeRangeRule{Min: 80, Max: 3600},
			&PayoutHoldPlanContactEmailLengthRule{MaxLength: 1000},
		},
	}
}

// PayoutHoldPlanStore keeps payout hold plans by code.
type PayoutHoldPlanStore interface {
	Find(code string) (*PayoutHoldPlan, bool)
	Save(item *PayoutHoldPlan)
	Remove(code string) bool
	List() []*PayoutHoldPlan
}

// MemoryPayoutHoldPlanStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldPlanStore struct {
	Items map[string]*PayoutHoldPlan
	Order []string
}

var _ PayoutHoldPlanStore = (*MemoryPayoutHoldPlanStore)(nil)

func (m *MemoryPayoutHoldPlanStore) Find(code string) (*PayoutHoldPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldPlanStore) Save(item *PayoutHoldPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldPlanStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldPlanStore) List() []*PayoutHoldPlan {
	out := []*PayoutHoldPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldPlanStore() PayoutHoldPlanStore {
	return &MemoryPayoutHoldPlanStore{Items: map[string]*PayoutHoldPlan{}, Order: []string{}}
}

// CachedPayoutHoldPlanStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldPlanStore struct {
	Inner  PayoutHoldPlanStore
	Cache  *cache.TTLCache[*PayoutHoldPlan]
	Hits   int
	Misses int
}

var _ PayoutHoldPlanStore = (*CachedPayoutHoldPlanStore)(nil)

func (c *CachedPayoutHoldPlanStore) Find(code string) (*PayoutHoldPlan, bool) {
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

func (c *CachedPayoutHoldPlanStore) Save(item *PayoutHoldPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldPlanStore) List() []*PayoutHoldPlan {
	return c.Inner.List()
}

func NewCachedPayoutHoldPlanStore(inner PayoutHoldPlanStore, ttl int, clockValue clock.Clock) PayoutHoldPlanStore {
	return &CachedPayoutHoldPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldPlan](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldPlanQuery selects payout hold plans. Empty fields match all.
type PayoutHoldPlanQuery struct {
	Segment       string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (p *PayoutHoldPlanQuery) Matches(item *PayoutHoldPlan) bool {
	if p.Segment != "" && text.Normalize(item.Segment) != text.Normalize(p.Segment) {
		return false
	}
	if item.BasketSize < p.MinBasketSize {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldPlanQuery) Apply(items []*PayoutHoldPlan) []*PayoutHoldPlan {
	matched := collections.Filter(items, func(candidate *PayoutHoldPlan) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldPlans(store PayoutHoldPlanStore, query *PayoutHoldPlanQuery) []*PayoutHoldPlan {
	return query.Apply(store.List())
}

// PayoutHoldPlanReport totals of payout hold plans by segment.
type PayoutHoldPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PayoutHoldPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PayoutHoldPlanReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"segment", "count", "total", "share"})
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

func BuildPayoutHoldPlanReport(title string, items []*PayoutHoldPlan, clockValue clock.Clock) *PayoutHoldPlanReport {
	groups := collections.GroupBy(items, func(entry *PayoutHoldPlan) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PayoutHoldPlan) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PayoutHoldPlanReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PayoutHoldPlanCoordinator moves payout hold plans through their life cycle and keeps a journal of what it
// did.
type PayoutHoldPlanCoordinator struct {
	Store     PayoutHoldPlanStore
	Validator *PayoutHoldPlanValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PayoutHoldPlanCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PayoutHoldPlanCoordinator) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold plan %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PayoutHoldPlanStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PayoutHoldPlanCoordinator) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold plan %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PayoutHoldPlanStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PayoutHoldPlanCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPayoutHoldPlanCoordinator(store PayoutHoldPlanStore, clockValue clock.Clock) *PayoutHoldPlanCoordinator {
	return &PayoutHoldPlanCoordinator{
		Store:     store,
		Validator: DefaultPayoutHoldPlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbePayoutHoldPlan runs the default retry policy against a probe that succeeds late.
func ProbePayoutHoldPlan() int {
	policy := retry.DefaultPolicy("payout-hold-plan")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizePayoutHoldPlanCode puts a payout hold plan code in its canonical PHP- form.
func NormalizePayoutHoldPlanCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PHP-") {
		return clean
	}
	return fmt.Sprintf("PHP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergePayoutHoldPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
