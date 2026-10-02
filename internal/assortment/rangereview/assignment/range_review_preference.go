package assignment

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewPreferenceStatus where a range review preference is in its life cycle.
type RangeReviewPreferenceStatus string

const (
	RangeReviewPreferenceStatusRequested RangeReviewPreferenceStatus = "requested"
	RangeReviewPreferenceStatusGranted   RangeReviewPreferenceStatus = "granted"
	RangeReviewPreferenceStatusRevoked   RangeReviewPreferenceStatus = "revoked"
	RangeReviewPreferenceStatusExpired   RangeReviewPreferenceStatus = "expired"
)

// RangeReviewPreference is a range review preference as the range review team keeps it.
type RangeReviewPreference struct {
	Code         string
	Title        string
	Archived     bool
	PackSize     int
	ContactEmail string
	Brand        string
	Pinned       bool
	Category     string
	Status       RangeReviewPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewPreference) IsTerminal() bool {
	switch r.Status {
	case RangeReviewPreferenceStatusExpired:
		return true
	}
	return false
}

func (r *RangeReviewPreference) CanMoveTo(next RangeReviewPreferenceStatus) bool {
	switch r.Status {
	case RangeReviewPreferenceStatusRequested:
		return next == RangeReviewPreferenceStatusGranted
	case RangeReviewPreferenceStatusGranted:
		switch next {
		case RangeReviewPreferenceStatusExpired:
			return true
		}
		return false
	case RangeReviewPreferenceStatusRevoked:
		return next == RangeReviewPreferenceStatusExpired
	}
	return false
}

func (r *RangeReviewPreference) MoveTo(next RangeReviewPreferenceStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review preference %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewPreference) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Title)
}

func (r *RangeReviewPreference) MeasuredValue() float64 {
	return float64(r.PackSize)
}

func (r *RangeReviewPreference) Copy() *RangeReviewPreference {
	return &RangeReviewPreference{
		Code:         r.Code,
		Title:        r.Title,
		Archived:     r.Archived,
		PackSize:     r.PackSize,
		ContactEmail: r.ContactEmail,
		Brand:        r.Brand,
		Pinned:       r.Pinned,
		Category:     r.Category,
		Status:       r.Status,
	}
}

func (r *RangeReviewPreference) GroupKey() string {
	return text.Normalize(r.Category)
}

// NewRangeReviewPreference starts a range review preference in status requested.
func NewRangeReviewPreference(code string, title string) *RangeReviewPreference {
	return &RangeReviewPreference{
		Code:         code,
		Title:        title,
		Archived:     false,
		PackSize:     0,
		ContactEmail: "",
		Brand:        "",
		Pinned:       false,
		Category:     "",
		Status:       RangeReviewPreferenceStatusRequested,
	}
}

// RangeReviewPreferenceRule is a rule a range review preference must pass. Check returns its problems, or
// none.
type RangeReviewPreferenceRule interface {
	Check(item *RangeReviewPreference) []string
}

type RangeReviewPreferenceContactEmailLengthRule struct {
	MaxLength int
}

var _ RangeReviewPreferenceRule = (*RangeReviewPreferenceContactEmailLengthRule)(nil)

func (r *RangeReviewPreferenceContactEmailLengthRule) Check(item *RangeReviewPreference) []string {
	size := len(item.ContactEmail)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewPreferencePackSizeRangeRule struct {
	Min int
	Max int
}

var _ RangeReviewPreferenceRule = (*RangeReviewPreferencePackSizeRangeRule)(nil)

func (r *RangeReviewPreferencePackSizeRangeRule) Check(item *RangeReviewPreference) []string {
	value := item.PackSize
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, r.Max))
	}
	return problems
}

type RangeReviewPreferenceRequiredTitleRule struct {
	Message string
}

var _ RangeReviewPreferenceRule = (*RangeReviewPreferenceRequiredTitleRule)(nil)

func (r *RangeReviewPreferenceRequiredTitleRule) Check(item *RangeReviewPreference) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewPreferenceRequiredCodeRule struct {
	Message string
}

var _ RangeReviewPreferenceRule = (*RangeReviewPreferenceRequiredCodeRule)(nil)

func (r *RangeReviewPreferenceRequiredCodeRule) Check(item *RangeReviewPreference) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewPreferenceTitleLengthRule struct {
	MaxLength int
}

var _ RangeReviewPreferenceRule = (*RangeReviewPreferenceTitleLengthRule)(nil)

func (r *RangeReviewPreferenceTitleLengthRule) Check(item *RangeReviewPreference) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RangeReviewPreferenceValidator runs every rule of a range review preference.
type RangeReviewPreferenceValidator struct {
	Rules []RangeReviewPreferenceRule
}

func (r *RangeReviewPreferenceValidator) Validate(item *RangeReviewPreference) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewPreferenceValidator) RequireValid(item *RangeReviewPreference) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewPreferenceValidator) ValidateAll(items []*RangeReviewPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewPreferenceValidator() *RangeReviewPreferenceValidator {
	return &RangeReviewPreferenceValidator{
		Rules: []RangeReviewPreferenceRule{
			&RangeReviewPreferenceContactEmailLengthRule{MaxLength: 120},
			&RangeReviewPreferencePackSizeRangeRule{Min: 32, Max: 120},
			&RangeReviewPreferenceRequiredTitleRule{Message: "range review preference needs a value"},
			&RangeReviewPreferenceRequiredCodeRule{Message: "range review preference needs an entry"},
			&RangeReviewPreferenceTitleLengthRule{MaxLength: 86400},
		},
	}
}

// RangeReviewPreferenceStore keeps range review preferences by code.
type RangeReviewPreferenceStore interface {
	Find(code string) (*RangeReviewPreference, bool)
	Save(item *RangeReviewPreference)
	Remove(code string) bool
	List() []*RangeReviewPreference
}

// MemoryRangeReviewPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewPreferenceStore struct {
	Items map[string]*RangeReviewPreference
	Order []string
}

var _ RangeReviewPreferenceStore = (*MemoryRangeReviewPreferenceStore)(nil)

func (m *MemoryRangeReviewPreferenceStore) Find(code string) (*RangeReviewPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewPreferenceStore) Save(item *RangeReviewPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewPreferenceStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewPreferenceStore) List() []*RangeReviewPreference {
	out := []*RangeReviewPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewPreferenceStore() RangeReviewPreferenceStore {
	return &MemoryRangeReviewPreferenceStore{Items: map[string]*RangeReviewPreference{}, Order: []string{}}
}

// CachedRangeReviewPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewPreferenceStore struct {
	Inner  RangeReviewPreferenceStore
	Cache  *cache.TTLCache[*RangeReviewPreference]
	Hits   int
	Misses int
}

var _ RangeReviewPreferenceStore = (*CachedRangeReviewPreferenceStore)(nil)

func (c *CachedRangeReviewPreferenceStore) Find(code string) (*RangeReviewPreference, bool) {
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

func (c *CachedRangeReviewPreferenceStore) Save(item *RangeReviewPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewPreferenceStore) List() []*RangeReviewPreference {
	return c.Inner.List()
}

func NewCachedRangeReviewPreferenceStore(inner RangeReviewPreferenceStore, ttl int, clockValue clock.Clock) RangeReviewPreferenceStore {
	return &CachedRangeReviewPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewPreference](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewPreferenceQuery selects range review preferences. Empty fields match all.
type RangeReviewPreferenceQuery struct {
	Category    string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (r *RangeReviewPreferenceQuery) Matches(item *RangeReviewPreference) bool {
	if r.Category != "" && text.Normalize(item.Category) != text.Normalize(r.Category) {
		return false
	}
	if item.PackSize < r.MinPackSize {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewPreferenceQuery) Apply(items []*RangeReviewPreference) []*RangeReviewPreference {
	matched := collections.Filter(items, func(candidate *RangeReviewPreference) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewPreferences(store RangeReviewPreferenceStore, query *RangeReviewPreferenceQuery) []*RangeReviewPreference {
	return query.Apply(store.List())
}

// RangeReviewPreferenceFactor is one step of the range review preference calculation.
type RangeReviewPreferenceFactor interface {
	Describe() string
	Adjust(item *RangeReviewPreference, value float64) float64
}

type PercentRangeReviewPreferenceAdjuster struct {
	Percent float64
}

var _ RangeReviewPreferenceFactor = (*PercentRangeReviewPreferenceAdjuster)(nil)

func (p *PercentRangeReviewPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRangeReviewPreferenceAdjuster) Adjust(item *RangeReviewPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingRangeReviewPreferenceAdjuster struct {
	Step float64
}

var _ RangeReviewPreferenceFactor = (*RoundingRangeReviewPreferenceAdjuster)(nil)

func (r *RoundingRangeReviewPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRangeReviewPreferenceAdjuster) Adjust(item *RangeReviewPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredRangeReviewPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RangeReviewPreferenceFactor = (*TieredRangeReviewPreferenceAdjuster)(nil)

func (trrpa *TieredRangeReviewPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trrpa.Bounds))
}

func (trrpa *TieredRangeReviewPreferenceAdjuster) Adjust(item *RangeReviewPreference, value float64) float64 {
	for index := range len(trrpa.Bounds) {
		if value <= trrpa.Bounds[index] && index < len(trrpa.Rates) {
			return value * trrpa.Rates[index]
		}
	}
	return value
}

type CapRangeReviewPreferenceAdjuster struct {
	Cap float64
}

var _ RangeReviewPreferenceFactor = (*CapRangeReviewPreferenceAdjuster)(nil)

func (c *CapRangeReviewPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRangeReviewPreferenceAdjuster) Adjust(item *RangeReviewPreference, value float64) float64 {
	return min(value, c.Cap)
}

// RangeReviewPreferenceEngine runs the range review preference steps in order and keeps a trace of each.
type RangeReviewPreferenceEngine struct {
	Steps   []RangeReviewPreferenceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RangeReviewPreferenceEngine) Compute(item *RangeReviewPreference) float64 {
	current := item.MeasuredValue()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RangeReviewPreferenceEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RangeReviewPreferenceEngine) EvaluateAll(items []*RangeReviewPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRangeReviewPreferenceEngine() *RangeReviewPreferenceEngine {
	return &RangeReviewPreferenceEngine{
		Steps: []RangeReviewPreferenceFactor{
			&PercentRangeReviewPreferenceAdjuster{Percent: 9.5},
			&RoundingRangeReviewPreferenceAdjuster{Step: 1.0},
			&TieredRangeReviewPreferenceAdjuster{
				Bounds: []float64{777.0, 2066.0, 4442.0},
				Rates:  []float64{1.03, 1.11, 0.91},
			},
			&CapRangeReviewPreferenceAdjuster{Cap: 44662.0},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 96314.5,
	}
}

// RangeReviewPreferenceDesk moves range review preferences through their life cycle and keeps a journal of
// what it did.
type RangeReviewPreferenceDesk struct {
	Store     RangeReviewPreferenceStore
	Validator *RangeReviewPreferenceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RangeReviewPreferenceEngine
}

func (r *RangeReviewPreferenceDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RangeReviewPreferenceDesk) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review preference %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RangeReviewPreferenceStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (r *RangeReviewPreferenceDesk) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review preference %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RangeReviewPreferenceStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (r *RangeReviewPreferenceDesk) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("range review preference %v not found", code)
	}
	result := r.Engine.Compute(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RangeReviewPreferenceDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRangeReviewPreferenceDesk(store RangeReviewPreferenceStore, clockValue clock.Clock) *RangeReviewPreferenceDesk {
	return &RangeReviewPreferenceDesk{
		Store:     store,
		Validator: DefaultRangeReviewPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRangeReviewPreferenceEngine(),
	}
}

func RangeReviewPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ClassifyRangeReviewPreference names the band a range review preference score falls in.
func ClassifyRangeReviewPreference(score float64) string {
	if score < 80.8 {
		return "minimal"
	}
	if score < 87.2 {
		return "medium"
	}
	return "high"
}
