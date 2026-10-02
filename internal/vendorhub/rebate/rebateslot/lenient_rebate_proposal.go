package rebateslot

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

// LenientRebateProposalStatus where a lenient rebate proposal is in its life cycle.
type LenientRebateProposalStatus string

const (
	LenientRebateProposalStatusProposed  LenientRebateProposalStatus = "proposed"
	LenientRebateProposalStatusApproved  LenientRebateProposalStatus = "approved"
	LenientRebateProposalStatusRejected  LenientRebateProposalStatus = "rejected"
	LenientRebateProposalStatusWithdrawn LenientRebateProposalStatus = "withdrawn"
)

// LenientRebateProposal is a lenient rebate proposal as the rebate team keeps it.
type LenientRebateProposal struct {
	Code         string
	Name         string
	Aisle        string
	Minimum      float64
	ReorderPoint int
	UnitPrice    float64
	PromoCode    string
	VendorID     string
	Label        string
	Status       LenientRebateProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientRebateProposal) IsTerminal() bool {
	switch l.Status {
	case LenientRebateProposalStatusWithdrawn:
		return true
	}
	return false
}

func (l *LenientRebateProposal) CanMoveTo(next LenientRebateProposalStatus) bool {
	switch l.Status {
	case LenientRebateProposalStatusProposed:
		switch next {
		case LenientRebateProposalStatusApproved:
			return true
		}
		return false
	case LenientRebateProposalStatusApproved:
		switch next {
		case LenientRebateProposalStatusRejected:
			return true
		}
		return false
	case LenientRebateProposalStatusRejected:
		switch next {
		case LenientRebateProposalStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *LenientRebateProposal) MoveTo(next LenientRebateProposalStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient rebate proposal %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientRebateProposal) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Name)
}

func (l *LenientRebateProposal) EffectiveExposure() float64 {
	return math.Round((l.Minimum-float64(l.ReorderPoint))*100) / 100
}

func (l *LenientRebateProposal) Copy() *LenientRebateProposal {
	return &LenientRebateProposal{
		Code:         l.Code,
		Name:         l.Name,
		Aisle:        l.Aisle,
		Minimum:      l.Minimum,
		ReorderPoint: l.ReorderPoint,
		UnitPrice:    l.UnitPrice,
		PromoCode:    l.PromoCode,
		VendorID:     l.VendorID,
		Label:        l.Label,
		Status:       l.Status,
	}
}

func (l *LenientRebateProposal) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLenientRebateProposal starts a lenient rebate proposal in status proposed.
func NewLenientRebateProposal(code string, name string) *LenientRebateProposal {
	return &LenientRebateProposal{
		Code:         code,
		Name:         name,
		Aisle:        "",
		Minimum:      0.0,
		ReorderPoint: 0,
		UnitPrice:    0.0,
		PromoCode:    "",
		VendorID:     "",
		Label:        "",
		Status:       LenientRebateProposalStatusProposed,
	}
}

// LenientRebateProposalRule is a rule a lenient rebate proposal must pass. Check returns its problems, or
// none.
type LenientRebateProposalRule interface {
	Check(item *LenientRebateProposal) []string
}

type LenientRebateProposalNameLengthRule struct {
	MaxLength int
}

var _ LenientRebateProposalRule = (*LenientRebateProposalNameLengthRule)(nil)

func (l *LenientRebateProposalNameLengthRule) Check(item *LenientRebateProposal) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientRebateProposalUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ LenientRebateProposalRule = (*LenientRebateProposalUnitPriceRangeRule)(nil)

func (l *LenientRebateProposalUnitPriceRangeRule) Check(item *LenientRebateProposal) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, l.Max))
	}
	return problems
}

type LenientRebateProposalRequiredCodeRule struct {
	Message string
}

var _ LenientRebateProposalRule = (*LenientRebateProposalRequiredCodeRule)(nil)

func (l *LenientRebateProposalRequiredCodeRule) Check(item *LenientRebateProposal) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientRebateProposalMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ LenientRebateProposalRule = (*LenientRebateProposalMinimumRangeRule)(nil)

func (l *LenientRebateProposalMinimumRangeRule) Check(item *LenientRebateProposal) []string {
	value := item.Minimum
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LenientRebateProposalCodeLengthRule struct {
	MaxLength int
}

var _ LenientRebateProposalRule = (*LenientRebateProposalCodeLengthRule)(nil)

func (l *LenientRebateProposalCodeLengthRule) Check(item *LenientRebateProposal) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientRebateProposalCodePrefixRule struct {
	Prefix string
}

var _ LenientRebateProposalRule = (*LenientRebateProposalCodePrefixRule)(nil)

func (l *LenientRebateProposalCodePrefixRule) Check(item *LenientRebateProposal) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// LenientRebateProposalValidator runs every rule of a lenient rebate proposal.
type LenientRebateProposalValidator struct {
	Rules []LenientRebateProposalRule
}

func (l *LenientRebateProposalValidator) Validate(item *LenientRebateProposal) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LenientRebateProposalValidator) RequireValid(item *LenientRebateProposal) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientRebateProposalValidator) ValidateAll(items []*LenientRebateProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientRebateProposalValidator() *LenientRebateProposalValidator {
	return &LenientRebateProposalValidator{
		Rules: []LenientRebateProposalRule{
			&LenientRebateProposalNameLengthRule{MaxLength: 64},
			&LenientRebateProposalUnitPriceRangeRule{Min: 8.5, Max: 117.8},
			&LenientRebateProposalRequiredCodeRule{Message: "lenient rebate proposal needs an entry"},
			&LenientRebateProposalMinimumRangeRule{Min: 1.4, Max: 3008.8},
			&LenientRebateProposalCodeLengthRule{MaxLength: 120},
			&LenientRebateProposalCodePrefixRule{Prefix: "X"},
		},
	}
}

// LenientRebateProposalStore keeps lenient rebate proposals by code.
type LenientRebateProposalStore interface {
	Find(code string) (*LenientRebateProposal, bool)
	Save(item *LenientRebateProposal)
	Remove(code string) bool
	List() []*LenientRebateProposal
}

// MemoryLenientRebateProposalStore keeps records in memory, in the order they were first saved.
type MemoryLenientRebateProposalStore struct {
	Items map[string]*LenientRebateProposal
	Order []string
}

var _ LenientRebateProposalStore = (*MemoryLenientRebateProposalStore)(nil)

func (m *MemoryLenientRebateProposalStore) Find(code string) (*LenientRebateProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientRebateProposalStore) Save(item *LenientRebateProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientRebateProposalStore) Remove(code string) bool {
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

func (m *MemoryLenientRebateProposalStore) List() []*LenientRebateProposal {
	out := []*LenientRebateProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientRebateProposalStore() LenientRebateProposalStore {
	return &MemoryLenientRebateProposalStore{Items: map[string]*LenientRebateProposal{}, Order: []string{}}
}

// CachedLenientRebateProposalStore serves reads from a short-lived cache in front of another store.
type CachedLenientRebateProposalStore struct {
	Inner  LenientRebateProposalStore
	Cache  *cache.TTLCache[*LenientRebateProposal]
	Hits   int
	Misses int
}

var _ LenientRebateProposalStore = (*CachedLenientRebateProposalStore)(nil)

func (c *CachedLenientRebateProposalStore) Find(code string) (*LenientRebateProposal, bool) {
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

func (c *CachedLenientRebateProposalStore) Save(item *LenientRebateProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientRebateProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientRebateProposalStore) List() []*LenientRebateProposal {
	return c.Inner.List()
}

func NewCachedLenientRebateProposalStore(inner LenientRebateProposalStore, ttl int, clockValue clock.Clock) LenientRebateProposalStore {
	return &CachedLenientRebateProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientRebateProposal](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientRebateProposalQuery selects lenient rebate proposals. Empty fields match all.
type LenientRebateProposalQuery struct {
	Name         string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (l *LenientRebateProposalQuery) Matches(item *LenientRebateProposal) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.UnitPrice < l.MinUnitPrice {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientRebateProposalQuery) Apply(items []*LenientRebateProposal) []*LenientRebateProposal {
	matched := collections.Filter(items, func(candidate *LenientRebateProposal) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientRebateProposals(store LenientRebateProposalStore, query *LenientRebateProposalQuery) []*LenientRebateProposal {
	return query.Apply(store.List())
}

// LenientRebateProposalModifier is one step of the lenient rebate proposal calculation.
type LenientRebateProposalModifier interface {
	Describe() string
	Adjust(item *LenientRebateProposal, value float64) float64
}

type TieredLenientRebateProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientRebateProposalModifier = (*TieredLenientRebateProposalAdjuster)(nil)

func (tlrpa *TieredLenientRebateProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlrpa.Bounds))
}

func (tlrpa *TieredLenientRebateProposalAdjuster) Adjust(item *LenientRebateProposal, value float64) float64 {
	for index := range len(tlrpa.Bounds) {
		if value <= tlrpa.Bounds[index] && index < len(tlrpa.Rates) {
			return value * tlrpa.Rates[index]
		}
	}
	return value
}

type NameLenientRebateProposalAdjuster struct {
	Factors map[string]float64
}

var _ LenientRebateProposalModifier = (*NameLenientRebateProposalAdjuster)(nil)

func (n *NameLenientRebateProposalAdjuster) Describe() string {
	return "by name"
}

func (n *NameLenientRebateProposalAdjuster) Adjust(item *LenientRebateProposal, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumLenientRebateProposalAdjuster struct {
	Minimum float64
}

var _ LenientRebateProposalModifier = (*MinimumLenientRebateProposalAdjuster)(nil)

func (m *MinimumLenientRebateProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientRebateProposalAdjuster) Adjust(item *LenientRebateProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// LenientRebateProposalEngine runs the lenient rebate proposal steps in order and keeps a trace of each.
type LenientRebateProposalEngine struct {
	Steps   []LenientRebateProposalModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientRebateProposalEngine) Run(item *LenientRebateProposal) float64 {
	current := item.EffectiveExposure()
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

func (l *LenientRebateProposalEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientRebateProposalEngine) EvaluateAll(items []*LenientRebateProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLenientRebateProposalEngine() *LenientRebateProposalEngine {
	return &LenientRebateProposalEngine{
		Steps: []LenientRebateProposalModifier{
			&TieredLenientRebateProposalAdjuster{
				Bounds: []float64{2891.0, 4254.0},
				Rates:  []float64{0.94, 0.86},
			},
			&NameLenientRebateProposalAdjuster{Factors: map[string]float64{"east": 0.91}},
			&MinimumLenientRebateProposalAdjuster{Minimum: 32.0},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 11328.2,
	}
}

// LenientRebateProposalReport totals of lenient rebate proposals by name.
type LenientRebateProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientRebateProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientRebateProposalReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"name", "count", "total", "share"})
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

func BuildLenientRebateProposalReport(title string, items []*LenientRebateProposal, clockValue clock.Clock) *LenientRebateProposalReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &LenientRebateProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LenientRebateProposalDesk moves lenient rebate proposals through their life cycle and keeps a journal of
// what it did.
type LenientRebateProposalDesk struct {
	Store     LenientRebateProposalStore
	Validator *LenientRebateProposalValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LenientRebateProposalEngine
}

func (l *LenientRebateProposalDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientRebateProposalDesk) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient rebate proposal %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientRebateProposalStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *LenientRebateProposalDesk) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient rebate proposal %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientRebateProposalStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *LenientRebateProposalDesk) Estimate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lenient rebate proposal %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LenientRebateProposalDesk) ReviewStale(cutoff int) int {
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

func NewLenientRebateProposalDesk(store LenientRebateProposalStore, clockValue clock.Clock) *LenientRebateProposalDesk {
	return &LenientRebateProposalDesk{
		Store:     store,
		Validator: DefaultLenientRebateProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLenientRebateProposalEngine(),
	}
}

// LenientRebateProposalBudgetFit counts how many amounts fit in a budget of 46429.0, in order.
func LenientRebateProposalBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 46429.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeLenientRebateProposal runs the default retry policy against a probe that succeeds late.
func ProbeLenientRebateProposal() int {
	policy := retry.DefaultPolicy("lenient-rebate-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
