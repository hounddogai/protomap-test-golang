// Package slot holds the variance slot records of ledgerops's variance work, and the rules, stores, and
// calculations around them.
package slot

import (
	"fmt"
	"math"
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

// VarianceSlotStatus where a variance slot is in its life cycle.
type VarianceSlotStatus string

const (
	VarianceSlotStatusIdle     VarianceSlotStatus = "idle"
	VarianceSlotStatusWarming  VarianceSlotStatus = "warming"
	VarianceSlotStatusReady    VarianceSlotStatus = "ready"
	VarianceSlotStatusDraining VarianceSlotStatus = "draining"
	VarianceSlotStatusStopped  VarianceSlotStatus = "stopped"
)

// VarianceSlot is the record of a variance slot and its current status.
type VarianceSlot struct {
	Code    string
	Name    string
	Tags    []string
	TaxCode string
	Ratio   float64
	Status  VarianceSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceSlot) IsTerminal() bool {
	switch v.Status {
	case VarianceSlotStatusStopped:
		return true
	}
	return false
}

func (v *VarianceSlot) CanMoveTo(next VarianceSlotStatus) bool {
	switch v.Status {
	case VarianceSlotStatusIdle:
		switch next {
		case VarianceSlotStatusStopped:
			return true
		}
		return false
	case VarianceSlotStatusWarming:
		return next == VarianceSlotStatusDraining || next == VarianceSlotStatusStopped
	case VarianceSlotStatusReady:
		switch next {
		case VarianceSlotStatusDraining, VarianceSlotStatusStopped:
			return true
		}
		return false
	case VarianceSlotStatusDraining:
		return next == VarianceSlotStatusStopped
	}
	return false
}

func (v *VarianceSlot) MoveTo(next VarianceSlotStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance slot %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	return nil
}

func (v *VarianceSlot) Label() string {
	return fmt.Sprintf("%v / %v", v.Code, v.Name)
}

func (v *VarianceSlot) HasTag(tag string) bool {
	for _, candidate := range v.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (v *VarianceSlot) MeasuredValue() float64 {
	return v.Ratio
}

func (v *VarianceSlot) Copy() *VarianceSlot {
	return &VarianceSlot{
		Code:    v.Code,
		Name:    v.Name,
		Tags:    v.Tags,
		TaxCode: v.TaxCode,
		Ratio:   v.Ratio,
		Status:  v.Status,
	}
}

func (v *VarianceSlot) GroupKey() string {
	return text.Normalize(v.Name)
}

// NewVarianceSlot starts a variance slot in status idle.
func NewVarianceSlot(code string, name string) *VarianceSlot {
	return &VarianceSlot{
		Code:    code,
		Name:    name,
		Tags:    []string{},
		TaxCode: "",
		Ratio:   0.0,
		Status:  VarianceSlotStatusIdle,
	}
}

// VarianceSlotRule is a rule a variance slot must pass. Check returns its problems, or none.
type VarianceSlotRule interface {
	Check(item *VarianceSlot) []string
}

type VarianceSlotAllowedNameRule struct {
	Allowed []string
}

var _ VarianceSlotRule = (*VarianceSlotAllowedNameRule)(nil)

func (v *VarianceSlotAllowedNameRule) Check(item *VarianceSlot) []string {
	if len(v.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(v.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is expired", item.Name)}
	}
	return []string{}
}

type VarianceSlotCodePrefixRule struct {
	Prefix string
}

var _ VarianceSlotRule = (*VarianceSlotCodePrefixRule)(nil)

func (v *VarianceSlotCodePrefixRule) Check(item *VarianceSlot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(v.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", v.Prefix)}
	}
	return []string{}
}

type VarianceSlotTaxCodeLengthRule struct {
	MaxLength int
}

var _ VarianceSlotRule = (*VarianceSlotTaxCodeLengthRule)(nil)

func (v *VarianceSlotTaxCodeLengthRule) Check(item *VarianceSlot) []string {
	size := len(item.TaxCode)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

// VarianceSlotValidator runs every rule of a variance slot.
type VarianceSlotValidator struct {
	Rules []VarianceSlotRule
}

func (v *VarianceSlotValidator) Validate(item *VarianceSlot) []string {
	problems := []string{}
	for _, rule := range v.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (v *VarianceSlotValidator) RequireValid(item *VarianceSlot) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceSlotValidator) ValidateAll(items []*VarianceSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceSlotValidator() *VarianceSlotValidator {
	return &VarianceSlotValidator{
		Rules: []VarianceSlotRule{
			&VarianceSlotAllowedNameRule{Allowed: []string{"scheduled", "lenient", "rolling"}},
			&VarianceSlotCodePrefixRule{Prefix: "OPS"},
			&VarianceSlotTaxCodeLengthRule{MaxLength: 3600},
		},
	}
}

// VarianceSlotStore keeps variance slots by code.
type VarianceSlotStore interface {
	Find(code string) (*VarianceSlot, bool)
	Save(item *VarianceSlot)
	Remove(code string) bool
	List() []*VarianceSlot
}

// MemoryVarianceSlotStore keeps records in memory, in the order they were first saved.
type MemoryVarianceSlotStore struct {
	Items map[string]*VarianceSlot
	Order []string
}

var _ VarianceSlotStore = (*MemoryVarianceSlotStore)(nil)

func (m *MemoryVarianceSlotStore) Find(code string) (*VarianceSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceSlotStore) Save(item *VarianceSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceSlotStore) Remove(code string) bool {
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

func (m *MemoryVarianceSlotStore) List() []*VarianceSlot {
	out := []*VarianceSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceSlotStore() VarianceSlotStore {
	return &MemoryVarianceSlotStore{Items: map[string]*VarianceSlot{}, Order: []string{}}
}

// CachedVarianceSlotStore serves reads from a short-lived cache in front of another store.
type CachedVarianceSlotStore struct {
	Inner  VarianceSlotStore
	Cache  *cache.TTLCache[*VarianceSlot]
	Hits   int
	Misses int
}

var _ VarianceSlotStore = (*CachedVarianceSlotStore)(nil)

func (c *CachedVarianceSlotStore) Find(code string) (*VarianceSlot, bool) {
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

func (c *CachedVarianceSlotStore) Save(item *VarianceSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceSlotStore) List() []*VarianceSlot {
	return c.Inner.List()
}

func NewCachedVarianceSlotStore(inner VarianceSlotStore, ttl int, clockValue clock.Clock) VarianceSlotStore {
	return &CachedVarianceSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceSlot](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceSlotQuery selects variance slots. Empty fields match all.
type VarianceSlotQuery struct {
	Name     string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (v *VarianceSlotQuery) Matches(item *VarianceSlot) bool {
	if v.Name != "" && text.Normalize(item.Name) != text.Normalize(v.Name) {
		return false
	}
	if item.Ratio < v.MinRatio {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceSlotQuery) Apply(items []*VarianceSlot) []*VarianceSlot {
	matched := collections.Filter(items, func(candidate *VarianceSlot) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceSlots(store VarianceSlotStore, query *VarianceSlotQuery) []*VarianceSlot {
	return query.Apply(store.List())
}

// VarianceSlotModifier is one step of the variance slot calculation.
type VarianceSlotModifier interface {
	Describe() string
	Adjust(item *VarianceSlot, value float64) float64
}

type TieredVarianceSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ VarianceSlotModifier = (*TieredVarianceSlotAdjuster)(nil)

func (tvsa *TieredVarianceSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tvsa.Bounds))
}

func (tvsa *TieredVarianceSlotAdjuster) Adjust(item *VarianceSlot, value float64) float64 {
	for index := range len(tvsa.Bounds) {
		if value <= tvsa.Bounds[index] && index < len(tvsa.Rates) {
			return value * tvsa.Rates[index]
		}
	}
	return value
}

type FlaggedVarianceSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ VarianceSlotModifier = (*FlaggedVarianceSlotAdjuster)(nil)

func (f *FlaggedVarianceSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedVarianceSlotAdjuster) Adjust(item *VarianceSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentVarianceSlotAdjuster struct {
	Percent float64
}

var _ VarianceSlotModifier = (*PercentVarianceSlotAdjuster)(nil)

func (p *PercentVarianceSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentVarianceSlotAdjuster) Adjust(item *VarianceSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// VarianceSlotEngine runs the variance slot steps in order and keeps a trace of each.
type VarianceSlotEngine struct {
	Steps   []VarianceSlotModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (v *VarianceSlotEngine) Evaluate(item *VarianceSlot) float64 {
	current := item.MeasuredValue()
	v.Trace = []string{}
	for _, step := range v.Steps {
		next := step.Adjust(item, current)
		v.Trace = append(v.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, v.Floor, v.Ceiling)
}

func (v *VarianceSlotEngine) Explain() string {
	return strings.Join(v.Trace, "\n")
}

func (v *VarianceSlotEngine) EvaluateAll(items []*VarianceSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = v.Evaluate(item)
	}
	return results
}

func DefaultVarianceSlotEngine(flagsValue *flags.Registry) *VarianceSlotEngine {
	return &VarianceSlotEngine{
		Steps: []VarianceSlotModifier{
			&TieredVarianceSlotAdjuster{
				Bounds: []float64{1959.0, 6738.0, 7048.0, 7692.0},
				Rates:  []float64{1.04, 1.17, 0.85, 0.87},
			},
			&FlaggedVarianceSlotAdjuster{Flags: flagsValue, Flag: "variance-slot-rolling", Percent: 1.3},
			&PercentVarianceSlotAdjuster{Percent: 8.8},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 1204.6,
	}
}

// VarianceSlotView how screens and exports show a variance slot.
type VarianceSlotView struct {
	Code        string
	Name        string
	TaxCodeText string
	Ratio       string
	StatusLabel string
}

func ToVarianceSlotView(item *VarianceSlot) *VarianceSlotView {
	return &VarianceSlotView{
		Code:        item.Code,
		Name:        item.Name,
		TaxCodeText: text.Truncate(item.TaxCode, 80),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToVarianceSlotViews(items []*VarianceSlot) []*VarianceSlotView {
	views := []*VarianceSlotView{}
	for _, item := range items {
		views = append(views, ToVarianceSlotView(item))
	}
	return views
}

func SumVarianceSlotView(view *VarianceSlotView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedRatio, nil
}

// ClassifyVarianceSlot names the band a variance slot score falls in.
func ClassifyVarianceSlot(score float64) string {
	if score < 12.4 {
		return "critical"
	}
	if score < 35.4 {
		return "low"
	}
	if score < 37.9 {
		return "ok"
	}
	if score < 75.3 {
		return "high"
	}
	return "watch"
}

func VarianceSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func VarianceSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.56
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
