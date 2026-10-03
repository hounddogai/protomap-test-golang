package lookbookcheckpoint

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookClaimStatus where a lookbook claim is in its life cycle.
type LookbookClaimStatus string

const (
	LookbookClaimStatusIdle     LookbookClaimStatus = "idle"
	LookbookClaimStatusWarming  LookbookClaimStatus = "warming"
	LookbookClaimStatusReady    LookbookClaimStatus = "ready"
	LookbookClaimStatusDraining LookbookClaimStatus = "draining"
	LookbookClaimStatusStopped  LookbookClaimStatus = "stopped"
)

// LookbookClaim is a lookbook claim as the lookbook team keeps it.
type LookbookClaim struct {
	Code       string
	Title      string
	Revision   int
	Ratio      float64
	PromoCode  string
	Maximum    float64
	Amount     float64
	MarginRate float64
	Phone      string
	Country    string
	Ceiling    float64
	Status     LookbookClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookClaim) IsTerminal() bool {
	switch l.Status {
	case LookbookClaimStatusStopped:
		return true
	}
	return false
}

func (l *LookbookClaim) CanMoveTo(next LookbookClaimStatus) bool {
	switch l.Status {
	case LookbookClaimStatusIdle:
		return next == LookbookClaimStatusReady || next == LookbookClaimStatusDraining
	case LookbookClaimStatusWarming:
		return next == LookbookClaimStatusReady || next == LookbookClaimStatusStopped
	case LookbookClaimStatusReady:
		switch next {
		case LookbookClaimStatusStopped:
			return true
		}
		return false
	case LookbookClaimStatusDraining:
		return next == LookbookClaimStatusStopped
	}
	return false
}

func (l *LookbookClaim) MoveTo(next LookbookClaimStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook claim %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Revision += 1
	return nil
}

func (l *LookbookClaim) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Title)
}

func (l *LookbookClaim) NetVolume() float64 {
	return math.Round(l.Ceiling*l.Amount*100) / 100
}

func (l *LookbookClaim) Copy() *LookbookClaim {
	return &LookbookClaim{
		Code:       l.Code,
		Title:      l.Title,
		Revision:   l.Revision,
		Ratio:      l.Ratio,
		PromoCode:  l.PromoCode,
		Maximum:    l.Maximum,
		Amount:     l.Amount,
		MarginRate: l.MarginRate,
		Phone:      l.Phone,
		Country:    l.Country,
		Ceiling:    l.Ceiling,
		Status:     l.Status,
	}
}

func (l *LookbookClaim) GroupKey() string {
	return text.Normalize(l.Country)
}

// NewLookbookClaim starts a lookbook claim in status idle.
func NewLookbookClaim(code string, title string) *LookbookClaim {
	return &LookbookClaim{
		Code:       code,
		Title:      title,
		Revision:   0,
		Ratio:      0.0,
		PromoCode:  "",
		Maximum:    0.0,
		Amount:     0.0,
		MarginRate: 0.0,
		Phone:      "",
		Country:    "",
		Ceiling:    0.0,
		Status:     LookbookClaimStatusIdle,
	}
}

// LookbookClaimRule is a rule a lookbook claim must pass. Check returns its problems, or none.
type LookbookClaimRule interface {
	Check(item *LookbookClaim) []string
}

type LookbookClaimCodeLengthRule struct {
	MaxLength int
}

var _ LookbookClaimRule = (*LookbookClaimCodeLengthRule)(nil)

func (l *LookbookClaimCodeLengthRule) Check(item *LookbookClaim) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookClaimTitleLengthRule struct {
	MaxLength int
}

var _ LookbookClaimRule = (*LookbookClaimTitleLengthRule)(nil)

func (l *LookbookClaimTitleLengthRule) Check(item *LookbookClaim) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookClaimRatioRangeRule struct {
	Min float64
	Max float64
}

var _ LookbookClaimRule = (*LookbookClaimRatioRangeRule)(nil)

func (l *LookbookClaimRatioRangeRule) Check(item *LookbookClaim) []string {
	value := item.Ratio
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LookbookClaimAllowedPromoCodeRule struct {
	Allowed []string
}

var _ LookbookClaimRule = (*LookbookClaimAllowedPromoCodeRule)(nil)

func (l *LookbookClaimAllowedPromoCodeRule) Check(item *LookbookClaim) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.PromoCode)) {
		return []string{fmt.Sprintf("promo code %v is not allowed", item.PromoCode)}
	}
	return []string{}
}

// LookbookClaimValidator runs every rule of a lookbook claim.
type LookbookClaimValidator struct {
	Rules []LookbookClaimRule
}

func (l *LookbookClaimValidator) Validate(item *LookbookClaim) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LookbookClaimValidator) RequireValid(item *LookbookClaim) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookClaimValidator) ValidateAll(items []*LookbookClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookClaimValidator() *LookbookClaimValidator {
	return &LookbookClaimValidator{
		Rules: []LookbookClaimRule{
			&LookbookClaimCodeLengthRule{MaxLength: 1000},
			&LookbookClaimTitleLengthRule{MaxLength: 1000},
			&LookbookClaimRatioRangeRule{Min: 4.3, Max: 1008.9},
			&LookbookClaimAllowedPromoCodeRule{Allowed: []string{"default", "capped", "tiered"}},
		},
	}
}

// LookbookClaimStore keeps lookbook claims by code.
type LookbookClaimStore interface {
	Find(code string) (*LookbookClaim, bool)
	Save(item *LookbookClaim)
	Remove(code string) bool
	List() []*LookbookClaim
}

// MemoryLookbookClaimStore keeps records in memory, in the order they were first saved.
type MemoryLookbookClaimStore struct {
	Items map[string]*LookbookClaim
	Order []string
}

var _ LookbookClaimStore = (*MemoryLookbookClaimStore)(nil)

func (m *MemoryLookbookClaimStore) Find(code string) (*LookbookClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookClaimStore) Save(item *LookbookClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookClaimStore) Remove(code string) bool {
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

func (m *MemoryLookbookClaimStore) List() []*LookbookClaim {
	out := []*LookbookClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookClaimStore() LookbookClaimStore {
	return &MemoryLookbookClaimStore{Items: map[string]*LookbookClaim{}, Order: []string{}}
}

// CachedLookbookClaimStore serves reads from a short-lived cache in front of another store.
type CachedLookbookClaimStore struct {
	Inner  LookbookClaimStore
	Cache  *cache.TTLCache[*LookbookClaim]
	Hits   int
	Misses int
}

var _ LookbookClaimStore = (*CachedLookbookClaimStore)(nil)

func (c *CachedLookbookClaimStore) Find(code string) (*LookbookClaim, bool) {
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

func (c *CachedLookbookClaimStore) Save(item *LookbookClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookClaimStore) List() []*LookbookClaim {
	return c.Inner.List()
}

func NewCachedLookbookClaimStore(inner LookbookClaimStore, ttl int, clockValue clock.Clock) LookbookClaimStore {
	return &CachedLookbookClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookClaim](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookClaimQuery selects lookbook claims. Empty fields match all.
type LookbookClaimQuery struct {
	Country    string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (l *LookbookClaimQuery) Matches(item *LookbookClaim) bool {
	if l.Country != "" && text.Normalize(item.Country) != text.Normalize(l.Country) {
		return false
	}
	if item.Ceiling < l.MinCeiling {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookClaimQuery) Apply(items []*LookbookClaim) []*LookbookClaim {
	matched := collections.Filter(items, func(candidate *LookbookClaim) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookClaims(store LookbookClaimStore, query *LookbookClaimQuery) []*LookbookClaim {
	return query.Apply(store.List())
}

// LookbookClaimModifier is one step of the lookbook claim calculation.
type LookbookClaimModifier interface {
	Describe() string
	Adjust(item *LookbookClaim, value float64) float64
}

type TieredLookbookClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LookbookClaimModifier = (*TieredLookbookClaimAdjuster)(nil)

func (tlca *TieredLookbookClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlca.Bounds))
}

func (tlca *TieredLookbookClaimAdjuster) Adjust(item *LookbookClaim, value float64) float64 {
	for index := range len(tlca.Bounds) {
		if value <= tlca.Bounds[index] && index < len(tlca.Rates) {
			return value * tlca.Rates[index]
		}
	}
	return value
}

type MinimumLookbookClaimAdjuster struct {
	Minimum float64
}

var _ LookbookClaimModifier = (*MinimumLookbookClaimAdjuster)(nil)

func (m *MinimumLookbookClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLookbookClaimAdjuster) Adjust(item *LookbookClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LookbookClaimMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ LookbookClaimModifier = (*LookbookClaimMarginRateOffsetAdjuster)(nil)

func (l *LookbookClaimMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", l.Weight)
}

func (l *LookbookClaimMarginRateOffsetAdjuster) Adjust(item *LookbookClaim, value float64) float64 {
	return value + item.MarginRate*l.Weight
}

type CountryLookbookClaimAdjuster struct {
	Factors map[string]float64
}

var _ LookbookClaimModifier = (*CountryLookbookClaimAdjuster)(nil)

func (c *CountryLookbookClaimAdjuster) Describe() string {
	return "by country"
}

func (c *CountryLookbookClaimAdjuster) Adjust(item *LookbookClaim, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentLookbookClaimAdjuster struct {
	Percent float64
}

var _ LookbookClaimModifier = (*PercentLookbookClaimAdjuster)(nil)

func (p *PercentLookbookClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLookbookClaimAdjuster) Adjust(item *LookbookClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedLookbookClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LookbookClaimModifier = (*FlaggedLookbookClaimAdjuster)(nil)

func (f *FlaggedLookbookClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLookbookClaimAdjuster) Adjust(item *LookbookClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// LookbookClaimEngine runs the lookbook claim steps in order and keeps a trace of each.
type LookbookClaimEngine struct {
	Steps   []LookbookClaimModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookClaimEngine) Price(item *LookbookClaim) float64 {
	current := item.NetVolume()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LookbookClaimEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookClaimEngine) EvaluateAll(items []*LookbookClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLookbookClaimEngine(flagsValue *flags.Registry) *LookbookClaimEngine {
	return &LookbookClaimEngine{
		Steps: []LookbookClaimModifier{
			&TieredLookbookClaimAdjuster{
				Bounds: []float64{2841.0, 4188.0, 7324.0, 8359.0},
				Rates:  []float64{1.01, 1.06, 1.05, 1.2},
			},
			&MinimumLookbookClaimAdjuster{Minimum: 21.2},
			&LookbookClaimMarginRateOffsetAdjuster{Weight: 0.94},
			&CountryLookbookClaimAdjuster{
				Factors: map[string]float64{"retail": 0.98, "central": 1.0, "south": 1.3},
			},
			&PercentLookbookClaimAdjuster{Percent: -22.0},
			&FlaggedLookbookClaimAdjuster{Flags: flagsValue, Flag: "lookbook-claim-tiered", Percent: 1.2},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 68170.5,
	}
}

// LookbookClaimReport totals of lookbook claims by country.
type LookbookClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LookbookClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LookbookClaimReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLookbookClaimReport(title string, items []*LookbookClaim, clockValue clock.Clock) *LookbookClaimReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &LookbookClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// LookbookClaimDesk moves lookbook claims through their life cycle and keeps a journal of what it did.
type LookbookClaimDesk struct {
	Store     LookbookClaimStore
	Validator *LookbookClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LookbookClaimEngine
}

func (l *LookbookClaimDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LookbookClaimDesk) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook claim %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LookbookClaimStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (l *LookbookClaimDesk) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook claim %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LookbookClaimStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (l *LookbookClaimDesk) Score(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lookbook claim %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LookbookClaimDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLookbookClaimDesk(store LookbookClaimStore, clockValue clock.Clock, flagsValue *flags.Registry) *LookbookClaimDesk {
	return &LookbookClaimDesk{
		Store:     store,
		Validator: DefaultLookbookClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLookbookClaimEngine(flagsValue),
	}
}

// ClassifyLookbookClaim names the band a lookbook claim score falls in.
func ClassifyLookbookClaim(score float64) string {
	if score < 9.8 {
		return "high"
	}
	if score < 55.1 {
		return "elevated"
	}
	return "critical"
}

func LookbookClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// LookbookClaimBudgetFit counts how many amounts fit in a budget of 48324.0, in order.
func LookbookClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 48324.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
