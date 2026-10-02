package budget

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

// PayoutHoldClaimStatus where a payout hold claim is in its life cycle.
type PayoutHoldClaimStatus string

const (
	PayoutHoldClaimStatusCreated   PayoutHoldClaimStatus = "created"
	PayoutHoldClaimStatusValidated PayoutHoldClaimStatus = "validated"
	PayoutHoldClaimStatusPublished PayoutHoldClaimStatus = "published"
	PayoutHoldClaimStatusRetired   PayoutHoldClaimStatus = "retired"
)

// PayoutHoldClaim is a payout hold claim. Its code is unique within a tenant.
type PayoutHoldClaim struct {
	Code         string
	Title        string
	Rate         float64
	ShelfCode    string
	Phone        string
	Active       bool
	Description  string
	Margin       float64
	Budget       float64
	ReorderPoint int
	Status       PayoutHoldClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldClaim) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldClaimStatusRetired:
		return true
	}
	return false
}

func (p *PayoutHoldClaim) CanMoveTo(next PayoutHoldClaimStatus) bool {
	switch p.Status {
	case PayoutHoldClaimStatusCreated:
		switch next {
		case PayoutHoldClaimStatusRetired:
			return true
		}
		return false
	case PayoutHoldClaimStatusValidated:
		switch next {
		case PayoutHoldClaimStatusPublished, PayoutHoldClaimStatusRetired:
			return true
		}
		return false
	case PayoutHoldClaimStatusPublished:
		switch next {
		case PayoutHoldClaimStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PayoutHoldClaim) MoveTo(next PayoutHoldClaimStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold claim %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PayoutHoldClaim) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PayoutHoldClaim) EffectiveLoad() float64 {
	return math.Round((float64(p.ReorderPoint)+p.Margin)*100) / 100
}

func (p *PayoutHoldClaim) Copy() *PayoutHoldClaim {
	return &PayoutHoldClaim{
		Code:         p.Code,
		Title:        p.Title,
		Rate:         p.Rate,
		ShelfCode:    p.ShelfCode,
		Phone:        p.Phone,
		Active:       p.Active,
		Description:  p.Description,
		Margin:       p.Margin,
		Budget:       p.Budget,
		ReorderPoint: p.ReorderPoint,
		Status:       p.Status,
	}
}

func (p *PayoutHoldClaim) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPayoutHoldClaim starts a payout hold claim in status created.
func NewPayoutHoldClaim(code string, title string) *PayoutHoldClaim {
	return &PayoutHoldClaim{
		Code:         code,
		Title:        title,
		Rate:         0.0,
		ShelfCode:    "",
		Phone:        "",
		Active:       false,
		Description:  "",
		Margin:       0.0,
		Budget:       0.0,
		ReorderPoint: 0,
		Status:       PayoutHoldClaimStatusCreated,
	}
}

// PayoutHoldClaimRule is a rule a payout hold claim must pass. Check returns its problems, or none.
type PayoutHoldClaimRule interface {
	Check(item *PayoutHoldClaim) []string
}

type PayoutHoldClaimActiveGuardRule struct {
	Limit float64
}

var _ PayoutHoldClaimRule = (*PayoutHoldClaimActiveGuardRule)(nil)

func (p *PayoutHoldClaimActiveGuardRule) Check(item *PayoutHoldClaim) []string {
	if item.Active && item.Rate > p.Limit {
		return []string{fmt.Sprintf("rate %v exceeds %v while active", item.Rate, p.Limit)}
	}
	return []string{}
}

type PayoutHoldClaimMarginRangeRule struct {
	Min float64
	Max float64
}

var _ PayoutHoldClaimRule = (*PayoutHoldClaimMarginRangeRule)(nil)

func (p *PayoutHoldClaimMarginRangeRule) Check(item *PayoutHoldClaim) []string {
	value := item.Margin
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, p.Max))
	}
	return problems
}

type PayoutHoldClaimPhoneLengthRule struct {
	MaxLength int
}

var _ PayoutHoldClaimRule = (*PayoutHoldClaimPhoneLengthRule)(nil)

func (p *PayoutHoldClaimPhoneLengthRule) Check(item *PayoutHoldClaim) []string {
	size := len(item.Phone)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PayoutHoldClaimValidator runs every rule of a payout hold claim.
type PayoutHoldClaimValidator struct {
	Rules []PayoutHoldClaimRule
}

func (p *PayoutHoldClaimValidator) Validate(item *PayoutHoldClaim) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PayoutHoldClaimValidator) RequireValid(item *PayoutHoldClaim) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldClaimValidator) ValidateAll(items []*PayoutHoldClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldClaimValidator() *PayoutHoldClaimValidator {
	return &PayoutHoldClaimValidator{
		Rules: []PayoutHoldClaimRule{
			&PayoutHoldClaimActiveGuardRule{Limit: 2.0},
			&PayoutHoldClaimMarginRangeRule{Min: 4.5, Max: 4033.2},
			&PayoutHoldClaimPhoneLengthRule{MaxLength: 64},
		},
	}
}

// PayoutHoldClaimStore keeps payout hold claims by code.
type PayoutHoldClaimStore interface {
	Find(code string) (*PayoutHoldClaim, bool)
	Save(item *PayoutHoldClaim)
	Remove(code string) bool
	List() []*PayoutHoldClaim
}

// MemoryPayoutHoldClaimStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldClaimStore struct {
	Items map[string]*PayoutHoldClaim
	Order []string
}

var _ PayoutHoldClaimStore = (*MemoryPayoutHoldClaimStore)(nil)

func (m *MemoryPayoutHoldClaimStore) Find(code string) (*PayoutHoldClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldClaimStore) Save(item *PayoutHoldClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldClaimStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldClaimStore) List() []*PayoutHoldClaim {
	out := []*PayoutHoldClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldClaimStore() PayoutHoldClaimStore {
	return &MemoryPayoutHoldClaimStore{Items: map[string]*PayoutHoldClaim{}, Order: []string{}}
}

// CachedPayoutHoldClaimStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldClaimStore struct {
	Inner  PayoutHoldClaimStore
	Cache  *cache.TTLCache[*PayoutHoldClaim]
	Hits   int
	Misses int
}

var _ PayoutHoldClaimStore = (*CachedPayoutHoldClaimStore)(nil)

func (c *CachedPayoutHoldClaimStore) Find(code string) (*PayoutHoldClaim, bool) {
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

func (c *CachedPayoutHoldClaimStore) Save(item *PayoutHoldClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldClaimStore) List() []*PayoutHoldClaim {
	return c.Inner.List()
}

func NewCachedPayoutHoldClaimStore(inner PayoutHoldClaimStore, ttl int, clockValue clock.Clock) PayoutHoldClaimStore {
	return &CachedPayoutHoldClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldClaim](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldClaimQuery selects payout hold claims. Empty fields match all.
type PayoutHoldClaimQuery struct {
	Title     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (p *PayoutHoldClaimQuery) Matches(item *PayoutHoldClaim) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Margin < p.MinMargin {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldClaimQuery) Apply(items []*PayoutHoldClaim) []*PayoutHoldClaim {
	matched := collections.Filter(items, func(candidate *PayoutHoldClaim) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldClaims(store PayoutHoldClaimStore, query *PayoutHoldClaimQuery) []*PayoutHoldClaim {
	return query.Apply(store.List())
}

// PayoutHoldClaimReport totals of payout hold claims by title.
type PayoutHoldClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PayoutHoldClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PayoutHoldClaimReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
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

func BuildPayoutHoldClaimReport(title string, items []*PayoutHoldClaim, clockValue clock.Clock) *PayoutHoldClaimReport {
	groups := collections.GroupBy(items, func(entry *PayoutHoldClaim) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PayoutHoldClaim) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PayoutHoldClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PayoutHoldClaimManager moves payout hold claims through their life cycle and keeps a journal of what it
// did.
type PayoutHoldClaimManager struct {
	Store     PayoutHoldClaimStore
	Validator *PayoutHoldClaimValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PayoutHoldClaimManager) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PayoutHoldClaimManager) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold claim %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PayoutHoldClaimStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PayoutHoldClaimManager) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold claim %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PayoutHoldClaimStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PayoutHoldClaimManager) Audit(cutoff int) int {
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

func NewPayoutHoldClaimManager(store PayoutHoldClaimStore, clockValue clock.Clock) *PayoutHoldClaimManager {
	return &PayoutHoldClaimManager{
		Store:     store,
		Validator: DefaultPayoutHoldClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyPayoutHoldClaim names the band a payout hold claim score falls in.
func ClassifyPayoutHoldClaim(score float64) string {
	if score < 62.5 {
		return "elevated"
	}
	if score < 62.9 {
		return "critical"
	}
	if score < 77.3 {
		return "minimal"
	}
	if score < 86.4 {
		return "ok"
	}
	return "high"
}

// ProbePayoutHoldClaim runs the default retry policy against a probe that succeeds late.
func ProbePayoutHoldClaim() int {
	policy := retry.DefaultPolicy("payout-hold-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PayoutHoldClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.76
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
