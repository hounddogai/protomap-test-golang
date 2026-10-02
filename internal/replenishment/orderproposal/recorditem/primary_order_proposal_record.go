// Package recorditem holds the primary order proposal record records of replenishment's order proposal work,
// and the rules, stores, and calculations around them.
package recorditem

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

// PrimaryOrderProposalRecordStatus where a primary order proposal record is in its life cycle.
type PrimaryOrderProposalRecordStatus string

const (
	PrimaryOrderProposalRecordStatusRequested PrimaryOrderProposalRecordStatus = "requested"
	PrimaryOrderProposalRecordStatusGranted   PrimaryOrderProposalRecordStatus = "granted"
	PrimaryOrderProposalRecordStatusRevoked   PrimaryOrderProposalRecordStatus = "revoked"
	PrimaryOrderProposalRecordStatusExpired   PrimaryOrderProposalRecordStatus = "expired"
)

// PrimaryOrderProposalRecord is one primary order proposal record, with what the planners need to act on it.
type PrimaryOrderProposalRecord struct {
	Code     string
	Name     string
	Pinned   bool
	Quantity int
	Category string
	OwnerID  string
	Status   PrimaryOrderProposalRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryOrderProposalRecord) IsTerminal() bool {
	switch p.Status {
	case PrimaryOrderProposalRecordStatusExpired:
		return true
	}
	return false
}

func (p *PrimaryOrderProposalRecord) CanMoveTo(next PrimaryOrderProposalRecordStatus) bool {
	switch p.Status {
	case PrimaryOrderProposalRecordStatusRequested:
		return next == PrimaryOrderProposalRecordStatusGranted || next == PrimaryOrderProposalRecordStatusRevoked
	case PrimaryOrderProposalRecordStatusGranted:
		switch next {
		case PrimaryOrderProposalRecordStatusExpired:
			return true
		}
		return false
	case PrimaryOrderProposalRecordStatusRevoked:
		return next == PrimaryOrderProposalRecordStatusExpired
	}
	return false
}

func (p *PrimaryOrderProposalRecord) MoveTo(next PrimaryOrderProposalRecordStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary order proposal record %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryOrderProposalRecord) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Name)
}

func (p *PrimaryOrderProposalRecord) MeasuredValue() float64 {
	return float64(p.Quantity)
}

func (p *PrimaryOrderProposalRecord) Copy() *PrimaryOrderProposalRecord {
	return &PrimaryOrderProposalRecord{
		Code:     p.Code,
		Name:     p.Name,
		Pinned:   p.Pinned,
		Quantity: p.Quantity,
		Category: p.Category,
		OwnerID:  p.OwnerID,
		Status:   p.Status,
	}
}

func (p *PrimaryOrderProposalRecord) GroupKey() string {
	return text.Normalize(p.Category)
}

// NewPrimaryOrderProposalRecord starts a primary order proposal record in status requested.
func NewPrimaryOrderProposalRecord(code string, name string) *PrimaryOrderProposalRecord {
	return &PrimaryOrderProposalRecord{
		Code:     code,
		Name:     name,
		Pinned:   false,
		Quantity: 0,
		Category: "",
		OwnerID:  "",
		Status:   PrimaryOrderProposalRecordStatusRequested,
	}
}

// PrimaryOrderProposalRecordRule is a rule a primary order proposal record must pass. Check returns its
// problems, or none.
type PrimaryOrderProposalRecordRule interface {
	Check(item *PrimaryOrderProposalRecord) []string
}

type PrimaryOrderProposalRecordRequiredOwnerIDRule struct {
	Message string
}

var _ PrimaryOrderProposalRecordRule = (*PrimaryOrderProposalRecordRequiredOwnerIDRule)(nil)

func (p *PrimaryOrderProposalRecordRequiredOwnerIDRule) Check(item *PrimaryOrderProposalRecord) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryOrderProposalRecordAllowedNameRule struct {
	Allowed []string
}

var _ PrimaryOrderProposalRecordRule = (*PrimaryOrderProposalRecordAllowedNameRule)(nil)

func (p *PrimaryOrderProposalRecordAllowedNameRule) Check(item *PrimaryOrderProposalRecord) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is too long", item.Name)}
	}
	return []string{}
}

type PrimaryOrderProposalRecordCategoryLengthRule struct {
	MaxLength int
}

var _ PrimaryOrderProposalRecordRule = (*PrimaryOrderProposalRecordCategoryLengthRule)(nil)

func (p *PrimaryOrderProposalRecordCategoryLengthRule) Check(item *PrimaryOrderProposalRecord) []string {
	size := len(item.Category)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryOrderProposalRecordRequiredNameRule struct {
	Message string
}

var _ PrimaryOrderProposalRecordRule = (*PrimaryOrderProposalRecordRequiredNameRule)(nil)

func (p *PrimaryOrderProposalRecordRequiredNameRule) Check(item *PrimaryOrderProposalRecord) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryOrderProposalRecordRequiredCodeRule struct {
	Message string
}

var _ PrimaryOrderProposalRecordRule = (*PrimaryOrderProposalRecordRequiredCodeRule)(nil)

func (p *PrimaryOrderProposalRecordRequiredCodeRule) Check(item *PrimaryOrderProposalRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryOrderProposalRecordRequiredCategoryRule struct {
	Message string
}

var _ PrimaryOrderProposalRecordRule = (*PrimaryOrderProposalRecordRequiredCategoryRule)(nil)

func (p *PrimaryOrderProposalRecordRequiredCategoryRule) Check(item *PrimaryOrderProposalRecord) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PrimaryOrderProposalRecordValidator runs every rule of a primary order proposal record.
type PrimaryOrderProposalRecordValidator struct {
	Rules []PrimaryOrderProposalRecordRule
}

func (p *PrimaryOrderProposalRecordValidator) Validate(item *PrimaryOrderProposalRecord) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryOrderProposalRecordValidator) RequireValid(item *PrimaryOrderProposalRecord) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryOrderProposalRecordValidator) ValidateAll(items []*PrimaryOrderProposalRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryOrderProposalRecordValidator() *PrimaryOrderProposalRecordValidator {
	return &PrimaryOrderProposalRecordValidator{
		Rules: []PrimaryOrderProposalRecordRule{
			&PrimaryOrderProposalRecordRequiredOwnerIDRule{
				Message: "primary order proposal record needs this field",
			},
			&PrimaryOrderProposalRecordAllowedNameRule{Allowed: []string{"fallback"}},
			&PrimaryOrderProposalRecordCategoryLengthRule{MaxLength: 120},
			&PrimaryOrderProposalRecordRequiredNameRule{Message: "primary order proposal record needs a value"},
			&PrimaryOrderProposalRecordRequiredCodeRule{
				Message: "primary order proposal record needs this field",
			},
			&PrimaryOrderProposalRecordRequiredCategoryRule{
				Message: "primary order proposal record needs an entry",
			},
		},
	}
}

// PrimaryOrderProposalRecordStore keeps primary order proposal records by code.
type PrimaryOrderProposalRecordStore interface {
	Find(code string) (*PrimaryOrderProposalRecord, bool)
	Save(item *PrimaryOrderProposalRecord)
	Remove(code string) bool
	List() []*PrimaryOrderProposalRecord
}

// MemoryPrimaryOrderProposalRecordStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryOrderProposalRecordStore struct {
	Items map[string]*PrimaryOrderProposalRecord
	Order []string
}

var _ PrimaryOrderProposalRecordStore = (*MemoryPrimaryOrderProposalRecordStore)(nil)

func (m *MemoryPrimaryOrderProposalRecordStore) Find(code string) (*PrimaryOrderProposalRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryOrderProposalRecordStore) Save(item *PrimaryOrderProposalRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryOrderProposalRecordStore) Remove(code string) bool {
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

func (m *MemoryPrimaryOrderProposalRecordStore) List() []*PrimaryOrderProposalRecord {
	out := []*PrimaryOrderProposalRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryOrderProposalRecordStore() PrimaryOrderProposalRecordStore {
	return &MemoryPrimaryOrderProposalRecordStore{
		Items: map[string]*PrimaryOrderProposalRecord{},
		Order: []string{},
	}
}

// CachedPrimaryOrderProposalRecordStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryOrderProposalRecordStore struct {
	Inner  PrimaryOrderProposalRecordStore
	Cache  *cache.TTLCache[*PrimaryOrderProposalRecord]
	Hits   int
	Misses int
}

var _ PrimaryOrderProposalRecordStore = (*CachedPrimaryOrderProposalRecordStore)(nil)

func (c *CachedPrimaryOrderProposalRecordStore) Find(code string) (*PrimaryOrderProposalRecord, bool) {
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

func (c *CachedPrimaryOrderProposalRecordStore) Save(item *PrimaryOrderProposalRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryOrderProposalRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryOrderProposalRecordStore) List() []*PrimaryOrderProposalRecord {
	return c.Inner.List()
}

func NewCachedPrimaryOrderProposalRecordStore(inner PrimaryOrderProposalRecordStore, ttl int, clockValue clock.Clock) PrimaryOrderProposalRecordStore {
	return &CachedPrimaryOrderProposalRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryOrderProposalRecord](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryOrderProposalRecordQuery selects primary order proposal records. Empty fields match all.
type PrimaryOrderProposalRecordQuery struct {
	Category    string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (p *PrimaryOrderProposalRecordQuery) Matches(item *PrimaryOrderProposalRecord) bool {
	if p.Category != "" && text.Normalize(item.Category) != text.Normalize(p.Category) {
		return false
	}
	if item.Quantity < p.MinQuantity {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryOrderProposalRecordQuery) Apply(items []*PrimaryOrderProposalRecord) []*PrimaryOrderProposalRecord {
	matched := collections.Filter(items, func(candidate *PrimaryOrderProposalRecord) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryOrderProposalRecords(store PrimaryOrderProposalRecordStore, query *PrimaryOrderProposalRecordQuery) []*PrimaryOrderProposalRecord {
	return query.Apply(store.List())
}

// PrimaryOrderProposalRecordStep is one step of the primary order proposal record calculation.
type PrimaryOrderProposalRecordStep interface {
	Describe() string
	Adjust(item *PrimaryOrderProposalRecord, value float64) float64
}

type RoundingPrimaryOrderProposalRecordAdjuster struct {
	Step float64
}

var _ PrimaryOrderProposalRecordStep = (*RoundingPrimaryOrderProposalRecordAdjuster)(nil)

func (r *RoundingPrimaryOrderProposalRecordAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPrimaryOrderProposalRecordAdjuster) Adjust(item *PrimaryOrderProposalRecord, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PrimaryOrderProposalRecordQuantityOffsetAdjuster struct {
	Weight float64
}

var _ PrimaryOrderProposalRecordStep = (*PrimaryOrderProposalRecordQuantityOffsetAdjuster)(nil)

func (p *PrimaryOrderProposalRecordQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", p.Weight)
}

func (p *PrimaryOrderProposalRecordQuantityOffsetAdjuster) Adjust(item *PrimaryOrderProposalRecord, value float64) float64 {
	return value + float64(item.Quantity)*p.Weight
}

type TieredPrimaryOrderProposalRecordAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PrimaryOrderProposalRecordStep = (*TieredPrimaryOrderProposalRecordAdjuster)(nil)

func (tpopra *TieredPrimaryOrderProposalRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpopra.Bounds))
}

func (tpopra *TieredPrimaryOrderProposalRecordAdjuster) Adjust(item *PrimaryOrderProposalRecord, value float64) float64 {
	for index := range len(tpopra.Bounds) {
		if value <= tpopra.Bounds[index] && index < len(tpopra.Rates) {
			return value * tpopra.Rates[index]
		}
	}
	return value
}

type PercentPrimaryOrderProposalRecordAdjuster struct {
	Percent float64
}

var _ PrimaryOrderProposalRecordStep = (*PercentPrimaryOrderProposalRecordAdjuster)(nil)

func (p *PercentPrimaryOrderProposalRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryOrderProposalRecordAdjuster) Adjust(item *PrimaryOrderProposalRecord, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CategoryPrimaryOrderProposalRecordAdjuster struct {
	Factors map[string]float64
}

var _ PrimaryOrderProposalRecordStep = (*CategoryPrimaryOrderProposalRecordAdjuster)(nil)

func (c *CategoryPrimaryOrderProposalRecordAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryPrimaryOrderProposalRecordAdjuster) Adjust(item *PrimaryOrderProposalRecord, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumPrimaryOrderProposalRecordAdjuster struct {
	Minimum float64
}

var _ PrimaryOrderProposalRecordStep = (*MinimumPrimaryOrderProposalRecordAdjuster)(nil)

func (m *MinimumPrimaryOrderProposalRecordAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPrimaryOrderProposalRecordAdjuster) Adjust(item *PrimaryOrderProposalRecord, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PrimaryOrderProposalRecordEngine runs the primary order proposal record steps in order and keeps a trace of
// each.
type PrimaryOrderProposalRecordEngine struct {
	Steps   []PrimaryOrderProposalRecordStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryOrderProposalRecordEngine) Evaluate(item *PrimaryOrderProposalRecord) float64 {
	current := item.MeasuredValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PrimaryOrderProposalRecordEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryOrderProposalRecordEngine) EvaluateAll(items []*PrimaryOrderProposalRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPrimaryOrderProposalRecordEngine() *PrimaryOrderProposalRecordEngine {
	return &PrimaryOrderProposalRecordEngine{
		Steps: []PrimaryOrderProposalRecordStep{
			&RoundingPrimaryOrderProposalRecordAdjuster{Step: 0.25},
			&PrimaryOrderProposalRecordQuantityOffsetAdjuster{Weight: 1.69},
			&TieredPrimaryOrderProposalRecordAdjuster{
				Bounds: []float64{1245.0, 2521.0, 7114.0},
				Rates:  []float64{1.1, 0.91, 1.11},
			},
			&PercentPrimaryOrderProposalRecordAdjuster{Percent: -8.6},
			&CategoryPrimaryOrderProposalRecordAdjuster{Factors: map[string]float64{"west": 1.01}},
			&MinimumPrimaryOrderProposalRecordAdjuster{Minimum: 4.7},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 20286.0,
	}
}

// PrimaryOrderProposalRecordWorkflow moves primary order proposal records through their life cycle and keeps
// a journal of what it did.
type PrimaryOrderProposalRecordWorkflow struct {
	Store     PrimaryOrderProposalRecordStore
	Validator *PrimaryOrderProposalRecordValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PrimaryOrderProposalRecordEngine
}

func (p *PrimaryOrderProposalRecordWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryOrderProposalRecordWorkflow) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary order proposal record %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryOrderProposalRecordStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PrimaryOrderProposalRecordWorkflow) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary order proposal record %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryOrderProposalRecordStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PrimaryOrderProposalRecordWorkflow) Quote(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("primary order proposal record %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PrimaryOrderProposalRecordWorkflow) ReviewStale(cutoff int) int {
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

func NewPrimaryOrderProposalRecordWorkflow(store PrimaryOrderProposalRecordStore, clockValue clock.Clock) *PrimaryOrderProposalRecordWorkflow {
	return &PrimaryOrderProposalRecordWorkflow{
		Store:     store,
		Validator: DefaultPrimaryOrderProposalRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPrimaryOrderProposalRecordEngine(),
	}
}

// PrimaryOrderProposalRecordBudgetFit counts how many amounts fit in a budget of 40542.0, in order.
func PrimaryOrderProposalRecordBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 40542.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PrimaryOrderProposalRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.54
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PrimaryOrderProposalRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// ClassifyPrimaryOrderProposalRecord names the band a primary order proposal record score falls in.
func ClassifyPrimaryOrderProposalRecord(score float64) string {
	if score < 33.1 {
		return "minimal"
	}
	if score < 77.2 {
		return "medium"
	}
	if score < 89.6 {
		return "low"
	}
	return "elevated"
}
