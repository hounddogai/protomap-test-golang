// Package rollup holds the lenient stylist rollup records of clienteling's stylist work, and the rules,
// stores, and calculations around them.
package rollup

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientStylistRollupStatus where a lenient stylist rollup is in its life cycle.
type LenientStylistRollupStatus string

const (
	LenientStylistRollupStatusRequested LenientStylistRollupStatus = "requested"
	LenientStylistRollupStatusGranted   LenientStylistRollupStatus = "granted"
	LenientStylistRollupStatusRevoked   LenientStylistRollupStatus = "revoked"
	LenientStylistRollupStatusExpired   LenientStylistRollupStatus = "expired"
)

// LenientStylistRollup is the record of a lenient stylist rollup and its current status.
type LenientStylistRollup struct {
	Code     string
	Name     string
	Discount float64
	Score    float64
	TaxCode  string
	Brand    string
	Status   LenientStylistRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientStylistRollup) IsTerminal() bool {
	switch l.Status {
	case LenientStylistRollupStatusExpired:
		return true
	}
	return false
}

func (l *LenientStylistRollup) CanMoveTo(next LenientStylistRollupStatus) bool {
	switch l.Status {
	case LenientStylistRollupStatusRequested:
		return next == LenientStylistRollupStatusRevoked
	case LenientStylistRollupStatusGranted:
		return next == LenientStylistRollupStatusExpired
	case LenientStylistRollupStatusRevoked:
		return next == LenientStylistRollupStatusExpired
	}
	return false
}

func (l *LenientStylistRollup) MoveTo(next LenientStylistRollupStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient stylist rollup %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientStylistRollup) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Name)
}

func (l *LenientStylistRollup) AdjustedExposure() float64 {
	return math.Round((l.Score-l.Discount)*100) / 100
}

func (l *LenientStylistRollup) Copy() *LenientStylistRollup {
	return &LenientStylistRollup{
		Code:     l.Code,
		Name:     l.Name,
		Discount: l.Discount,
		Score:    l.Score,
		TaxCode:  l.TaxCode,
		Brand:    l.Brand,
		Status:   l.Status,
	}
}

func (l *LenientStylistRollup) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLenientStylistRollup starts a lenient stylist rollup in status requested.
func NewLenientStylistRollup(code string, name string) *LenientStylistRollup {
	return &LenientStylistRollup{
		Code:     code,
		Name:     name,
		Discount: 0.0,
		Score:    0.0,
		TaxCode:  "",
		Brand:    "",
		Status:   LenientStylistRollupStatusRequested,
	}
}

// LenientStylistRollupRule is a rule a lenient stylist rollup must pass. Check returns its problems, or none.
type LenientStylistRollupRule interface {
	Check(item *LenientStylistRollup) []string
}

type LenientStylistRollupScoreRangeRule struct {
	Min float64
	Max float64
}

var _ LenientStylistRollupRule = (*LenientStylistRollupScoreRangeRule)(nil)

func (l *LenientStylistRollupScoreRangeRule) Check(item *LenientStylistRollup) []string {
	value := item.Score
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, l.Max))
	}
	return problems
}

type LenientStylistRollupNameLengthRule struct {
	MaxLength int
}

var _ LenientStylistRollupRule = (*LenientStylistRollupNameLengthRule)(nil)

func (l *LenientStylistRollupNameLengthRule) Check(item *LenientStylistRollup) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientStylistRollupDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ LenientStylistRollupRule = (*LenientStylistRollupDiscountRangeRule)(nil)

func (l *LenientStylistRollupDiscountRangeRule) Check(item *LenientStylistRollup) []string {
	value := item.Discount
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, l.Max))
	}
	return problems
}

type LenientStylistRollupBrandLengthRule struct {
	MaxLength int
}

var _ LenientStylistRollupRule = (*LenientStylistRollupBrandLengthRule)(nil)

func (l *LenientStylistRollupBrandLengthRule) Check(item *LenientStylistRollup) []string {
	size := len(item.Brand)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientStylistRollupCodePrefixRule struct {
	Prefix string
}

var _ LenientStylistRollupRule = (*LenientStylistRollupCodePrefixRule)(nil)

func (l *LenientStylistRollupCodePrefixRule) Check(item *LenientStylistRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// LenientStylistRollupValidator runs every rule of a lenient stylist rollup.
type LenientStylistRollupValidator struct {
	Rules []LenientStylistRollupRule
}

func (l *LenientStylistRollupValidator) Validate(item *LenientStylistRollup) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LenientStylistRollupValidator) RequireValid(item *LenientStylistRollup) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientStylistRollupValidator) ValidateAll(items []*LenientStylistRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientStylistRollupValidator() *LenientStylistRollupValidator {
	return &LenientStylistRollupValidator{
		Rules: []LenientStylistRollupRule{
			&LenientStylistRollupScoreRangeRule{Min: 0.3, Max: 3569.8},
			&LenientStylistRollupNameLengthRule{MaxLength: 80},
			&LenientStylistRollupDiscountRangeRule{Min: 8.0, Max: 3312.7},
			&LenientStylistRollupBrandLengthRule{MaxLength: 80},
			&LenientStylistRollupCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// LenientStylistRollupStore keeps lenient stylist rollups by code.
type LenientStylistRollupStore interface {
	Find(code string) (*LenientStylistRollup, bool)
	Save(item *LenientStylistRollup)
	Remove(code string) bool
	List() []*LenientStylistRollup
}

// MemoryLenientStylistRollupStore keeps records in memory, in the order they were first saved.
type MemoryLenientStylistRollupStore struct {
	Items map[string]*LenientStylistRollup
	Order []string
}

var _ LenientStylistRollupStore = (*MemoryLenientStylistRollupStore)(nil)

func (m *MemoryLenientStylistRollupStore) Find(code string) (*LenientStylistRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientStylistRollupStore) Save(item *LenientStylistRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientStylistRollupStore) Remove(code string) bool {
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

func (m *MemoryLenientStylistRollupStore) List() []*LenientStylistRollup {
	out := []*LenientStylistRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientStylistRollupStore() LenientStylistRollupStore {
	return &MemoryLenientStylistRollupStore{Items: map[string]*LenientStylistRollup{}, Order: []string{}}
}

// CachedLenientStylistRollupStore serves reads from a short-lived cache in front of another store.
type CachedLenientStylistRollupStore struct {
	Inner  LenientStylistRollupStore
	Cache  *cache.TTLCache[*LenientStylistRollup]
	Hits   int
	Misses int
}

var _ LenientStylistRollupStore = (*CachedLenientStylistRollupStore)(nil)

func (c *CachedLenientStylistRollupStore) Find(code string) (*LenientStylistRollup, bool) {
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

func (c *CachedLenientStylistRollupStore) Save(item *LenientStylistRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientStylistRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientStylistRollupStore) List() []*LenientStylistRollup {
	return c.Inner.List()
}

func NewCachedLenientStylistRollupStore(inner LenientStylistRollupStore, ttl int, clockValue clock.Clock) LenientStylistRollupStore {
	return &CachedLenientStylistRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientStylistRollup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientStylistRollupQuery selects lenient stylist rollups. Empty fields match all.
type LenientStylistRollupQuery struct {
	Name     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (l *LenientStylistRollupQuery) Matches(item *LenientStylistRollup) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.Score < l.MinScore {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientStylistRollupQuery) Apply(items []*LenientStylistRollup) []*LenientStylistRollup {
	matched := collections.Filter(items, func(candidate *LenientStylistRollup) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientStylistRollups(store LenientStylistRollupStore, query *LenientStylistRollupQuery) []*LenientStylistRollup {
	return query.Apply(store.List())
}

// LenientStylistRollupService moves lenient stylist rollups through their life cycle and keeps a journal of
// what it did.
type LenientStylistRollupService struct {
	Store     LenientStylistRollupStore
	Validator *LenientStylistRollupValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LenientStylistRollupService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientStylistRollupService) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient stylist rollup %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientStylistRollupStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (l *LenientStylistRollupService) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient stylist rollup %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientStylistRollupStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (l *LenientStylistRollupService) Audit(cutoff int) int {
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

func NewLenientStylistRollupService(store LenientStylistRollupStore, clockValue clock.Clock) *LenientStylistRollupService {
	return &LenientStylistRollupService{
		Store:     store,
		Validator: DefaultLenientStylistRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeLenientStylistRollup runs the default retry policy against a probe that succeeds late.
func ProbeLenientStylistRollup() int {
	policy := retry.DefaultPolicy("lenient-stylist-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func LenientStylistRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.5
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func LenientStylistRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func MergeLenientStylistRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
