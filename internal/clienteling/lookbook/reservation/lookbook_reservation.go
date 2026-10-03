// Package reservation holds the lookbook reservation records of clienteling's lookbook work, and the rules,
// stores, and calculations around them.
package reservation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookReservationStatus where a lookbook reservation is in its life cycle.
type LookbookReservationStatus string

const (
	LookbookReservationStatusRequested LookbookReservationStatus = "requested"
	LookbookReservationStatusGranted   LookbookReservationStatus = "granted"
	LookbookReservationStatusRevoked   LookbookReservationStatus = "revoked"
	LookbookReservationStatusExpired   LookbookReservationStatus = "expired"
)

// LookbookReservation is the record of a lookbook reservation and its current status.
type LookbookReservation struct {
	Code       string
	Title      string
	Attributes map[string]string
	ShelfCode  string
	Reviewer   string
	ExpiresAt  int
	CreatedAt  int
	Ratio      float64
	Locale     string
	Status     LookbookReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookReservation) IsTerminal() bool {
	switch l.Status {
	case LookbookReservationStatusExpired:
		return true
	}
	return false
}

func (l *LookbookReservation) CanMoveTo(next LookbookReservationStatus) bool {
	switch l.Status {
	case LookbookReservationStatusRequested:
		switch next {
		case LookbookReservationStatusRevoked:
			return true
		}
		return false
	case LookbookReservationStatusGranted:
		return next == LookbookReservationStatusRevoked || next == LookbookReservationStatusExpired
	case LookbookReservationStatusRevoked:
		switch next {
		case LookbookReservationStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *LookbookReservation) MoveTo(next LookbookReservationStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook reservation %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (l *LookbookReservation) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Title)
}

func (l *LookbookReservation) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *LookbookReservation) ProjectedTotal() float64 {
	return math.Round((float64(l.ExpiresAt)+l.Ratio)*100) / 100
}

func (l *LookbookReservation) Copy() *LookbookReservation {
	return &LookbookReservation{
		Code:       l.Code,
		Title:      l.Title,
		Attributes: l.Attributes,
		ShelfCode:  l.ShelfCode,
		Reviewer:   l.Reviewer,
		ExpiresAt:  l.ExpiresAt,
		CreatedAt:  l.CreatedAt,
		Ratio:      l.Ratio,
		Locale:     l.Locale,
		Status:     l.Status,
	}
}

func (l *LookbookReservation) GroupKey() string {
	return text.Normalize(l.Locale)
}

// NewLookbookReservation starts a lookbook reservation in status requested.
func NewLookbookReservation(code string, title string) *LookbookReservation {
	return &LookbookReservation{
		Code:       code,
		Title:      title,
		Attributes: map[string]string{},
		ShelfCode:  "",
		Reviewer:   "",
		ExpiresAt:  0,
		CreatedAt:  0,
		Ratio:      0.0,
		Locale:     "",
		Status:     LookbookReservationStatusRequested,
	}
}

// LookbookReservationRule is a rule a lookbook reservation must pass. Check returns its problems, or none.
type LookbookReservationRule interface {
	Check(item *LookbookReservation) []string
}

type LookbookReservationCodePrefixRule struct {
	Prefix string
}

var _ LookbookReservationRule = (*LookbookReservationCodePrefixRule)(nil)

func (l *LookbookReservationCodePrefixRule) Check(item *LookbookReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LookbookReservationRequiredReviewerRule struct {
	Message string
}

var _ LookbookReservationRule = (*LookbookReservationRequiredReviewerRule)(nil)

func (l *LookbookReservationRequiredReviewerRule) Check(item *LookbookReservation) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookReservationRequiredTitleRule struct {
	Message string
}

var _ LookbookReservationRule = (*LookbookReservationRequiredTitleRule)(nil)

func (l *LookbookReservationRequiredTitleRule) Check(item *LookbookReservation) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookReservationTitleLengthRule struct {
	MaxLength int
}

var _ LookbookReservationRule = (*LookbookReservationTitleLengthRule)(nil)

func (l *LookbookReservationTitleLengthRule) Check(item *LookbookReservation) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookReservationShelfCodeLengthRule struct {
	MaxLength int
}

var _ LookbookReservationRule = (*LookbookReservationShelfCodeLengthRule)(nil)

func (l *LookbookReservationShelfCodeLengthRule) Check(item *LookbookReservation) []string {
	size := len(item.ShelfCode)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookReservationExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ LookbookReservationRule = (*LookbookReservationExpiresAtRangeRule)(nil)

func (l *LookbookReservationExpiresAtRangeRule) Check(item *LookbookReservation) []string {
	value := item.ExpiresAt
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LookbookReservationValidator runs every rule of a lookbook reservation.
type LookbookReservationValidator struct {
	Rules []LookbookReservationRule
}

func (l *LookbookReservationValidator) Validate(item *LookbookReservation) []string {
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

func (l *LookbookReservationValidator) RequireValid(item *LookbookReservation) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookReservationValidator) ValidateAll(items []*LookbookReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookReservationValidator() *LookbookReservationValidator {
	return &LookbookReservationValidator{
		Rules: []LookbookReservationRule{
			&LookbookReservationCodePrefixRule{Prefix: "X"},
			&LookbookReservationRequiredReviewerRule{Message: "lookbook reservation needs this field"},
			&LookbookReservationRequiredTitleRule{Message: "lookbook reservation needs this field"},
			&LookbookReservationTitleLengthRule{MaxLength: 80},
			&LookbookReservationShelfCodeLengthRule{MaxLength: 255},
			&LookbookReservationExpiresAtRangeRule{Min: 80, Max: 1000},
		},
	}
}

// LookbookReservationStore keeps lookbook reservations by code.
type LookbookReservationStore interface {
	Find(code string) (*LookbookReservation, bool)
	Save(item *LookbookReservation)
	Remove(code string) bool
	List() []*LookbookReservation
}

// MemoryLookbookReservationStore keeps records in memory, in the order they were first saved.
type MemoryLookbookReservationStore struct {
	Items map[string]*LookbookReservation
	Order []string
}

var _ LookbookReservationStore = (*MemoryLookbookReservationStore)(nil)

func (m *MemoryLookbookReservationStore) Find(code string) (*LookbookReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookReservationStore) Save(item *LookbookReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookReservationStore) Remove(code string) bool {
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

func (m *MemoryLookbookReservationStore) List() []*LookbookReservation {
	out := []*LookbookReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookReservationStore() LookbookReservationStore {
	return &MemoryLookbookReservationStore{Items: map[string]*LookbookReservation{}, Order: []string{}}
}

// CachedLookbookReservationStore serves reads from a short-lived cache in front of another store.
type CachedLookbookReservationStore struct {
	Inner  LookbookReservationStore
	Cache  *cache.TTLCache[*LookbookReservation]
	Hits   int
	Misses int
}

var _ LookbookReservationStore = (*CachedLookbookReservationStore)(nil)

func (c *CachedLookbookReservationStore) Find(code string) (*LookbookReservation, bool) {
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

func (c *CachedLookbookReservationStore) Save(item *LookbookReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookReservationStore) List() []*LookbookReservation {
	return c.Inner.List()
}

func NewCachedLookbookReservationStore(inner LookbookReservationStore, ttl int, clockValue clock.Clock) LookbookReservationStore {
	return &CachedLookbookReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookReservation](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookReservationQuery selects lookbook reservations. Empty fields match all.
type LookbookReservationQuery struct {
	Locale       string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (l *LookbookReservationQuery) Matches(item *LookbookReservation) bool {
	if l.Locale != "" && text.Normalize(item.Locale) != text.Normalize(l.Locale) {
		return false
	}
	if item.ExpiresAt < l.MinExpiresAt {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookReservationQuery) Apply(items []*LookbookReservation) []*LookbookReservation {
	matched := collections.Filter(items, func(candidate *LookbookReservation) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookReservations(store LookbookReservationStore, query *LookbookReservationQuery) []*LookbookReservation {
	return query.Apply(store.List())
}

// LookbookReservationFactor is one step of the lookbook reservation calculation.
type LookbookReservationFactor interface {
	Describe() string
	Adjust(item *LookbookReservation, value float64) float64
}

type PercentLookbookReservationAdjuster struct {
	Percent float64
}

var _ LookbookReservationFactor = (*PercentLookbookReservationAdjuster)(nil)

func (p *PercentLookbookReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLookbookReservationAdjuster) Adjust(item *LookbookReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumLookbookReservationAdjuster struct {
	Minimum float64
}

var _ LookbookReservationFactor = (*MinimumLookbookReservationAdjuster)(nil)

func (m *MinimumLookbookReservationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLookbookReservationAdjuster) Adjust(item *LookbookReservation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedLookbookReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LookbookReservationFactor = (*FlaggedLookbookReservationAdjuster)(nil)

func (f *FlaggedLookbookReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLookbookReservationAdjuster) Adjust(item *LookbookReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingLookbookReservationAdjuster struct {
	Step float64
}

var _ LookbookReservationFactor = (*RoundingLookbookReservationAdjuster)(nil)

func (r *RoundingLookbookReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLookbookReservationAdjuster) Adjust(item *LookbookReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapLookbookReservationAdjuster struct {
	Cap float64
}

var _ LookbookReservationFactor = (*CapLookbookReservationAdjuster)(nil)

func (c *CapLookbookReservationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLookbookReservationAdjuster) Adjust(item *LookbookReservation, value float64) float64 {
	return min(value, c.Cap)
}

// LookbookReservationEngine runs the lookbook reservation steps in order and keeps a trace of each.
type LookbookReservationEngine struct {
	Steps   []LookbookReservationFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookReservationEngine) Run(item *LookbookReservation) float64 {
	current := item.ProjectedTotal()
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

func (l *LookbookReservationEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookReservationEngine) EvaluateAll(items []*LookbookReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLookbookReservationEngine(flagsValue *flags.Registry) *LookbookReservationEngine {
	return &LookbookReservationEngine{
		Steps: []LookbookReservationFactor{
			&PercentLookbookReservationAdjuster{Percent: 25.0},
			&MinimumLookbookReservationAdjuster{Minimum: 12.3},
			&FlaggedLookbookReservationAdjuster{
				Flags:   flagsValue,
				Flag:    "lookbook-reservation-weighted",
				Percent: 0.9,
			},
			&RoundingLookbookReservationAdjuster{Step: 0.5},
			&CapLookbookReservationAdjuster{Cap: 21070.0},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 42401.4,
	}
}

// LookbookReservationService moves lookbook reservations through their life cycle and keeps a journal of what
// it did.
type LookbookReservationService struct {
	Store     LookbookReservationStore
	Validator *LookbookReservationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LookbookReservationEngine
}

func (l *LookbookReservationService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LookbookReservationService) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook reservation %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LookbookReservationStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (l *LookbookReservationService) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook reservation %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LookbookReservationStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (l *LookbookReservationService) Score(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lookbook reservation %v not found", code)
	}
	result := l.Engine.Run(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LookbookReservationService) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewLookbookReservationService(store LookbookReservationStore, clockValue clock.Clock, flagsValue *flags.Registry) *LookbookReservationService {
	return &LookbookReservationService{
		Store:     store,
		Validator: DefaultLookbookReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLookbookReservationEngine(flagsValue),
	}
}

func LookbookReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeLookbookReservationCode puts a lookbook reservation code in its canonical LR- form.
func NormalizeLookbookReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LR-") {
		return clean
	}
	return fmt.Sprintf("LR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func LookbookReservationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.8
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
