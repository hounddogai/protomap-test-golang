// Package batch holds the price ladder batch records of pricingops's price ladder work, and the rules,
// stores, and calculations around them.
package batch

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderBatchStatus where a price ladder batch is in its life cycle.
type PriceLadderBatchStatus string

const (
	PriceLadderBatchStatusDraft     PriceLadderBatchStatus = "draft"
	PriceLadderBatchStatusPending   PriceLadderBatchStatus = "pending"
	PriceLadderBatchStatusActive    PriceLadderBatchStatus = "active"
	PriceLadderBatchStatusSuspended PriceLadderBatchStatus = "suspended"
	PriceLadderBatchStatusClosed    PriceLadderBatchStatus = "closed"
)

// PriceLadderBatch is the record of a price ladder batch and its current status.
type PriceLadderBatch struct {
	Code      string
	Name      string
	Label     string
	OwnerID   string
	Margin    float64
	ShelfCode string
	Version   int
	BatchSize int
	Rate      float64
	Status    PriceLadderBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderBatch) IsTerminal() bool {
	switch p.Status {
	case PriceLadderBatchStatusClosed:
		return true
	}
	return false
}

func (p *PriceLadderBatch) CanMoveTo(next PriceLadderBatchStatus) bool {
	switch p.Status {
	case PriceLadderBatchStatusDraft:
		switch next {
		case PriceLadderBatchStatusActive, PriceLadderBatchStatusClosed:
			return true
		}
		return false
	case PriceLadderBatchStatusPending:
		switch next {
		case PriceLadderBatchStatusClosed:
			return true
		}
		return false
	case PriceLadderBatchStatusActive:
		return next == PriceLadderBatchStatusSuspended || next == PriceLadderBatchStatusClosed
	case PriceLadderBatchStatusSuspended:
		switch next {
		case PriceLadderBatchStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PriceLadderBatch) MoveTo(next PriceLadderBatchStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder batch %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Version += 1
	return nil
}

func (p *PriceLadderBatch) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "price ladder batch", p.Code)
}

func (p *PriceLadderBatch) EffectiveVolume() float64 {
	return math.Round((p.Rate+float64(p.Version))*100) / 100
}

func (p *PriceLadderBatch) Copy() *PriceLadderBatch {
	return &PriceLadderBatch{
		Code:      p.Code,
		Name:      p.Name,
		Label:     p.Label,
		OwnerID:   p.OwnerID,
		Margin:    p.Margin,
		ShelfCode: p.ShelfCode,
		Version:   p.Version,
		BatchSize: p.BatchSize,
		Rate:      p.Rate,
		Status:    p.Status,
	}
}

func (p *PriceLadderBatch) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPriceLadderBatch starts a price ladder batch in status draft.
func NewPriceLadderBatch(code string, name string) *PriceLadderBatch {
	return &PriceLadderBatch{
		Code:      code,
		Name:      name,
		Label:     "",
		OwnerID:   "",
		Margin:    0.0,
		ShelfCode: "",
		Version:   0,
		BatchSize: 0,
		Rate:      0.0,
		Status:    PriceLadderBatchStatusDraft,
	}
}

// PriceLadderBatchRule is a rule a price ladder batch must pass. Check returns its problems, or none.
type PriceLadderBatchRule interface {
	Check(item *PriceLadderBatch) []string
}

type PriceLadderBatchOwnerIDLengthRule struct {
	MaxLength int
}

var _ PriceLadderBatchRule = (*PriceLadderBatchOwnerIDLengthRule)(nil)

func (p *PriceLadderBatchOwnerIDLengthRule) Check(item *PriceLadderBatch) []string {
	size := len(item.OwnerID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderBatchRateRangeRule struct {
	Min float64
	Max float64
}

var _ PriceLadderBatchRule = (*PriceLadderBatchRateRangeRule)(nil)

func (p *PriceLadderBatchRateRangeRule) Check(item *PriceLadderBatch) []string {
	value := item.Rate
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PriceLadderBatchBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ PriceLadderBatchRule = (*PriceLadderBatchBatchSizeRangeRule)(nil)

func (p *PriceLadderBatchBatchSizeRangeRule) Check(item *PriceLadderBatch) []string {
	value := item.BatchSize
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, p.Max))
	}
	return problems
}

type PriceLadderBatchRequiredNameRule struct {
	Message string
}

var _ PriceLadderBatchRule = (*PriceLadderBatchRequiredNameRule)(nil)

func (p *PriceLadderBatchRequiredNameRule) Check(item *PriceLadderBatch) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderBatchVersionRangeRule struct {
	Min int
	Max int
}

var _ PriceLadderBatchRule = (*PriceLadderBatchVersionRangeRule)(nil)

func (p *PriceLadderBatchVersionRangeRule) Check(item *PriceLadderBatch) []string {
	value := item.Version
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, p.Max))
	}
	return problems
}

// PriceLadderBatchValidator runs every rule of a price ladder batch.
type PriceLadderBatchValidator struct {
	Rules []PriceLadderBatchRule
}

func (p *PriceLadderBatchValidator) Validate(item *PriceLadderBatch) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PriceLadderBatchValidator) RequireValid(item *PriceLadderBatch) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderBatchValidator) ValidateAll(items []*PriceLadderBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderBatchValidator() *PriceLadderBatchValidator {
	return &PriceLadderBatchValidator{
		Rules: []PriceLadderBatchRule{
			&PriceLadderBatchOwnerIDLengthRule{MaxLength: 64},
			&PriceLadderBatchRateRangeRule{Min: 1.6, Max: 3806.7},
			&PriceLadderBatchBatchSizeRangeRule{Min: 16, Max: 255},
			&PriceLadderBatchRequiredNameRule{Message: "price ladder batch needs a value"},
			&PriceLadderBatchVersionRangeRule{Min: 80, Max: 1000},
		},
	}
}

// PriceLadderBatchStore keeps price ladder batches by code.
type PriceLadderBatchStore interface {
	Find(code string) (*PriceLadderBatch, bool)
	Save(item *PriceLadderBatch)
	Remove(code string) bool
	List() []*PriceLadderBatch
}

// MemoryPriceLadderBatchStore keeps records in memory, in the order they were first saved.
type MemoryPriceLadderBatchStore struct {
	Items map[string]*PriceLadderBatch
	Order []string
}

var _ PriceLadderBatchStore = (*MemoryPriceLadderBatchStore)(nil)

func (m *MemoryPriceLadderBatchStore) Find(code string) (*PriceLadderBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceLadderBatchStore) Save(item *PriceLadderBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceLadderBatchStore) Remove(code string) bool {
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

func (m *MemoryPriceLadderBatchStore) List() []*PriceLadderBatch {
	out := []*PriceLadderBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceLadderBatchStore() PriceLadderBatchStore {
	return &MemoryPriceLadderBatchStore{Items: map[string]*PriceLadderBatch{}, Order: []string{}}
}

// CachedPriceLadderBatchStore serves reads from a short-lived cache in front of another store.
type CachedPriceLadderBatchStore struct {
	Inner  PriceLadderBatchStore
	Cache  *cache.TTLCache[*PriceLadderBatch]
	Hits   int
	Misses int
}

var _ PriceLadderBatchStore = (*CachedPriceLadderBatchStore)(nil)

func (c *CachedPriceLadderBatchStore) Find(code string) (*PriceLadderBatch, bool) {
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

func (c *CachedPriceLadderBatchStore) Save(item *PriceLadderBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceLadderBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceLadderBatchStore) List() []*PriceLadderBatch {
	return c.Inner.List()
}

func NewCachedPriceLadderBatchStore(inner PriceLadderBatchStore, ttl int, clockValue clock.Clock) PriceLadderBatchStore {
	return &CachedPriceLadderBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceLadderBatch](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceLadderBatchQuery selects price ladder batches. Empty fields match all.
type PriceLadderBatchQuery struct {
	Name      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (p *PriceLadderBatchQuery) Matches(item *PriceLadderBatch) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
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

func (p *PriceLadderBatchQuery) Apply(items []*PriceLadderBatch) []*PriceLadderBatch {
	matched := collections.Filter(items, func(candidate *PriceLadderBatch) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceLadderBatches(store PriceLadderBatchStore, query *PriceLadderBatchQuery) []*PriceLadderBatch {
	return query.Apply(store.List())
}

// PriceLadderBatchStep is one step of the price ladder batch calculation.
type PriceLadderBatchStep interface {
	Describe() string
	Adjust(item *PriceLadderBatch, value float64) float64
}

type PriceLadderBatchMarginOffsetAdjuster struct {
	Weight float64
}

var _ PriceLadderBatchStep = (*PriceLadderBatchMarginOffsetAdjuster)(nil)

func (p *PriceLadderBatchMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", p.Weight)
}

func (p *PriceLadderBatchMarginOffsetAdjuster) Adjust(item *PriceLadderBatch, value float64) float64 {
	return value + item.Margin*p.Weight
}

type FlaggedPriceLadderBatchAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceLadderBatchStep = (*FlaggedPriceLadderBatchAdjuster)(nil)

func (f *FlaggedPriceLadderBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceLadderBatchAdjuster) Adjust(item *PriceLadderBatch, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumPriceLadderBatchAdjuster struct {
	Minimum float64
}

var _ PriceLadderBatchStep = (*MinimumPriceLadderBatchAdjuster)(nil)

func (m *MinimumPriceLadderBatchAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceLadderBatchAdjuster) Adjust(item *PriceLadderBatch, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type NamePriceLadderBatchAdjuster struct {
	Factors map[string]float64
}

var _ PriceLadderBatchStep = (*NamePriceLadderBatchAdjuster)(nil)

func (n *NamePriceLadderBatchAdjuster) Describe() string {
	return "by name"
}

func (n *NamePriceLadderBatchAdjuster) Adjust(item *PriceLadderBatch, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingPriceLadderBatchAdjuster struct {
	Step float64
}

var _ PriceLadderBatchStep = (*RoundingPriceLadderBatchAdjuster)(nil)

func (r *RoundingPriceLadderBatchAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceLadderBatchAdjuster) Adjust(item *PriceLadderBatch, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredPriceLadderBatchAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceLadderBatchStep = (*TieredPriceLadderBatchAdjuster)(nil)

func (tplba *TieredPriceLadderBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tplba.Bounds))
}

func (tplba *TieredPriceLadderBatchAdjuster) Adjust(item *PriceLadderBatch, value float64) float64 {
	for index := range len(tplba.Bounds) {
		if value <= tplba.Bounds[index] && index < len(tplba.Rates) {
			return value * tplba.Rates[index]
		}
	}
	return value
}

// PriceLadderBatchEngine runs the price ladder batch steps in order and keeps a trace of each.
type PriceLadderBatchEngine struct {
	Steps   []PriceLadderBatchStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderBatchEngine) Evaluate(item *PriceLadderBatch) float64 {
	current := item.EffectiveVolume()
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

func (p *PriceLadderBatchEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderBatchEngine) EvaluateAll(items []*PriceLadderBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPriceLadderBatchEngine(flagsValue *flags.Registry) *PriceLadderBatchEngine {
	return &PriceLadderBatchEngine{
		Steps: []PriceLadderBatchStep{
			&PriceLadderBatchMarginOffsetAdjuster{Weight: 1.56},
			&FlaggedPriceLadderBatchAdjuster{
				Flags:   flagsValue,
				Flag:    "price-ladder-batch-lenient",
				Percent: -1.0,
			},
			&MinimumPriceLadderBatchAdjuster{Minimum: 27.9},
			&NamePriceLadderBatchAdjuster{
				Factors: map[string]float64{"south": 1.08, "online": 0.92, "retail": 1.36},
			},
			&RoundingPriceLadderBatchAdjuster{Step: 0.25},
			&TieredPriceLadderBatchAdjuster{
				Bounds: []float64{1377.0, 4053.0, 7284.0},
				Rates:  []float64{1.2, 0.87, 1.12},
			},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 47763.6,
	}
}

// PriceLadderBatchView how screens and exports show a price ladder batch.
type PriceLadderBatchView struct {
	Code        string
	Name        string
	Label       string
	OwnerID     string
	MarginText  string
	ShelfCode   string
	Version     string
	BatchSize   string
	Rate        string
	StatusLabel string
}

func ToPriceLadderBatchView(item *PriceLadderBatch) *PriceLadderBatchView {
	return &PriceLadderBatchView{
		Code:        item.Code,
		Name:        item.Name,
		Label:       item.Label,
		OwnerID:     text.Truncate(item.OwnerID, 80),
		MarginText:  strconv.FormatFloat(item.Margin, 'f', 2, 64),
		ShelfCode:   item.ShelfCode,
		Version:     strconv.Itoa(item.Version),
		BatchSize:   strconv.Itoa(item.BatchSize),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPriceLadderBatchViews(items []*PriceLadderBatch) []*PriceLadderBatchView {
	views := []*PriceLadderBatchView{}
	for _, item := range items {
		views = append(views, ToPriceLadderBatchView(item))
	}
	return views
}

func SumPriceLadderBatchView(view *PriceLadderBatchView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return parsedMargin + float64(parsedVersion) + float64(parsedBatchSize), nil
}

// ProbePriceLadderBatch runs the default retry policy against a probe that succeeds late.
func ProbePriceLadderBatch() int {
	policy := retry.DefaultPolicy("price-ladder-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PriceLadderBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func PriceLadderBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}
