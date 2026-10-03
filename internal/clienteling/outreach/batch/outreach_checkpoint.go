package batch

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

// OutreachCheckpointStatus where a outreach checkpoint is in its life cycle.
type OutreachCheckpointStatus string

const (
	OutreachCheckpointStatusDraft     OutreachCheckpointStatus = "draft"
	OutreachCheckpointStatusPending   OutreachCheckpointStatus = "pending"
	OutreachCheckpointStatusActive    OutreachCheckpointStatus = "active"
	OutreachCheckpointStatusSuspended OutreachCheckpointStatus = "suspended"
	OutreachCheckpointStatusClosed    OutreachCheckpointStatus = "closed"
)

// OutreachCheckpoint is a outreach checkpoint. Its code is unique within a tenant.
type OutreachCheckpoint struct {
	Code         string
	Title        string
	LeadTimeDays int
	Cost         float64
	VendorID     string
	Sequence     int
	Channel      string
	Threshold    float64
	Brand        string
	Ceiling      float64
	OwnerID      string
	Status       OutreachCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachCheckpoint) IsTerminal() bool {
	switch o.Status {
	case OutreachCheckpointStatusClosed:
		return true
	}
	return false
}

func (o *OutreachCheckpoint) CanMoveTo(next OutreachCheckpointStatus) bool {
	switch o.Status {
	case OutreachCheckpointStatusDraft:
		switch next {
		case OutreachCheckpointStatusPending, OutreachCheckpointStatusSuspended:
			return true
		}
		return false
	case OutreachCheckpointStatusPending:
		switch next {
		case OutreachCheckpointStatusActive, OutreachCheckpointStatusClosed:
			return true
		}
		return false
	case OutreachCheckpointStatusActive:
		return next == OutreachCheckpointStatusSuspended || next == OutreachCheckpointStatusClosed
	case OutreachCheckpointStatusSuspended:
		switch next {
		case OutreachCheckpointStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (o *OutreachCheckpoint) MoveTo(next OutreachCheckpointStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach checkpoint %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OutreachCheckpoint) Label() string {
	return fmt.Sprintf("%v (%v)", o.Code, o.Title)
}

func (o *OutreachCheckpoint) WeightedTotal() float64 {
	return math.Round((float64(o.LeadTimeDays)-float64(o.Sequence))*100) / 100
}

func (o *OutreachCheckpoint) Copy() *OutreachCheckpoint {
	return &OutreachCheckpoint{
		Code:         o.Code,
		Title:        o.Title,
		LeadTimeDays: o.LeadTimeDays,
		Cost:         o.Cost,
		VendorID:     o.VendorID,
		Sequence:     o.Sequence,
		Channel:      o.Channel,
		Threshold:    o.Threshold,
		Brand:        o.Brand,
		Ceiling:      o.Ceiling,
		OwnerID:      o.OwnerID,
		Status:       o.Status,
	}
}

func (o *OutreachCheckpoint) GroupKey() string {
	return text.Normalize(o.Channel)
}

// NewOutreachCheckpoint starts a outreach checkpoint in status draft.
func NewOutreachCheckpoint(code string, title string) *OutreachCheckpoint {
	return &OutreachCheckpoint{
		Code:         code,
		Title:        title,
		LeadTimeDays: 0,
		Cost:         0.0,
		VendorID:     "",
		Sequence:     0,
		Channel:      "",
		Threshold:    0.0,
		Brand:        "",
		Ceiling:      0.0,
		OwnerID:      "",
		Status:       OutreachCheckpointStatusDraft,
	}
}

// OutreachCheckpointRule is a rule a outreach checkpoint must pass. Check returns its problems, or none.
type OutreachCheckpointRule interface {
	Check(item *OutreachCheckpoint) []string
}

type OutreachCheckpointRequiredTitleRule struct {
	Message string
}

var _ OutreachCheckpointRule = (*OutreachCheckpointRequiredTitleRule)(nil)

func (o *OutreachCheckpointRequiredTitleRule) Check(item *OutreachCheckpoint) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachCheckpointThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ OutreachCheckpointRule = (*OutreachCheckpointThresholdRangeRule)(nil)

func (o *OutreachCheckpointThresholdRangeRule) Check(item *OutreachCheckpoint) []string {
	value := item.Threshold
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, o.Max))
	}
	return problems
}

type OutreachCheckpointVendorIDLengthRule struct {
	MaxLength int
}

var _ OutreachCheckpointRule = (*OutreachCheckpointVendorIDLengthRule)(nil)

func (o *OutreachCheckpointVendorIDLengthRule) Check(item *OutreachCheckpoint) []string {
	size := len(item.VendorID)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachCheckpointTitleLengthRule struct {
	MaxLength int
}

var _ OutreachCheckpointRule = (*OutreachCheckpointTitleLengthRule)(nil)

func (o *OutreachCheckpointTitleLengthRule) Check(item *OutreachCheckpoint) []string {
	size := len(item.Title)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

// OutreachCheckpointValidator runs every rule of a outreach checkpoint.
type OutreachCheckpointValidator struct {
	Rules []OutreachCheckpointRule
}

func (o *OutreachCheckpointValidator) Validate(item *OutreachCheckpoint) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OutreachCheckpointValidator) RequireValid(item *OutreachCheckpoint) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachCheckpointValidator) ValidateAll(items []*OutreachCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachCheckpointValidator() *OutreachCheckpointValidator {
	return &OutreachCheckpointValidator{
		Rules: []OutreachCheckpointRule{
			&OutreachCheckpointRequiredTitleRule{Message: "outreach checkpoint needs this field"},
			&OutreachCheckpointThresholdRangeRule{Min: 2.6, Max: 2616.1},
			&OutreachCheckpointVendorIDLengthRule{MaxLength: 86400},
			&OutreachCheckpointTitleLengthRule{MaxLength: 3600},
		},
	}
}

// OutreachCheckpointStore keeps outreach checkpoints by code.
type OutreachCheckpointStore interface {
	Find(code string) (*OutreachCheckpoint, bool)
	Save(item *OutreachCheckpoint)
	Remove(code string) bool
	List() []*OutreachCheckpoint
}

// MemoryOutreachCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryOutreachCheckpointStore struct {
	Items map[string]*OutreachCheckpoint
	Order []string
}

var _ OutreachCheckpointStore = (*MemoryOutreachCheckpointStore)(nil)

func (m *MemoryOutreachCheckpointStore) Find(code string) (*OutreachCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachCheckpointStore) Save(item *OutreachCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachCheckpointStore) Remove(code string) bool {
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

func (m *MemoryOutreachCheckpointStore) List() []*OutreachCheckpoint {
	out := []*OutreachCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachCheckpointStore() OutreachCheckpointStore {
	return &MemoryOutreachCheckpointStore{Items: map[string]*OutreachCheckpoint{}, Order: []string{}}
}

// CachedOutreachCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedOutreachCheckpointStore struct {
	Inner  OutreachCheckpointStore
	Cache  *cache.TTLCache[*OutreachCheckpoint]
	Hits   int
	Misses int
}

var _ OutreachCheckpointStore = (*CachedOutreachCheckpointStore)(nil)

func (c *CachedOutreachCheckpointStore) Find(code string) (*OutreachCheckpoint, bool) {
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

func (c *CachedOutreachCheckpointStore) Save(item *OutreachCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachCheckpointStore) List() []*OutreachCheckpoint {
	return c.Inner.List()
}

func NewCachedOutreachCheckpointStore(inner OutreachCheckpointStore, ttl int, clockValue clock.Clock) OutreachCheckpointStore {
	return &CachedOutreachCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachCheckpoint](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachCheckpointQuery selects outreach checkpoints. Empty fields match all.
type OutreachCheckpointQuery struct {
	Channel      string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (o *OutreachCheckpointQuery) Matches(item *OutreachCheckpoint) bool {
	if o.Channel != "" && text.Normalize(item.Channel) != text.Normalize(o.Channel) {
		return false
	}
	if item.Threshold < o.MinThreshold {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachCheckpointQuery) Apply(items []*OutreachCheckpoint) []*OutreachCheckpoint {
	matched := collections.Filter(items, func(candidate *OutreachCheckpoint) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachCheckpoints(store OutreachCheckpointStore, query *OutreachCheckpointQuery) []*OutreachCheckpoint {
	return query.Apply(store.List())
}

// OutreachCheckpointStep is one step of the outreach checkpoint calculation.
type OutreachCheckpointStep interface {
	Describe() string
	Adjust(item *OutreachCheckpoint, value float64) float64
}

type OutreachCheckpointCostOffsetAdjuster struct {
	Weight float64
}

var _ OutreachCheckpointStep = (*OutreachCheckpointCostOffsetAdjuster)(nil)

func (o *OutreachCheckpointCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", o.Weight)
}

func (o *OutreachCheckpointCostOffsetAdjuster) Adjust(item *OutreachCheckpoint, value float64) float64 {
	return value + item.Cost*o.Weight
}

type RoundingOutreachCheckpointAdjuster struct {
	Step float64
}

var _ OutreachCheckpointStep = (*RoundingOutreachCheckpointAdjuster)(nil)

func (r *RoundingOutreachCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOutreachCheckpointAdjuster) Adjust(item *OutreachCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredOutreachCheckpointAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OutreachCheckpointStep = (*TieredOutreachCheckpointAdjuster)(nil)

func (toca *TieredOutreachCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(toca.Bounds))
}

func (toca *TieredOutreachCheckpointAdjuster) Adjust(item *OutreachCheckpoint, value float64) float64 {
	for index := range len(toca.Bounds) {
		if value <= toca.Bounds[index] && index < len(toca.Rates) {
			return value * toca.Rates[index]
		}
	}
	return value
}

type PercentOutreachCheckpointAdjuster struct {
	Percent float64
}

var _ OutreachCheckpointStep = (*PercentOutreachCheckpointAdjuster)(nil)

func (p *PercentOutreachCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOutreachCheckpointAdjuster) Adjust(item *OutreachCheckpoint, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// OutreachCheckpointEngine runs the outreach checkpoint steps in order and keeps a trace of each.
type OutreachCheckpointEngine struct {
	Steps   []OutreachCheckpointStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachCheckpointEngine) Run(item *OutreachCheckpoint) float64 {
	current := item.WeightedTotal()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OutreachCheckpointEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachCheckpointEngine) EvaluateAll(items []*OutreachCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Run(item)
	}
	return results
}

func DefaultOutreachCheckpointEngine() *OutreachCheckpointEngine {
	return &OutreachCheckpointEngine{
		Steps: []OutreachCheckpointStep{
			&OutreachCheckpointCostOffsetAdjuster{Weight: 0.55},
			&RoundingOutreachCheckpointAdjuster{Step: 5.0},
			&TieredOutreachCheckpointAdjuster{Bounds: []float64{901.0, 6885.0}, Rates: []float64{0.83, 1.17}},
			&PercentOutreachCheckpointAdjuster{Percent: 5.3},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 99406.1,
	}
}

// OutreachCheckpointDesk moves outreach checkpoints through their life cycle and keeps a journal of what it
// did.
type OutreachCheckpointDesk struct {
	Store     OutreachCheckpointStore
	Validator *OutreachCheckpointValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OutreachCheckpointEngine
}

func (o *OutreachCheckpointDesk) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OutreachCheckpointDesk) Submit(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach checkpoint %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OutreachCheckpointStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (o *OutreachCheckpointDesk) Finish(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OutreachCheckpointStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (o *OutreachCheckpointDesk) Estimate(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("outreach checkpoint %v not found", code)
	}
	result := o.Engine.Run(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OutreachCheckpointDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOutreachCheckpointDesk(store OutreachCheckpointStore, clockValue clock.Clock) *OutreachCheckpointDesk {
	return &OutreachCheckpointDesk{
		Store:     store,
		Validator: DefaultOutreachCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOutreachCheckpointEngine(),
	}
}

// NormalizeOutreachCheckpointCode puts a outreach checkpoint code in its canonical OC- form.
func NormalizeOutreachCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OC-") {
		return clean
	}
	return fmt.Sprintf("OC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyOutreachCheckpoint names the band a outreach checkpoint score falls in.
func ClassifyOutreachCheckpoint(score float64) string {
	if score < 5.7 {
		return "medium"
	}
	if score < 7.0 {
		return "elevated"
	}
	if score < 79.4 {
		return "ok"
	}
	return "low"
}
