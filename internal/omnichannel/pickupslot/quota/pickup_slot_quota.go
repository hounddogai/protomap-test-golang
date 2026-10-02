// Package quota holds the pickup slot quota records of omnichannel's pickup slot work, and the rules, stores,
// and calculations around them.
package quota

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PickupSlotQuotaStatus where a pickup slot quota is in its life cycle.
type PickupSlotQuotaStatus string

const (
	PickupSlotQuotaStatusNew     PickupSlotQuotaStatus = "new"
	PickupSlotQuotaStatusQueued  PickupSlotQuotaStatus = "queued"
	PickupSlotQuotaStatusRunning PickupSlotQuotaStatus = "running"
	PickupSlotQuotaStatusDone    PickupSlotQuotaStatus = "done"
	PickupSlotQuotaStatusFailed  PickupSlotQuotaStatus = "failed"
)

// PickupSlotQuota is one pickup slot quota, with what the planners need to act on it.
type PickupSlotQuota struct {
	Code        string
	Label       string
	Margin      float64
	Revision    int
	Rate        float64
	Segment     string
	Description string
	Status      PickupSlotQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotQuota) IsTerminal() bool {
	switch p.Status {
	case PickupSlotQuotaStatusFailed:
		return true
	}
	return false
}

func (p *PickupSlotQuota) CanMoveTo(next PickupSlotQuotaStatus) bool {
	switch p.Status {
	case PickupSlotQuotaStatusNew:
		return next == PickupSlotQuotaStatusDone
	case PickupSlotQuotaStatusQueued:
		return next == PickupSlotQuotaStatusDone
	case PickupSlotQuotaStatusRunning:
		return next == PickupSlotQuotaStatusDone
	case PickupSlotQuotaStatusDone:
		return next == PickupSlotQuotaStatusFailed
	}
	return false
}

func (p *PickupSlotQuota) MoveTo(next PickupSlotQuotaStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot quota %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Revision += 1
	return nil
}

func (p *PickupSlotQuota) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PickupSlotQuota) AdjustedValue() float64 {
	return math.Round(p.Margin*float64(p.Revision)*100) / 100
}

func (p *PickupSlotQuota) Copy() *PickupSlotQuota {
	return &PickupSlotQuota{
		Code:        p.Code,
		Label:       p.Label,
		Margin:      p.Margin,
		Revision:    p.Revision,
		Rate:        p.Rate,
		Segment:     p.Segment,
		Description: p.Description,
		Status:      p.Status,
	}
}

func (p *PickupSlotQuota) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPickupSlotQuota starts a pickup slot quota in status new.
func NewPickupSlotQuota(code string, label string) *PickupSlotQuota {
	return &PickupSlotQuota{
		Code:        code,
		Label:       label,
		Margin:      0.0,
		Revision:    0,
		Rate:        0.0,
		Segment:     "",
		Description: "",
		Status:      PickupSlotQuotaStatusNew,
	}
}

// PickupSlotQuotaRule is a rule a pickup slot quota must pass. Check returns its problems, or none.
type PickupSlotQuotaRule interface {
	Check(item *PickupSlotQuota) []string
}

type PickupSlotQuotaRequiredLabelRule struct {
	Message string
}

var _ PickupSlotQuotaRule = (*PickupSlotQuotaRequiredLabelRule)(nil)

func (p *PickupSlotQuotaRequiredLabelRule) Check(item *PickupSlotQuota) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotQuotaRequiredSegmentRule struct {
	Message string
}

var _ PickupSlotQuotaRule = (*PickupSlotQuotaRequiredSegmentRule)(nil)

func (p *PickupSlotQuotaRequiredSegmentRule) Check(item *PickupSlotQuota) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotQuotaMarginRangeRule struct {
	Min float64
	Max float64
}

var _ PickupSlotQuotaRule = (*PickupSlotQuotaMarginRangeRule)(nil)

func (p *PickupSlotQuotaMarginRangeRule) Check(item *PickupSlotQuota) []string {
	value := item.Margin
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PickupSlotQuotaRequiredCodeRule struct {
	Message string
}

var _ PickupSlotQuotaRule = (*PickupSlotQuotaRequiredCodeRule)(nil)

func (p *PickupSlotQuotaRequiredCodeRule) Check(item *PickupSlotQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotQuotaRevisionRangeRule struct {
	Min int
	Max int
}

var _ PickupSlotQuotaRule = (*PickupSlotQuotaRevisionRangeRule)(nil)

func (p *PickupSlotQuotaRevisionRangeRule) Check(item *PickupSlotQuota) []string {
	value := item.Revision
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PickupSlotQuotaValidator runs every rule of a pickup slot quota.
type PickupSlotQuotaValidator struct {
	Rules []PickupSlotQuotaRule
}

func (p *PickupSlotQuotaValidator) Validate(item *PickupSlotQuota) []string {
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

func (p *PickupSlotQuotaValidator) RequireValid(item *PickupSlotQuota) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotQuotaValidator) ValidateAll(items []*PickupSlotQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotQuotaValidator() *PickupSlotQuotaValidator {
	return &PickupSlotQuotaValidator{
		Rules: []PickupSlotQuotaRule{
			&PickupSlotQuotaRequiredLabelRule{Message: "pickup slot quota needs this field"},
			&PickupSlotQuotaRequiredSegmentRule{Message: "pickup slot quota needs an entry"},
			&PickupSlotQuotaMarginRangeRule{Min: 9.9, Max: 4551.1},
			&PickupSlotQuotaRequiredCodeRule{Message: "pickup slot quota needs an entry"},
			&PickupSlotQuotaRevisionRangeRule{Min: 255, Max: 86400},
		},
	}
}

// PickupSlotQuotaStore keeps pickup slot quotas by code.
type PickupSlotQuotaStore interface {
	Find(code string) (*PickupSlotQuota, bool)
	Save(item *PickupSlotQuota)
	Remove(code string) bool
	List() []*PickupSlotQuota
}

// MemoryPickupSlotQuotaStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotQuotaStore struct {
	Items map[string]*PickupSlotQuota
	Order []string
}

var _ PickupSlotQuotaStore = (*MemoryPickupSlotQuotaStore)(nil)

func (m *MemoryPickupSlotQuotaStore) Find(code string) (*PickupSlotQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotQuotaStore) Save(item *PickupSlotQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotQuotaStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotQuotaStore) List() []*PickupSlotQuota {
	out := []*PickupSlotQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotQuotaStore() PickupSlotQuotaStore {
	return &MemoryPickupSlotQuotaStore{Items: map[string]*PickupSlotQuota{}, Order: []string{}}
}

// CachedPickupSlotQuotaStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotQuotaStore struct {
	Inner  PickupSlotQuotaStore
	Cache  *cache.TTLCache[*PickupSlotQuota]
	Hits   int
	Misses int
}

var _ PickupSlotQuotaStore = (*CachedPickupSlotQuotaStore)(nil)

func (c *CachedPickupSlotQuotaStore) Find(code string) (*PickupSlotQuota, bool) {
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

func (c *CachedPickupSlotQuotaStore) Save(item *PickupSlotQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotQuotaStore) List() []*PickupSlotQuota {
	return c.Inner.List()
}

func NewCachedPickupSlotQuotaStore(inner PickupSlotQuotaStore, ttl int, clockValue clock.Clock) PickupSlotQuotaStore {
	return &CachedPickupSlotQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotQuota](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotQuotaQuery selects pickup slot quotas. Empty fields match all.
type PickupSlotQuotaQuery struct {
	Segment   string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (p *PickupSlotQuotaQuery) Matches(item *PickupSlotQuota) bool {
	if p.Segment != "" && text.Normalize(item.Segment) != text.Normalize(p.Segment) {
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

func (p *PickupSlotQuotaQuery) Apply(items []*PickupSlotQuota) []*PickupSlotQuota {
	matched := collections.Filter(items, func(candidate *PickupSlotQuota) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotQuotas(store PickupSlotQuotaStore, query *PickupSlotQuotaQuery) []*PickupSlotQuota {
	return query.Apply(store.List())
}

// PickupSlotQuotaStep is one step of the pickup slot quota calculation.
type PickupSlotQuotaStep interface {
	Describe() string
	Adjust(item *PickupSlotQuota, value float64) float64
}

type TieredPickupSlotQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PickupSlotQuotaStep = (*TieredPickupSlotQuotaAdjuster)(nil)

func (tpsqa *TieredPickupSlotQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpsqa.Bounds))
}

func (tpsqa *TieredPickupSlotQuotaAdjuster) Adjust(item *PickupSlotQuota, value float64) float64 {
	for index := range len(tpsqa.Bounds) {
		if value <= tpsqa.Bounds[index] && index < len(tpsqa.Rates) {
			return value * tpsqa.Rates[index]
		}
	}
	return value
}

type CapPickupSlotQuotaAdjuster struct {
	Cap float64
}

var _ PickupSlotQuotaStep = (*CapPickupSlotQuotaAdjuster)(nil)

func (c *CapPickupSlotQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPickupSlotQuotaAdjuster) Adjust(item *PickupSlotQuota, value float64) float64 {
	return min(value, c.Cap)
}

type PickupSlotQuotaRevisionOffsetAdjuster struct {
	Weight float64
}

var _ PickupSlotQuotaStep = (*PickupSlotQuotaRevisionOffsetAdjuster)(nil)

func (p *PickupSlotQuotaRevisionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus revision times %v", p.Weight)
}

func (p *PickupSlotQuotaRevisionOffsetAdjuster) Adjust(item *PickupSlotQuota, value float64) float64 {
	return value + float64(item.Revision)*p.Weight
}

type SegmentPickupSlotQuotaAdjuster struct {
	Factors map[string]float64
}

var _ PickupSlotQuotaStep = (*SegmentPickupSlotQuotaAdjuster)(nil)

func (s *SegmentPickupSlotQuotaAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentPickupSlotQuotaAdjuster) Adjust(item *PickupSlotQuota, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingPickupSlotQuotaAdjuster struct {
	Step float64
}

var _ PickupSlotQuotaStep = (*RoundingPickupSlotQuotaAdjuster)(nil)

func (r *RoundingPickupSlotQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPickupSlotQuotaAdjuster) Adjust(item *PickupSlotQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentPickupSlotQuotaAdjuster struct {
	Percent float64
}

var _ PickupSlotQuotaStep = (*PercentPickupSlotQuotaAdjuster)(nil)

func (p *PercentPickupSlotQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPickupSlotQuotaAdjuster) Adjust(item *PickupSlotQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PickupSlotQuotaEngine runs the pickup slot quota steps in order and keeps a trace of each.
type PickupSlotQuotaEngine struct {
	Steps   []PickupSlotQuotaStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PickupSlotQuotaEngine) Compute(item *PickupSlotQuota) float64 {
	current := item.AdjustedValue()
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

func (p *PickupSlotQuotaEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PickupSlotQuotaEngine) EvaluateAll(items []*PickupSlotQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPickupSlotQuotaEngine() *PickupSlotQuotaEngine {
	return &PickupSlotQuotaEngine{
		Steps: []PickupSlotQuotaStep{
			&TieredPickupSlotQuotaAdjuster{
				Bounds: []float64{4313.0, 4717.0, 7735.0},
				Rates:  []float64{1.02, 1.02, 0.98},
			},
			&CapPickupSlotQuotaAdjuster{Cap: 5911.0},
			&PickupSlotQuotaRevisionOffsetAdjuster{Weight: 0.78},
			&SegmentPickupSlotQuotaAdjuster{
				Factors: map[string]float64{"central": 1.24, "retail": 1.37, "online": 0.97},
			},
			&RoundingPickupSlotQuotaAdjuster{Step: 0.05},
			&PercentPickupSlotQuotaAdjuster{Percent: 20.1},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 55087.3,
	}
}

// PickupSlotQuotaWorkflow moves pickup slot quotas through their life cycle and keeps a journal of what it
// did.
type PickupSlotQuotaWorkflow struct {
	Store     PickupSlotQuotaStore
	Validator *PickupSlotQuotaValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PickupSlotQuotaEngine
}

func (p *PickupSlotQuotaWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PickupSlotQuotaWorkflow) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot quota %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PickupSlotQuotaStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (p *PickupSlotQuotaWorkflow) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot quota %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PickupSlotQuotaStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (p *PickupSlotQuotaWorkflow) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pickup slot quota %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PickupSlotQuotaWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPickupSlotQuotaWorkflow(store PickupSlotQuotaStore, clockValue clock.Clock) *PickupSlotQuotaWorkflow {
	return &PickupSlotQuotaWorkflow{
		Store:     store,
		Validator: DefaultPickupSlotQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPickupSlotQuotaEngine(),
	}
}

func PickupSlotQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func PickupSlotQuotaWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.35
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizePickupSlotQuotaCode puts a pickup slot quota code in its canonical PSQ- form.
func NormalizePickupSlotQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PSQ-") {
		return clean
	}
	return fmt.Sprintf("PSQ-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyPickupSlotQuota names the band a pickup slot quota score falls in.
func ClassifyPickupSlotQuota(score float64) string {
	if score < 18.6 {
		return "elevated"
	}
	if score < 53.4 {
		return "medium"
	}
	if score < 71.6 {
		return "watch"
	}
	if score < 98.1 {
		return "ok"
	}
	return "high"
}
