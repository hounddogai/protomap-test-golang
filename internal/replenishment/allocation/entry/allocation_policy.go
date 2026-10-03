package entry

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationPolicyRule is a rule a allocation policy must pass. Check returns its problems, or none.
type AllocationPolicyRule interface {
	Check(item *AllocationPolicy) []string
}

type AllocationPolicyRequiredLocaleRule struct {
	Message string
}

var _ AllocationPolicyRule = (*AllocationPolicyRequiredLocaleRule)(nil)

func (a *AllocationPolicyRequiredLocaleRule) Check(item *AllocationPolicy) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationPolicyDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ AllocationPolicyRule = (*AllocationPolicyDiscountRangeRule)(nil)

func (a *AllocationPolicyDiscountRangeRule) Check(item *AllocationPolicy) []string {
	value := item.Discount
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AllocationPolicyPackSizeRangeRule struct {
	Min int
	Max int
}

var _ AllocationPolicyRule = (*AllocationPolicyPackSizeRangeRule)(nil)

func (a *AllocationPolicyPackSizeRangeRule) Check(item *AllocationPolicy) []string {
	value := item.PackSize
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, a.Max))
	}
	return problems
}

type AllocationPolicyCodeLengthRule struct {
	MaxLength int
}

var _ AllocationPolicyRule = (*AllocationPolicyCodeLengthRule)(nil)

func (a *AllocationPolicyCodeLengthRule) Check(item *AllocationPolicy) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AllocationPolicyValidator runs every rule of a allocation policy.
type AllocationPolicyValidator struct {
	Rules []AllocationPolicyRule
}

func (a *AllocationPolicyValidator) Validate(item *AllocationPolicy) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AllocationPolicyValidator) RequireValid(item *AllocationPolicy) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationPolicyValidator) ValidateAll(items []*AllocationPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationPolicyValidator() *AllocationPolicyValidator {
	return &AllocationPolicyValidator{
		Rules: []AllocationPolicyRule{
			&AllocationPolicyRequiredLocaleRule{Message: "allocation policy needs an entry"},
			&AllocationPolicyDiscountRangeRule{Min: 3.8, Max: 1803.4},
			&AllocationPolicyPackSizeRangeRule{Min: 120, Max: 1000},
			&AllocationPolicyCodeLengthRule{MaxLength: 255},
		},
	}
}

// AllocationPolicyStore keeps allocation policies by code.
type AllocationPolicyStore interface {
	Find(code string) (*AllocationPolicy, bool)
	Save(item *AllocationPolicy)
	Remove(code string) bool
	List() []*AllocationPolicy
}

// MemoryAllocationPolicyStore keeps records in memory, in the order they were first saved.
type MemoryAllocationPolicyStore struct {
	Items map[string]*AllocationPolicy
	Order []string
}

var _ AllocationPolicyStore = (*MemoryAllocationPolicyStore)(nil)

func (m *MemoryAllocationPolicyStore) Find(code string) (*AllocationPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationPolicyStore) Save(item *AllocationPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationPolicyStore) Remove(code string) bool {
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

func (m *MemoryAllocationPolicyStore) List() []*AllocationPolicy {
	out := []*AllocationPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationPolicyStore() AllocationPolicyStore {
	return &MemoryAllocationPolicyStore{Items: map[string]*AllocationPolicy{}, Order: []string{}}
}

// CachedAllocationPolicyStore serves reads from a short-lived cache in front of another store.
type CachedAllocationPolicyStore struct {
	Inner  AllocationPolicyStore
	Cache  *cache.TTLCache[*AllocationPolicy]
	Hits   int
	Misses int
}

var _ AllocationPolicyStore = (*CachedAllocationPolicyStore)(nil)

func (c *CachedAllocationPolicyStore) Find(code string) (*AllocationPolicy, bool) {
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

func (c *CachedAllocationPolicyStore) Save(item *AllocationPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationPolicyStore) List() []*AllocationPolicy {
	return c.Inner.List()
}

func NewCachedAllocationPolicyStore(inner AllocationPolicyStore, ttl int, clockValue clock.Clock) AllocationPolicyStore {
	return &CachedAllocationPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationPolicy](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationPolicyQuery selects allocation policies. Empty fields match all.
type AllocationPolicyQuery struct {
	Locale          string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (a *AllocationPolicyQuery) Matches(item *AllocationPolicy) bool {
	if a.Locale != "" && text.Normalize(item.Locale) != text.Normalize(a.Locale) {
		return false
	}
	if item.ReorderPoint < a.MinReorderPoint {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationPolicyQuery) Apply(items []*AllocationPolicy) []*AllocationPolicy {
	matched := collections.Filter(items, func(candidate *AllocationPolicy) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationPolicies(store AllocationPolicyStore, query *AllocationPolicyQuery) []*AllocationPolicy {
	return query.Apply(store.List())
}

// AllocationPolicyModifier is one step of the allocation policy calculation.
type AllocationPolicyModifier interface {
	Describe() string
	Adjust(item *AllocationPolicy, value float64) float64
}

type AllocationPolicyReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ AllocationPolicyModifier = (*AllocationPolicyReorderPointOffsetAdjuster)(nil)

func (a *AllocationPolicyReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", a.Weight)
}

func (a *AllocationPolicyReorderPointOffsetAdjuster) Adjust(item *AllocationPolicy, value float64) float64 {
	return value + float64(item.ReorderPoint)*a.Weight
}

type LocaleAllocationPolicyAdjuster struct {
	Factors map[string]float64
}

var _ AllocationPolicyModifier = (*LocaleAllocationPolicyAdjuster)(nil)

func (l *LocaleAllocationPolicyAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleAllocationPolicyAdjuster) Adjust(item *AllocationPolicy, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedAllocationPolicyAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AllocationPolicyModifier = (*FlaggedAllocationPolicyAdjuster)(nil)

func (f *FlaggedAllocationPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAllocationPolicyAdjuster) Adjust(item *AllocationPolicy, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredAllocationPolicyAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AllocationPolicyModifier = (*TieredAllocationPolicyAdjuster)(nil)

func (tapa *TieredAllocationPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tapa.Bounds))
}

func (tapa *TieredAllocationPolicyAdjuster) Adjust(item *AllocationPolicy, value float64) float64 {
	for index := range len(tapa.Bounds) {
		if value <= tapa.Bounds[index] && index < len(tapa.Rates) {
			return value * tapa.Rates[index]
		}
	}
	return value
}

type CapAllocationPolicyAdjuster struct {
	Cap float64
}

var _ AllocationPolicyModifier = (*CapAllocationPolicyAdjuster)(nil)

func (c *CapAllocationPolicyAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAllocationPolicyAdjuster) Adjust(item *AllocationPolicy, value float64) float64 {
	return min(value, c.Cap)
}

// AllocationPolicyEngine runs the allocation policy steps in order and keeps a trace of each.
type AllocationPolicyEngine struct {
	Steps   []AllocationPolicyModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationPolicyEngine) Price(item *AllocationPolicy) float64 {
	current := item.WeightedExposure()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AllocationPolicyEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationPolicyEngine) EvaluateAll(items []*AllocationPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAllocationPolicyEngine(flagsValue *flags.Registry) *AllocationPolicyEngine {
	return &AllocationPolicyEngine{
		Steps: []AllocationPolicyModifier{
			&AllocationPolicyReorderPointOffsetAdjuster{Weight: 0.43},
			&LocaleAllocationPolicyAdjuster{Factors: map[string]float64{"east": 1.16}},
			&FlaggedAllocationPolicyAdjuster{
				Flags:   flagsValue,
				Flag:    "allocation-policy-pending",
				Percent: -4.4,
			},
			&TieredAllocationPolicyAdjuster{Bounds: []float64{1382.0, 2338.0}, Rates: []float64{1.01, 1.18}},
			&CapAllocationPolicyAdjuster{Cap: 27363.0},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 67332.1,
	}
}

// AllocationPolicyView how screens and exports show a allocation policy.
type AllocationPolicyView struct {
	CodeText     string
	TitleText    string
	PackSize     string
	Notes        string
	Capacity     string
	Discount     string
	ReorderPoint string
	Locale       string
	Checksum     string
	TaxCodeText  string
	Source       string
	StatusLabel  string
}

func ToAllocationPolicyView(item *AllocationPolicy) *AllocationPolicyView {
	return &AllocationPolicyView{
		CodeText:     item.Code,
		TitleText:    item.Title,
		PackSize:     strconv.Itoa(item.PackSize),
		Notes:        item.Notes,
		Capacity:     strconv.Itoa(item.Capacity),
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Locale:       item.Locale,
		Checksum:     item.Checksum,
		TaxCodeText:  text.Truncate(item.TaxCode, 120),
		Source:       item.Source,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationPolicyViews(items []*AllocationPolicy) []*AllocationPolicyView {
	views := []*AllocationPolicyView{}
	for _, item := range items {
		views = append(views, ToAllocationPolicyView(item))
	}
	return views
}

func SumAllocationPolicyView(view *AllocationPolicyView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedCapacity) + parsedDiscount, nil
}

// AllocationPolicyManager moves allocation policies through their life cycle and keeps a journal of what it
// did.
type AllocationPolicyManager struct {
	Store     AllocationPolicyStore
	Validator *AllocationPolicyValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AllocationPolicyEngine
}

func (a *AllocationPolicyManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AllocationPolicyManager) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation policy %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AllocationPolicyStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (a *AllocationPolicyManager) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation policy %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AllocationPolicyStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (a *AllocationPolicyManager) Evaluate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("allocation policy %v not found", code)
	}
	result := a.Engine.Price(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AllocationPolicyManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAllocationPolicyManager(store AllocationPolicyStore, clockValue clock.Clock, flagsValue *flags.Registry) *AllocationPolicyManager {
	return &AllocationPolicyManager{
		Store:     store,
		Validator: DefaultAllocationPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAllocationPolicyEngine(flagsValue),
	}
}

// ProbeAllocationPolicy runs the default retry policy against a probe that succeeds late.
func ProbeAllocationPolicy() int {
	policy := retry.DefaultPolicy("allocation-policy")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyAllocationPolicy names the band a allocation policy score falls in.
func ClassifyAllocationPolicy(score float64) string {
	if score < 7.8 {
		return "low"
	}
	if score < 11.7 {
		return "minimal"
	}
	if score < 52.2 {
		return "watch"
	}
	if score < 67.3 {
		return "critical"
	}
	return "elevated"
}
