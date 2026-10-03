package policy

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DelistingPolicyRule is a rule a delisting policy must pass. Check returns its problems, or none.
type DelistingPolicyRule interface {
	Check(item *DelistingPolicy) []string
}

type DelistingPolicyFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ DelistingPolicyRule = (*DelistingPolicyFloorValueRangeRule)(nil)

func (d *DelistingPolicyFloorValueRangeRule) Check(item *DelistingPolicy) []string {
	value := item.FloorValue
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, d.Max))
	}
	return problems
}

type DelistingPolicyAllowedCodeRule struct {
	Allowed []string
}

var _ DelistingPolicyRule = (*DelistingPolicyAllowedCodeRule)(nil)

func (d *DelistingPolicyAllowedCodeRule) Check(item *DelistingPolicy) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

type DelistingPolicyRequiredBrandRule struct {
	Message string
}

var _ DelistingPolicyRule = (*DelistingPolicyRequiredBrandRule)(nil)

func (d *DelistingPolicyRequiredBrandRule) Check(item *DelistingPolicy) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingPolicyTitleLengthRule struct {
	MaxLength int
}

var _ DelistingPolicyRule = (*DelistingPolicyTitleLengthRule)(nil)

func (d *DelistingPolicyTitleLengthRule) Check(item *DelistingPolicy) []string {
	size := len(item.Title)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingPolicyVendorIDLengthRule struct {
	MaxLength int
}

var _ DelistingPolicyRule = (*DelistingPolicyVendorIDLengthRule)(nil)

func (d *DelistingPolicyVendorIDLengthRule) Check(item *DelistingPolicy) []string {
	size := len(item.VendorID)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingPolicyRequiredTitleRule struct {
	Message string
}

var _ DelistingPolicyRule = (*DelistingPolicyRequiredTitleRule)(nil)

func (d *DelistingPolicyRequiredTitleRule) Check(item *DelistingPolicy) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DelistingPolicyValidator runs every rule of a delisting policy.
type DelistingPolicyValidator struct {
	Rules []DelistingPolicyRule
}

func (d *DelistingPolicyValidator) Validate(item *DelistingPolicy) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DelistingPolicyValidator) RequireValid(item *DelistingPolicy) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingPolicyValidator) ValidateAll(items []*DelistingPolicy) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingPolicyValidator() *DelistingPolicyValidator {
	return &DelistingPolicyValidator{
		Rules: []DelistingPolicyRule{
			&DelistingPolicyFloorValueRangeRule{Min: 8.3, Max: 4036.8},
			&DelistingPolicyAllowedCodeRule{Allowed: []string{"scheduled", "capped", "fallback"}},
			&DelistingPolicyRequiredBrandRule{Message: "delisting policy needs this field"},
			&DelistingPolicyTitleLengthRule{MaxLength: 255},
			&DelistingPolicyVendorIDLengthRule{MaxLength: 1000},
			&DelistingPolicyRequiredTitleRule{Message: "delisting policy needs a value"},
		},
	}
}

// DelistingPolicyStore keeps delisting policies by code.
type DelistingPolicyStore interface {
	Find(code string) (*DelistingPolicy, bool)
	Save(item *DelistingPolicy)
	Remove(code string) bool
	List() []*DelistingPolicy
}

// MemoryDelistingPolicyStore keeps records in memory, in the order they were first saved.
type MemoryDelistingPolicyStore struct {
	Items map[string]*DelistingPolicy
	Order []string
}

var _ DelistingPolicyStore = (*MemoryDelistingPolicyStore)(nil)

func (m *MemoryDelistingPolicyStore) Find(code string) (*DelistingPolicy, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingPolicyStore) Save(item *DelistingPolicy) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingPolicyStore) Remove(code string) bool {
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

func (m *MemoryDelistingPolicyStore) List() []*DelistingPolicy {
	out := []*DelistingPolicy{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingPolicyStore() DelistingPolicyStore {
	return &MemoryDelistingPolicyStore{Items: map[string]*DelistingPolicy{}, Order: []string{}}
}

// CachedDelistingPolicyStore serves reads from a short-lived cache in front of another store.
type CachedDelistingPolicyStore struct {
	Inner  DelistingPolicyStore
	Cache  *cache.TTLCache[*DelistingPolicy]
	Hits   int
	Misses int
}

var _ DelistingPolicyStore = (*CachedDelistingPolicyStore)(nil)

func (c *CachedDelistingPolicyStore) Find(code string) (*DelistingPolicy, bool) {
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

func (c *CachedDelistingPolicyStore) Save(item *DelistingPolicy) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingPolicyStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingPolicyStore) List() []*DelistingPolicy {
	return c.Inner.List()
}

func NewCachedDelistingPolicyStore(inner DelistingPolicyStore, ttl int, clockValue clock.Clock) DelistingPolicyStore {
	return &CachedDelistingPolicyStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingPolicy](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingPolicyQuery selects delisting policies. Empty fields match all.
type DelistingPolicyQuery struct {
	Title        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (d *DelistingPolicyQuery) Matches(item *DelistingPolicy) bool {
	if d.Title != "" && text.Normalize(item.Title) != text.Normalize(d.Title) {
		return false
	}
	if item.UpdatedAt < d.MinUpdatedAt {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingPolicyQuery) Apply(items []*DelistingPolicy) []*DelistingPolicy {
	matched := collections.Filter(items, func(candidate *DelistingPolicy) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingPolicies(store DelistingPolicyStore, query *DelistingPolicyQuery) []*DelistingPolicy {
	return query.Apply(store.List())
}

// DelistingPolicyModifier is one step of the delisting policy calculation.
type DelistingPolicyModifier interface {
	Describe() string
	Adjust(item *DelistingPolicy, value float64) float64
}

type PercentDelistingPolicyAdjuster struct {
	Percent float64
}

var _ DelistingPolicyModifier = (*PercentDelistingPolicyAdjuster)(nil)

func (p *PercentDelistingPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDelistingPolicyAdjuster) Adjust(item *DelistingPolicy, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedDelistingPolicyAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DelistingPolicyModifier = (*FlaggedDelistingPolicyAdjuster)(nil)

func (f *FlaggedDelistingPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDelistingPolicyAdjuster) Adjust(item *DelistingPolicy, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingDelistingPolicyAdjuster struct {
	Step float64
}

var _ DelistingPolicyModifier = (*RoundingDelistingPolicyAdjuster)(nil)

func (r *RoundingDelistingPolicyAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDelistingPolicyAdjuster) Adjust(item *DelistingPolicy, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredDelistingPolicyAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DelistingPolicyModifier = (*TieredDelistingPolicyAdjuster)(nil)

func (tdpa *TieredDelistingPolicyAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdpa.Bounds))
}

func (tdpa *TieredDelistingPolicyAdjuster) Adjust(item *DelistingPolicy, value float64) float64 {
	for index := range len(tdpa.Bounds) {
		if value <= tdpa.Bounds[index] && index < len(tdpa.Rates) {
			return value * tdpa.Rates[index]
		}
	}
	return value
}

// DelistingPolicyEngine runs the delisting policy steps in order and keeps a trace of each.
type DelistingPolicyEngine struct {
	Steps   []DelistingPolicyModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingPolicyEngine) Evaluate(item *DelistingPolicy) float64 {
	current := item.EffectiveLoad()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DelistingPolicyEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingPolicyEngine) EvaluateAll(items []*DelistingPolicy) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDelistingPolicyEngine(flagsValue *flags.Registry) *DelistingPolicyEngine {
	return &DelistingPolicyEngine{
		Steps: []DelistingPolicyModifier{
			&PercentDelistingPolicyAdjuster{Percent: -19.1},
			&FlaggedDelistingPolicyAdjuster{Flags: flagsValue, Flag: "delisting-policy-rolling", Percent: 6.1},
			&RoundingDelistingPolicyAdjuster{Step: 5.0},
			&TieredDelistingPolicyAdjuster{
				Bounds: []float64{468.0, 4086.0, 6201.0, 7747.0},
				Rates:  []float64{1.2, 1.19, 1.13, 1.06},
			},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 45716.1,
	}
}

// DelistingPolicyView how screens and exports show a delisting policy.
type DelistingPolicyView struct {
	Code           string
	Title          string
	UpdatedAt      string
	Ceiling        string
	ListPrice      string
	FloorValueText string
	BrandText      string
	VendorID       string
	StatusLabel    string
}

func ToDelistingPolicyView(item *DelistingPolicy) *DelistingPolicyView {
	return &DelistingPolicyView{
		Code:           item.Code,
		Title:          item.Title,
		UpdatedAt:      strconv.Itoa(item.UpdatedAt),
		Ceiling:        strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		ListPrice:      strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		BrandText:      item.Brand,
		VendorID:       item.VendorID,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingPolicyViews(items []*DelistingPolicy) []*DelistingPolicyView {
	views := []*DelistingPolicyView{}
	for _, item := range items {
		views = append(views, ToDelistingPolicyView(item))
	}
	return views
}

func SumDelistingPolicyView(view *DelistingPolicyView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedCeiling + parsedListPrice, nil
}

// DelistingPolicyReport totals of delisting policies by title.
type DelistingPolicyReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingPolicyReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingPolicyReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDelistingPolicyReport(title string, items []*DelistingPolicy, clockValue clock.Clock) *DelistingPolicyReport {
	groups := collections.GroupBy(items, func(entry *DelistingPolicy) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DelistingPolicy) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &DelistingPolicyReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DelistingPolicyService moves delisting policies through their life cycle and keeps a journal of what it
// did.
type DelistingPolicyService struct {
	Store     DelistingPolicyStore
	Validator *DelistingPolicyValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DelistingPolicyEngine
}

func (d *DelistingPolicyService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DelistingPolicyService) Submit(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting policy %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DelistingPolicyStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (d *DelistingPolicyService) Close(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting policy %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DelistingPolicyStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (d *DelistingPolicyService) Score(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("delisting policy %v not found", code)
	}
	result := d.Engine.Evaluate(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DelistingPolicyService) Audit(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDelistingPolicyService(store DelistingPolicyStore, clockValue clock.Clock, flagsValue *flags.Registry) *DelistingPolicyService {
	return &DelistingPolicyService{
		Store:     store,
		Validator: DefaultDelistingPolicyValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDelistingPolicyEngine(flagsValue),
	}
}

// ProbeDelistingPolicy runs the default retry policy against a probe that succeeds late.
func ProbeDelistingPolicy() int {
	policyValue := retry.DefaultPolicy("delisting-policy")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeDelistingPolicyCode puts a delisting policy code in its canonical DP- form.
func NormalizeDelistingPolicyCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DP-") {
		return clean
	}
	return fmt.Sprintf("DP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeDelistingPolicyLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func DelistingPolicyWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.64
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
