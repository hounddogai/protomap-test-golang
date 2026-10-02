package rule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramRecordStatus where a planogram record is in its life cycle.
type PlanogramRecordStatus string

const (
	PlanogramRecordStatusNew     PlanogramRecordStatus = "new"
	PlanogramRecordStatusQueued  PlanogramRecordStatus = "queued"
	PlanogramRecordStatusRunning PlanogramRecordStatus = "running"
	PlanogramRecordStatusDone    PlanogramRecordStatus = "done"
	PlanogramRecordStatusFailed  PlanogramRecordStatus = "failed"
)

// PlanogramRecord is one planogram record, with what the planners need to act on it.
type PlanogramRecord struct {
	Code     string
	Label    string
	EndsAt   int
	Maximum  float64
	Unit     string
	VendorID string
	Status   PlanogramRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramRecord) IsTerminal() bool {
	switch p.Status {
	case PlanogramRecordStatusFailed:
		return true
	}
	return false
}

func (p *PlanogramRecord) CanMoveTo(next PlanogramRecordStatus) bool {
	switch p.Status {
	case PlanogramRecordStatusNew:
		switch next {
		case PlanogramRecordStatusDone, PlanogramRecordStatusFailed:
			return true
		}
		return false
	case PlanogramRecordStatusQueued:
		switch next {
		case PlanogramRecordStatusDone, PlanogramRecordStatusFailed:
			return true
		}
		return false
	case PlanogramRecordStatusRunning:
		switch next {
		case PlanogramRecordStatusDone:
			return true
		}
		return false
	case PlanogramRecordStatusDone:
		return next == PlanogramRecordStatusFailed
	}
	return false
}

func (p *PlanogramRecord) MoveTo(next PlanogramRecordStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram record %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PlanogramRecord) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "planogram record", p.Code)
}

func (p *PlanogramRecord) NetExposure() float64 {
	return math.Round((float64(p.EndsAt)+p.Maximum)*100) / 100
}

func (p *PlanogramRecord) Copy() *PlanogramRecord {
	return &PlanogramRecord{
		Code:     p.Code,
		Label:    p.Label,
		EndsAt:   p.EndsAt,
		Maximum:  p.Maximum,
		Unit:     p.Unit,
		VendorID: p.VendorID,
		Status:   p.Status,
	}
}

func (p *PlanogramRecord) GroupKey() string {
	return text.Normalize(p.Unit)
}

// NewPlanogramRecord starts a planogram record in status new.
func NewPlanogramRecord(code string, label string) *PlanogramRecord {
	return &PlanogramRecord{
		Code:     code,
		Label:    label,
		EndsAt:   0,
		Maximum:  0.0,
		Unit:     "",
		VendorID: "",
		Status:   PlanogramRecordStatusNew,
	}
}

// PlanogramRecordRule is a rule a planogram record must pass. Check returns its problems, or none.
type PlanogramRecordRule interface {
	Check(item *PlanogramRecord) []string
}

type PlanogramRecordRequiredCodeRule struct {
	Message string
}

var _ PlanogramRecordRule = (*PlanogramRecordRequiredCodeRule)(nil)

func (p *PlanogramRecordRequiredCodeRule) Check(item *PlanogramRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramRecordRequiredVendorIDRule struct {
	Message string
}

var _ PlanogramRecordRule = (*PlanogramRecordRequiredVendorIDRule)(nil)

func (p *PlanogramRecordRequiredVendorIDRule) Check(item *PlanogramRecord) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramRecordRequiredLabelRule struct {
	Message string
}

var _ PlanogramRecordRule = (*PlanogramRecordRequiredLabelRule)(nil)

func (p *PlanogramRecordRequiredLabelRule) Check(item *PlanogramRecord) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramRecordAllowedUnitRule struct {
	Allowed []string
}

var _ PlanogramRecordRule = (*PlanogramRecordAllowedUnitRule)(nil)

func (p *PlanogramRecordAllowedUnitRule) Check(item *PlanogramRecord) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is unknown", item.Unit)}
	}
	return []string{}
}

type PlanogramRecordEndsAtRangeRule struct {
	Min int
	Max int
}

var _ PlanogramRecordRule = (*PlanogramRecordEndsAtRangeRule)(nil)

func (p *PlanogramRecordEndsAtRangeRule) Check(item *PlanogramRecord) []string {
	value := item.EndsAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PlanogramRecordValidator runs every rule of a planogram record.
type PlanogramRecordValidator struct {
	Rules []PlanogramRecordRule
}

func (p *PlanogramRecordValidator) Validate(item *PlanogramRecord) []string {
	problems := []string{}
	for _, ruleValue := range p.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PlanogramRecordValidator) RequireValid(item *PlanogramRecord) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramRecordValidator) ValidateAll(items []*PlanogramRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramRecordValidator() *PlanogramRecordValidator {
	return &PlanogramRecordValidator{
		Rules: []PlanogramRecordRule{
			&PlanogramRecordRequiredCodeRule{Message: "planogram record needs an entry"},
			&PlanogramRecordRequiredVendorIDRule{Message: "planogram record needs a value"},
			&PlanogramRecordRequiredLabelRule{Message: "planogram record needs this field"},
			&PlanogramRecordAllowedUnitRule{Allowed: []string{"capped"}},
			&PlanogramRecordEndsAtRangeRule{Min: 80, Max: 86400},
		},
	}
}

// PlanogramRecordStore keeps planogram records by code.
type PlanogramRecordStore interface {
	Find(code string) (*PlanogramRecord, bool)
	Save(item *PlanogramRecord)
	Remove(code string) bool
	List() []*PlanogramRecord
}

// MemoryPlanogramRecordStore keeps records in memory, in the order they were first saved.
type MemoryPlanogramRecordStore struct {
	Items map[string]*PlanogramRecord
	Order []string
}

var _ PlanogramRecordStore = (*MemoryPlanogramRecordStore)(nil)

func (m *MemoryPlanogramRecordStore) Find(code string) (*PlanogramRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPlanogramRecordStore) Save(item *PlanogramRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPlanogramRecordStore) Remove(code string) bool {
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

func (m *MemoryPlanogramRecordStore) List() []*PlanogramRecord {
	out := []*PlanogramRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPlanogramRecordStore() PlanogramRecordStore {
	return &MemoryPlanogramRecordStore{Items: map[string]*PlanogramRecord{}, Order: []string{}}
}

// CachedPlanogramRecordStore serves reads from a short-lived cache in front of another store.
type CachedPlanogramRecordStore struct {
	Inner  PlanogramRecordStore
	Cache  *cache.TTLCache[*PlanogramRecord]
	Hits   int
	Misses int
}

var _ PlanogramRecordStore = (*CachedPlanogramRecordStore)(nil)

func (c *CachedPlanogramRecordStore) Find(code string) (*PlanogramRecord, bool) {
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

func (c *CachedPlanogramRecordStore) Save(item *PlanogramRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPlanogramRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPlanogramRecordStore) List() []*PlanogramRecord {
	return c.Inner.List()
}

func NewCachedPlanogramRecordStore(inner PlanogramRecordStore, ttl int, clockValue clock.Clock) PlanogramRecordStore {
	return &CachedPlanogramRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PlanogramRecord](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PlanogramRecordQuery selects planogram records. Empty fields match all.
type PlanogramRecordQuery struct {
	Unit      string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (p *PlanogramRecordQuery) Matches(item *PlanogramRecord) bool {
	if p.Unit != "" && text.Normalize(item.Unit) != text.Normalize(p.Unit) {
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

func (p *PlanogramRecordQuery) Apply(items []*PlanogramRecord) []*PlanogramRecord {
	matched := collections.Filter(items, func(candidate *PlanogramRecord) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPlanogramRecords(store PlanogramRecordStore, query *PlanogramRecordQuery) []*PlanogramRecord {
	return query.Apply(store.List())
}

// PlanogramRecordModifier is one step of the planogram record calculation.
type PlanogramRecordModifier interface {
	Describe() string
	Adjust(item *PlanogramRecord, value float64) float64
}

type PlanogramRecordEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ PlanogramRecordModifier = (*PlanogramRecordEndsAtOffsetAdjuster)(nil)

func (p *PlanogramRecordEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", p.Weight)
}

func (p *PlanogramRecordEndsAtOffsetAdjuster) Adjust(item *PlanogramRecord, value float64) float64 {
	return value + float64(item.EndsAt)*p.Weight
}

type PercentPlanogramRecordAdjuster struct {
	Percent float64
}

var _ PlanogramRecordModifier = (*PercentPlanogramRecordAdjuster)(nil)

func (p *PercentPlanogramRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPlanogramRecordAdjuster) Adjust(item *PlanogramRecord, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumPlanogramRecordAdjuster struct {
	Minimum float64
}

var _ PlanogramRecordModifier = (*MinimumPlanogramRecordAdjuster)(nil)

func (m *MinimumPlanogramRecordAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPlanogramRecordAdjuster) Adjust(item *PlanogramRecord, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PlanogramRecordEngine runs the planogram record steps in order and keeps a trace of each.
type PlanogramRecordEngine struct {
	Steps   []PlanogramRecordModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramRecordEngine) Run(item *PlanogramRecord) float64 {
	current := item.NetExposure()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PlanogramRecordEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramRecordEngine) EvaluateAll(items []*PlanogramRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPlanogramRecordEngine() *PlanogramRecordEngine {
	return &PlanogramRecordEngine{
		Steps: []PlanogramRecordModifier{
			&PlanogramRecordEndsAtOffsetAdjuster{Weight: 1.1},
			&PercentPlanogramRecordAdjuster{Percent: 5.1},
			&MinimumPlanogramRecordAdjuster{Minimum: 25.5},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 42873.6,
	}
}

// PlanogramRecordView how screens and exports show a planogram record.
type PlanogramRecordView struct {
	Code        string
	Label       string
	EndsAt      string
	Maximum     string
	Unit        string
	VendorID    string
	StatusLabel string
}

func ToPlanogramRecordView(item *PlanogramRecord) *PlanogramRecordView {
	return &PlanogramRecordView{
		Code:        item.Code,
		Label:       text.Truncate(item.Label, 40),
		EndsAt:      strconv.Itoa(item.EndsAt),
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Unit:        item.Unit,
		VendorID:    text.Truncate(item.VendorID, 40),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramRecordViews(items []*PlanogramRecord) []*PlanogramRecordView {
	views := []*PlanogramRecordView{}
	for _, item := range items {
		views = append(views, ToPlanogramRecordView(item))
	}
	return views
}

func SumPlanogramRecordView(view *PlanogramRecordView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return float64(parsedEndsAt) + parsedMaximum, nil
}

// PlanogramRecordCoordinator moves planogram records through their life cycle and keeps a journal of what it
// did.
type PlanogramRecordCoordinator struct {
	Store     PlanogramRecordStore
	Validator *PlanogramRecordValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PlanogramRecordEngine
}

func (p *PlanogramRecordCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PlanogramRecordCoordinator) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("planogram record %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PlanogramRecordStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (p *PlanogramRecordCoordinator) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("planogram record %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PlanogramRecordStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (p *PlanogramRecordCoordinator) Quote(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("planogram record %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PlanogramRecordCoordinator) Sweep(cutoff int) int {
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

func NewPlanogramRecordCoordinator(store PlanogramRecordStore, clockValue clock.Clock) *PlanogramRecordCoordinator {
	return &PlanogramRecordCoordinator{
		Store:     store,
		Validator: DefaultPlanogramRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPlanogramRecordEngine(),
	}
}

func PlanogramRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

func PlanogramRecordBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
