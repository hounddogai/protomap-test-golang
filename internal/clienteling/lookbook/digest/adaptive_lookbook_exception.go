package digest

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveLookbookExceptionStatus where a adaptive lookbook exception is in its life cycle.
type AdaptiveLookbookExceptionStatus string

const (
	AdaptiveLookbookExceptionStatusDraft     AdaptiveLookbookExceptionStatus = "draft"
	AdaptiveLookbookExceptionStatusPending   AdaptiveLookbookExceptionStatus = "pending"
	AdaptiveLookbookExceptionStatusActive    AdaptiveLookbookExceptionStatus = "active"
	AdaptiveLookbookExceptionStatusSuspended AdaptiveLookbookExceptionStatus = "suspended"
	AdaptiveLookbookExceptionStatusClosed    AdaptiveLookbookExceptionStatus = "closed"
)

// AdaptiveLookbookException is the record of a adaptive lookbook exception and its current status.
type AdaptiveLookbookException struct {
	Code     string
	Title    string
	Retries  int
	EndsAt   int
	Archived bool
	Reviewer string
	Sequence int
	Discount float64
	Status   AdaptiveLookbookExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveLookbookException) IsTerminal() bool {
	switch a.Status {
	case AdaptiveLookbookExceptionStatusClosed:
		return true
	}
	return false
}

func (a *AdaptiveLookbookException) CanMoveTo(next AdaptiveLookbookExceptionStatus) bool {
	switch a.Status {
	case AdaptiveLookbookExceptionStatusDraft:
		return next == AdaptiveLookbookExceptionStatusPending || next == AdaptiveLookbookExceptionStatusSuspended
	case AdaptiveLookbookExceptionStatusPending:
		return next == AdaptiveLookbookExceptionStatusSuspended || next == AdaptiveLookbookExceptionStatusClosed
	case AdaptiveLookbookExceptionStatusActive:
		return next == AdaptiveLookbookExceptionStatusClosed
	case AdaptiveLookbookExceptionStatusSuspended:
		return next == AdaptiveLookbookExceptionStatusClosed
	}
	return false
}

func (a *AdaptiveLookbookException) MoveTo(next AdaptiveLookbookExceptionStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive lookbook exception %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.EndsAt = int(time.Now().Unix())
	return nil
}

func (a *AdaptiveLookbookException) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Title)
}

func (a *AdaptiveLookbookException) WeightedLoad() float64 {
	return math.Round(float64(a.Sequence)*a.Discount*100) / 100
}

func (a *AdaptiveLookbookException) Copy() *AdaptiveLookbookException {
	return &AdaptiveLookbookException{
		Code:     a.Code,
		Title:    a.Title,
		Retries:  a.Retries,
		EndsAt:   a.EndsAt,
		Archived: a.Archived,
		Reviewer: a.Reviewer,
		Sequence: a.Sequence,
		Discount: a.Discount,
		Status:   a.Status,
	}
}

func (a *AdaptiveLookbookException) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAdaptiveLookbookException starts a adaptive lookbook exception in status draft.
func NewAdaptiveLookbookException(code string, title string) *AdaptiveLookbookException {
	return &AdaptiveLookbookException{
		Code:     code,
		Title:    title,
		Retries:  0,
		EndsAt:   0,
		Archived: false,
		Reviewer: "",
		Sequence: 0,
		Discount: 0.0,
		Status:   AdaptiveLookbookExceptionStatusDraft,
	}
}

// AdaptiveLookbookExceptionRule is a rule a adaptive lookbook exception must pass. Check returns its
// problems, or none.
type AdaptiveLookbookExceptionRule interface {
	Check(item *AdaptiveLookbookException) []string
}

type AdaptiveLookbookExceptionRequiredCodeRule struct {
	Message string
}

var _ AdaptiveLookbookExceptionRule = (*AdaptiveLookbookExceptionRequiredCodeRule)(nil)

func (a *AdaptiveLookbookExceptionRequiredCodeRule) Check(item *AdaptiveLookbookException) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveLookbookExceptionRequiredReviewerRule struct {
	Message string
}

var _ AdaptiveLookbookExceptionRule = (*AdaptiveLookbookExceptionRequiredReviewerRule)(nil)

func (a *AdaptiveLookbookExceptionRequiredReviewerRule) Check(item *AdaptiveLookbookException) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveLookbookExceptionRetriesRangeRule struct {
	Min int
	Max int
}

var _ AdaptiveLookbookExceptionRule = (*AdaptiveLookbookExceptionRetriesRangeRule)(nil)

func (a *AdaptiveLookbookExceptionRetriesRangeRule) Check(item *AdaptiveLookbookException) []string {
	value := item.Retries
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptiveLookbookExceptionTitleLengthRule struct {
	MaxLength int
}

var _ AdaptiveLookbookExceptionRule = (*AdaptiveLookbookExceptionTitleLengthRule)(nil)

func (a *AdaptiveLookbookExceptionTitleLengthRule) Check(item *AdaptiveLookbookException) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveLookbookExceptionDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveLookbookExceptionRule = (*AdaptiveLookbookExceptionDiscountRangeRule)(nil)

func (a *AdaptiveLookbookExceptionDiscountRangeRule) Check(item *AdaptiveLookbookException) []string {
	value := item.Discount
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptiveLookbookExceptionRequiredTitleRule struct {
	Message string
}

var _ AdaptiveLookbookExceptionRule = (*AdaptiveLookbookExceptionRequiredTitleRule)(nil)

func (a *AdaptiveLookbookExceptionRequiredTitleRule) Check(item *AdaptiveLookbookException) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AdaptiveLookbookExceptionValidator runs every rule of a adaptive lookbook exception.
type AdaptiveLookbookExceptionValidator struct {
	Rules []AdaptiveLookbookExceptionRule
}

func (a *AdaptiveLookbookExceptionValidator) Validate(item *AdaptiveLookbookException) []string {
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

func (a *AdaptiveLookbookExceptionValidator) RequireValid(item *AdaptiveLookbookException) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveLookbookExceptionValidator) ValidateAll(items []*AdaptiveLookbookException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveLookbookExceptionValidator() *AdaptiveLookbookExceptionValidator {
	return &AdaptiveLookbookExceptionValidator{
		Rules: []AdaptiveLookbookExceptionRule{
			&AdaptiveLookbookExceptionRequiredCodeRule{Message: "adaptive lookbook exception needs this field"},
			&AdaptiveLookbookExceptionRequiredReviewerRule{Message: "adaptive lookbook exception needs a value"},
			&AdaptiveLookbookExceptionRetriesRangeRule{Min: 16, Max: 120},
			&AdaptiveLookbookExceptionTitleLengthRule{MaxLength: 16},
			&AdaptiveLookbookExceptionDiscountRangeRule{Min: 8.6, Max: 961.7},
			&AdaptiveLookbookExceptionRequiredTitleRule{Message: "adaptive lookbook exception needs this field"},
		},
	}
}

// AdaptiveLookbookExceptionStore keeps adaptive lookbook exceptions by code.
type AdaptiveLookbookExceptionStore interface {
	Find(code string) (*AdaptiveLookbookException, bool)
	Save(item *AdaptiveLookbookException)
	Remove(code string) bool
	List() []*AdaptiveLookbookException
}

// MemoryAdaptiveLookbookExceptionStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveLookbookExceptionStore struct {
	Items map[string]*AdaptiveLookbookException
	Order []string
}

var _ AdaptiveLookbookExceptionStore = (*MemoryAdaptiveLookbookExceptionStore)(nil)

func (m *MemoryAdaptiveLookbookExceptionStore) Find(code string) (*AdaptiveLookbookException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveLookbookExceptionStore) Save(item *AdaptiveLookbookException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveLookbookExceptionStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveLookbookExceptionStore) List() []*AdaptiveLookbookException {
	out := []*AdaptiveLookbookException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveLookbookExceptionStore() AdaptiveLookbookExceptionStore {
	return &MemoryAdaptiveLookbookExceptionStore{
		Items: map[string]*AdaptiveLookbookException{},
		Order: []string{},
	}
}

// CachedAdaptiveLookbookExceptionStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveLookbookExceptionStore struct {
	Inner  AdaptiveLookbookExceptionStore
	Cache  *cache.TTLCache[*AdaptiveLookbookException]
	Hits   int
	Misses int
}

var _ AdaptiveLookbookExceptionStore = (*CachedAdaptiveLookbookExceptionStore)(nil)

func (c *CachedAdaptiveLookbookExceptionStore) Find(code string) (*AdaptiveLookbookException, bool) {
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

func (c *CachedAdaptiveLookbookExceptionStore) Save(item *AdaptiveLookbookException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveLookbookExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveLookbookExceptionStore) List() []*AdaptiveLookbookException {
	return c.Inner.List()
}

func NewCachedAdaptiveLookbookExceptionStore(inner AdaptiveLookbookExceptionStore, ttl int, clockValue clock.Clock) AdaptiveLookbookExceptionStore {
	return &CachedAdaptiveLookbookExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveLookbookException](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveLookbookExceptionQuery selects adaptive lookbook exceptions. Empty fields match all.
type AdaptiveLookbookExceptionQuery struct {
	Title      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (a *AdaptiveLookbookExceptionQuery) Matches(item *AdaptiveLookbookException) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.Retries < a.MinRetries {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveLookbookExceptionQuery) Apply(items []*AdaptiveLookbookException) []*AdaptiveLookbookException {
	matched := collections.Filter(items, func(candidate *AdaptiveLookbookException) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveLookbookExceptions(store AdaptiveLookbookExceptionStore, query *AdaptiveLookbookExceptionQuery) []*AdaptiveLookbookException {
	return query.Apply(store.List())
}

// AdaptiveLookbookExceptionModifier is one step of the adaptive lookbook exception calculation.
type AdaptiveLookbookExceptionModifier interface {
	Describe() string
	Adjust(item *AdaptiveLookbookException, value float64) float64
}

type RoundingAdaptiveLookbookExceptionAdjuster struct {
	Step float64
}

var _ AdaptiveLookbookExceptionModifier = (*RoundingAdaptiveLookbookExceptionAdjuster)(nil)

func (r *RoundingAdaptiveLookbookExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptiveLookbookExceptionAdjuster) Adjust(item *AdaptiveLookbookException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapAdaptiveLookbookExceptionAdjuster struct {
	Cap float64
}

var _ AdaptiveLookbookExceptionModifier = (*CapAdaptiveLookbookExceptionAdjuster)(nil)

func (c *CapAdaptiveLookbookExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAdaptiveLookbookExceptionAdjuster) Adjust(item *AdaptiveLookbookException, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumAdaptiveLookbookExceptionAdjuster struct {
	Minimum float64
}

var _ AdaptiveLookbookExceptionModifier = (*MinimumAdaptiveLookbookExceptionAdjuster)(nil)

func (m *MinimumAdaptiveLookbookExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAdaptiveLookbookExceptionAdjuster) Adjust(item *AdaptiveLookbookException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// AdaptiveLookbookExceptionEngine runs the adaptive lookbook exception steps in order and keeps a trace of
// each.
type AdaptiveLookbookExceptionEngine struct {
	Steps   []AdaptiveLookbookExceptionModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveLookbookExceptionEngine) Price(item *AdaptiveLookbookException) float64 {
	current := item.WeightedLoad()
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

func (a *AdaptiveLookbookExceptionEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveLookbookExceptionEngine) EvaluateAll(items []*AdaptiveLookbookException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAdaptiveLookbookExceptionEngine() *AdaptiveLookbookExceptionEngine {
	return &AdaptiveLookbookExceptionEngine{
		Steps: []AdaptiveLookbookExceptionModifier{
			&RoundingAdaptiveLookbookExceptionAdjuster{Step: 0.25},
			&CapAdaptiveLookbookExceptionAdjuster{Cap: 12895.0},
			&MinimumAdaptiveLookbookExceptionAdjuster{Minimum: 16.2},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 29164.2,
	}
}

// AdaptiveLookbookExceptionDesk moves adaptive lookbook exceptions through their life cycle and keeps a
// journal of what it did.
type AdaptiveLookbookExceptionDesk struct {
	Store     AdaptiveLookbookExceptionStore
	Validator *AdaptiveLookbookExceptionValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AdaptiveLookbookExceptionEngine
}

func (a *AdaptiveLookbookExceptionDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveLookbookExceptionDesk) Advance(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive lookbook exception %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveLookbookExceptionStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (a *AdaptiveLookbookExceptionDesk) Settle(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive lookbook exception %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveLookbookExceptionStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (a *AdaptiveLookbookExceptionDesk) Quote(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("adaptive lookbook exception %v not found", code)
	}
	result := a.Engine.Price(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AdaptiveLookbookExceptionDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAdaptiveLookbookExceptionDesk(store AdaptiveLookbookExceptionStore, clockValue clock.Clock) *AdaptiveLookbookExceptionDesk {
	return &AdaptiveLookbookExceptionDesk{
		Store:     store,
		Validator: DefaultAdaptiveLookbookExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAdaptiveLookbookExceptionEngine(),
	}
}

// NormalizeAdaptiveLookbookExceptionCode puts a adaptive lookbook exception code in its canonical ALE- form.
func NormalizeAdaptiveLookbookExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ALE-") {
		return clean
	}
	return fmt.Sprintf("ALE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func AdaptiveLookbookExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergeAdaptiveLookbookExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
