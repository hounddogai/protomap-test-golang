package review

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

// OutreachSnapshotStatus where a outreach snapshot is in its life cycle.
type OutreachSnapshotStatus string

const (
	OutreachSnapshotStatusNew     OutreachSnapshotStatus = "new"
	OutreachSnapshotStatusQueued  OutreachSnapshotStatus = "queued"
	OutreachSnapshotStatusRunning OutreachSnapshotStatus = "running"
	OutreachSnapshotStatusDone    OutreachSnapshotStatus = "done"
	OutreachSnapshotStatusFailed  OutreachSnapshotStatus = "failed"
)

// OutreachSnapshot is a outreach snapshot. Its code is unique within a tenant.
type OutreachSnapshot struct {
	Code     string
	Label    string
	Maximum  float64
	OwnerID  string
	Category string
	Tags     []string
	Priority int
	Status   OutreachSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachSnapshot) IsTerminal() bool {
	switch o.Status {
	case OutreachSnapshotStatusFailed:
		return true
	}
	return false
}

func (o *OutreachSnapshot) CanMoveTo(next OutreachSnapshotStatus) bool {
	switch o.Status {
	case OutreachSnapshotStatusNew:
		return next == OutreachSnapshotStatusQueued || next == OutreachSnapshotStatusRunning
	case OutreachSnapshotStatusQueued:
		return next == OutreachSnapshotStatusFailed
	case OutreachSnapshotStatusRunning:
		switch next {
		case OutreachSnapshotStatusDone, OutreachSnapshotStatusFailed:
			return true
		}
		return false
	case OutreachSnapshotStatusDone:
		switch next {
		case OutreachSnapshotStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (o *OutreachSnapshot) MoveTo(next OutreachSnapshotStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach snapshot %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OutreachSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", o.Code, o.Label)
}

func (o *OutreachSnapshot) HasTag(tag string) bool {
	for _, candidate := range o.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (o *OutreachSnapshot) ProjectedExposure() float64 {
	return math.Round((float64(o.Priority)-o.Maximum)*100) / 100
}

func (o *OutreachSnapshot) Copy() *OutreachSnapshot {
	return &OutreachSnapshot{
		Code:     o.Code,
		Label:    o.Label,
		Maximum:  o.Maximum,
		OwnerID:  o.OwnerID,
		Category: o.Category,
		Tags:     o.Tags,
		Priority: o.Priority,
		Status:   o.Status,
	}
}

func (o *OutreachSnapshot) GroupKey() string {
	return text.Normalize(o.Category)
}

// NewOutreachSnapshot starts a outreach snapshot in status new.
func NewOutreachSnapshot(code string, label string) *OutreachSnapshot {
	return &OutreachSnapshot{
		Code:     code,
		Label:    label,
		Maximum:  0.0,
		OwnerID:  "",
		Category: "",
		Tags:     []string{},
		Priority: 0,
		Status:   OutreachSnapshotStatusNew,
	}
}

// OutreachSnapshotRule is a rule a outreach snapshot must pass. Check returns its problems, or none.
type OutreachSnapshotRule interface {
	Check(item *OutreachSnapshot) []string
}

type OutreachSnapshotTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ OutreachSnapshotRule = (*OutreachSnapshotTagsLimitRule)(nil)

func (o *OutreachSnapshotTagsLimitRule) Check(item *OutreachSnapshot) []string {
	problems := []string{}
	if len(item.Tags) > o.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), o.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(o.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type OutreachSnapshotOwnerIDLengthRule struct {
	MaxLength int
}

var _ OutreachSnapshotRule = (*OutreachSnapshotOwnerIDLengthRule)(nil)

func (o *OutreachSnapshotOwnerIDLengthRule) Check(item *OutreachSnapshot) []string {
	size := len(item.OwnerID)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachSnapshotMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ OutreachSnapshotRule = (*OutreachSnapshotMaximumRangeRule)(nil)

func (o *OutreachSnapshotMaximumRangeRule) Check(item *OutreachSnapshot) []string {
	value := item.Maximum
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OutreachSnapshotCodeLengthRule struct {
	MaxLength int
}

var _ OutreachSnapshotRule = (*OutreachSnapshotCodeLengthRule)(nil)

func (o *OutreachSnapshotCodeLengthRule) Check(item *OutreachSnapshot) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachSnapshotRequiredCategoryRule struct {
	Message string
}

var _ OutreachSnapshotRule = (*OutreachSnapshotRequiredCategoryRule)(nil)

func (o *OutreachSnapshotRequiredCategoryRule) Check(item *OutreachSnapshot) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OutreachSnapshotValidator runs every rule of a outreach snapshot.
type OutreachSnapshotValidator struct {
	Rules []OutreachSnapshotRule
}

func (o *OutreachSnapshotValidator) Validate(item *OutreachSnapshot) []string {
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

func (o *OutreachSnapshotValidator) RequireValid(item *OutreachSnapshot) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachSnapshotValidator) ValidateAll(items []*OutreachSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachSnapshotValidator() *OutreachSnapshotValidator {
	return &OutreachSnapshotValidator{
		Rules: []OutreachSnapshotRule{
			&OutreachSnapshotTagsLimitRule{MaxCount: 64, Banned: []string{"seasonal", "batched", "tiered"}},
			&OutreachSnapshotOwnerIDLengthRule{MaxLength: 32},
			&OutreachSnapshotMaximumRangeRule{Min: 5.1, Max: 3900.6},
			&OutreachSnapshotCodeLengthRule{MaxLength: 32},
			&OutreachSnapshotRequiredCategoryRule{Message: "outreach snapshot needs this field"},
		},
	}
}

// OutreachSnapshotStore keeps outreach snapshots by code.
type OutreachSnapshotStore interface {
	Find(code string) (*OutreachSnapshot, bool)
	Save(item *OutreachSnapshot)
	Remove(code string) bool
	List() []*OutreachSnapshot
}

// MemoryOutreachSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryOutreachSnapshotStore struct {
	Items map[string]*OutreachSnapshot
	Order []string
}

var _ OutreachSnapshotStore = (*MemoryOutreachSnapshotStore)(nil)

func (m *MemoryOutreachSnapshotStore) Find(code string) (*OutreachSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachSnapshotStore) Save(item *OutreachSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachSnapshotStore) Remove(code string) bool {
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

func (m *MemoryOutreachSnapshotStore) List() []*OutreachSnapshot {
	out := []*OutreachSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachSnapshotStore() OutreachSnapshotStore {
	return &MemoryOutreachSnapshotStore{Items: map[string]*OutreachSnapshot{}, Order: []string{}}
}

// CachedOutreachSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedOutreachSnapshotStore struct {
	Inner  OutreachSnapshotStore
	Cache  *cache.TTLCache[*OutreachSnapshot]
	Hits   int
	Misses int
}

var _ OutreachSnapshotStore = (*CachedOutreachSnapshotStore)(nil)

func (c *CachedOutreachSnapshotStore) Find(code string) (*OutreachSnapshot, bool) {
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

func (c *CachedOutreachSnapshotStore) Save(item *OutreachSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachSnapshotStore) List() []*OutreachSnapshot {
	return c.Inner.List()
}

func NewCachedOutreachSnapshotStore(inner OutreachSnapshotStore, ttl int, clockValue clock.Clock) OutreachSnapshotStore {
	return &CachedOutreachSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachSnapshot](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachSnapshotQuery selects outreach snapshots. Empty fields match all.
type OutreachSnapshotQuery struct {
	Category   string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (o *OutreachSnapshotQuery) Matches(item *OutreachSnapshot) bool {
	if o.Category != "" && text.Normalize(item.Category) != text.Normalize(o.Category) {
		return false
	}
	if item.Maximum < o.MinMaximum {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachSnapshotQuery) Apply(items []*OutreachSnapshot) []*OutreachSnapshot {
	matched := collections.Filter(items, func(candidate *OutreachSnapshot) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachSnapshots(store OutreachSnapshotStore, query *OutreachSnapshotQuery) []*OutreachSnapshot {
	return query.Apply(store.List())
}

// OutreachSnapshotFactor is one step of the outreach snapshot calculation.
type OutreachSnapshotFactor interface {
	Describe() string
	Adjust(item *OutreachSnapshot, value float64) float64
}

type RoundingOutreachSnapshotAdjuster struct {
	Step float64
}

var _ OutreachSnapshotFactor = (*RoundingOutreachSnapshotAdjuster)(nil)

func (r *RoundingOutreachSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOutreachSnapshotAdjuster) Adjust(item *OutreachSnapshot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CategoryOutreachSnapshotAdjuster struct {
	Factors map[string]float64
}

var _ OutreachSnapshotFactor = (*CategoryOutreachSnapshotAdjuster)(nil)

func (c *CategoryOutreachSnapshotAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryOutreachSnapshotAdjuster) Adjust(item *OutreachSnapshot, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapOutreachSnapshotAdjuster struct {
	Cap float64
}

var _ OutreachSnapshotFactor = (*CapOutreachSnapshotAdjuster)(nil)

func (c *CapOutreachSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOutreachSnapshotAdjuster) Adjust(item *OutreachSnapshot, value float64) float64 {
	return min(value, c.Cap)
}

type PercentOutreachSnapshotAdjuster struct {
	Percent float64
}

var _ OutreachSnapshotFactor = (*PercentOutreachSnapshotAdjuster)(nil)

func (p *PercentOutreachSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOutreachSnapshotAdjuster) Adjust(item *OutreachSnapshot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// OutreachSnapshotEngine runs the outreach snapshot steps in order and keeps a trace of each.
type OutreachSnapshotEngine struct {
	Steps   []OutreachSnapshotFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachSnapshotEngine) Evaluate(item *OutreachSnapshot) float64 {
	current := item.ProjectedExposure()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OutreachSnapshotEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachSnapshotEngine) EvaluateAll(items []*OutreachSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOutreachSnapshotEngine() *OutreachSnapshotEngine {
	return &OutreachSnapshotEngine{
		Steps: []OutreachSnapshotFactor{
			&RoundingOutreachSnapshotAdjuster{Step: 0.5},
			&CategoryOutreachSnapshotAdjuster{
				Factors: map[string]float64{"east": 1.1, "south": 1.28, "online": 0.9},
			},
			&CapOutreachSnapshotAdjuster{Cap: 30793.0},
			&PercentOutreachSnapshotAdjuster{Percent: 1.7},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 54310.8,
	}
}

// OutreachSnapshotDesk moves outreach snapshots through their life cycle and keeps a journal of what it did.
type OutreachSnapshotDesk struct {
	Store     OutreachSnapshotStore
	Validator *OutreachSnapshotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OutreachSnapshotEngine
}

func (o *OutreachSnapshotDesk) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OutreachSnapshotDesk) Start(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach snapshot %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OutreachSnapshotStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (o *OutreachSnapshotDesk) Finish(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach snapshot %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OutreachSnapshotStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (o *OutreachSnapshotDesk) Evaluate(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("outreach snapshot %v not found", code)
	}
	result := o.Engine.Evaluate(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OutreachSnapshotDesk) ReviewStale(cutoff int) int {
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

func NewOutreachSnapshotDesk(store OutreachSnapshotStore, clockValue clock.Clock) *OutreachSnapshotDesk {
	return &OutreachSnapshotDesk{
		Store:     store,
		Validator: DefaultOutreachSnapshotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOutreachSnapshotEngine(),
	}
}

// NormalizeOutreachSnapshotCode puts a outreach snapshot code in its canonical OS- form.
func NormalizeOutreachSnapshotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OS-") {
		return clean
	}
	return fmt.Sprintf("OS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func OutreachSnapshotBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func OutreachSnapshotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// ClassifyOutreachSnapshot names the band a outreach snapshot score falls in.
func ClassifyOutreachSnapshot(score float64) string {
	if score < 2.4 {
		return "minimal"
	}
	if score < 10.9 {
		return "medium"
	}
	if score < 69.3 {
		return "low"
	}
	if score < 75.6 {
		return "watch"
	}
	return "ok"
}
