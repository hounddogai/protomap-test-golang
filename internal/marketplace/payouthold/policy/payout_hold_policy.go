package policy

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PayoutHoldPolicyRule is a rule a payout hold policy must pass. Check returns its problems, or none.
type PayoutHoldPolicyRule interface {
	Check(item *PayoutHoldPolicy) []string
}

type PayoutHoldPolicyCodePrefixRule struct {
	Prefix string
}

var _ PayoutHoldPolicyRule = (*PayoutHoldPolicyCodePrefixRule)(nil)

func (p *PayoutHoldPolicyCodePrefixRule) Check(item *PayoutHoldPolicy) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PayoutHoldPolicyRequiredLabelRule struct {
	Message string
}

var _ PayoutHoldPolicyRule = (*PayoutHoldPolicyRequiredLabelRule)(nil)

func (p *PayoutHoldPolicyRequiredLabelRule) Check(item *PayoutHoldPolicy) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldPolicyCodeLengthRule struct {
	MaxLength int
}

var _ PayoutHoldPolicyRule = (*PayoutHoldPolicyCodeLengthRule)(nil)

func (p *PayoutHoldPolicyCodeLengthRule) Check(item *PayoutHoldPolicy) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldPolicyAllowedStoreIDRule struct {
	Allowed []string
}

var _ PayoutHoldPolicyRule = (*PayoutHoldPolicyAllowedStoreIDRule)(nil)

func (p *PayoutHoldPolicyAllowedStoreIDRule) Check(item *PayoutHoldPolicy) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.StoreID)) {
		return []string{fmt.Sprintf("store id %v is expired", item.StoreID)}
	}
	return []string{}
}

type PayoutHoldPolicyStoreIDLengthRule struct {
	MaxLength int
}

var _ PayoutHoldPolicyRule = (*PayoutHoldPolicyStoreIDLengthRule)(nil)

func (p *PayoutHoldPolicyStoreIDLengthRule) Check(item *PayoutHoldPolicy) []string {
	size := len(item.StoreID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PayoutHoldPolicyValidator runs every rule of a payout hold policy.
type PayoutHoldPolicyValidator struct {
	Rules []PayoutHoldPolicyRule
}

func (p *PayoutHoldPolicyValidator) Validate(item *PayoutHoldPolicy) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PayoutHoldPolicyValidator) RequireValid(item *PayoutHoldPolicy) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldPolicyValidator) ValidateAll(items []*PayoutHoldPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldPolicyValidator() *PayoutHoldPolicyValidator {
	return &PayoutHoldPolicyValidator{
		Rules: []PayoutHoldPolicyRule{
			&PayoutHoldPolicyCodePrefixRule{Prefix: "REF"},
			&PayoutHoldPolicyRequiredLabelRule{Message: "payout hold policy needs an entry"},
			&PayoutHoldPolicyCodeLengthRule{MaxLength: 64},
			&PayoutHoldPolicyAllowedStoreIDRule{Allowed: []string{}},
			&PayoutHoldPolicyStoreIDLengthRule{MaxLength: 86400},
		},
	}
}

// PayoutHoldPolicyStore keeps payout hold policies by code.
type PayoutHoldPolicyStore interface {
	Find(code string) (*PayoutHoldPolicy, bool)
	Save(item *PayoutHoldPolicy)
	Remove(code string) bool
	List() []*PayoutHoldPolicy
}

// MemoryPayoutHoldPolicyStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldPolicyStore struct {
	Items map[string]*PayoutHoldPolicy
	Order []string
}

var _ PayoutHoldPolicyStore = (*MemoryPayoutHoldPolicyStore)(nil)

func (m *MemoryPayoutHoldPolicyStore) Find(code string) (*PayoutHoldPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldPolicyStore) Save(item *PayoutHoldPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldPolicyStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldPolicyStore) List() []*PayoutHoldPolicy {
	out := []*PayoutHoldPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldPolicyStore() PayoutHoldPolicyStore {
	return &MemoryPayoutHoldPolicyStore{Items: map[string]*PayoutHoldPolicy{}, Order: []string{}}
}

// CachedPayoutHoldPolicyStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldPolicyStore struct {
	Inner  PayoutHoldPolicyStore
	Cache  *cache.TTLCache[*PayoutHoldPolicy]
	Hits   int
	Misses int
}

var _ PayoutHoldPolicyStore = (*CachedPayoutHoldPolicyStore)(nil)

func (c *CachedPayoutHoldPolicyStore) Find(code string) (*PayoutHoldPolicy, bool) {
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

func (c *CachedPayoutHoldPolicyStore) Save(item *PayoutHoldPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldPolicyStore) List() []*PayoutHoldPolicy {
	return c.Inner.List()
}

func NewCachedPayoutHoldPolicyStore(inner PayoutHoldPolicyStore, ttl int, clockValue clock.Clock) PayoutHoldPolicyStore {
	return &CachedPayoutHoldPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldPolicy](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldPolicyQuery selects payout hold policies. Empty fields match all.
type PayoutHoldPolicyQuery struct {
	Label       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (p *PayoutHoldPolicyQuery) Matches(item *PayoutHoldPolicy) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.Quantity < p.MinQuantity {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldPolicyQuery) Apply(items []*PayoutHoldPolicy) []*PayoutHoldPolicy {
	matched := collections.Filter(items, func(candidate *PayoutHoldPolicy) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldPolicies(store PayoutHoldPolicyStore, query *PayoutHoldPolicyQuery) []*PayoutHoldPolicy {
	return query.Apply(store.List())
}

// PayoutHoldPolicyModifier is one step of the payout hold policy calculation.
type PayoutHoldPolicyModifier interface {
	Describe() string
	Adjust(item *PayoutHoldPolicy, value float64) float64
}

type PercentPayoutHoldPolicyAdjuster struct {
	Percent float64
}

var _ PayoutHoldPolicyModifier = (*PercentPayoutHoldPolicyAdjuster)(nil)

func (p *PercentPayoutHoldPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPayoutHoldPolicyAdjuster) Adjust(item *PayoutHoldPolicy, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type PayoutHoldPolicyThresholdOffsetAdjuster struct {
	Weight float64
}

var _ PayoutHoldPolicyModifier = (*PayoutHoldPolicyThresholdOffsetAdjuster)(nil)

func (p *PayoutHoldPolicyThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", p.Weight)
}

func (p *PayoutHoldPolicyThresholdOffsetAdjuster) Adjust(item *PayoutHoldPolicy, value float64) float64 {
	return value + item.Threshold*p.Weight
}

type RoundingPayoutHoldPolicyAdjuster struct {
	Step float64
}

var _ PayoutHoldPolicyModifier = (*RoundingPayoutHoldPolicyAdjuster)(nil)

func (r *RoundingPayoutHoldPolicyAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPayoutHoldPolicyAdjuster) Adjust(item *PayoutHoldPolicy, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredPayoutHoldPolicyAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PayoutHoldPolicyModifier = (*TieredPayoutHoldPolicyAdjuster)(nil)

func (tphpa *TieredPayoutHoldPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tphpa.Bounds))
}

func (tphpa *TieredPayoutHoldPolicyAdjuster) Adjust(item *PayoutHoldPolicy, value float64) float64 {
	for index := range len(tphpa.Bounds) {
		if value <= tphpa.Bounds[index] && index < len(tphpa.Rates) {
			return value * tphpa.Rates[index]
		}
	}
	return value
}

type FlaggedPayoutHoldPolicyAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PayoutHoldPolicyModifier = (*FlaggedPayoutHoldPolicyAdjuster)(nil)

func (f *FlaggedPayoutHoldPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPayoutHoldPolicyAdjuster) Adjust(item *PayoutHoldPolicy, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PayoutHoldPolicyEngine runs the payout hold policy steps in order and keeps a trace of each.
type PayoutHoldPolicyEngine struct {
	Steps   []PayoutHoldPolicyModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PayoutHoldPolicyEngine) Evaluate(item *PayoutHoldPolicy) float64 {
	current := item.ProjectedVolume()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PayoutHoldPolicyEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PayoutHoldPolicyEngine) EvaluateAll(items []*PayoutHoldPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPayoutHoldPolicyEngine(flagsValue *flags.Registry) *PayoutHoldPolicyEngine {
	return &PayoutHoldPolicyEngine{
		Steps: []PayoutHoldPolicyModifier{
			&PercentPayoutHoldPolicyAdjuster{Percent: 18.9},
			&PayoutHoldPolicyThresholdOffsetAdjuster{Weight: 0.46},
			&RoundingPayoutHoldPolicyAdjuster{Step: 1.0},
			&TieredPayoutHoldPolicyAdjuster{
				Bounds: []float64{297.0, 3062.0, 6299.0, 9548.0},
				Rates:  []float64{0.85, 1.11, 1.01, 1.19},
			},
			&FlaggedPayoutHoldPolicyAdjuster{
				Flags:   flagsValue,
				Flag:    "payout-hold-policy-seasonal",
				Percent: 8.8,
			},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 15726.9,
	}
}

// PayoutHoldPolicyView how screens and exports show a payout hold policy.
type PayoutHoldPolicyView struct {
	Code        string
	Label       string
	Threshold   string
	StoreID     string
	Quantity    string
	ExpiresAt   string
	StatusLabel string
}

func ToPayoutHoldPolicyView(item *PayoutHoldPolicy) *PayoutHoldPolicyView {
	return &PayoutHoldPolicyView{
		Code:        item.Code,
		Label:       text.Truncate(item.Label, 64),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StoreID:     text.Truncate(item.StoreID, 120),
		Quantity:    strconv.Itoa(item.Quantity),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPayoutHoldPolicyViews(items []*PayoutHoldPolicy) []*PayoutHoldPolicyView {
	views := []*PayoutHoldPolicyView{}
	for _, item := range items {
		views = append(views, ToPayoutHoldPolicyView(item))
	}
	return views
}

func SumPayoutHoldPolicyView(view *PayoutHoldPolicyView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return parsedThreshold + float64(parsedQuantity) + float64(parsedExpiresAt), nil
}

func PayoutHoldPolicySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// PayoutHoldPolicyBudgetFit counts how many amounts fit in a budget of 61845.0, in order.
func PayoutHoldPolicyBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 61845.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
