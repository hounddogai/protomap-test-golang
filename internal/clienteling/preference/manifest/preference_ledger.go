package manifest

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

// PreferenceLedgerStatus where a preference ledger is in its life cycle.
type PreferenceLedgerStatus string

const (
	PreferenceLedgerStatusCreated   PreferenceLedgerStatus = "created"
	PreferenceLedgerStatusValidated PreferenceLedgerStatus = "validated"
	PreferenceLedgerStatusPublished PreferenceLedgerStatus = "published"
	PreferenceLedgerStatusRetired   PreferenceLedgerStatus = "retired"
)

// PreferenceLedger is one preference ledger, with what the planners need to act on it.
type PreferenceLedger struct {
	Code         string
	Label        string
	Approved     bool
	ContactEmail string
	TaxCode      string
	Priority     int
	DiscountRate float64
	Timezone     string
	Reviewer     string
	FloorValue   float64
	Status       PreferenceLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceLedger) IsTerminal() bool {
	switch p.Status {
	case PreferenceLedgerStatusRetired:
		return true
	}
	return false
}

func (p *PreferenceLedger) CanMoveTo(next PreferenceLedgerStatus) bool {
	switch p.Status {
	case PreferenceLedgerStatusCreated:
		switch next {
		case PreferenceLedgerStatusValidated, PreferenceLedgerStatusRetired:
			return true
		}
		return false
	case PreferenceLedgerStatusValidated:
		return next == PreferenceLedgerStatusPublished
	case PreferenceLedgerStatusPublished:
		switch next {
		case PreferenceLedgerStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PreferenceLedger) MoveTo(next PreferenceLedgerStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference ledger %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PreferenceLedger) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Label)
}

func (p *PreferenceLedger) NetExposure() float64 {
	return math.Round((p.FloorValue-float64(p.Priority))*100) / 100
}

func (p *PreferenceLedger) Copy() *PreferenceLedger {
	return &PreferenceLedger{
		Code:         p.Code,
		Label:        p.Label,
		Approved:     p.Approved,
		ContactEmail: p.ContactEmail,
		TaxCode:      p.TaxCode,
		Priority:     p.Priority,
		DiscountRate: p.DiscountRate,
		Timezone:     p.Timezone,
		Reviewer:     p.Reviewer,
		FloorValue:   p.FloorValue,
		Status:       p.Status,
	}
}

func (p *PreferenceLedger) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPreferenceLedger starts a preference ledger in status created.
func NewPreferenceLedger(code string, label string) *PreferenceLedger {
	return &PreferenceLedger{
		Code:         code,
		Label:        label,
		Approved:     false,
		ContactEmail: "",
		TaxCode:      "",
		Priority:     0,
		DiscountRate: 0.0,
		Timezone:     "",
		Reviewer:     "",
		FloorValue:   0.0,
		Status:       PreferenceLedgerStatusCreated,
	}
}

// PreferenceLedgerRule is a rule a preference ledger must pass. Check returns its problems, or none.
type PreferenceLedgerRule interface {
	Check(item *PreferenceLedger) []string
}

type PreferenceLedgerPriorityRangeRule struct {
	Min int
	Max int
}

var _ PreferenceLedgerRule = (*PreferenceLedgerPriorityRangeRule)(nil)

func (p *PreferenceLedgerPriorityRangeRule) Check(item *PreferenceLedger) []string {
	value := item.Priority
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, p.Max))
	}
	return problems
}

type PreferenceLedgerApprovedGuardRule struct {
	Limit int
}

var _ PreferenceLedgerRule = (*PreferenceLedgerApprovedGuardRule)(nil)

func (p *PreferenceLedgerApprovedGuardRule) Check(item *PreferenceLedger) []string {
	if item.Approved && item.Priority > p.Limit {
		return []string{fmt.Sprintf("priority %v exceeds %v while approved", item.Priority, p.Limit)}
	}
	return []string{}
}

type PreferenceLedgerContactEmailLengthRule struct {
	MaxLength int
}

var _ PreferenceLedgerRule = (*PreferenceLedgerContactEmailLengthRule)(nil)

func (p *PreferenceLedgerContactEmailLengthRule) Check(item *PreferenceLedger) []string {
	size := len(item.ContactEmail)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PreferenceLedgerValidator runs every rule of a preference ledger.
type PreferenceLedgerValidator struct {
	Rules []PreferenceLedgerRule
}

func (p *PreferenceLedgerValidator) Validate(item *PreferenceLedger) []string {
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

func (p *PreferenceLedgerValidator) RequireValid(item *PreferenceLedger) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceLedgerValidator) ValidateAll(items []*PreferenceLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceLedgerValidator() *PreferenceLedgerValidator {
	return &PreferenceLedgerValidator{
		Rules: []PreferenceLedgerRule{
			&PreferenceLedgerPriorityRangeRule{Min: 80, Max: 3600},
			&PreferenceLedgerApprovedGuardRule{Limit: 80},
			&PreferenceLedgerContactEmailLengthRule{MaxLength: 1000},
		},
	}
}

// PreferenceLedgerStore keeps preference ledgers by code.
type PreferenceLedgerStore interface {
	Find(code string) (*PreferenceLedger, bool)
	Save(item *PreferenceLedger)
	Remove(code string) bool
	List() []*PreferenceLedger
}

// MemoryPreferenceLedgerStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceLedgerStore struct {
	Items map[string]*PreferenceLedger
	Order []string
}

var _ PreferenceLedgerStore = (*MemoryPreferenceLedgerStore)(nil)

func (m *MemoryPreferenceLedgerStore) Find(code string) (*PreferenceLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceLedgerStore) Save(item *PreferenceLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceLedgerStore) Remove(code string) bool {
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

func (m *MemoryPreferenceLedgerStore) List() []*PreferenceLedger {
	out := []*PreferenceLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceLedgerStore() PreferenceLedgerStore {
	return &MemoryPreferenceLedgerStore{Items: map[string]*PreferenceLedger{}, Order: []string{}}
}

// CachedPreferenceLedgerStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceLedgerStore struct {
	Inner  PreferenceLedgerStore
	Cache  *cache.TTLCache[*PreferenceLedger]
	Hits   int
	Misses int
}

var _ PreferenceLedgerStore = (*CachedPreferenceLedgerStore)(nil)

func (c *CachedPreferenceLedgerStore) Find(code string) (*PreferenceLedger, bool) {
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

func (c *CachedPreferenceLedgerStore) Save(item *PreferenceLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceLedgerStore) List() []*PreferenceLedger {
	return c.Inner.List()
}

func NewCachedPreferenceLedgerStore(inner PreferenceLedgerStore, ttl int, clockValue clock.Clock) PreferenceLedgerStore {
	return &CachedPreferenceLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceLedger](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceLedgerQuery selects preference ledgers. Empty fields match all.
type PreferenceLedgerQuery struct {
	Label         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (p *PreferenceLedgerQuery) Matches(item *PreferenceLedger) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.FloorValue < p.MinFloorValue {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceLedgerQuery) Apply(items []*PreferenceLedger) []*PreferenceLedger {
	matched := collections.Filter(items, func(candidate *PreferenceLedger) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceLedgers(store PreferenceLedgerStore, query *PreferenceLedgerQuery) []*PreferenceLedger {
	return query.Apply(store.List())
}

// PreferenceLedgerAdjuster is one step of the preference ledger calculation.
type PreferenceLedgerAdjuster interface {
	Describe() string
	Adjust(item *PreferenceLedger, value float64) float64
}

type FlaggedPreferenceLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PreferenceLedgerAdjuster = (*FlaggedPreferenceLedgerAdjuster)(nil)

func (f *FlaggedPreferenceLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPreferenceLedgerAdjuster) Adjust(item *PreferenceLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelPreferenceLedgerAdjuster struct {
	Factors map[string]float64
}

var _ PreferenceLedgerAdjuster = (*LabelPreferenceLedgerAdjuster)(nil)

func (l *LabelPreferenceLedgerAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPreferenceLedgerAdjuster) Adjust(item *PreferenceLedger, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapPreferenceLedgerAdjuster struct {
	Cap float64
}

var _ PreferenceLedgerAdjuster = (*CapPreferenceLedgerAdjuster)(nil)

func (c *CapPreferenceLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPreferenceLedgerAdjuster) Adjust(item *PreferenceLedger, value float64) float64 {
	return min(value, c.Cap)
}

type TieredPreferenceLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PreferenceLedgerAdjuster = (*TieredPreferenceLedgerAdjuster)(nil)

func (tpla *TieredPreferenceLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpla.Bounds))
}

func (tpla *TieredPreferenceLedgerAdjuster) Adjust(item *PreferenceLedger, value float64) float64 {
	for index := range len(tpla.Bounds) {
		if value <= tpla.Bounds[index] && index < len(tpla.Rates) {
			return value * tpla.Rates[index]
		}
	}
	return value
}

// PreferenceLedgerEngine runs the preference ledger steps in order and keeps a trace of each.
type PreferenceLedgerEngine struct {
	Steps   []PreferenceLedgerAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PreferenceLedgerEngine) Compute(item *PreferenceLedger) float64 {
	current := item.NetExposure()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PreferenceLedgerEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PreferenceLedgerEngine) EvaluateAll(items []*PreferenceLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPreferenceLedgerEngine(flagsValue *flags.Registry) *PreferenceLedgerEngine {
	return &PreferenceLedgerEngine{
		Steps: []PreferenceLedgerAdjuster{
			&FlaggedPreferenceLedgerAdjuster{
				Flags:   flagsValue,
				Flag:    "preference-ledger-rolling",
				Percent: -6.4,
			},
			&LabelPreferenceLedgerAdjuster{
				Factors: map[string]float64{"online": 1.19, "west": 1.36, "north": 1.2},
			},
			&CapPreferenceLedgerAdjuster{Cap: 35911.0},
			&TieredPreferenceLedgerAdjuster{
				Bounds: []float64{4069.0, 5227.0, 6793.0, 9465.0},
				Rates:  []float64{1.14, 1.03, 0.94, 0.88},
			},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 52936.4,
	}
}

// PreferenceLedgerView how screens and exports show a preference ledger.
type PreferenceLedgerView struct {
	Code             string
	Label            string
	Approved         string
	ContactEmailText string
	TaxCode          string
	PriorityText     string
	DiscountRateText string
	Timezone         string
	Reviewer         string
	FloorValueText   string
	StatusLabel      string
}

func ToPreferenceLedgerView(item *PreferenceLedger) *PreferenceLedgerView {
	return &PreferenceLedgerView{
		Code:             item.Code,
		Label:            item.Label,
		Approved:         fmt.Sprintf("%v", item.Approved),
		ContactEmailText: item.ContactEmail,
		TaxCode:          item.TaxCode,
		PriorityText:     strconv.Itoa(item.Priority),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Timezone:         item.Timezone,
		Reviewer:         item.Reviewer,
		FloorValueText:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPreferenceLedgerViews(items []*PreferenceLedger) []*PreferenceLedgerView {
	views := []*PreferenceLedgerView{}
	for _, item := range items {
		views = append(views, ToPreferenceLedgerView(item))
	}
	return views
}

func SumPreferenceLedgerView(view *PreferenceLedgerView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedPriority) + parsedDiscountRate + parsedFloorValue, nil
}

// PreferenceLedgerWorkflow moves preference ledgers through their life cycle and keeps a journal of what it
// did.
type PreferenceLedgerWorkflow struct {
	Store     PreferenceLedgerStore
	Validator *PreferenceLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PreferenceLedgerEngine
}

func (p *PreferenceLedgerWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PreferenceLedgerWorkflow) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference ledger %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PreferenceLedgerStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PreferenceLedgerWorkflow) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("preference ledger %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PreferenceLedgerStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PreferenceLedgerWorkflow) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("preference ledger %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PreferenceLedgerWorkflow) ReviewStale(cutoff int) int {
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

func NewPreferenceLedgerWorkflow(store PreferenceLedgerStore, clockValue clock.Clock, flagsValue *flags.Registry) *PreferenceLedgerWorkflow {
	return &PreferenceLedgerWorkflow{
		Store:     store,
		Validator: DefaultPreferenceLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPreferenceLedgerEngine(flagsValue),
	}
}

func MergePreferenceLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PreferenceLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
