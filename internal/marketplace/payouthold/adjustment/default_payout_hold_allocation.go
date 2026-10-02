package adjustment

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultPayoutHoldAllocationStatus where a default payout hold allocation is in its life cycle.
type DefaultPayoutHoldAllocationStatus string

const (
	DefaultPayoutHoldAllocationStatusIdle     DefaultPayoutHoldAllocationStatus = "idle"
	DefaultPayoutHoldAllocationStatusWarming  DefaultPayoutHoldAllocationStatus = "warming"
	DefaultPayoutHoldAllocationStatusReady    DefaultPayoutHoldAllocationStatus = "ready"
	DefaultPayoutHoldAllocationStatusDraining DefaultPayoutHoldAllocationStatus = "draining"
	DefaultPayoutHoldAllocationStatusStopped  DefaultPayoutHoldAllocationStatus = "stopped"
)

// DefaultPayoutHoldAllocation is a default payout hold allocation as the payout hold team keeps it.
type DefaultPayoutHoldAllocation struct {
	Code       string
	Name       string
	Approved   bool
	EndsAt     int
	BasketSize int
	Label      string
	Visible    bool
	StartsAt   int
	SKU        string
	Ratio      float64
	Status     DefaultPayoutHoldAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultPayoutHoldAllocation) IsTerminal() bool {
	switch d.Status {
	case DefaultPayoutHoldAllocationStatusStopped:
		return true
	}
	return false
}

func (d *DefaultPayoutHoldAllocation) CanMoveTo(next DefaultPayoutHoldAllocationStatus) bool {
	switch d.Status {
	case DefaultPayoutHoldAllocationStatusIdle:
		return next == DefaultPayoutHoldAllocationStatusReady || next == DefaultPayoutHoldAllocationStatusDraining
	case DefaultPayoutHoldAllocationStatusWarming:
		switch next {
		case DefaultPayoutHoldAllocationStatusReady, DefaultPayoutHoldAllocationStatusDraining:
			return true
		}
		return false
	case DefaultPayoutHoldAllocationStatusReady:
		switch next {
		case DefaultPayoutHoldAllocationStatusDraining, DefaultPayoutHoldAllocationStatusStopped:
			return true
		}
		return false
	case DefaultPayoutHoldAllocationStatusDraining:
		switch next {
		case DefaultPayoutHoldAllocationStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultPayoutHoldAllocation) MoveTo(next DefaultPayoutHoldAllocationStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default payout hold allocation %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.EndsAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultPayoutHoldAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Name)
}

func (d *DefaultPayoutHoldAllocation) AdjustedLoad() float64 {
	return math.Round((float64(d.StartsAt)+float64(d.BasketSize))*100) / 100
}

func (d *DefaultPayoutHoldAllocation) Copy() *DefaultPayoutHoldAllocation {
	return &DefaultPayoutHoldAllocation{
		Code:       d.Code,
		Name:       d.Name,
		Approved:   d.Approved,
		EndsAt:     d.EndsAt,
		BasketSize: d.BasketSize,
		Label:      d.Label,
		Visible:    d.Visible,
		StartsAt:   d.StartsAt,
		SKU:        d.SKU,
		Ratio:      d.Ratio,
		Status:     d.Status,
	}
}

func (d *DefaultPayoutHoldAllocation) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDefaultPayoutHoldAllocation starts a default payout hold allocation in status idle.
func NewDefaultPayoutHoldAllocation(code string, name string) *DefaultPayoutHoldAllocation {
	return &DefaultPayoutHoldAllocation{
		Code:       code,
		Name:       name,
		Approved:   false,
		EndsAt:     0,
		BasketSize: 0,
		Label:      "",
		Visible:    false,
		StartsAt:   0,
		SKU:        "",
		Ratio:      0.0,
		Status:     DefaultPayoutHoldAllocationStatusIdle,
	}
}

// DefaultPayoutHoldAllocationRule is a rule a default payout hold allocation must pass. Check returns its
// problems, or none.
type DefaultPayoutHoldAllocationRule interface {
	Check(item *DefaultPayoutHoldAllocation) []string
}

type DefaultPayoutHoldAllocationApprovedGuardRule struct {
	Limit int
}

var _ DefaultPayoutHoldAllocationRule = (*DefaultPayoutHoldAllocationApprovedGuardRule)(nil)

func (d *DefaultPayoutHoldAllocationApprovedGuardRule) Check(item *DefaultPayoutHoldAllocation) []string {
	if item.Approved && item.EndsAt > d.Limit {
		return []string{fmt.Sprintf("ends at %v exceeds %v while approved", item.EndsAt, d.Limit)}
	}
	return []string{}
}

type DefaultPayoutHoldAllocationRequiredNameRule struct {
	Message string
}

var _ DefaultPayoutHoldAllocationRule = (*DefaultPayoutHoldAllocationRequiredNameRule)(nil)

func (d *DefaultPayoutHoldAllocationRequiredNameRule) Check(item *DefaultPayoutHoldAllocation) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultPayoutHoldAllocationBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ DefaultPayoutHoldAllocationRule = (*DefaultPayoutHoldAllocationBasketSizeRangeRule)(nil)

func (d *DefaultPayoutHoldAllocationBasketSizeRangeRule) Check(item *DefaultPayoutHoldAllocation) []string {
	value := item.BasketSize
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultPayoutHoldAllocationRequiredSKURule struct {
	Message string
}

var _ DefaultPayoutHoldAllocationRule = (*DefaultPayoutHoldAllocationRequiredSKURule)(nil)

func (d *DefaultPayoutHoldAllocationRequiredSKURule) Check(item *DefaultPayoutHoldAllocation) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DefaultPayoutHoldAllocationValidator runs every rule of a default payout hold allocation.
type DefaultPayoutHoldAllocationValidator struct {
	Rules []DefaultPayoutHoldAllocationRule
}

func (d *DefaultPayoutHoldAllocationValidator) Validate(item *DefaultPayoutHoldAllocation) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultPayoutHoldAllocationValidator) RequireValid(item *DefaultPayoutHoldAllocation) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultPayoutHoldAllocationValidator) ValidateAll(items []*DefaultPayoutHoldAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultPayoutHoldAllocationValidator() *DefaultPayoutHoldAllocationValidator {
	return &DefaultPayoutHoldAllocationValidator{
		Rules: []DefaultPayoutHoldAllocationRule{
			&DefaultPayoutHoldAllocationApprovedGuardRule{Limit: 1000},
			&DefaultPayoutHoldAllocationRequiredNameRule{
				Message: "default payout hold allocation needs a value",
			},
			&DefaultPayoutHoldAllocationBasketSizeRangeRule{Min: 64, Max: 80},
			&DefaultPayoutHoldAllocationRequiredSKURule{
				Message: "default payout hold allocation needs an entry",
			},
		},
	}
}

// DefaultPayoutHoldAllocationStore keeps default payout hold allocations by code.
type DefaultPayoutHoldAllocationStore interface {
	Find(code string) (*DefaultPayoutHoldAllocation, bool)
	Save(item *DefaultPayoutHoldAllocation)
	Remove(code string) bool
	List() []*DefaultPayoutHoldAllocation
}

// MemoryDefaultPayoutHoldAllocationStore keeps records in memory, in the order they were first saved.
type MemoryDefaultPayoutHoldAllocationStore struct {
	Items map[string]*DefaultPayoutHoldAllocation
	Order []string
}

var _ DefaultPayoutHoldAllocationStore = (*MemoryDefaultPayoutHoldAllocationStore)(nil)

func (m *MemoryDefaultPayoutHoldAllocationStore) Find(code string) (*DefaultPayoutHoldAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultPayoutHoldAllocationStore) Save(item *DefaultPayoutHoldAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultPayoutHoldAllocationStore) Remove(code string) bool {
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

func (m *MemoryDefaultPayoutHoldAllocationStore) List() []*DefaultPayoutHoldAllocation {
	out := []*DefaultPayoutHoldAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultPayoutHoldAllocationStore() DefaultPayoutHoldAllocationStore {
	return &MemoryDefaultPayoutHoldAllocationStore{
		Items: map[string]*DefaultPayoutHoldAllocation{},
		Order: []string{},
	}
}

// CachedDefaultPayoutHoldAllocationStore serves reads from a short-lived cache in front of another store.
type CachedDefaultPayoutHoldAllocationStore struct {
	Inner  DefaultPayoutHoldAllocationStore
	Cache  *cache.TTLCache[*DefaultPayoutHoldAllocation]
	Hits   int
	Misses int
}

var _ DefaultPayoutHoldAllocationStore = (*CachedDefaultPayoutHoldAllocationStore)(nil)

func (c *CachedDefaultPayoutHoldAllocationStore) Find(code string) (*DefaultPayoutHoldAllocation, bool) {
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

func (c *CachedDefaultPayoutHoldAllocationStore) Save(item *DefaultPayoutHoldAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultPayoutHoldAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultPayoutHoldAllocationStore) List() []*DefaultPayoutHoldAllocation {
	return c.Inner.List()
}

func NewCachedDefaultPayoutHoldAllocationStore(inner DefaultPayoutHoldAllocationStore, ttl int, clockValue clock.Clock) DefaultPayoutHoldAllocationStore {
	return &CachedDefaultPayoutHoldAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultPayoutHoldAllocation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultPayoutHoldAllocationQuery selects default payout hold allocations. Empty fields match all.
type DefaultPayoutHoldAllocationQuery struct {
	Name      string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (d *DefaultPayoutHoldAllocationQuery) Matches(item *DefaultPayoutHoldAllocation) bool {
	if d.Name != "" && text.Normalize(item.Name) != text.Normalize(d.Name) {
		return false
	}
	if item.EndsAt < d.MinEndsAt {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultPayoutHoldAllocationQuery) Apply(items []*DefaultPayoutHoldAllocation) []*DefaultPayoutHoldAllocation {
	matched := collections.Filter(items, func(candidate *DefaultPayoutHoldAllocation) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultPayoutHoldAllocations(store DefaultPayoutHoldAllocationStore, query *DefaultPayoutHoldAllocationQuery) []*DefaultPayoutHoldAllocation {
	return query.Apply(store.List())
}

// DefaultPayoutHoldAllocationModifier is one step of the default payout hold allocation calculation.
type DefaultPayoutHoldAllocationModifier interface {
	Describe() string
	Adjust(item *DefaultPayoutHoldAllocation, value float64) float64
}

type FlaggedDefaultPayoutHoldAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultPayoutHoldAllocationModifier = (*FlaggedDefaultPayoutHoldAllocationAdjuster)(nil)

func (f *FlaggedDefaultPayoutHoldAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultPayoutHoldAllocationAdjuster) Adjust(item *DefaultPayoutHoldAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type DefaultPayoutHoldAllocationBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ DefaultPayoutHoldAllocationModifier = (*DefaultPayoutHoldAllocationBasketSizeOffsetAdjuster)(nil)

func (d *DefaultPayoutHoldAllocationBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", d.Weight)
}

func (d *DefaultPayoutHoldAllocationBasketSizeOffsetAdjuster) Adjust(item *DefaultPayoutHoldAllocation, value float64) float64 {
	return value + float64(item.BasketSize)*d.Weight
}

type CapDefaultPayoutHoldAllocationAdjuster struct {
	Cap float64
}

var _ DefaultPayoutHoldAllocationModifier = (*CapDefaultPayoutHoldAllocationAdjuster)(nil)

func (c *CapDefaultPayoutHoldAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultPayoutHoldAllocationAdjuster) Adjust(item *DefaultPayoutHoldAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type TieredDefaultPayoutHoldAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultPayoutHoldAllocationModifier = (*TieredDefaultPayoutHoldAllocationAdjuster)(nil)

func (tdphaa *TieredDefaultPayoutHoldAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdphaa.Bounds))
}

func (tdphaa *TieredDefaultPayoutHoldAllocationAdjuster) Adjust(item *DefaultPayoutHoldAllocation, value float64) float64 {
	for index := range len(tdphaa.Bounds) {
		if value <= tdphaa.Bounds[index] && index < len(tdphaa.Rates) {
			return value * tdphaa.Rates[index]
		}
	}
	return value
}

// DefaultPayoutHoldAllocationEngine runs the default payout hold allocation steps in order and keeps a trace
// of each.
type DefaultPayoutHoldAllocationEngine struct {
	Steps   []DefaultPayoutHoldAllocationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultPayoutHoldAllocationEngine) Compute(item *DefaultPayoutHoldAllocation) float64 {
	current := item.AdjustedLoad()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultPayoutHoldAllocationEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultPayoutHoldAllocationEngine) EvaluateAll(items []*DefaultPayoutHoldAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDefaultPayoutHoldAllocationEngine(flagsValue *flags.Registry) *DefaultPayoutHoldAllocationEngine {
	return &DefaultPayoutHoldAllocationEngine{
		Steps: []DefaultPayoutHoldAllocationModifier{
			&FlaggedDefaultPayoutHoldAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "default-payout-hold-allocation-seasonal",
				Percent: -5.6,
			},
			&DefaultPayoutHoldAllocationBasketSizeOffsetAdjuster{Weight: 0.81},
			&CapDefaultPayoutHoldAllocationAdjuster{Cap: 34052.0},
			&TieredDefaultPayoutHoldAllocationAdjuster{
				Bounds: []float64{2222.0, 5191.0, 6016.0, 9487.0},
				Rates:  []float64{1.09, 0.84, 0.99, 1.11},
			},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 30391.4,
	}
}

// DefaultPayoutHoldAllocationView how screens and exports show a default payout hold allocation.
type DefaultPayoutHoldAllocationView struct {
	Code         string
	Name         string
	ApprovedText string
	EndsAtText   string
	BasketSize   string
	Label        string
	Visible      string
	StartsAtText string
	SKU          string
	Ratio        string
	StatusLabel  string
}

func ToDefaultPayoutHoldAllocationView(item *DefaultPayoutHoldAllocation) *DefaultPayoutHoldAllocationView {
	return &DefaultPayoutHoldAllocationView{
		Code:         item.Code,
		Name:         item.Name,
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		EndsAtText:   strconv.Itoa(item.EndsAt),
		BasketSize:   strconv.Itoa(item.BasketSize),
		Label:        text.Truncate(item.Label, 64),
		Visible:      fmt.Sprintf("%v", item.Visible),
		StartsAtText: strconv.Itoa(item.StartsAt),
		SKU:          item.SKU,
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultPayoutHoldAllocationViews(items []*DefaultPayoutHoldAllocation) []*DefaultPayoutHoldAllocationView {
	views := []*DefaultPayoutHoldAllocationView{}
	for _, item := range items {
		views = append(views, ToDefaultPayoutHoldAllocationView(item))
	}
	return views
}

func SumDefaultPayoutHoldAllocationView(view *DefaultPayoutHoldAllocationView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedEndsAt) + float64(parsedBasketSize) + float64(parsedStartsAt), nil
}

// ClassifyDefaultPayoutHoldAllocation names the band a default payout hold allocation score falls in.
func ClassifyDefaultPayoutHoldAllocation(score float64) string {
	if score < 38.3 {
		return "ok"
	}
	if score < 59.7 {
		return "low"
	}
	if score < 87.6 {
		return "minimal"
	}
	return "medium"
}

func DefaultPayoutHoldAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeDefaultPayoutHoldAllocationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
