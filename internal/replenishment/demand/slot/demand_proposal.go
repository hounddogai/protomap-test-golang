package slot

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

// DemandProposalStatus where a demand proposal is in its life cycle.
type DemandProposalStatus string

const (
	DemandProposalStatusProposed  DemandProposalStatus = "proposed"
	DemandProposalStatusApproved  DemandProposalStatus = "approved"
	DemandProposalStatusRejected  DemandProposalStatus = "rejected"
	DemandProposalStatusWithdrawn DemandProposalStatus = "withdrawn"
)

// DemandProposal is a demand proposal as the demand team keeps it.
type DemandProposal struct {
	Code      string
	Title     string
	ListPrice float64
	PackSize  int
	Segment   string
	Cost      float64
	Revision  int
	Status    DemandProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandProposal) IsTerminal() bool {
	switch d.Status {
	case DemandProposalStatusWithdrawn:
		return true
	}
	return false
}

func (d *DemandProposal) CanMoveTo(next DemandProposalStatus) bool {
	switch d.Status {
	case DemandProposalStatusProposed:
		return next == DemandProposalStatusRejected
	case DemandProposalStatusApproved:
		switch next {
		case DemandProposalStatusRejected:
			return true
		}
		return false
	case DemandProposalStatusRejected:
		switch next {
		case DemandProposalStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (d *DemandProposal) MoveTo(next DemandProposalStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand proposal %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Revision += 1
	return nil
}

func (d *DemandProposal) Label() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Title)
}

func (d *DemandProposal) EffectiveLoad() float64 {
	return math.Round(d.Cost*d.ListPrice*100) / 100
}

func (d *DemandProposal) Copy() *DemandProposal {
	return &DemandProposal{
		Code:      d.Code,
		Title:     d.Title,
		ListPrice: d.ListPrice,
		PackSize:  d.PackSize,
		Segment:   d.Segment,
		Cost:      d.Cost,
		Revision:  d.Revision,
		Status:    d.Status,
	}
}

func (d *DemandProposal) GroupKey() string {
	return text.Normalize(d.Segment)
}

// NewDemandProposal starts a demand proposal in status proposed.
func NewDemandProposal(code string, title string) *DemandProposal {
	return &DemandProposal{
		Code:      code,
		Title:     title,
		ListPrice: 0.0,
		PackSize:  0,
		Segment:   "",
		Cost:      0.0,
		Revision:  0,
		Status:    DemandProposalStatusProposed,
	}
}

// DemandProposalRule is a rule a demand proposal must pass. Check returns its problems, or none.
type DemandProposalRule interface {
	Check(item *DemandProposal) []string
}

type DemandProposalRequiredSegmentRule struct {
	Message string
}

var _ DemandProposalRule = (*DemandProposalRequiredSegmentRule)(nil)

func (d *DemandProposalRequiredSegmentRule) Check(item *DemandProposal) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandProposalRequiredCodeRule struct {
	Message string
}

var _ DemandProposalRule = (*DemandProposalRequiredCodeRule)(nil)

func (d *DemandProposalRequiredCodeRule) Check(item *DemandProposal) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandProposalTitleLengthRule struct {
	MaxLength int
}

var _ DemandProposalRule = (*DemandProposalTitleLengthRule)(nil)

func (d *DemandProposalTitleLengthRule) Check(item *DemandProposal) []string {
	size := len(item.Title)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DemandProposalListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ DemandProposalRule = (*DemandProposalListPriceRangeRule)(nil)

func (d *DemandProposalListPriceRangeRule) Check(item *DemandProposal) []string {
	value := item.ListPrice
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DemandProposalPackSizeRangeRule struct {
	Min int
	Max int
}

var _ DemandProposalRule = (*DemandProposalPackSizeRangeRule)(nil)

func (d *DemandProposalPackSizeRangeRule) Check(item *DemandProposal) []string {
	value := item.PackSize
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, d.Max))
	}
	return problems
}

type DemandProposalAllowedCodeRule struct {
	Allowed []string
}

var _ DemandProposalRule = (*DemandProposalAllowedCodeRule)(nil)

func (d *DemandProposalAllowedCodeRule) Check(item *DemandProposal) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

// DemandProposalValidator runs every rule of a demand proposal.
type DemandProposalValidator struct {
	Rules []DemandProposalRule
}

func (d *DemandProposalValidator) Validate(item *DemandProposal) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DemandProposalValidator) RequireValid(item *DemandProposal) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandProposalValidator) ValidateAll(items []*DemandProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandProposalValidator() *DemandProposalValidator {
	return &DemandProposalValidator{
		Rules: []DemandProposalRule{
			&DemandProposalRequiredSegmentRule{Message: "demand proposal needs a value"},
			&DemandProposalRequiredCodeRule{Message: "demand proposal needs this field"},
			&DemandProposalTitleLengthRule{MaxLength: 64},
			&DemandProposalListPriceRangeRule{Min: 4.6, Max: 4490.6},
			&DemandProposalPackSizeRangeRule{Min: 16, Max: 64},
			&DemandProposalAllowedCodeRule{Allowed: []string{"fallback", "primary"}},
		},
	}
}

// DemandProposalStore keeps demand proposals by code.
type DemandProposalStore interface {
	Find(code string) (*DemandProposal, bool)
	Save(item *DemandProposal)
	Remove(code string) bool
	List() []*DemandProposal
}

// MemoryDemandProposalStore keeps records in memory, in the order they were first saved.
type MemoryDemandProposalStore struct {
	Items map[string]*DemandProposal
	Order []string
}

var _ DemandProposalStore = (*MemoryDemandProposalStore)(nil)

func (m *MemoryDemandProposalStore) Find(code string) (*DemandProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandProposalStore) Save(item *DemandProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandProposalStore) Remove(code string) bool {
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

func (m *MemoryDemandProposalStore) List() []*DemandProposal {
	out := []*DemandProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandProposalStore() DemandProposalStore {
	return &MemoryDemandProposalStore{Items: map[string]*DemandProposal{}, Order: []string{}}
}

// CachedDemandProposalStore serves reads from a short-lived cache in front of another store.
type CachedDemandProposalStore struct {
	Inner  DemandProposalStore
	Cache  *cache.TTLCache[*DemandProposal]
	Hits   int
	Misses int
}

var _ DemandProposalStore = (*CachedDemandProposalStore)(nil)

func (c *CachedDemandProposalStore) Find(code string) (*DemandProposal, bool) {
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

func (c *CachedDemandProposalStore) Save(item *DemandProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandProposalStore) List() []*DemandProposal {
	return c.Inner.List()
}

func NewCachedDemandProposalStore(inner DemandProposalStore, ttl int, clockValue clock.Clock) DemandProposalStore {
	return &CachedDemandProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandProposal](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandProposalQuery selects demand proposals. Empty fields match all.
type DemandProposalQuery struct {
	Segment  string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (d *DemandProposalQuery) Matches(item *DemandProposal) bool {
	if d.Segment != "" && text.Normalize(item.Segment) != text.Normalize(d.Segment) {
		return false
	}
	if item.Cost < d.MinCost {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandProposalQuery) Apply(items []*DemandProposal) []*DemandProposal {
	matched := collections.Filter(items, func(candidate *DemandProposal) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandProposals(store DemandProposalStore, query *DemandProposalQuery) []*DemandProposal {
	return query.Apply(store.List())
}

// DemandProposalAdjuster is one step of the demand proposal calculation.
type DemandProposalAdjuster interface {
	Describe() string
	Adjust(item *DemandProposal, value float64) float64
}

type DemandProposalRevisionOffsetAdjuster struct {
	Weight float64
}

var _ DemandProposalAdjuster = (*DemandProposalRevisionOffsetAdjuster)(nil)

func (d *DemandProposalRevisionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus revision times %v", d.Weight)
}

func (d *DemandProposalRevisionOffsetAdjuster) Adjust(item *DemandProposal, value float64) float64 {
	return value + float64(item.Revision)*d.Weight
}

type FlaggedDemandProposalAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DemandProposalAdjuster = (*FlaggedDemandProposalAdjuster)(nil)

func (f *FlaggedDemandProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDemandProposalAdjuster) Adjust(item *DemandProposal, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapDemandProposalAdjuster struct {
	Cap float64
}

var _ DemandProposalAdjuster = (*CapDemandProposalAdjuster)(nil)

func (c *CapDemandProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDemandProposalAdjuster) Adjust(item *DemandProposal, value float64) float64 {
	return min(value, c.Cap)
}

type SegmentDemandProposalAdjuster struct {
	Factors map[string]float64
}

var _ DemandProposalAdjuster = (*SegmentDemandProposalAdjuster)(nil)

func (s *SegmentDemandProposalAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentDemandProposalAdjuster) Adjust(item *DemandProposal, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingDemandProposalAdjuster struct {
	Step float64
}

var _ DemandProposalAdjuster = (*RoundingDemandProposalAdjuster)(nil)

func (r *RoundingDemandProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDemandProposalAdjuster) Adjust(item *DemandProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentDemandProposalAdjuster struct {
	Percent float64
}

var _ DemandProposalAdjuster = (*PercentDemandProposalAdjuster)(nil)

func (p *PercentDemandProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDemandProposalAdjuster) Adjust(item *DemandProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// DemandProposalEngine runs the demand proposal steps in order and keeps a trace of each.
type DemandProposalEngine struct {
	Steps   []DemandProposalAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandProposalEngine) Evaluate(item *DemandProposal) float64 {
	current := item.EffectiveLoad()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DemandProposalEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandProposalEngine) EvaluateAll(items []*DemandProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDemandProposalEngine(flagsValue *flags.Registry) *DemandProposalEngine {
	return &DemandProposalEngine{
		Steps: []DemandProposalAdjuster{
			&DemandProposalRevisionOffsetAdjuster{Weight: 0.72},
			&FlaggedDemandProposalAdjuster{Flags: flagsValue, Flag: "demand-proposal-weighted", Percent: -7.8},
			&CapDemandProposalAdjuster{Cap: 33896.0},
			&SegmentDemandProposalAdjuster{
				Factors: map[string]float64{"north": 1.0, "online": 0.74, "east": 1.24},
			},
			&RoundingDemandProposalAdjuster{Step: 1.0},
			&PercentDemandProposalAdjuster{Percent: 18.7},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 22659.2,
	}
}

// DemandProposalWorkflow moves demand proposals through their life cycle and keeps a journal of what it did.
type DemandProposalWorkflow struct {
	Store     DemandProposalStore
	Validator *DemandProposalValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DemandProposalEngine
}

func (d *DemandProposalWorkflow) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DemandProposalWorkflow) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand proposal %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DemandProposalStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (d *DemandProposalWorkflow) Retire(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand proposal %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DemandProposalStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (d *DemandProposalWorkflow) Estimate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("demand proposal %v not found", code)
	}
	result := d.Engine.Evaluate(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DemandProposalWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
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

func NewDemandProposalWorkflow(store DemandProposalStore, clockValue clock.Clock, flagsValue *flags.Registry) *DemandProposalWorkflow {
	return &DemandProposalWorkflow{
		Store:     store,
		Validator: DefaultDemandProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDemandProposalEngine(flagsValue),
	}
}

func DemandProposalBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func MergeDemandProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyDemandProposal names the band a demand proposal score falls in.
func ClassifyDemandProposal(score float64) string {
	if score < 51.0 {
		return "critical"
	}
	if score < 92.6 {
		return "minimal"
	}
	return "elevated"
}

// DemandProposalBudgetFit counts how many amounts fit in a budget of 17556.0, in order.
func DemandProposalBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 17556.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
