package request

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryCompetitorQuoteProposalStatus where a primary competitor quote proposal is in its life cycle.
type PrimaryCompetitorQuoteProposalStatus string

const (
	PrimaryCompetitorQuoteProposalStatusCreated   PrimaryCompetitorQuoteProposalStatus = "created"
	PrimaryCompetitorQuoteProposalStatusValidated PrimaryCompetitorQuoteProposalStatus = "validated"
	PrimaryCompetitorQuoteProposalStatusPublished PrimaryCompetitorQuoteProposalStatus = "published"
	PrimaryCompetitorQuoteProposalStatusRetired   PrimaryCompetitorQuoteProposalStatus = "retired"
)

// PrimaryCompetitorQuoteProposal is the record of a primary competitor quote proposal and its current status.
type PrimaryCompetitorQuoteProposal struct {
	Code            string
	Label           string
	StoreID         string
	Quantity        int
	DurationMinutes int
	Capacity        int
	CreatedAt       int
	LeadTimeDays    int
	Status          PrimaryCompetitorQuoteProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryCompetitorQuoteProposal) IsTerminal() bool {
	switch p.Status {
	case PrimaryCompetitorQuoteProposalStatusRetired:
		return true
	}
	return false
}

func (p *PrimaryCompetitorQuoteProposal) CanMoveTo(next PrimaryCompetitorQuoteProposalStatus) bool {
	switch p.Status {
	case PrimaryCompetitorQuoteProposalStatusCreated:
		switch next {
		case PrimaryCompetitorQuoteProposalStatusValidated, PrimaryCompetitorQuoteProposalStatusRetired:
			return true
		}
		return false
	case PrimaryCompetitorQuoteProposalStatusValidated:
		return next == PrimaryCompetitorQuoteProposalStatusPublished
	case PrimaryCompetitorQuoteProposalStatusPublished:
		return next == PrimaryCompetitorQuoteProposalStatusRetired
	}
	return false
}

func (p *PrimaryCompetitorQuoteProposal) MoveTo(next PrimaryCompetitorQuoteProposalStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary competitor quote proposal %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryCompetitorQuoteProposal) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PrimaryCompetitorQuoteProposal) WeightedValue() float64 {
	return math.Round(float64(p.Capacity)*float64(p.CreatedAt)*100) / 100
}

func (p *PrimaryCompetitorQuoteProposal) Copy() *PrimaryCompetitorQuoteProposal {
	return &PrimaryCompetitorQuoteProposal{
		Code:            p.Code,
		Label:           p.Label,
		StoreID:         p.StoreID,
		Quantity:        p.Quantity,
		DurationMinutes: p.DurationMinutes,
		Capacity:        p.Capacity,
		CreatedAt:       p.CreatedAt,
		LeadTimeDays:    p.LeadTimeDays,
		Status:          p.Status,
	}
}

func (p *PrimaryCompetitorQuoteProposal) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPrimaryCompetitorQuoteProposal starts a primary competitor quote proposal in status created.
func NewPrimaryCompetitorQuoteProposal(code string, label string) *PrimaryCompetitorQuoteProposal {
	return &PrimaryCompetitorQuoteProposal{
		Code:            code,
		Label:           label,
		StoreID:         "",
		Quantity:        0,
		DurationMinutes: 0,
		Capacity:        0,
		CreatedAt:       0,
		LeadTimeDays:    0,
		Status:          PrimaryCompetitorQuoteProposalStatusCreated,
	}
}

// PrimaryCompetitorQuoteProposalRule is a rule a primary competitor quote proposal must pass. Check returns
// its problems, or none.
type PrimaryCompetitorQuoteProposalRule interface {
	Check(item *PrimaryCompetitorQuoteProposal) []string
}

type PrimaryCompetitorQuoteProposalCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryCompetitorQuoteProposalRule = (*PrimaryCompetitorQuoteProposalCodeLengthRule)(nil)

func (p *PrimaryCompetitorQuoteProposalCodeLengthRule) Check(item *PrimaryCompetitorQuoteProposal) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryCompetitorQuoteProposalStoreIDLengthRule struct {
	MaxLength int
}

var _ PrimaryCompetitorQuoteProposalRule = (*PrimaryCompetitorQuoteProposalStoreIDLengthRule)(nil)

func (p *PrimaryCompetitorQuoteProposalStoreIDLengthRule) Check(item *PrimaryCompetitorQuoteProposal) []string {
	size := len(item.StoreID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryCompetitorQuoteProposalCapacityRangeRule struct {
	Min int
	Max int
}

var _ PrimaryCompetitorQuoteProposalRule = (*PrimaryCompetitorQuoteProposalCapacityRangeRule)(nil)

func (p *PrimaryCompetitorQuoteProposalCapacityRangeRule) Check(item *PrimaryCompetitorQuoteProposal) []string {
	value := item.Capacity
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PrimaryCompetitorQuoteProposalValidator runs every rule of a primary competitor quote proposal.
type PrimaryCompetitorQuoteProposalValidator struct {
	Rules []PrimaryCompetitorQuoteProposalRule
}

func (p *PrimaryCompetitorQuoteProposalValidator) Validate(item *PrimaryCompetitorQuoteProposal) []string {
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

func (p *PrimaryCompetitorQuoteProposalValidator) RequireValid(item *PrimaryCompetitorQuoteProposal) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryCompetitorQuoteProposalValidator) ValidateAll(items []*PrimaryCompetitorQuoteProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryCompetitorQuoteProposalValidator() *PrimaryCompetitorQuoteProposalValidator {
	return &PrimaryCompetitorQuoteProposalValidator{
		Rules: []PrimaryCompetitorQuoteProposalRule{
			&PrimaryCompetitorQuoteProposalCodeLengthRule{MaxLength: 16},
			&PrimaryCompetitorQuoteProposalStoreIDLengthRule{MaxLength: 80},
			&PrimaryCompetitorQuoteProposalCapacityRangeRule{Min: 64, Max: 255},
		},
	}
}

// PrimaryCompetitorQuoteProposalStore keeps primary competitor quote proposals by code.
type PrimaryCompetitorQuoteProposalStore interface {
	Find(code string) (*PrimaryCompetitorQuoteProposal, bool)
	Save(item *PrimaryCompetitorQuoteProposal)
	Remove(code string) bool
	List() []*PrimaryCompetitorQuoteProposal
}

// MemoryPrimaryCompetitorQuoteProposalStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryCompetitorQuoteProposalStore struct {
	Items map[string]*PrimaryCompetitorQuoteProposal
	Order []string
}

var _ PrimaryCompetitorQuoteProposalStore = (*MemoryPrimaryCompetitorQuoteProposalStore)(nil)

func (m *MemoryPrimaryCompetitorQuoteProposalStore) Find(code string) (*PrimaryCompetitorQuoteProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryCompetitorQuoteProposalStore) Save(item *PrimaryCompetitorQuoteProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryCompetitorQuoteProposalStore) Remove(code string) bool {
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

func (m *MemoryPrimaryCompetitorQuoteProposalStore) List() []*PrimaryCompetitorQuoteProposal {
	out := []*PrimaryCompetitorQuoteProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryCompetitorQuoteProposalStore() PrimaryCompetitorQuoteProposalStore {
	return &MemoryPrimaryCompetitorQuoteProposalStore{
		Items: map[string]*PrimaryCompetitorQuoteProposal{},
		Order: []string{},
	}
}

// CachedPrimaryCompetitorQuoteProposalStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryCompetitorQuoteProposalStore struct {
	Inner  PrimaryCompetitorQuoteProposalStore
	Cache  *cache.TTLCache[*PrimaryCompetitorQuoteProposal]
	Hits   int
	Misses int
}

var _ PrimaryCompetitorQuoteProposalStore = (*CachedPrimaryCompetitorQuoteProposalStore)(nil)

func (c *CachedPrimaryCompetitorQuoteProposalStore) Find(code string) (*PrimaryCompetitorQuoteProposal, bool) {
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

func (c *CachedPrimaryCompetitorQuoteProposalStore) Save(item *PrimaryCompetitorQuoteProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryCompetitorQuoteProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryCompetitorQuoteProposalStore) List() []*PrimaryCompetitorQuoteProposal {
	return c.Inner.List()
}

func NewCachedPrimaryCompetitorQuoteProposalStore(inner PrimaryCompetitorQuoteProposalStore, ttl int, clockValue clock.Clock) PrimaryCompetitorQuoteProposalStore {
	return &CachedPrimaryCompetitorQuoteProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryCompetitorQuoteProposal](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryCompetitorQuoteProposalQuery selects primary competitor quote proposals. Empty fields match all.
type PrimaryCompetitorQuoteProposalQuery struct {
	Label        string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (p *PrimaryCompetitorQuoteProposalQuery) Matches(item *PrimaryCompetitorQuoteProposal) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.CreatedAt < p.MinCreatedAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryCompetitorQuoteProposalQuery) Apply(items []*PrimaryCompetitorQuoteProposal) []*PrimaryCompetitorQuoteProposal {
	matched := collections.Filter(items, func(candidate *PrimaryCompetitorQuoteProposal) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryCompetitorQuoteProposals(store PrimaryCompetitorQuoteProposalStore, query *PrimaryCompetitorQuoteProposalQuery) []*PrimaryCompetitorQuoteProposal {
	return query.Apply(store.List())
}

// PrimaryCompetitorQuoteProposalStep is one step of the primary competitor quote proposal calculation.
type PrimaryCompetitorQuoteProposalStep interface {
	Describe() string
	Adjust(item *PrimaryCompetitorQuoteProposal, value float64) float64
}

type TieredPrimaryCompetitorQuoteProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryCompetitorQuoteProposalStep = (*TieredPrimaryCompetitorQuoteProposalAdjuster)(nil)

func (tpcqpa *TieredPrimaryCompetitorQuoteProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpcqpa.Bounds))
}

func (tpcqpa *TieredPrimaryCompetitorQuoteProposalAdjuster) Adjust(item *PrimaryCompetitorQuoteProposal, value float64) float64 {
	for index := range len(tpcqpa.Bounds) {
		if value <= tpcqpa.Bounds[index] && index < len(tpcqpa.Rates) {
			return value * tpcqpa.Rates[index]
		}
	}
	return value
}

type RoundingPrimaryCompetitorQuoteProposalAdjuster struct {
	Step float64
}

var _ PrimaryCompetitorQuoteProposalStep = (*RoundingPrimaryCompetitorQuoteProposalAdjuster)(nil)

func (r *RoundingPrimaryCompetitorQuoteProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryCompetitorQuoteProposalAdjuster) Adjust(item *PrimaryCompetitorQuoteProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapPrimaryCompetitorQuoteProposalAdjuster struct {
	Cap float64
}

var _ PrimaryCompetitorQuoteProposalStep = (*CapPrimaryCompetitorQuoteProposalAdjuster)(nil)

func (c *CapPrimaryCompetitorQuoteProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryCompetitorQuoteProposalAdjuster) Adjust(item *PrimaryCompetitorQuoteProposal, value float64) float64 {
	return min(value, c.Cap)
}

type PercentPrimaryCompetitorQuoteProposalAdjuster struct {
	Percent float64
}

var _ PrimaryCompetitorQuoteProposalStep = (*PercentPrimaryCompetitorQuoteProposalAdjuster)(nil)

func (p *PercentPrimaryCompetitorQuoteProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryCompetitorQuoteProposalAdjuster) Adjust(item *PrimaryCompetitorQuoteProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelPrimaryCompetitorQuoteProposalAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryCompetitorQuoteProposalStep = (*LabelPrimaryCompetitorQuoteProposalAdjuster)(nil)

func (l *LabelPrimaryCompetitorQuoteProposalAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPrimaryCompetitorQuoteProposalAdjuster) Adjust(item *PrimaryCompetitorQuoteProposal, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PrimaryCompetitorQuoteProposalQuantityOffsetAdjuster struct {
	Weight float64
}

var _ PrimaryCompetitorQuoteProposalStep = (*PrimaryCompetitorQuoteProposalQuantityOffsetAdjuster)(nil)

func (p *PrimaryCompetitorQuoteProposalQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", p.Weight)
}

func (p *PrimaryCompetitorQuoteProposalQuantityOffsetAdjuster) Adjust(item *PrimaryCompetitorQuoteProposal, value float64) float64 {
	return value + float64(item.Quantity)*p.Weight
}

// PrimaryCompetitorQuoteProposalEngine runs the primary competitor quote proposal steps in order and keeps a
// trace of each.
type PrimaryCompetitorQuoteProposalEngine struct {
	Steps   []PrimaryCompetitorQuoteProposalStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryCompetitorQuoteProposalEngine) Run(item *PrimaryCompetitorQuoteProposal) float64 {
	current := item.WeightedValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PrimaryCompetitorQuoteProposalEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryCompetitorQuoteProposalEngine) EvaluateAll(items []*PrimaryCompetitorQuoteProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPrimaryCompetitorQuoteProposalEngine() *PrimaryCompetitorQuoteProposalEngine {
	return &PrimaryCompetitorQuoteProposalEngine{
		Steps: []PrimaryCompetitorQuoteProposalStep{
			&TieredPrimaryCompetitorQuoteProposalAdjuster{
				Bounds: []float64{2239.0, 5453.0},
				Rates:  []float64{0.85, 1.16},
			},
			&RoundingPrimaryCompetitorQuoteProposalAdjuster{Step: 0.25},
			&CapPrimaryCompetitorQuoteProposalAdjuster{Cap: 18655.0},
			&PercentPrimaryCompetitorQuoteProposalAdjuster{Percent: -9.9},
			&LabelPrimaryCompetitorQuoteProposalAdjuster{
				Factors: map[string]float64{"online": 0.84, "central": 1.13, "south": 1.22},
			},
			&PrimaryCompetitorQuoteProposalQuantityOffsetAdjuster{Weight: 0.91},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 43232.9,
	}
}

// PrimaryCompetitorQuoteProposalView how screens and exports show a primary competitor quote proposal.
type PrimaryCompetitorQuoteProposalView struct {
	CodeText        string
	Label           string
	StoreID         string
	Quantity        string
	DurationMinutes string
	CapacityText    string
	CreatedAt       string
	LeadTimeDays    string
	StatusLabel     string
}

func ToPrimaryCompetitorQuoteProposalView(item *PrimaryCompetitorQuoteProposal) *PrimaryCompetitorQuoteProposalView {
	return &PrimaryCompetitorQuoteProposalView{
		CodeText:        item.Code,
		Label:           text.Truncate(item.Label, 80),
		StoreID:         item.StoreID,
		Quantity:        strconv.Itoa(item.Quantity),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		CapacityText:    strconv.Itoa(item.Capacity),
		CreatedAt:       strconv.Itoa(item.CreatedAt),
		LeadTimeDays:    strconv.Itoa(item.LeadTimeDays),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryCompetitorQuoteProposalViews(items []*PrimaryCompetitorQuoteProposal) []*PrimaryCompetitorQuoteProposalView {
	views := []*PrimaryCompetitorQuoteProposalView{}
	for _, item := range items {
		views = append(views, ToPrimaryCompetitorQuoteProposalView(item))
	}
	return views
}

func SumPrimaryCompetitorQuoteProposalView(view *PrimaryCompetitorQuoteProposalView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return float64(parsedQuantity) + float64(parsedDurationMinutes) + float64(parsedCapacity), nil
}

// NormalizePrimaryCompetitorQuoteProposalCode puts a primary competitor quote proposal code in its canonical
// PCQP- form.
func NormalizePrimaryCompetitorQuoteProposalCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PCQP-") {
		return clean
	}
	return fmt.Sprintf("PCQP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbePrimaryCompetitorQuoteProposal runs the default retry policy against a probe that succeeds late.
func ProbePrimaryCompetitorQuoteProposal() int {
	policy := retry.DefaultPolicy("primary-competitor-quote-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
