package manifest

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryAccrualAgreementStatus where a primary accrual agreement is in its life cycle.
type PrimaryAccrualAgreementStatus string

const (
	PrimaryAccrualAgreementStatusCreated   PrimaryAccrualAgreementStatus = "created"
	PrimaryAccrualAgreementStatusValidated PrimaryAccrualAgreementStatus = "validated"
	PrimaryAccrualAgreementStatusPublished PrimaryAccrualAgreementStatus = "published"
	PrimaryAccrualAgreementStatusRetired   PrimaryAccrualAgreementStatus = "retired"
)

// PrimaryAccrualAgreement is the record of a primary accrual agreement and its current status.
type PrimaryAccrualAgreement struct {
	Code         string
	Name         string
	EndsAt       int
	Source       string
	CreatedAt    int
	DiscountRate float64
	Rate         float64
	Aisle        string
	Region       string
	Quantity     int
	Segment      string
	Status       PrimaryAccrualAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryAccrualAgreement) IsTerminal() bool {
	switch p.Status {
	case PrimaryAccrualAgreementStatusRetired:
		return true
	}
	return false
}

func (p *PrimaryAccrualAgreement) CanMoveTo(next PrimaryAccrualAgreementStatus) bool {
	switch p.Status {
	case PrimaryAccrualAgreementStatusCreated:
		switch next {
		case PrimaryAccrualAgreementStatusValidated:
			return true
		}
		return false
	case PrimaryAccrualAgreementStatusValidated:
		return next == PrimaryAccrualAgreementStatusPublished || next == PrimaryAccrualAgreementStatusRetired
	case PrimaryAccrualAgreementStatusPublished:
		return next == PrimaryAccrualAgreementStatusRetired
	}
	return false
}

func (p *PrimaryAccrualAgreement) MoveTo(next PrimaryAccrualAgreementStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary accrual agreement %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PrimaryAccrualAgreement) Label() string {
	return fmt.Sprintf("%v %v", "primary accrual agreement", p.Code)
}

func (p *PrimaryAccrualAgreement) AdjustedValue() float64 {
	return math.Round((p.DiscountRate-float64(p.EndsAt))*100) / 100
}

func (p *PrimaryAccrualAgreement) Copy() *PrimaryAccrualAgreement {
	return &PrimaryAccrualAgreement{
		Code:         p.Code,
		Name:         p.Name,
		EndsAt:       p.EndsAt,
		Source:       p.Source,
		CreatedAt:    p.CreatedAt,
		DiscountRate: p.DiscountRate,
		Rate:         p.Rate,
		Aisle:        p.Aisle,
		Region:       p.Region,
		Quantity:     p.Quantity,
		Segment:      p.Segment,
		Status:       p.Status,
	}
}

func (p *PrimaryAccrualAgreement) GroupKey() string {
	return text.Normalize(p.Source)
}

// NewPrimaryAccrualAgreement starts a primary accrual agreement in status created.
func NewPrimaryAccrualAgreement(code string, name string) *PrimaryAccrualAgreement {
	return &PrimaryAccrualAgreement{
		Code:         code,
		Name:         name,
		EndsAt:       0,
		Source:       "",
		CreatedAt:    0,
		DiscountRate: 0.0,
		Rate:         0.0,
		Aisle:        "",
		Region:       "",
		Quantity:     0,
		Segment:      "",
		Status:       PrimaryAccrualAgreementStatusCreated,
	}
}

// PrimaryAccrualAgreementRule is a rule a primary accrual agreement must pass. Check returns its problems, or
// none.
type PrimaryAccrualAgreementRule interface {
	Check(item *PrimaryAccrualAgreement) []string
}

type PrimaryAccrualAgreementCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ PrimaryAccrualAgreementRule = (*PrimaryAccrualAgreementCreatedAtRangeRule)(nil)

func (p *PrimaryAccrualAgreementCreatedAtRangeRule) Check(item *PrimaryAccrualAgreement) []string {
	value := item.CreatedAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PrimaryAccrualAgreementDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryAccrualAgreementRule = (*PrimaryAccrualAgreementDiscountRateRangeRule)(nil)

func (p *PrimaryAccrualAgreementDiscountRateRangeRule) Check(item *PrimaryAccrualAgreement) []string {
	value := item.DiscountRate
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PrimaryAccrualAgreementRequiredNameRule struct {
	Message string
}

var _ PrimaryAccrualAgreementRule = (*PrimaryAccrualAgreementRequiredNameRule)(nil)

func (p *PrimaryAccrualAgreementRequiredNameRule) Check(item *PrimaryAccrualAgreement) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryAccrualAgreementRequiredCodeRule struct {
	Message string
}

var _ PrimaryAccrualAgreementRule = (*PrimaryAccrualAgreementRequiredCodeRule)(nil)

func (p *PrimaryAccrualAgreementRequiredCodeRule) Check(item *PrimaryAccrualAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryAccrualAgreementCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryAccrualAgreementRule = (*PrimaryAccrualAgreementCodeLengthRule)(nil)

func (p *PrimaryAccrualAgreementCodeLengthRule) Check(item *PrimaryAccrualAgreement) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PrimaryAccrualAgreementValidator runs every rule of a primary accrual agreement.
type PrimaryAccrualAgreementValidator struct {
	Rules []PrimaryAccrualAgreementRule
}

func (p *PrimaryAccrualAgreementValidator) Validate(item *PrimaryAccrualAgreement) []string {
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

func (p *PrimaryAccrualAgreementValidator) RequireValid(item *PrimaryAccrualAgreement) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryAccrualAgreementValidator) ValidateAll(items []*PrimaryAccrualAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryAccrualAgreementValidator() *PrimaryAccrualAgreementValidator {
	return &PrimaryAccrualAgreementValidator{
		Rules: []PrimaryAccrualAgreementRule{
			&PrimaryAccrualAgreementCreatedAtRangeRule{Min: 80, Max: 120},
			&PrimaryAccrualAgreementDiscountRateRangeRule{Min: 9.4, Max: 3923.8},
			&PrimaryAccrualAgreementRequiredNameRule{Message: "primary accrual agreement needs this field"},
			&PrimaryAccrualAgreementRequiredCodeRule{Message: "primary accrual agreement needs this field"},
			&PrimaryAccrualAgreementCodeLengthRule{MaxLength: 86400},
		},
	}
}

// PrimaryAccrualAgreementStore keeps primary accrual agreements by code.
type PrimaryAccrualAgreementStore interface {
	Find(code string) (*PrimaryAccrualAgreement, bool)
	Save(item *PrimaryAccrualAgreement)
	Remove(code string) bool
	List() []*PrimaryAccrualAgreement
}

// MemoryPrimaryAccrualAgreementStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryAccrualAgreementStore struct {
	Items map[string]*PrimaryAccrualAgreement
	Order []string
}

var _ PrimaryAccrualAgreementStore = (*MemoryPrimaryAccrualAgreementStore)(nil)

func (m *MemoryPrimaryAccrualAgreementStore) Find(code string) (*PrimaryAccrualAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryAccrualAgreementStore) Save(item *PrimaryAccrualAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryAccrualAgreementStore) Remove(code string) bool {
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

func (m *MemoryPrimaryAccrualAgreementStore) List() []*PrimaryAccrualAgreement {
	out := []*PrimaryAccrualAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryAccrualAgreementStore() PrimaryAccrualAgreementStore {
	return &MemoryPrimaryAccrualAgreementStore{Items: map[string]*PrimaryAccrualAgreement{}, Order: []string{}}
}

// CachedPrimaryAccrualAgreementStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryAccrualAgreementStore struct {
	Inner  PrimaryAccrualAgreementStore
	Cache  *cache.TTLCache[*PrimaryAccrualAgreement]
	Hits   int
	Misses int
}

var _ PrimaryAccrualAgreementStore = (*CachedPrimaryAccrualAgreementStore)(nil)

func (c *CachedPrimaryAccrualAgreementStore) Find(code string) (*PrimaryAccrualAgreement, bool) {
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

func (c *CachedPrimaryAccrualAgreementStore) Save(item *PrimaryAccrualAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryAccrualAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryAccrualAgreementStore) List() []*PrimaryAccrualAgreement {
	return c.Inner.List()
}

func NewCachedPrimaryAccrualAgreementStore(inner PrimaryAccrualAgreementStore, ttl int, clockValue clock.Clock) PrimaryAccrualAgreementStore {
	return &CachedPrimaryAccrualAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryAccrualAgreement](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryAccrualAgreementQuery selects primary accrual agreements. Empty fields match all.
type PrimaryAccrualAgreementQuery struct {
	Source    string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (p *PrimaryAccrualAgreementQuery) Matches(item *PrimaryAccrualAgreement) bool {
	if p.Source != "" && text.Normalize(item.Source) != text.Normalize(p.Source) {
		return false
	}
	if item.EndsAt < p.MinEndsAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryAccrualAgreementQuery) Apply(items []*PrimaryAccrualAgreement) []*PrimaryAccrualAgreement {
	matched := collections.Filter(items, func(candidate *PrimaryAccrualAgreement) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryAccrualAgreements(store PrimaryAccrualAgreementStore, query *PrimaryAccrualAgreementQuery) []*PrimaryAccrualAgreement {
	return query.Apply(store.List())
}

// PrimaryAccrualAgreementAdjuster is one step of the primary accrual agreement calculation.
type PrimaryAccrualAgreementAdjuster interface {
	Describe() string
	Adjust(item *PrimaryAccrualAgreement, value float64) float64
}

type FlaggedPrimaryAccrualAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PrimaryAccrualAgreementAdjuster = (*FlaggedPrimaryAccrualAgreementAdjuster)(nil)

func (f *FlaggedPrimaryAccrualAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPrimaryAccrualAgreementAdjuster) Adjust(item *PrimaryAccrualAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredPrimaryAccrualAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryAccrualAgreementAdjuster = (*TieredPrimaryAccrualAgreementAdjuster)(nil)

func (tpaaa *TieredPrimaryAccrualAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpaaa.Bounds))
}

func (tpaaa *TieredPrimaryAccrualAgreementAdjuster) Adjust(item *PrimaryAccrualAgreement, value float64) float64 {
	for index := range len(tpaaa.Bounds) {
		if value <= tpaaa.Bounds[index] && index < len(tpaaa.Rates) {
			return value * tpaaa.Rates[index]
		}
	}
	return value
}

type PrimaryAccrualAgreementQuantityOffsetAdjuster struct {
	Weight float64
}

var _ PrimaryAccrualAgreementAdjuster = (*PrimaryAccrualAgreementQuantityOffsetAdjuster)(nil)

func (p *PrimaryAccrualAgreementQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", p.Weight)
}

func (p *PrimaryAccrualAgreementQuantityOffsetAdjuster) Adjust(item *PrimaryAccrualAgreement, value float64) float64 {
	return value + float64(item.Quantity)*p.Weight
}

type SourcePrimaryAccrualAgreementAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryAccrualAgreementAdjuster = (*SourcePrimaryAccrualAgreementAdjuster)(nil)

func (s *SourcePrimaryAccrualAgreementAdjuster) Describe() string {
	return "by source"
}

func (s *SourcePrimaryAccrualAgreementAdjuster) Adjust(item *PrimaryAccrualAgreement, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapPrimaryAccrualAgreementAdjuster struct {
	Cap float64
}

var _ PrimaryAccrualAgreementAdjuster = (*CapPrimaryAccrualAgreementAdjuster)(nil)

func (c *CapPrimaryAccrualAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryAccrualAgreementAdjuster) Adjust(item *PrimaryAccrualAgreement, value float64) float64 {
	return min(value, c.Cap)
}

// PrimaryAccrualAgreementEngine runs the primary accrual agreement steps in order and keeps a trace of each.
type PrimaryAccrualAgreementEngine struct {
	Steps   []PrimaryAccrualAgreementAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryAccrualAgreementEngine) Run(item *PrimaryAccrualAgreement) float64 {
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

func (p *PrimaryAccrualAgreementEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryAccrualAgreementEngine) EvaluateAll(items []*PrimaryAccrualAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPrimaryAccrualAgreementEngine(flagsValue *flags.Registry) *PrimaryAccrualAgreementEngine {
	return &PrimaryAccrualAgreementEngine{
		Steps: []PrimaryAccrualAgreementAdjuster{
			&FlaggedPrimaryAccrualAgreementAdjuster{
				Flags:   flagsValue,
				Flag:    "primary-accrual-agreement-fallback",
				Percent: -4.7,
			},
			&TieredPrimaryAccrualAgreementAdjuster{
				Bounds: []float64{2312.0, 2674.0},
				Rates:  []float64{0.99, 1.18},
			},
			&PrimaryAccrualAgreementQuantityOffsetAdjuster{Weight: 1.33},
			&SourcePrimaryAccrualAgreementAdjuster{Factors: map[string]float64{"online": 1.31}},
			&CapPrimaryAccrualAgreementAdjuster{Cap: 23947.0},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 28084.9,
	}
}

// PrimaryAccrualAgreementManager moves primary accrual agreements through their life cycle and keeps a
// journal of what it did.
type PrimaryAccrualAgreementManager struct {
	Store     PrimaryAccrualAgreementStore
	Validator *PrimaryAccrualAgreementValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PrimaryAccrualAgreementEngine
}

func (p *PrimaryAccrualAgreementManager) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryAccrualAgreementManager) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary accrual agreement %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryAccrualAgreementStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PrimaryAccrualAgreementManager) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary accrual agreement %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryAccrualAgreementStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PrimaryAccrualAgreementManager) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("primary accrual agreement %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PrimaryAccrualAgreementManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewPrimaryAccrualAgreementManager(store PrimaryAccrualAgreementStore, clockValue clock.Clock, flagsValue *flags.Registry) *PrimaryAccrualAgreementManager {
	return &PrimaryAccrualAgreementManager{
		Store:     store,
		Validator: DefaultPrimaryAccrualAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPrimaryAccrualAgreementEngine(flagsValue),
	}
}

func PrimaryAccrualAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.69
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizePrimaryAccrualAgreementCode puts a primary accrual agreement code in its canonical PAA- form.
func NormalizePrimaryAccrualAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PAA-") {
		return clean
	}
	return fmt.Sprintf("PAA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyPrimaryAccrualAgreement names the band a primary accrual agreement score falls in.
func ClassifyPrimaryAccrualAgreement(score float64) string {
	if score < 6.0 {
		return "high"
	}
	if score < 15.9 {
		return "watch"
	}
	if score < 28.4 {
		return "low"
	}
	return "ok"
}
