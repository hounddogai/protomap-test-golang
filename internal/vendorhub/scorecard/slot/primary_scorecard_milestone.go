package slot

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

// PrimaryScorecardMilestoneStatus where a primary scorecard milestone is in its life cycle.
type PrimaryScorecardMilestoneStatus string

const (
	PrimaryScorecardMilestoneStatusCreated   PrimaryScorecardMilestoneStatus = "created"
	PrimaryScorecardMilestoneStatusValidated PrimaryScorecardMilestoneStatus = "validated"
	PrimaryScorecardMilestoneStatusPublished PrimaryScorecardMilestoneStatus = "published"
	PrimaryScorecardMilestoneStatusRetired   PrimaryScorecardMilestoneStatus = "retired"
)

// PrimaryScorecardMilestone is a primary scorecard milestone as the scorecard team keeps it.
type PrimaryScorecardMilestone struct {
	Code         string
	Label        string
	BasketSize   int
	OwnerID      string
	Channel      string
	DiscountRate float64
	Amount       float64
	Tags         []string
	PromoCode    string
	VendorID     string
	ReorderPoint int
	Status       PrimaryScorecardMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryScorecardMilestone) IsTerminal() bool {
	switch p.Status {
	case PrimaryScorecardMilestoneStatusRetired:
		return true
	}
	return false
}

func (p *PrimaryScorecardMilestone) CanMoveTo(next PrimaryScorecardMilestoneStatus) bool {
	switch p.Status {
	case PrimaryScorecardMilestoneStatusCreated:
		return next == PrimaryScorecardMilestoneStatusPublished || next == PrimaryScorecardMilestoneStatusRetired
	case PrimaryScorecardMilestoneStatusValidated:
		switch next {
		case PrimaryScorecardMilestoneStatusPublished:
			return true
		}
		return false
	case PrimaryScorecardMilestoneStatusPublished:
		switch next {
		case PrimaryScorecardMilestoneStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryScorecardMilestone) MoveTo(next PrimaryScorecardMilestoneStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary scorecard milestone %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryScorecardMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Label)
}

func (p *PrimaryScorecardMilestone) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PrimaryScorecardMilestone) EffectiveVolume() float64 {
	return math.Round((float64(p.BasketSize)+p.DiscountRate)*100) / 100
}

func (p *PrimaryScorecardMilestone) Copy() *PrimaryScorecardMilestone {
	return &PrimaryScorecardMilestone{
		Code:         p.Code,
		Label:        p.Label,
		BasketSize:   p.BasketSize,
		OwnerID:      p.OwnerID,
		Channel:      p.Channel,
		DiscountRate: p.DiscountRate,
		Amount:       p.Amount,
		Tags:         p.Tags,
		PromoCode:    p.PromoCode,
		VendorID:     p.VendorID,
		ReorderPoint: p.ReorderPoint,
		Status:       p.Status,
	}
}

func (p *PrimaryScorecardMilestone) GroupKey() string {
	return text.Normalize(p.Channel)
}

// NewPrimaryScorecardMilestone starts a primary scorecard milestone in status created.
func NewPrimaryScorecardMilestone(code string, label string) *PrimaryScorecardMilestone {
	return &PrimaryScorecardMilestone{
		Code:         code,
		Label:        label,
		BasketSize:   0,
		OwnerID:      "",
		Channel:      "",
		DiscountRate: 0.0,
		Amount:       0.0,
		Tags:         []string{},
		PromoCode:    "",
		VendorID:     "",
		ReorderPoint: 0,
		Status:       PrimaryScorecardMilestoneStatusCreated,
	}
}

// PrimaryScorecardMilestoneRule is a rule a primary scorecard milestone must pass. Check returns its
// problems, or none.
type PrimaryScorecardMilestoneRule interface {
	Check(item *PrimaryScorecardMilestone) []string
}

type PrimaryScorecardMilestoneDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryScorecardMilestoneRule = (*PrimaryScorecardMilestoneDiscountRateRangeRule)(nil)

func (p *PrimaryScorecardMilestoneDiscountRateRangeRule) Check(item *PrimaryScorecardMilestone) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryScorecardMilestoneAmountRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryScorecardMilestoneRule = (*PrimaryScorecardMilestoneAmountRangeRule)(nil)

func (p *PrimaryScorecardMilestoneAmountRangeRule) Check(item *PrimaryScorecardMilestone) []string {
	value := item.Amount
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryScorecardMilestoneOwnerIDLengthRule struct {
	MaxLength int
}

var _ PrimaryScorecardMilestoneRule = (*PrimaryScorecardMilestoneOwnerIDLengthRule)(nil)

func (p *PrimaryScorecardMilestoneOwnerIDLengthRule) Check(item *PrimaryScorecardMilestone) []string {
	size := len(item.OwnerID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryScorecardMilestoneLabelLengthRule struct {
	MaxLength int
}

var _ PrimaryScorecardMilestoneRule = (*PrimaryScorecardMilestoneLabelLengthRule)(nil)

func (p *PrimaryScorecardMilestoneLabelLengthRule) Check(item *PrimaryScorecardMilestone) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PrimaryScorecardMilestoneValidator runs every rule of a primary scorecard milestone.
type PrimaryScorecardMilestoneValidator struct {
	Rules []PrimaryScorecardMilestoneRule
}

func (p *PrimaryScorecardMilestoneValidator) Validate(item *PrimaryScorecardMilestone) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryScorecardMilestoneValidator) RequireValid(item *PrimaryScorecardMilestone) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryScorecardMilestoneValidator) ValidateAll(items []*PrimaryScorecardMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryScorecardMilestoneValidator() *PrimaryScorecardMilestoneValidator {
	return &PrimaryScorecardMilestoneValidator{
		Rules: []PrimaryScorecardMilestoneRule{
			&PrimaryScorecardMilestoneDiscountRateRangeRule{Min: 3.7, Max: 3476.8},
			&PrimaryScorecardMilestoneAmountRangeRule{Min: 3.8, Max: 234.3},
			&PrimaryScorecardMilestoneOwnerIDLengthRule{MaxLength: 80},
			&PrimaryScorecardMilestoneLabelLengthRule{MaxLength: 3600},
		},
	}
}

// PrimaryScorecardMilestoneStore keeps primary scorecard milestones by code.
type PrimaryScorecardMilestoneStore interface {
	Find(code string) (*PrimaryScorecardMilestone, bool)
	Save(item *PrimaryScorecardMilestone)
	Remove(code string) bool
	List() []*PrimaryScorecardMilestone
}

// MemoryPrimaryScorecardMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryScorecardMilestoneStore struct {
	Items map[string]*PrimaryScorecardMilestone
	Order []string
}

var _ PrimaryScorecardMilestoneStore = (*MemoryPrimaryScorecardMilestoneStore)(nil)

func (m *MemoryPrimaryScorecardMilestoneStore) Find(code string) (*PrimaryScorecardMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryScorecardMilestoneStore) Save(item *PrimaryScorecardMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryScorecardMilestoneStore) Remove(code string) bool {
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

func (m *MemoryPrimaryScorecardMilestoneStore) List() []*PrimaryScorecardMilestone {
	out := []*PrimaryScorecardMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryScorecardMilestoneStore() PrimaryScorecardMilestoneStore {
	return &MemoryPrimaryScorecardMilestoneStore{
		Items: map[string]*PrimaryScorecardMilestone{},
		Order: []string{},
	}
}

// CachedPrimaryScorecardMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryScorecardMilestoneStore struct {
	Inner  PrimaryScorecardMilestoneStore
	Cache  *cache.TTLCache[*PrimaryScorecardMilestone]
	Hits   int
	Misses int
}

var _ PrimaryScorecardMilestoneStore = (*CachedPrimaryScorecardMilestoneStore)(nil)

func (c *CachedPrimaryScorecardMilestoneStore) Find(code string) (*PrimaryScorecardMilestone, bool) {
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

func (c *CachedPrimaryScorecardMilestoneStore) Save(item *PrimaryScorecardMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryScorecardMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryScorecardMilestoneStore) List() []*PrimaryScorecardMilestone {
	return c.Inner.List()
}

func NewCachedPrimaryScorecardMilestoneStore(inner PrimaryScorecardMilestoneStore, ttl int, clockValue clock.Clock) PrimaryScorecardMilestoneStore {
	return &CachedPrimaryScorecardMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryScorecardMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryScorecardMilestoneQuery selects primary scorecard milestones. Empty fields match all.
type PrimaryScorecardMilestoneQuery struct {
	Channel         string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (p *PrimaryScorecardMilestoneQuery) Matches(item *PrimaryScorecardMilestone) bool {
	if p.Channel != "" && text.Normalize(item.Channel) != text.Normalize(p.Channel) {
		return false
	}
	if item.ReorderPoint < p.MinReorderPoint {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryScorecardMilestoneQuery) Apply(items []*PrimaryScorecardMilestone) []*PrimaryScorecardMilestone {
	matched := collections.Filter(items, func(candidate *PrimaryScorecardMilestone) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryScorecardMilestones(store PrimaryScorecardMilestoneStore, query *PrimaryScorecardMilestoneQuery) []*PrimaryScorecardMilestone {
	return query.Apply(store.List())
}

// PrimaryScorecardMilestoneFactor is one step of the primary scorecard milestone calculation.
type PrimaryScorecardMilestoneFactor interface {
	Describe() string
	Adjust(item *PrimaryScorecardMilestone, value float64) float64
}

type PrimaryScorecardMilestoneDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ PrimaryScorecardMilestoneFactor = (*PrimaryScorecardMilestoneDiscountRateOffsetAdjuster)(nil)

func (p *PrimaryScorecardMilestoneDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", p.Weight)
}

func (p *PrimaryScorecardMilestoneDiscountRateOffsetAdjuster) Adjust(item *PrimaryScorecardMilestone, value float64) float64 {
	return value + item.DiscountRate*p.Weight
}

type CapPrimaryScorecardMilestoneAdjuster struct {
	Cap float64
}

var _ PrimaryScorecardMilestoneFactor = (*CapPrimaryScorecardMilestoneAdjuster)(nil)

func (c *CapPrimaryScorecardMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryScorecardMilestoneAdjuster) Adjust(item *PrimaryScorecardMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type PercentPrimaryScorecardMilestoneAdjuster struct {
	Percent float64
}

var _ PrimaryScorecardMilestoneFactor = (*PercentPrimaryScorecardMilestoneAdjuster)(nil)

func (p *PercentPrimaryScorecardMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryScorecardMilestoneAdjuster) Adjust(item *PrimaryScorecardMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredPrimaryScorecardMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryScorecardMilestoneFactor = (*TieredPrimaryScorecardMilestoneAdjuster)(nil)

func (tpsma *TieredPrimaryScorecardMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpsma.Bounds))
}

func (tpsma *TieredPrimaryScorecardMilestoneAdjuster) Adjust(item *PrimaryScorecardMilestone, value float64) float64 {
	for index := range len(tpsma.Bounds) {
		if value <= tpsma.Bounds[index] && index < len(tpsma.Rates) {
			return value * tpsma.Rates[index]
		}
	}
	return value
}

type MinimumPrimaryScorecardMilestoneAdjuster struct {
	Minimum float64
}

var _ PrimaryScorecardMilestoneFactor = (*MinimumPrimaryScorecardMilestoneAdjuster)(nil)

func (m *MinimumPrimaryScorecardMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPrimaryScorecardMilestoneAdjuster) Adjust(item *PrimaryScorecardMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ChannelPrimaryScorecardMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryScorecardMilestoneFactor = (*ChannelPrimaryScorecardMilestoneAdjuster)(nil)

func (c *ChannelPrimaryScorecardMilestoneAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelPrimaryScorecardMilestoneAdjuster) Adjust(item *PrimaryScorecardMilestone, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PrimaryScorecardMilestoneEngine runs the primary scorecard milestone steps in order and keeps a trace of
// each.
type PrimaryScorecardMilestoneEngine struct {
	Steps   []PrimaryScorecardMilestoneFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryScorecardMilestoneEngine) Price(item *PrimaryScorecardMilestone) float64 {
	current := item.EffectiveVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PrimaryScorecardMilestoneEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryScorecardMilestoneEngine) EvaluateAll(items []*PrimaryScorecardMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPrimaryScorecardMilestoneEngine() *PrimaryScorecardMilestoneEngine {
	return &PrimaryScorecardMilestoneEngine{
		Steps: []PrimaryScorecardMilestoneFactor{
			&PrimaryScorecardMilestoneDiscountRateOffsetAdjuster{Weight: 1.51},
			&CapPrimaryScorecardMilestoneAdjuster{Cap: 46329.0},
			&PercentPrimaryScorecardMilestoneAdjuster{Percent: -8.3},
			&TieredPrimaryScorecardMilestoneAdjuster{
				Bounds: []float64{262.0, 3335.0, 4664.0, 5155.0},
				Rates:  []float64{0.94, 0.94, 1.15, 1.14},
			},
			&MinimumPrimaryScorecardMilestoneAdjuster{Minimum: 14.3},
			&ChannelPrimaryScorecardMilestoneAdjuster{Factors: map[string]float64{"retail": 1.33}},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 49339.0,
	}
}

// PrimaryScorecardMilestoneWorkflow moves primary scorecard milestones through their life cycle and keeps a
// journal of what it did.
type PrimaryScorecardMilestoneWorkflow struct {
	Store     PrimaryScorecardMilestoneStore
	Validator *PrimaryScorecardMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PrimaryScorecardMilestoneEngine
}

func (p *PrimaryScorecardMilestoneWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryScorecardMilestoneWorkflow) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary scorecard milestone %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryScorecardMilestoneStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PrimaryScorecardMilestoneWorkflow) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary scorecard milestone %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryScorecardMilestoneStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PrimaryScorecardMilestoneWorkflow) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("primary scorecard milestone %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PrimaryScorecardMilestoneWorkflow) Audit(cutoff int) int {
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

func NewPrimaryScorecardMilestoneWorkflow(store PrimaryScorecardMilestoneStore, clockValue clock.Clock) *PrimaryScorecardMilestoneWorkflow {
	return &PrimaryScorecardMilestoneWorkflow{
		Store:     store,
		Validator: DefaultPrimaryScorecardMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPrimaryScorecardMilestoneEngine(),
	}
}

// NormalizePrimaryScorecardMilestoneCode puts a primary scorecard milestone code in its canonical PSM- form.
func NormalizePrimaryScorecardMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PSM-") {
		return clean
	}
	return fmt.Sprintf("PSM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PrimaryScorecardMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
