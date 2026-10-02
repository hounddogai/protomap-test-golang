package request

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationReservationStatus where a allocation reservation is in its life cycle.
type AllocationReservationStatus string

const (
	AllocationReservationStatusNew     AllocationReservationStatus = "new"
	AllocationReservationStatusQueued  AllocationReservationStatus = "queued"
	AllocationReservationStatusRunning AllocationReservationStatus = "running"
	AllocationReservationStatusDone    AllocationReservationStatus = "done"
	AllocationReservationStatusFailed  AllocationReservationStatus = "failed"
)

// AllocationReservation is a allocation reservation. Its code is unique within a tenant.
type AllocationReservation struct {
	Code      string
	Label     string
	Tags      []string
	Category  string
	Title     string
	Sequence  int
	Visible   bool
	Active    bool
	UpdatedAt int
	Status    AllocationReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationReservation) IsTerminal() bool {
	switch a.Status {
	case AllocationReservationStatusFailed:
		return true
	}
	return false
}

func (a *AllocationReservation) CanMoveTo(next AllocationReservationStatus) bool {
	switch a.Status {
	case AllocationReservationStatusNew:
		switch next {
		case AllocationReservationStatusDone:
			return true
		}
		return false
	case AllocationReservationStatusQueued:
		return next == AllocationReservationStatusFailed
	case AllocationReservationStatusRunning:
		return next == AllocationReservationStatusDone || next == AllocationReservationStatusFailed
	case AllocationReservationStatusDone:
		switch next {
		case AllocationReservationStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationReservation) MoveTo(next AllocationReservationStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation reservation %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (a *AllocationReservation) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Label)
}

func (a *AllocationReservation) HasTag(tag string) bool {
	for _, candidate := range a.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (a *AllocationReservation) AdjustedValue() float64 {
	return math.Round(float64(a.Sequence)*float64(a.UpdatedAt)*100) / 100
}

func (a *AllocationReservation) Copy() *AllocationReservation {
	return &AllocationReservation{
		Code:      a.Code,
		Label:     a.Label,
		Tags:      a.Tags,
		Category:  a.Category,
		Title:     a.Title,
		Sequence:  a.Sequence,
		Visible:   a.Visible,
		Active:    a.Active,
		UpdatedAt: a.UpdatedAt,
		Status:    a.Status,
	}
}

func (a *AllocationReservation) GroupKey() string {
	return text.Normalize(a.Category)
}

// NewAllocationReservation starts a allocation reservation in status new.
func NewAllocationReservation(code string, label string) *AllocationReservation {
	return &AllocationReservation{
		Code:      code,
		Label:     label,
		Tags:      []string{},
		Category:  "",
		Title:     "",
		Sequence:  0,
		Visible:   false,
		Active:    false,
		UpdatedAt: 0,
		Status:    AllocationReservationStatusNew,
	}
}

// AllocationReservationRule is a rule a allocation reservation must pass. Check returns its problems, or
// none.
type AllocationReservationRule interface {
	Check(item *AllocationReservation) []string
}

type AllocationReservationUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ AllocationReservationRule = (*AllocationReservationUpdatedAtRangeRule)(nil)

func (a *AllocationReservationUpdatedAtRangeRule) Check(item *AllocationReservation) []string {
	value := item.UpdatedAt
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AllocationReservationVisibleGuardRule struct {
	Limit int
}

var _ AllocationReservationRule = (*AllocationReservationVisibleGuardRule)(nil)

func (a *AllocationReservationVisibleGuardRule) Check(item *AllocationReservation) []string {
	if item.Visible && item.Sequence > a.Limit {
		return []string{fmt.Sprintf("sequence %v exceeds %v while visible", item.Sequence, a.Limit)}
	}
	return []string{}
}

type AllocationReservationTitleLengthRule struct {
	MaxLength int
}

var _ AllocationReservationRule = (*AllocationReservationTitleLengthRule)(nil)

func (a *AllocationReservationTitleLengthRule) Check(item *AllocationReservation) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AllocationReservationValidator runs every rule of a allocation reservation.
type AllocationReservationValidator struct {
	Rules []AllocationReservationRule
}

func (a *AllocationReservationValidator) Validate(item *AllocationReservation) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AllocationReservationValidator) RequireValid(item *AllocationReservation) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationReservationValidator) ValidateAll(items []*AllocationReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationReservationValidator() *AllocationReservationValidator {
	return &AllocationReservationValidator{
		Rules: []AllocationReservationRule{
			&AllocationReservationUpdatedAtRangeRule{Min: 120, Max: 1000},
			&AllocationReservationVisibleGuardRule{Limit: 64},
			&AllocationReservationTitleLengthRule{MaxLength: 16},
		},
	}
}

// AllocationReservationStore keeps allocation reservations by code.
type AllocationReservationStore interface {
	Find(code string) (*AllocationReservation, bool)
	Save(item *AllocationReservation)
	Remove(code string) bool
	List() []*AllocationReservation
}

// MemoryAllocationReservationStore keeps records in memory, in the order they were first saved.
type MemoryAllocationReservationStore struct {
	Items map[string]*AllocationReservation
	Order []string
}

var _ AllocationReservationStore = (*MemoryAllocationReservationStore)(nil)

func (m *MemoryAllocationReservationStore) Find(code string) (*AllocationReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationReservationStore) Save(item *AllocationReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationReservationStore) Remove(code string) bool {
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

func (m *MemoryAllocationReservationStore) List() []*AllocationReservation {
	out := []*AllocationReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationReservationStore() AllocationReservationStore {
	return &MemoryAllocationReservationStore{Items: map[string]*AllocationReservation{}, Order: []string{}}
}

// CachedAllocationReservationStore serves reads from a short-lived cache in front of another store.
type CachedAllocationReservationStore struct {
	Inner  AllocationReservationStore
	Cache  *cache.TTLCache[*AllocationReservation]
	Hits   int
	Misses int
}

var _ AllocationReservationStore = (*CachedAllocationReservationStore)(nil)

func (c *CachedAllocationReservationStore) Find(code string) (*AllocationReservation, bool) {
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

func (c *CachedAllocationReservationStore) Save(item *AllocationReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationReservationStore) List() []*AllocationReservation {
	return c.Inner.List()
}

func NewCachedAllocationReservationStore(inner AllocationReservationStore, ttl int, clockValue clock.Clock) AllocationReservationStore {
	return &CachedAllocationReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationReservation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationReservationQuery selects allocation reservations. Empty fields match all.
type AllocationReservationQuery struct {
	Category     string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (a *AllocationReservationQuery) Matches(item *AllocationReservation) bool {
	if a.Category != "" && text.Normalize(item.Category) != text.Normalize(a.Category) {
		return false
	}
	if item.UpdatedAt < a.MinUpdatedAt {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationReservationQuery) Apply(items []*AllocationReservation) []*AllocationReservation {
	matched := collections.Filter(items, func(candidate *AllocationReservation) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationReservations(store AllocationReservationStore, query *AllocationReservationQuery) []*AllocationReservation {
	return query.Apply(store.List())
}

// AllocationReservationModifier is one step of the allocation reservation calculation.
type AllocationReservationModifier interface {
	Describe() string
	Adjust(item *AllocationReservation, value float64) float64
}

type FlaggedAllocationReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AllocationReservationModifier = (*FlaggedAllocationReservationAdjuster)(nil)

func (f *FlaggedAllocationReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAllocationReservationAdjuster) Adjust(item *AllocationReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentAllocationReservationAdjuster struct {
	Percent float64
}

var _ AllocationReservationModifier = (*PercentAllocationReservationAdjuster)(nil)

func (p *PercentAllocationReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAllocationReservationAdjuster) Adjust(item *AllocationReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CategoryAllocationReservationAdjuster struct {
	Factors map[string]float64
}

var _ AllocationReservationModifier = (*CategoryAllocationReservationAdjuster)(nil)

func (c *CategoryAllocationReservationAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryAllocationReservationAdjuster) Adjust(item *AllocationReservation, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapAllocationReservationAdjuster struct {
	Cap float64
}

var _ AllocationReservationModifier = (*CapAllocationReservationAdjuster)(nil)

func (c *CapAllocationReservationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAllocationReservationAdjuster) Adjust(item *AllocationReservation, value float64) float64 {
	return min(value, c.Cap)
}

// AllocationReservationEngine runs the allocation reservation steps in order and keeps a trace of each.
type AllocationReservationEngine struct {
	Steps   []AllocationReservationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationReservationEngine) Price(item *AllocationReservation) float64 {
	current := item.AdjustedValue()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AllocationReservationEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationReservationEngine) EvaluateAll(items []*AllocationReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAllocationReservationEngine(flagsValue *flags.Registry) *AllocationReservationEngine {
	return &AllocationReservationEngine{
		Steps: []AllocationReservationModifier{
			&FlaggedAllocationReservationAdjuster{
				Flags:   flagsValue,
				Flag:    "allocation-reservation-capped",
				Percent: -3.3,
			},
			&PercentAllocationReservationAdjuster{Percent: -5.4},
			&CategoryAllocationReservationAdjuster{Factors: map[string]float64{"west": 0.98}},
			&CapAllocationReservationAdjuster{Cap: 21758.0},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 11315.1,
	}
}

// ClassifyAllocationReservation names the band a allocation reservation score falls in.
func ClassifyAllocationReservation(score float64) string {
	if score < 10.0 {
		return "ok"
	}
	if score < 11.4 {
		return "minimal"
	}
	if score < 17.4 {
		return "critical"
	}
	if score < 89.4 {
		return "high"
	}
	return "low"
}

// NormalizeAllocationReservationCode puts a allocation reservation code in its canonical AR- form.
func NormalizeAllocationReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AR-") {
		return clean
	}
	return fmt.Sprintf("AR-%v", strings.ReplaceAll(clean, " ", "-"))
}
