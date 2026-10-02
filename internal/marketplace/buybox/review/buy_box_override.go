package review

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BuyBoxOverrideStatus where a buy box override is in its life cycle.
type BuyBoxOverrideStatus string

const (
	BuyBoxOverrideStatusCreated   BuyBoxOverrideStatus = "created"
	BuyBoxOverrideStatusValidated BuyBoxOverrideStatus = "validated"
	BuyBoxOverrideStatusPublished BuyBoxOverrideStatus = "published"
	BuyBoxOverrideStatusRetired   BuyBoxOverrideStatus = "retired"
)

// BuyBoxOverride is the record of a buy box override and its current status.
type BuyBoxOverride struct {
	Code         string
	Label        string
	Segment      string
	ContactEmail string
	Amount       float64
	Status       BuyBoxOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxOverride) IsTerminal() bool {
	switch b.Status {
	case BuyBoxOverrideStatusRetired:
		return true
	}
	return false
}

func (b *BuyBoxOverride) CanMoveTo(next BuyBoxOverrideStatus) bool {
	switch b.Status {
	case BuyBoxOverrideStatusCreated:
		return next == BuyBoxOverrideStatusValidated
	case BuyBoxOverrideStatusValidated:
		return next == BuyBoxOverrideStatusPublished
	case BuyBoxOverrideStatusPublished:
		return next == BuyBoxOverrideStatusRetired
	}
	return false
}

func (b *BuyBoxOverride) MoveTo(next BuyBoxOverrideStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box override %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BuyBoxOverride) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Label)
}

func (b *BuyBoxOverride) MeasuredValue() float64 {
	return b.Amount
}

func (b *BuyBoxOverride) Copy() *BuyBoxOverride {
	return &BuyBoxOverride{
		Code:         b.Code,
		Label:        b.Label,
		Segment:      b.Segment,
		ContactEmail: b.ContactEmail,
		Amount:       b.Amount,
		Status:       b.Status,
	}
}

func (b *BuyBoxOverride) GroupKey() string {
	return text.Normalize(b.Segment)
}

// NewBuyBoxOverride starts a buy box override in status created.
func NewBuyBoxOverride(code string, label string) *BuyBoxOverride {
	return &BuyBoxOverride{
		Code:         code,
		Label:        label,
		Segment:      "",
		ContactEmail: "",
		Amount:       0.0,
		Status:       BuyBoxOverrideStatusCreated,
	}
}

// BuyBoxOverrideRule is a rule a buy box override must pass. Check returns its problems, or none.
type BuyBoxOverrideRule interface {
	Check(item *BuyBoxOverride) []string
}

type BuyBoxOverrideAllowedContactEmailRule struct {
	Allowed []string
}

var _ BuyBoxOverrideRule = (*BuyBoxOverrideAllowedContactEmailRule)(nil)

func (b *BuyBoxOverrideAllowedContactEmailRule) Check(item *BuyBoxOverride) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.ContactEmail)) {
		return []string{fmt.Sprintf("contact email %v is stale", item.ContactEmail)}
	}
	return []string{}
}

type BuyBoxOverrideAmountRangeRule struct {
	Min float64
	Max float64
}

var _ BuyBoxOverrideRule = (*BuyBoxOverrideAmountRangeRule)(nil)

func (b *BuyBoxOverrideAmountRangeRule) Check(item *BuyBoxOverride) []string {
	value := item.Amount
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BuyBoxOverrideSegmentLengthRule struct {
	MaxLength int
}

var _ BuyBoxOverrideRule = (*BuyBoxOverrideSegmentLengthRule)(nil)

func (b *BuyBoxOverrideSegmentLengthRule) Check(item *BuyBoxOverride) []string {
	size := len(item.Segment)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BuyBoxOverrideValidator runs every rule of a buy box override.
type BuyBoxOverrideValidator struct {
	Rules []BuyBoxOverrideRule
}

func (b *BuyBoxOverrideValidator) Validate(item *BuyBoxOverride) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BuyBoxOverrideValidator) RequireValid(item *BuyBoxOverride) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxOverrideValidator) ValidateAll(items []*BuyBoxOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxOverrideValidator() *BuyBoxOverrideValidator {
	return &BuyBoxOverrideValidator{
		Rules: []BuyBoxOverrideRule{
			&BuyBoxOverrideAllowedContactEmailRule{Allowed: []string{}},
			&BuyBoxOverrideAmountRangeRule{Min: 0.3, Max: 3100.1},
			&BuyBoxOverrideSegmentLengthRule{MaxLength: 64},
		},
	}
}

// BuyBoxOverrideStore keeps buy box overrides by code.
type BuyBoxOverrideStore interface {
	Find(code string) (*BuyBoxOverride, bool)
	Save(item *BuyBoxOverride)
	Remove(code string) bool
	List() []*BuyBoxOverride
}

// MemoryBuyBoxOverrideStore keeps records in memory, in the order they were first saved.
type MemoryBuyBoxOverrideStore struct {
	Items map[string]*BuyBoxOverride
	Order []string
}

var _ BuyBoxOverrideStore = (*MemoryBuyBoxOverrideStore)(nil)

func (m *MemoryBuyBoxOverrideStore) Find(code string) (*BuyBoxOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBuyBoxOverrideStore) Save(item *BuyBoxOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBuyBoxOverrideStore) Remove(code string) bool {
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

func (m *MemoryBuyBoxOverrideStore) List() []*BuyBoxOverride {
	out := []*BuyBoxOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBuyBoxOverrideStore() BuyBoxOverrideStore {
	return &MemoryBuyBoxOverrideStore{Items: map[string]*BuyBoxOverride{}, Order: []string{}}
}

// CachedBuyBoxOverrideStore serves reads from a short-lived cache in front of another store.
type CachedBuyBoxOverrideStore struct {
	Inner  BuyBoxOverrideStore
	Cache  *cache.TTLCache[*BuyBoxOverride]
	Hits   int
	Misses int
}

var _ BuyBoxOverrideStore = (*CachedBuyBoxOverrideStore)(nil)

func (c *CachedBuyBoxOverrideStore) Find(code string) (*BuyBoxOverride, bool) {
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

func (c *CachedBuyBoxOverrideStore) Save(item *BuyBoxOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBuyBoxOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBuyBoxOverrideStore) List() []*BuyBoxOverride {
	return c.Inner.List()
}

func NewCachedBuyBoxOverrideStore(inner BuyBoxOverrideStore, ttl int, clockValue clock.Clock) BuyBoxOverrideStore {
	return &CachedBuyBoxOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BuyBoxOverride](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BuyBoxOverrideQuery selects buy box overrides. Empty fields match all.
type BuyBoxOverrideQuery struct {
	Segment   string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (b *BuyBoxOverrideQuery) Matches(item *BuyBoxOverride) bool {
	if b.Segment != "" && text.Normalize(item.Segment) != text.Normalize(b.Segment) {
		return false
	}
	if item.Amount < b.MinAmount {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BuyBoxOverrideQuery) Apply(items []*BuyBoxOverride) []*BuyBoxOverride {
	matched := collections.Filter(items, func(candidate *BuyBoxOverride) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBuyBoxOverrides(store BuyBoxOverrideStore, query *BuyBoxOverrideQuery) []*BuyBoxOverride {
	return query.Apply(store.List())
}

// BuyBoxOverrideModifier is one step of the buy box override calculation.
type BuyBoxOverrideModifier interface {
	Describe() string
	Adjust(item *BuyBoxOverride, value float64) float64
}

type TieredBuyBoxOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BuyBoxOverrideModifier = (*TieredBuyBoxOverrideAdjuster)(nil)

func (tbboa *TieredBuyBoxOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbboa.Bounds))
}

func (tbboa *TieredBuyBoxOverrideAdjuster) Adjust(item *BuyBoxOverride, value float64) float64 {
	for index := range len(tbboa.Bounds) {
		if value <= tbboa.Bounds[index] && index < len(tbboa.Rates) {
			return value * tbboa.Rates[index]
		}
	}
	return value
}

type SegmentBuyBoxOverrideAdjuster struct {
	Factors map[string]float64
}

var _ BuyBoxOverrideModifier = (*SegmentBuyBoxOverrideAdjuster)(nil)

func (s *SegmentBuyBoxOverrideAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentBuyBoxOverrideAdjuster) Adjust(item *BuyBoxOverride, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumBuyBoxOverrideAdjuster struct {
	Minimum float64
}

var _ BuyBoxOverrideModifier = (*MinimumBuyBoxOverrideAdjuster)(nil)

func (m *MinimumBuyBoxOverrideAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBuyBoxOverrideAdjuster) Adjust(item *BuyBoxOverride, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedBuyBoxOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BuyBoxOverrideModifier = (*FlaggedBuyBoxOverrideAdjuster)(nil)

func (f *FlaggedBuyBoxOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBuyBoxOverrideAdjuster) Adjust(item *BuyBoxOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapBuyBoxOverrideAdjuster struct {
	Cap float64
}

var _ BuyBoxOverrideModifier = (*CapBuyBoxOverrideAdjuster)(nil)

func (c *CapBuyBoxOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBuyBoxOverrideAdjuster) Adjust(item *BuyBoxOverride, value float64) float64 {
	return min(value, c.Cap)
}

type BuyBoxOverrideAmountOffsetAdjuster struct {
	Weight float64
}

var _ BuyBoxOverrideModifier = (*BuyBoxOverrideAmountOffsetAdjuster)(nil)

func (b *BuyBoxOverrideAmountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus amount times %v", b.Weight)
}

func (b *BuyBoxOverrideAmountOffsetAdjuster) Adjust(item *BuyBoxOverride, value float64) float64 {
	return value + item.Amount*b.Weight
}

// BuyBoxOverrideEngine runs the buy box override steps in order and keeps a trace of each.
type BuyBoxOverrideEngine struct {
	Steps   []BuyBoxOverrideModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BuyBoxOverrideEngine) Compute(item *BuyBoxOverride) float64 {
	current := item.MeasuredValue()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BuyBoxOverrideEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BuyBoxOverrideEngine) EvaluateAll(items []*BuyBoxOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Compute(item)
	}
	return results
}

func DefaultBuyBoxOverrideEngine(flagsValue *flags.Registry) *BuyBoxOverrideEngine {
	return &BuyBoxOverrideEngine{
		Steps: []BuyBoxOverrideModifier{
			&TieredBuyBoxOverrideAdjuster{Bounds: []float64{1409.0, 5438.0}, Rates: []float64{1.02, 1.17}},
			&SegmentBuyBoxOverrideAdjuster{Factors: map[string]float64{"south": 1.27, "online": 1.02}},
			&MinimumBuyBoxOverrideAdjuster{Minimum: 29.1},
			&FlaggedBuyBoxOverrideAdjuster{Flags: flagsValue, Flag: "buy-box-override-pending", Percent: -8.5},
			&CapBuyBoxOverrideAdjuster{Cap: 28610.0},
			&BuyBoxOverrideAmountOffsetAdjuster{Weight: 1.93},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 83545.9,
	}
}

// BuyBoxOverrideView how screens and exports show a buy box override.
type BuyBoxOverrideView struct {
	CodeText     string
	Label        string
	Segment      string
	ContactEmail string
	AmountText   string
	StatusLabel  string
}

func ToBuyBoxOverrideView(item *BuyBoxOverride) *BuyBoxOverrideView {
	return &BuyBoxOverrideView{
		CodeText:     item.Code,
		Label:        text.Truncate(item.Label, 120),
		Segment:      text.Truncate(item.Segment, 40),
		ContactEmail: text.Truncate(item.ContactEmail, 80),
		AmountText:   strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToBuyBoxOverrideViews(items []*BuyBoxOverride) []*BuyBoxOverrideView {
	views := []*BuyBoxOverrideView{}
	for _, item := range items {
		views = append(views, ToBuyBoxOverrideView(item))
	}
	return views
}

func SumBuyBoxOverrideView(view *BuyBoxOverrideView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// BuyBoxOverrideBudgetFit counts how many amounts fit in a budget of 32669.0, in order.
func BuyBoxOverrideBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 32669.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyBuyBoxOverride names the band a buy box override score falls in.
func ClassifyBuyBoxOverride(score float64) string {
	if score < 54.0 {
		return "critical"
	}
	if score < 59.9 {
		return "elevated"
	}
	return "ok"
}
