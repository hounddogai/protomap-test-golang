package milestone

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientHandoffReservationStatus where a lenient handoff reservation is in its life cycle.
type LenientHandoffReservationStatus string

const (
	LenientHandoffReservationStatusCreated   LenientHandoffReservationStatus = "created"
	LenientHandoffReservationStatusValidated LenientHandoffReservationStatus = "validated"
	LenientHandoffReservationStatusPublished LenientHandoffReservationStatus = "published"
	LenientHandoffReservationStatusRetired   LenientHandoffReservationStatus = "retired"
)

// LenientHandoffReservation is a lenient handoff reservation. Its code is unique within a tenant.
type LenientHandoffReservation struct {
	Code         string
	Label        string
	Checksum     string
	ExternalRef  string
	DiscountRate float64
	Status       LenientHandoffReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientHandoffReservation) IsTerminal() bool {
	switch l.Status {
	case LenientHandoffReservationStatusRetired:
		return true
	}
	return false
}

func (l *LenientHandoffReservation) CanMoveTo(next LenientHandoffReservationStatus) bool {
	switch l.Status {
	case LenientHandoffReservationStatusCreated:
		return next == LenientHandoffReservationStatusValidated
	case LenientHandoffReservationStatusValidated:
		switch next {
		case LenientHandoffReservationStatusPublished, LenientHandoffReservationStatusRetired:
			return true
		}
		return false
	case LenientHandoffReservationStatusPublished:
		switch next {
		case LenientHandoffReservationStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (l *LenientHandoffReservation) MoveTo(next LenientHandoffReservationStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient handoff reservation %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientHandoffReservation) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Label)
}

func (l *LenientHandoffReservation) MeasuredValue() float64 {
	return l.DiscountRate
}

func (l *LenientHandoffReservation) Copy() *LenientHandoffReservation {
	return &LenientHandoffReservation{
		Code:         l.Code,
		Label:        l.Label,
		Checksum:     l.Checksum,
		ExternalRef:  l.ExternalRef,
		DiscountRate: l.DiscountRate,
		Status:       l.Status,
	}
}

func (l *LenientHandoffReservation) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLenientHandoffReservation starts a lenient handoff reservation in status created.
func NewLenientHandoffReservation(code string, label string) *LenientHandoffReservation {
	return &LenientHandoffReservation{
		Code:         code,
		Label:        label,
		Checksum:     "",
		ExternalRef:  "",
		DiscountRate: 0.0,
		Status:       LenientHandoffReservationStatusCreated,
	}
}

// LenientHandoffReservationRule is a rule a lenient handoff reservation must pass. Check returns its
// problems, or none.
type LenientHandoffReservationRule interface {
	Check(item *LenientHandoffReservation) []string
}

type LenientHandoffReservationExternalRefLengthRule struct {
	MaxLength int
}

var _ LenientHandoffReservationRule = (*LenientHandoffReservationExternalRefLengthRule)(nil)

func (l *LenientHandoffReservationExternalRefLengthRule) Check(item *LenientHandoffReservation) []string {
	size := len(item.ExternalRef)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientHandoffReservationRequiredLabelRule struct {
	Message string
}

var _ LenientHandoffReservationRule = (*LenientHandoffReservationRequiredLabelRule)(nil)

func (l *LenientHandoffReservationRequiredLabelRule) Check(item *LenientHandoffReservation) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientHandoffReservationCodePrefixRule struct {
	Prefix string
}

var _ LenientHandoffReservationRule = (*LenientHandoffReservationCodePrefixRule)(nil)

func (l *LenientHandoffReservationCodePrefixRule) Check(item *LenientHandoffReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// LenientHandoffReservationValidator runs every rule of a lenient handoff reservation.
type LenientHandoffReservationValidator struct {
	Rules []LenientHandoffReservationRule
}

func (l *LenientHandoffReservationValidator) Validate(item *LenientHandoffReservation) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LenientHandoffReservationValidator) RequireValid(item *LenientHandoffReservation) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientHandoffReservationValidator) ValidateAll(items []*LenientHandoffReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientHandoffReservationValidator() *LenientHandoffReservationValidator {
	return &LenientHandoffReservationValidator{
		Rules: []LenientHandoffReservationRule{
			&LenientHandoffReservationExternalRefLengthRule{MaxLength: 80},
			&LenientHandoffReservationRequiredLabelRule{Message: "lenient handoff reservation needs a value"},
			&LenientHandoffReservationCodePrefixRule{Prefix: "X"},
		},
	}
}

// LenientHandoffReservationStore keeps lenient handoff reservations by code.
type LenientHandoffReservationStore interface {
	Find(code string) (*LenientHandoffReservation, bool)
	Save(item *LenientHandoffReservation)
	Remove(code string) bool
	List() []*LenientHandoffReservation
}

// MemoryLenientHandoffReservationStore keeps records in memory, in the order they were first saved.
type MemoryLenientHandoffReservationStore struct {
	Items map[string]*LenientHandoffReservation
	Order []string
}

var _ LenientHandoffReservationStore = (*MemoryLenientHandoffReservationStore)(nil)

func (m *MemoryLenientHandoffReservationStore) Find(code string) (*LenientHandoffReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientHandoffReservationStore) Save(item *LenientHandoffReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientHandoffReservationStore) Remove(code string) bool {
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

func (m *MemoryLenientHandoffReservationStore) List() []*LenientHandoffReservation {
	out := []*LenientHandoffReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientHandoffReservationStore() LenientHandoffReservationStore {
	return &MemoryLenientHandoffReservationStore{
		Items: map[string]*LenientHandoffReservation{},
		Order: []string{},
	}
}

// CachedLenientHandoffReservationStore serves reads from a short-lived cache in front of another store.
type CachedLenientHandoffReservationStore struct {
	Inner  LenientHandoffReservationStore
	Cache  *cache.TTLCache[*LenientHandoffReservation]
	Hits   int
	Misses int
}

var _ LenientHandoffReservationStore = (*CachedLenientHandoffReservationStore)(nil)

func (c *CachedLenientHandoffReservationStore) Find(code string) (*LenientHandoffReservation, bool) {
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

func (c *CachedLenientHandoffReservationStore) Save(item *LenientHandoffReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientHandoffReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientHandoffReservationStore) List() []*LenientHandoffReservation {
	return c.Inner.List()
}

func NewCachedLenientHandoffReservationStore(inner LenientHandoffReservationStore, ttl int, clockValue clock.Clock) LenientHandoffReservationStore {
	return &CachedLenientHandoffReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientHandoffReservation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientHandoffReservationQuery selects lenient handoff reservations. Empty fields match all.
type LenientHandoffReservationQuery struct {
	Label           string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (l *LenientHandoffReservationQuery) Matches(item *LenientHandoffReservation) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.DiscountRate < l.MinDiscountRate {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientHandoffReservationQuery) Apply(items []*LenientHandoffReservation) []*LenientHandoffReservation {
	matched := collections.Filter(items, func(candidate *LenientHandoffReservation) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientHandoffReservations(store LenientHandoffReservationStore, query *LenientHandoffReservationQuery) []*LenientHandoffReservation {
	return query.Apply(store.List())
}

// LenientHandoffReservationAdjuster is one step of the lenient handoff reservation calculation.
type LenientHandoffReservationAdjuster interface {
	Describe() string
	Adjust(item *LenientHandoffReservation, value float64) float64
}

type LabelLenientHandoffReservationAdjuster struct {
	Factors map[string]float64
}

var _ LenientHandoffReservationAdjuster = (*LabelLenientHandoffReservationAdjuster)(nil)

func (l *LabelLenientHandoffReservationAdjuster) Describe() string {
	return "by label"
}

func (l *LabelLenientHandoffReservationAdjuster) Adjust(item *LenientHandoffReservation, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedLenientHandoffReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LenientHandoffReservationAdjuster = (*FlaggedLenientHandoffReservationAdjuster)(nil)

func (f *FlaggedLenientHandoffReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLenientHandoffReservationAdjuster) Adjust(item *LenientHandoffReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LenientHandoffReservationDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ LenientHandoffReservationAdjuster = (*LenientHandoffReservationDiscountRateOffsetAdjuster)(nil)

func (l *LenientHandoffReservationDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", l.Weight)
}

func (l *LenientHandoffReservationDiscountRateOffsetAdjuster) Adjust(item *LenientHandoffReservation, value float64) float64 {
	return value + item.DiscountRate*l.Weight
}

type MinimumLenientHandoffReservationAdjuster struct {
	Minimum float64
}

var _ LenientHandoffReservationAdjuster = (*MinimumLenientHandoffReservationAdjuster)(nil)

func (m *MinimumLenientHandoffReservationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientHandoffReservationAdjuster) Adjust(item *LenientHandoffReservation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// LenientHandoffReservationEngine runs the lenient handoff reservation steps in order and keeps a trace of
// each.
type LenientHandoffReservationEngine struct {
	Steps   []LenientHandoffReservationAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientHandoffReservationEngine) Price(item *LenientHandoffReservation) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LenientHandoffReservationEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientHandoffReservationEngine) EvaluateAll(items []*LenientHandoffReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLenientHandoffReservationEngine(flagsValue *flags.Registry) *LenientHandoffReservationEngine {
	return &LenientHandoffReservationEngine{
		Steps: []LenientHandoffReservationAdjuster{
			&LabelLenientHandoffReservationAdjuster{Factors: map[string]float64{"north": 1.38, "online": 0.92}},
			&FlaggedLenientHandoffReservationAdjuster{
				Flags:   flagsValue,
				Flag:    "lenient-handoff-reservation-tiered",
				Percent: 4.1,
			},
			&LenientHandoffReservationDiscountRateOffsetAdjuster{Weight: 1.87},
			&MinimumLenientHandoffReservationAdjuster{Minimum: 48.5},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 29612.0,
	}
}

// LenientHandoffReservationManager moves lenient handoff reservations through their life cycle and keeps a
// journal of what it did.
type LenientHandoffReservationManager struct {
	Store     LenientHandoffReservationStore
	Validator *LenientHandoffReservationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LenientHandoffReservationEngine
}

func (l *LenientHandoffReservationManager) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientHandoffReservationManager) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient handoff reservation %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientHandoffReservationStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (l *LenientHandoffReservationManager) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient handoff reservation %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientHandoffReservationStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (l *LenientHandoffReservationManager) Score(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lenient handoff reservation %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LenientHandoffReservationManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLenientHandoffReservationManager(store LenientHandoffReservationStore, clockValue clock.Clock, flagsValue *flags.Registry) *LenientHandoffReservationManager {
	return &LenientHandoffReservationManager{
		Store:     store,
		Validator: DefaultLenientHandoffReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLenientHandoffReservationEngine(flagsValue),
	}
}

// ProbeLenientHandoffReservation runs the default retry policy against a probe that succeeds late.
func ProbeLenientHandoffReservation() int {
	policy := retry.DefaultPolicy("lenient-handoff-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// LenientHandoffReservationBudgetFit counts how many amounts fit in a budget of 33856.0, in order.
func LenientHandoffReservationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 33856.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyLenientHandoffReservation names the band a lenient handoff reservation score falls in.
func ClassifyLenientHandoffReservation(score float64) string {
	if score < 19.1 {
		return "high"
	}
	if score < 69.9 {
		return "critical"
	}
	if score < 85.6 {
		return "elevated"
	}
	return "ok"
}

func LenientHandoffReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
