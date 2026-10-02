package planogramsummary

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryPlanogramRecordStatus where a primary planogram record is in its life cycle.
type PrimaryPlanogramRecordStatus string

const (
	PrimaryPlanogramRecordStatusRequested PrimaryPlanogramRecordStatus = "requested"
	PrimaryPlanogramRecordStatusGranted   PrimaryPlanogramRecordStatus = "granted"
	PrimaryPlanogramRecordStatusRevoked   PrimaryPlanogramRecordStatus = "revoked"
	PrimaryPlanogramRecordStatusExpired   PrimaryPlanogramRecordStatus = "expired"
)

// PrimaryPlanogramRecord is a primary planogram record as the planogram team keeps it.
type PrimaryPlanogramRecord struct {
	Code       string
	Title      string
	Timezone   string
	Attributes map[string]string
	Version    int
	Status     PrimaryPlanogramRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryPlanogramRecord) IsTerminal() bool {
	switch p.Status {
	case PrimaryPlanogramRecordStatusExpired:
		return true
	}
	return false
}

func (p *PrimaryPlanogramRecord) CanMoveTo(next PrimaryPlanogramRecordStatus) bool {
	switch p.Status {
	case PrimaryPlanogramRecordStatusRequested:
		return next == PrimaryPlanogramRecordStatusGranted
	case PrimaryPlanogramRecordStatusGranted:
		switch next {
		case PrimaryPlanogramRecordStatusExpired:
			return true
		}
		return false
	case PrimaryPlanogramRecordStatusRevoked:
		switch next {
		case PrimaryPlanogramRecordStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryPlanogramRecord) MoveTo(next PrimaryPlanogramRecordStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary planogram record %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Version += 1
	return nil
}

func (p *PrimaryPlanogramRecord) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Title)
}

func (p *PrimaryPlanogramRecord) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PrimaryPlanogramRecord) MeasuredValue() float64 {
	return float64(p.Version)
}

func (p *PrimaryPlanogramRecord) Copy() *PrimaryPlanogramRecord {
	return &PrimaryPlanogramRecord{
		Code:       p.Code,
		Title:      p.Title,
		Timezone:   p.Timezone,
		Attributes: p.Attributes,
		Version:    p.Version,
		Status:     p.Status,
	}
}

func (p *PrimaryPlanogramRecord) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPrimaryPlanogramRecord starts a primary planogram record in status requested.
func NewPrimaryPlanogramRecord(code string, title string) *PrimaryPlanogramRecord {
	return &PrimaryPlanogramRecord{
		Code:       code,
		Title:      title,
		Timezone:   "",
		Attributes: map[string]string{},
		Version:    0,
		Status:     PrimaryPlanogramRecordStatusRequested,
	}
}

// PrimaryPlanogramRecordRule is a rule a primary planogram record must pass. Check returns its problems, or
// none.
type PrimaryPlanogramRecordRule interface {
	Check(item *PrimaryPlanogramRecord) []string
}

type PrimaryPlanogramRecordCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryPlanogramRecordRule = (*PrimaryPlanogramRecordCodeLengthRule)(nil)

func (p *PrimaryPlanogramRecordCodeLengthRule) Check(item *PrimaryPlanogramRecord) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryPlanogramRecordRequiredTimezoneRule struct {
	Message string
}

var _ PrimaryPlanogramRecordRule = (*PrimaryPlanogramRecordRequiredTimezoneRule)(nil)

func (p *PrimaryPlanogramRecordRequiredTimezoneRule) Check(item *PrimaryPlanogramRecord) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryPlanogramRecordTitleLengthRule struct {
	MaxLength int
}

var _ PrimaryPlanogramRecordRule = (*PrimaryPlanogramRecordTitleLengthRule)(nil)

func (p *PrimaryPlanogramRecordTitleLengthRule) Check(item *PrimaryPlanogramRecord) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryPlanogramRecordRequiredCodeRule struct {
	Message string
}

var _ PrimaryPlanogramRecordRule = (*PrimaryPlanogramRecordRequiredCodeRule)(nil)

func (p *PrimaryPlanogramRecordRequiredCodeRule) Check(item *PrimaryPlanogramRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PrimaryPlanogramRecordCodePrefixRule struct {
	Prefix string
}

var _ PrimaryPlanogramRecordRule = (*PrimaryPlanogramRecordCodePrefixRule)(nil)

func (p *PrimaryPlanogramRecordCodePrefixRule) Check(item *PrimaryPlanogramRecord) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PrimaryPlanogramRecordRequiredTitleRule struct {
	Message string
}

var _ PrimaryPlanogramRecordRule = (*PrimaryPlanogramRecordRequiredTitleRule)(nil)

func (p *PrimaryPlanogramRecordRequiredTitleRule) Check(item *PrimaryPlanogramRecord) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PrimaryPlanogramRecordValidator runs every rule of a primary planogram record.
type PrimaryPlanogramRecordValidator struct {
	Rules []PrimaryPlanogramRecordRule
}

func (p *PrimaryPlanogramRecordValidator) Validate(item *PrimaryPlanogramRecord) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryPlanogramRecordValidator) RequireValid(item *PrimaryPlanogramRecord) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryPlanogramRecordValidator) ValidateAll(items []*PrimaryPlanogramRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryPlanogramRecordValidator() *PrimaryPlanogramRecordValidator {
	return &PrimaryPlanogramRecordValidator{
		Rules: []PrimaryPlanogramRecordRule{
			&PrimaryPlanogramRecordCodeLengthRule{MaxLength: 64},
			&PrimaryPlanogramRecordRequiredTimezoneRule{Message: "primary planogram record needs a value"},
			&PrimaryPlanogramRecordTitleLengthRule{MaxLength: 1000},
			&PrimaryPlanogramRecordRequiredCodeRule{Message: "primary planogram record needs a value"},
			&PrimaryPlanogramRecordCodePrefixRule{Prefix: "ACM"},
			&PrimaryPlanogramRecordRequiredTitleRule{Message: "primary planogram record needs this field"},
		},
	}
}

// PrimaryPlanogramRecordStore keeps primary planogram records by code.
type PrimaryPlanogramRecordStore interface {
	Find(code string) (*PrimaryPlanogramRecord, bool)
	Save(item *PrimaryPlanogramRecord)
	Remove(code string) bool
	List() []*PrimaryPlanogramRecord
}

// MemoryPrimaryPlanogramRecordStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryPlanogramRecordStore struct {
	Items map[string]*PrimaryPlanogramRecord
	Order []string
}

var _ PrimaryPlanogramRecordStore = (*MemoryPrimaryPlanogramRecordStore)(nil)

func (m *MemoryPrimaryPlanogramRecordStore) Find(code string) (*PrimaryPlanogramRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryPlanogramRecordStore) Save(item *PrimaryPlanogramRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryPlanogramRecordStore) Remove(code string) bool {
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

func (m *MemoryPrimaryPlanogramRecordStore) List() []*PrimaryPlanogramRecord {
	out := []*PrimaryPlanogramRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryPlanogramRecordStore() PrimaryPlanogramRecordStore {
	return &MemoryPrimaryPlanogramRecordStore{Items: map[string]*PrimaryPlanogramRecord{}, Order: []string{}}
}

// CachedPrimaryPlanogramRecordStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryPlanogramRecordStore struct {
	Inner  PrimaryPlanogramRecordStore
	Cache  *cache.TTLCache[*PrimaryPlanogramRecord]
	Hits   int
	Misses int
}

var _ PrimaryPlanogramRecordStore = (*CachedPrimaryPlanogramRecordStore)(nil)

func (c *CachedPrimaryPlanogramRecordStore) Find(code string) (*PrimaryPlanogramRecord, bool) {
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

func (c *CachedPrimaryPlanogramRecordStore) Save(item *PrimaryPlanogramRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryPlanogramRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryPlanogramRecordStore) List() []*PrimaryPlanogramRecord {
	return c.Inner.List()
}

func NewCachedPrimaryPlanogramRecordStore(inner PrimaryPlanogramRecordStore, ttl int, clockValue clock.Clock) PrimaryPlanogramRecordStore {
	return &CachedPrimaryPlanogramRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryPlanogramRecord](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryPlanogramRecordQuery selects primary planogram records. Empty fields match all.
type PrimaryPlanogramRecordQuery struct {
	Title      string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (p *PrimaryPlanogramRecordQuery) Matches(item *PrimaryPlanogramRecord) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Version < p.MinVersion {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryPlanogramRecordQuery) Apply(items []*PrimaryPlanogramRecord) []*PrimaryPlanogramRecord {
	matched := collections.Filter(items, func(candidate *PrimaryPlanogramRecord) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryPlanogramRecords(store PrimaryPlanogramRecordStore, query *PrimaryPlanogramRecordQuery) []*PrimaryPlanogramRecord {
	return query.Apply(store.List())
}

// PrimaryPlanogramRecordFactor is one step of the primary planogram record calculation.
type PrimaryPlanogramRecordFactor interface {
	Describe() string
	Adjust(item *PrimaryPlanogramRecord, value float64) float64
}

type PercentPrimaryPlanogramRecordAdjuster struct {
	Percent float64
}

var _ PrimaryPlanogramRecordFactor = (*PercentPrimaryPlanogramRecordAdjuster)(nil)

func (p *PercentPrimaryPlanogramRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPrimaryPlanogramRecordAdjuster) Adjust(item *PrimaryPlanogramRecord, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapPrimaryPlanogramRecordAdjuster struct {
	Cap float64
}

var _ PrimaryPlanogramRecordFactor = (*CapPrimaryPlanogramRecordAdjuster)(nil)

func (c *CapPrimaryPlanogramRecordAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPrimaryPlanogramRecordAdjuster) Adjust(item *PrimaryPlanogramRecord, value float64) float64 {
	return min(value, c.Cap)
}

type PrimaryPlanogramRecordVersionOffsetAdjuster struct {
	Weight float64
}

var _ PrimaryPlanogramRecordFactor = (*PrimaryPlanogramRecordVersionOffsetAdjuster)(nil)

func (p *PrimaryPlanogramRecordVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", p.Weight)
}

func (p *PrimaryPlanogramRecordVersionOffsetAdjuster) Adjust(item *PrimaryPlanogramRecord, value float64) float64 {
	return value + float64(item.Version)*p.Weight
}

// PrimaryPlanogramRecordEngine runs the primary planogram record steps in order and keeps a trace of each.
type PrimaryPlanogramRecordEngine struct {
	Steps   []PrimaryPlanogramRecordFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PrimaryPlanogramRecordEngine) Evaluate(item *PrimaryPlanogramRecord) float64 {
	current := item.MeasuredValue()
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

func (p *PrimaryPlanogramRecordEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PrimaryPlanogramRecordEngine) EvaluateAll(items []*PrimaryPlanogramRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPrimaryPlanogramRecordEngine() *PrimaryPlanogramRecordEngine {
	return &PrimaryPlanogramRecordEngine{
		Steps: []PrimaryPlanogramRecordFactor{
			&PercentPrimaryPlanogramRecordAdjuster{Percent: -4.5},
			&CapPrimaryPlanogramRecordAdjuster{Cap: 39145.0},
			&PrimaryPlanogramRecordVersionOffsetAdjuster{Weight: 0.68},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 60104.1,
	}
}

// PrimaryPlanogramRecordDesk moves primary planogram records through their life cycle and keeps a journal of
// what it did.
type PrimaryPlanogramRecordDesk struct {
	Store     PrimaryPlanogramRecordStore
	Validator *PrimaryPlanogramRecordValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PrimaryPlanogramRecordEngine
}

func (p *PrimaryPlanogramRecordDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryPlanogramRecordDesk) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary planogram record %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryPlanogramRecordStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PrimaryPlanogramRecordDesk) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary planogram record %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryPlanogramRecordStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PrimaryPlanogramRecordDesk) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("primary planogram record %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PrimaryPlanogramRecordDesk) ReviewStale(cutoff int) int {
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

func NewPrimaryPlanogramRecordDesk(store PrimaryPlanogramRecordStore, clockValue clock.Clock) *PrimaryPlanogramRecordDesk {
	return &PrimaryPlanogramRecordDesk{
		Store:     store,
		Validator: DefaultPrimaryPlanogramRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPrimaryPlanogramRecordEngine(),
	}
}

// ProbePrimaryPlanogramRecord runs the default retry policy against a probe that succeeds late.
func ProbePrimaryPlanogramRecord() int {
	policy := retry.DefaultPolicy("primary-planogram-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyPrimaryPlanogramRecord names the band a primary planogram record score falls in.
func ClassifyPrimaryPlanogramRecord(score float64) string {
	if score < 5.1 {
		return "high"
	}
	if score < 20.2 {
		return "elevated"
	}
	if score < 42.4 {
		return "low"
	}
	if score < 95.6 {
		return "ok"
	}
	return "critical"
}

func PrimaryPlanogramRecordBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
