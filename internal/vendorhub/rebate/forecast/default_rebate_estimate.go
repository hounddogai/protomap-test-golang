package forecast

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultRebateEstimateStatus where a default rebate estimate is in its life cycle.
type DefaultRebateEstimateStatus string

const (
	DefaultRebateEstimateStatusPlanned    DefaultRebateEstimateStatus = "planned"
	DefaultRebateEstimateStatusScheduled  DefaultRebateEstimateStatus = "scheduled"
	DefaultRebateEstimateStatusInProgress DefaultRebateEstimateStatus = "in_progress"
	DefaultRebateEstimateStatusCompleted  DefaultRebateEstimateStatus = "completed"
	DefaultRebateEstimateStatusCancelled  DefaultRebateEstimateStatus = "cancelled"
)

// DefaultRebateEstimate is a default rebate estimate as the rebate team keeps it.
type DefaultRebateEstimate struct {
	Code        string
	Title       string
	Amount      float64
	Capacity    int
	Approved    bool
	FloorValue  float64
	Label       string
	Archived    bool
	Limit       int
	ExternalRef string
	Summary     string
	Status      DefaultRebateEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultRebateEstimate) IsTerminal() bool {
	switch d.Status {
	case DefaultRebateEstimateStatusCancelled:
		return true
	}
	return false
}

func (d *DefaultRebateEstimate) CanMoveTo(next DefaultRebateEstimateStatus) bool {
	switch d.Status {
	case DefaultRebateEstimateStatusPlanned:
		switch next {
		case DefaultRebateEstimateStatusScheduled, DefaultRebateEstimateStatusCompleted:
			return true
		}
		return false
	case DefaultRebateEstimateStatusScheduled:
		switch next {
		case DefaultRebateEstimateStatusCancelled:
			return true
		}
		return false
	case DefaultRebateEstimateStatusInProgress:
		return next == DefaultRebateEstimateStatusCompleted
	case DefaultRebateEstimateStatusCompleted:
		switch next {
		case DefaultRebateEstimateStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultRebateEstimate) MoveTo(next DefaultRebateEstimateStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default rebate estimate %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultRebateEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Title)
}

func (d *DefaultRebateEstimate) ProjectedTotal() float64 {
	return math.Round(d.Amount*float64(d.Capacity)*100) / 100
}

func (d *DefaultRebateEstimate) Copy() *DefaultRebateEstimate {
	return &DefaultRebateEstimate{
		Code:        d.Code,
		Title:       d.Title,
		Amount:      d.Amount,
		Capacity:    d.Capacity,
		Approved:    d.Approved,
		FloorValue:  d.FloorValue,
		Label:       d.Label,
		Archived:    d.Archived,
		Limit:       d.Limit,
		ExternalRef: d.ExternalRef,
		Summary:     d.Summary,
		Status:      d.Status,
	}
}

func (d *DefaultRebateEstimate) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDefaultRebateEstimate starts a default rebate estimate in status planned.
func NewDefaultRebateEstimate(code string, title string) *DefaultRebateEstimate {
	return &DefaultRebateEstimate{
		Code:        code,
		Title:       title,
		Amount:      0.0,
		Capacity:    0,
		Approved:    false,
		FloorValue:  0.0,
		Label:       "",
		Archived:    false,
		Limit:       0,
		ExternalRef: "",
		Summary:     "",
		Status:      DefaultRebateEstimateStatusPlanned,
	}
}

// DefaultRebateEstimateRule is a rule a default rebate estimate must pass. Check returns its problems, or
// none.
type DefaultRebateEstimateRule interface {
	Check(item *DefaultRebateEstimate) []string
}

type DefaultRebateEstimateExternalRefLengthRule struct {
	MaxLength int
}

var _ DefaultRebateEstimateRule = (*DefaultRebateEstimateExternalRefLengthRule)(nil)

func (d *DefaultRebateEstimateExternalRefLengthRule) Check(item *DefaultRebateEstimate) []string {
	size := len(item.ExternalRef)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultRebateEstimateAmountRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultRebateEstimateRule = (*DefaultRebateEstimateAmountRangeRule)(nil)

func (d *DefaultRebateEstimateAmountRangeRule) Check(item *DefaultRebateEstimate) []string {
	value := item.Amount
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultRebateEstimateCodePrefixRule struct {
	Prefix string
}

var _ DefaultRebateEstimateRule = (*DefaultRebateEstimateCodePrefixRule)(nil)

func (d *DefaultRebateEstimateCodePrefixRule) Check(item *DefaultRebateEstimate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultRebateEstimateLabelLengthRule struct {
	MaxLength int
}

var _ DefaultRebateEstimateRule = (*DefaultRebateEstimateLabelLengthRule)(nil)

func (d *DefaultRebateEstimateLabelLengthRule) Check(item *DefaultRebateEstimate) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultRebateEstimateApprovedGuardRule struct {
	Limit float64
}

var _ DefaultRebateEstimateRule = (*DefaultRebateEstimateApprovedGuardRule)(nil)

func (d *DefaultRebateEstimateApprovedGuardRule) Check(item *DefaultRebateEstimate) []string {
	if item.Approved && item.Amount > d.Limit {
		return []string{fmt.Sprintf("amount %v exceeds %v while approved", item.Amount, d.Limit)}
	}
	return []string{}
}

type DefaultRebateEstimateLimitRangeRule struct {
	Min int
	Max int
}

var _ DefaultRebateEstimateRule = (*DefaultRebateEstimateLimitRangeRule)(nil)

func (d *DefaultRebateEstimateLimitRangeRule) Check(item *DefaultRebateEstimate) []string {
	value := item.Limit
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, d.Max))
	}
	return problems
}

// DefaultRebateEstimateValidator runs every rule of a default rebate estimate.
type DefaultRebateEstimateValidator struct {
	Rules []DefaultRebateEstimateRule
}

func (d *DefaultRebateEstimateValidator) Validate(item *DefaultRebateEstimate) []string {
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

func (d *DefaultRebateEstimateValidator) RequireValid(item *DefaultRebateEstimate) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultRebateEstimateValidator) ValidateAll(items []*DefaultRebateEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultRebateEstimateValidator() *DefaultRebateEstimateValidator {
	return &DefaultRebateEstimateValidator{
		Rules: []DefaultRebateEstimateRule{
			&DefaultRebateEstimateExternalRefLengthRule{MaxLength: 16},
			&DefaultRebateEstimateAmountRangeRule{Min: 6.0, Max: 4769.8},
			&DefaultRebateEstimateCodePrefixRule{Prefix: "X"},
			&DefaultRebateEstimateLabelLengthRule{MaxLength: 3600},
			&DefaultRebateEstimateApprovedGuardRule{Limit: 7.1},
			&DefaultRebateEstimateLimitRangeRule{Min: 120, Max: 86400},
		},
	}
}

// DefaultRebateEstimateStore keeps default rebate estimates by code.
type DefaultRebateEstimateStore interface {
	Find(code string) (*DefaultRebateEstimate, bool)
	Save(item *DefaultRebateEstimate)
	Remove(code string) bool
	List() []*DefaultRebateEstimate
}

// MemoryDefaultRebateEstimateStore keeps records in memory, in the order they were first saved.
type MemoryDefaultRebateEstimateStore struct {
	Items map[string]*DefaultRebateEstimate
	Order []string
}

var _ DefaultRebateEstimateStore = (*MemoryDefaultRebateEstimateStore)(nil)

func (m *MemoryDefaultRebateEstimateStore) Find(code string) (*DefaultRebateEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultRebateEstimateStore) Save(item *DefaultRebateEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultRebateEstimateStore) Remove(code string) bool {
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

func (m *MemoryDefaultRebateEstimateStore) List() []*DefaultRebateEstimate {
	out := []*DefaultRebateEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultRebateEstimateStore() DefaultRebateEstimateStore {
	return &MemoryDefaultRebateEstimateStore{Items: map[string]*DefaultRebateEstimate{}, Order: []string{}}
}

// CachedDefaultRebateEstimateStore serves reads from a short-lived cache in front of another store.
type CachedDefaultRebateEstimateStore struct {
	Inner  DefaultRebateEstimateStore
	Cache  *cache.TTLCache[*DefaultRebateEstimate]
	Hits   int
	Misses int
}

var _ DefaultRebateEstimateStore = (*CachedDefaultRebateEstimateStore)(nil)

func (c *CachedDefaultRebateEstimateStore) Find(code string) (*DefaultRebateEstimate, bool) {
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

func (c *CachedDefaultRebateEstimateStore) Save(item *DefaultRebateEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultRebateEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultRebateEstimateStore) List() []*DefaultRebateEstimate {
	return c.Inner.List()
}

func NewCachedDefaultRebateEstimateStore(inner DefaultRebateEstimateStore, ttl int, clockValue clock.Clock) DefaultRebateEstimateStore {
	return &CachedDefaultRebateEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultRebateEstimate](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultRebateEstimateQuery selects default rebate estimates. Empty fields match all.
type DefaultRebateEstimateQuery struct {
	Title       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (d *DefaultRebateEstimateQuery) Matches(item *DefaultRebateEstimate) bool {
	if d.Title != "" && text.Normalize(item.Title) != text.Normalize(d.Title) {
		return false
	}
	if item.Capacity < d.MinCapacity {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultRebateEstimateQuery) Apply(items []*DefaultRebateEstimate) []*DefaultRebateEstimate {
	matched := collections.Filter(items, func(candidate *DefaultRebateEstimate) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultRebateEstimates(store DefaultRebateEstimateStore, query *DefaultRebateEstimateQuery) []*DefaultRebateEstimate {
	return query.Apply(store.List())
}

// DefaultRebateEstimateStep is one step of the default rebate estimate calculation.
type DefaultRebateEstimateStep interface {
	Describe() string
	Adjust(item *DefaultRebateEstimate, value float64) float64
}

type FlaggedDefaultRebateEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultRebateEstimateStep = (*FlaggedDefaultRebateEstimateAdjuster)(nil)

func (f *FlaggedDefaultRebateEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultRebateEstimateAdjuster) Adjust(item *DefaultRebateEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentDefaultRebateEstimateAdjuster struct {
	Percent float64
}

var _ DefaultRebateEstimateStep = (*PercentDefaultRebateEstimateAdjuster)(nil)

func (p *PercentDefaultRebateEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultRebateEstimateAdjuster) Adjust(item *DefaultRebateEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredDefaultRebateEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultRebateEstimateStep = (*TieredDefaultRebateEstimateAdjuster)(nil)

func (tdrea *TieredDefaultRebateEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdrea.Bounds))
}

func (tdrea *TieredDefaultRebateEstimateAdjuster) Adjust(item *DefaultRebateEstimate, value float64) float64 {
	for index := range len(tdrea.Bounds) {
		if value <= tdrea.Bounds[index] && index < len(tdrea.Rates) {
			return value * tdrea.Rates[index]
		}
	}
	return value
}

// DefaultRebateEstimateEngine runs the default rebate estimate steps in order and keeps a trace of each.
type DefaultRebateEstimateEngine struct {
	Steps   []DefaultRebateEstimateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultRebateEstimateEngine) Evaluate(item *DefaultRebateEstimate) float64 {
	current := item.ProjectedTotal()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultRebateEstimateEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultRebateEstimateEngine) EvaluateAll(items []*DefaultRebateEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDefaultRebateEstimateEngine(flagsValue *flags.Registry) *DefaultRebateEstimateEngine {
	return &DefaultRebateEstimateEngine{
		Steps: []DefaultRebateEstimateStep{
			&FlaggedDefaultRebateEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "default-rebate-estimate-fallback",
				Percent: 3.0,
			},
			&PercentDefaultRebateEstimateAdjuster{Percent: 9.6},
			&TieredDefaultRebateEstimateAdjuster{
				Bounds: []float64{251.0, 4061.0, 4075.0, 7118.0},
				Rates:  []float64{1.01, 0.96, 0.99, 1.01},
			},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 83723.3,
	}
}

// NormalizeDefaultRebateEstimateCode puts a default rebate estimate code in its canonical DRE- form.
func NormalizeDefaultRebateEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DRE-") {
		return clean
	}
	return fmt.Sprintf("DRE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyDefaultRebateEstimate names the band a default rebate estimate score falls in.
func ClassifyDefaultRebateEstimate(score float64) string {
	if score < 9.9 {
		return "high"
	}
	if score < 39.7 {
		return "low"
	}
	if score < 44.8 {
		return "medium"
	}
	if score < 78.6 {
		return "ok"
	}
	return "minimal"
}
