// Package budget holds the payout hold budget records of marketplace's payout hold work, and the rules,
// stores, and calculations around them.
package budget

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PayoutHoldBudgetStatus where a payout hold budget is in its life cycle.
type PayoutHoldBudgetStatus string

const (
	PayoutHoldBudgetStatusIdle     PayoutHoldBudgetStatus = "idle"
	PayoutHoldBudgetStatusWarming  PayoutHoldBudgetStatus = "warming"
	PayoutHoldBudgetStatusReady    PayoutHoldBudgetStatus = "ready"
	PayoutHoldBudgetStatusDraining PayoutHoldBudgetStatus = "draining"
	PayoutHoldBudgetStatusStopped  PayoutHoldBudgetStatus = "stopped"
)

// PayoutHoldBudget is a payout hold budget. Its code is unique within a tenant.
type PayoutHoldBudget struct {
	Code      string
	Label     string
	PromoCode string
	Locale    string
	Currency  string
	EndsAt    int
	Status    PayoutHoldBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldBudget) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldBudgetStatusStopped:
		return true
	}
	return false
}

func (p *PayoutHoldBudget) CanMoveTo(next PayoutHoldBudgetStatus) bool {
	switch p.Status {
	case PayoutHoldBudgetStatusIdle:
		switch next {
		case PayoutHoldBudgetStatusReady:
			return true
		}
		return false
	case PayoutHoldBudgetStatusWarming:
		switch next {
		case PayoutHoldBudgetStatusReady:
			return true
		}
		return false
	case PayoutHoldBudgetStatusReady:
		return next == PayoutHoldBudgetStatusDraining
	case PayoutHoldBudgetStatusDraining:
		return next == PayoutHoldBudgetStatusStopped
	}
	return false
}

func (p *PayoutHoldBudget) MoveTo(next PayoutHoldBudgetStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold budget %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PayoutHoldBudget) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PayoutHoldBudget) MeasuredValue() float64 {
	return float64(p.EndsAt)
}

func (p *PayoutHoldBudget) Copy() *PayoutHoldBudget {
	return &PayoutHoldBudget{
		Code:      p.Code,
		Label:     p.Label,
		PromoCode: p.PromoCode,
		Locale:    p.Locale,
		Currency:  p.Currency,
		EndsAt:    p.EndsAt,
		Status:    p.Status,
	}
}

func (p *PayoutHoldBudget) GroupKey() string {
	return text.Normalize(p.Locale)
}

// NewPayoutHoldBudget starts a payout hold budget in status idle.
func NewPayoutHoldBudget(code string, label string) *PayoutHoldBudget {
	return &PayoutHoldBudget{
		Code:      code,
		Label:     label,
		PromoCode: "",
		Locale:    "",
		Currency:  "",
		EndsAt:    0,
		Status:    PayoutHoldBudgetStatusIdle,
	}
}

// PayoutHoldBudgetRule is a rule a payout hold budget must pass. Check returns its problems, or none.
type PayoutHoldBudgetRule interface {
	Check(item *PayoutHoldBudget) []string
}

type PayoutHoldBudgetRequiredCodeRule struct {
	Message string
}

var _ PayoutHoldBudgetRule = (*PayoutHoldBudgetRequiredCodeRule)(nil)

func (p *PayoutHoldBudgetRequiredCodeRule) Check(item *PayoutHoldBudget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldBudgetEndsAtRangeRule struct {
	Min int
	Max int
}

var _ PayoutHoldBudgetRule = (*PayoutHoldBudgetEndsAtRangeRule)(nil)

func (p *PayoutHoldBudgetEndsAtRangeRule) Check(item *PayoutHoldBudget) []string {
	value := item.EndsAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PayoutHoldBudgetLabelLengthRule struct {
	MaxLength int
}

var _ PayoutHoldBudgetRule = (*PayoutHoldBudgetLabelLengthRule)(nil)

func (p *PayoutHoldBudgetLabelLengthRule) Check(item *PayoutHoldBudget) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PayoutHoldBudgetValidator runs every rule of a payout hold budget.
type PayoutHoldBudgetValidator struct {
	Rules []PayoutHoldBudgetRule
}

func (p *PayoutHoldBudgetValidator) Validate(item *PayoutHoldBudget) []string {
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

func (p *PayoutHoldBudgetValidator) RequireValid(item *PayoutHoldBudget) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldBudgetValidator) ValidateAll(items []*PayoutHoldBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldBudgetValidator() *PayoutHoldBudgetValidator {
	return &PayoutHoldBudgetValidator{
		Rules: []PayoutHoldBudgetRule{
			&PayoutHoldBudgetRequiredCodeRule{Message: "payout hold budget needs a value"},
			&PayoutHoldBudgetEndsAtRangeRule{Min: 64, Max: 80},
			&PayoutHoldBudgetLabelLengthRule{MaxLength: 86400},
		},
	}
}

// PayoutHoldBudgetStore keeps payout hold budgets by code.
type PayoutHoldBudgetStore interface {
	Find(code string) (*PayoutHoldBudget, bool)
	Save(item *PayoutHoldBudget)
	Remove(code string) bool
	List() []*PayoutHoldBudget
}

// MemoryPayoutHoldBudgetStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldBudgetStore struct {
	Items map[string]*PayoutHoldBudget
	Order []string
}

var _ PayoutHoldBudgetStore = (*MemoryPayoutHoldBudgetStore)(nil)

func (m *MemoryPayoutHoldBudgetStore) Find(code string) (*PayoutHoldBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldBudgetStore) Save(item *PayoutHoldBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldBudgetStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldBudgetStore) List() []*PayoutHoldBudget {
	out := []*PayoutHoldBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldBudgetStore() PayoutHoldBudgetStore {
	return &MemoryPayoutHoldBudgetStore{Items: map[string]*PayoutHoldBudget{}, Order: []string{}}
}

// CachedPayoutHoldBudgetStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldBudgetStore struct {
	Inner  PayoutHoldBudgetStore
	Cache  *cache.TTLCache[*PayoutHoldBudget]
	Hits   int
	Misses int
}

var _ PayoutHoldBudgetStore = (*CachedPayoutHoldBudgetStore)(nil)

func (c *CachedPayoutHoldBudgetStore) Find(code string) (*PayoutHoldBudget, bool) {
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

func (c *CachedPayoutHoldBudgetStore) Save(item *PayoutHoldBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldBudgetStore) List() []*PayoutHoldBudget {
	return c.Inner.List()
}

func NewCachedPayoutHoldBudgetStore(inner PayoutHoldBudgetStore, ttl int, clockValue clock.Clock) PayoutHoldBudgetStore {
	return &CachedPayoutHoldBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldBudget](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldBudgetQuery selects payout hold budgets. Empty fields match all.
type PayoutHoldBudgetQuery struct {
	Locale    string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (p *PayoutHoldBudgetQuery) Matches(item *PayoutHoldBudget) bool {
	if p.Locale != "" && text.Normalize(item.Locale) != text.Normalize(p.Locale) {
		return false
	}
	if item.EndsAt < p.MinEndsAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldBudgetQuery) Apply(items []*PayoutHoldBudget) []*PayoutHoldBudget {
	matched := collections.Filter(items, func(candidate *PayoutHoldBudget) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldBudgets(store PayoutHoldBudgetStore, query *PayoutHoldBudgetQuery) []*PayoutHoldBudget {
	return query.Apply(store.List())
}

// PayoutHoldBudgetView how screens and exports show a payout hold budget.
type PayoutHoldBudgetView struct {
	CodeText    string
	Label       string
	PromoCode   string
	Locale      string
	Currency    string
	EndsAtText  string
	StatusLabel string
}

func ToPayoutHoldBudgetView(item *PayoutHoldBudget) *PayoutHoldBudgetView {
	return &PayoutHoldBudgetView{
		CodeText:    item.Code,
		Label:       item.Label,
		PromoCode:   item.PromoCode,
		Locale:      item.Locale,
		Currency:    item.Currency,
		EndsAtText:  strconv.Itoa(item.EndsAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPayoutHoldBudgetViews(items []*PayoutHoldBudget) []*PayoutHoldBudgetView {
	views := []*PayoutHoldBudgetView{}
	for _, item := range items {
		views = append(views, ToPayoutHoldBudgetView(item))
	}
	return views
}

func SumPayoutHoldBudgetView(view *PayoutHoldBudgetView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedEndsAt), nil
}

// PayoutHoldBudgetReport totals of payout hold budgets by locale.
type PayoutHoldBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PayoutHoldBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PayoutHoldBudgetReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"locale", "count", "total", "share"})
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

func BuildPayoutHoldBudgetReport(title string, items []*PayoutHoldBudget, clockValue clock.Clock) *PayoutHoldBudgetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &PayoutHoldBudgetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizePayoutHoldBudgetCode puts a payout hold budget code in its canonical PHB- form.
func NormalizePayoutHoldBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PHB-") {
		return clean
	}
	return fmt.Sprintf("PHB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbePayoutHoldBudget runs the default retry policy against a probe that succeeds late.
func ProbePayoutHoldBudget() int {
	policy := retry.DefaultPolicy("payout-hold-budget")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PayoutHoldBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

// ClassifyPayoutHoldBudget names the band a payout hold budget score falls in.
func ClassifyPayoutHoldBudget(score float64) string {
	if score < 22.0 {
		return "ok"
	}
	if score < 50.8 {
		return "high"
	}
	if score < 96.0 {
		return "low"
	}
	return "elevated"
}
