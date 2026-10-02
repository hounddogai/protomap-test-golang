// Package ledger holds the fallback scorecard ledger records of vendorhub's scorecard work, and the rules,
// stores, and calculations around them.
package ledger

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

// FallbackScorecardLedgerStatus where a fallback scorecard ledger is in its life cycle.
type FallbackScorecardLedgerStatus string

const (
	FallbackScorecardLedgerStatusNew     FallbackScorecardLedgerStatus = "new"
	FallbackScorecardLedgerStatusQueued  FallbackScorecardLedgerStatus = "queued"
	FallbackScorecardLedgerStatusRunning FallbackScorecardLedgerStatus = "running"
	FallbackScorecardLedgerStatusDone    FallbackScorecardLedgerStatus = "done"
	FallbackScorecardLedgerStatusFailed  FallbackScorecardLedgerStatus = "failed"
)

// FallbackScorecardLedger is a fallback scorecard ledger. Its code is unique within a tenant.
type FallbackScorecardLedger struct {
	Code        string
	Title       string
	Phone       string
	ExternalRef string
	Retries     int
	Margin      float64
	Status      FallbackScorecardLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackScorecardLedger) IsTerminal() bool {
	switch f.Status {
	case FallbackScorecardLedgerStatusFailed:
		return true
	}
	return false
}

func (f *FallbackScorecardLedger) CanMoveTo(next FallbackScorecardLedgerStatus) bool {
	switch f.Status {
	case FallbackScorecardLedgerStatusNew:
		return next == FallbackScorecardLedgerStatusRunning || next == FallbackScorecardLedgerStatusFailed
	case FallbackScorecardLedgerStatusQueued:
		switch next {
		case FallbackScorecardLedgerStatusRunning, FallbackScorecardLedgerStatusDone:
			return true
		}
		return false
	case FallbackScorecardLedgerStatusRunning:
		return next == FallbackScorecardLedgerStatusFailed
	case FallbackScorecardLedgerStatusDone:
		return next == FallbackScorecardLedgerStatusFailed
	}
	return false
}

func (f *FallbackScorecardLedger) MoveTo(next FallbackScorecardLedgerStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback scorecard ledger %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackScorecardLedger) Label() string {
	return fmt.Sprintf("%v %v", "fallback scorecard ledger", f.Code)
}

func (f *FallbackScorecardLedger) WeightedVolume() float64 {
	return math.Round((f.Margin-float64(f.Retries))*100) / 100
}

func (f *FallbackScorecardLedger) Copy() *FallbackScorecardLedger {
	return &FallbackScorecardLedger{
		Code:        f.Code,
		Title:       f.Title,
		Phone:       f.Phone,
		ExternalRef: f.ExternalRef,
		Retries:     f.Retries,
		Margin:      f.Margin,
		Status:      f.Status,
	}
}

func (f *FallbackScorecardLedger) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFallbackScorecardLedger starts a fallback scorecard ledger in status new.
func NewFallbackScorecardLedger(code string, title string) *FallbackScorecardLedger {
	return &FallbackScorecardLedger{
		Code:        code,
		Title:       title,
		Phone:       "",
		ExternalRef: "",
		Retries:     0,
		Margin:      0.0,
		Status:      FallbackScorecardLedgerStatusNew,
	}
}

// FallbackScorecardLedgerRule is a rule a fallback scorecard ledger must pass. Check returns its problems, or
// none.
type FallbackScorecardLedgerRule interface {
	Check(item *FallbackScorecardLedger) []string
}

type FallbackScorecardLedgerAllowedTitleRule struct {
	Allowed []string
}

var _ FallbackScorecardLedgerRule = (*FallbackScorecardLedgerAllowedTitleRule)(nil)

func (f *FallbackScorecardLedgerAllowedTitleRule) Check(item *FallbackScorecardLedger) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is below minimum", item.Title)}
	}
	return []string{}
}

type FallbackScorecardLedgerRequiredPhoneRule struct {
	Message string
}

var _ FallbackScorecardLedgerRule = (*FallbackScorecardLedgerRequiredPhoneRule)(nil)

func (f *FallbackScorecardLedgerRequiredPhoneRule) Check(item *FallbackScorecardLedger) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackScorecardLedgerCodeLengthRule struct {
	MaxLength int
}

var _ FallbackScorecardLedgerRule = (*FallbackScorecardLedgerCodeLengthRule)(nil)

func (f *FallbackScorecardLedgerCodeLengthRule) Check(item *FallbackScorecardLedger) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackScorecardLedgerTitleLengthRule struct {
	MaxLength int
}

var _ FallbackScorecardLedgerRule = (*FallbackScorecardLedgerTitleLengthRule)(nil)

func (f *FallbackScorecardLedgerTitleLengthRule) Check(item *FallbackScorecardLedger) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackScorecardLedgerExternalRefLengthRule struct {
	MaxLength int
}

var _ FallbackScorecardLedgerRule = (*FallbackScorecardLedgerExternalRefLengthRule)(nil)

func (f *FallbackScorecardLedgerExternalRefLengthRule) Check(item *FallbackScorecardLedger) []string {
	size := len(item.ExternalRef)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackScorecardLedgerMarginRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackScorecardLedgerRule = (*FallbackScorecardLedgerMarginRangeRule)(nil)

func (f *FallbackScorecardLedgerMarginRangeRule) Check(item *FallbackScorecardLedger) []string {
	value := item.Margin
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, f.Max))
	}
	return problems
}

// FallbackScorecardLedgerValidator runs every rule of a fallback scorecard ledger.
type FallbackScorecardLedgerValidator struct {
	Rules []FallbackScorecardLedgerRule
}

func (f *FallbackScorecardLedgerValidator) Validate(item *FallbackScorecardLedger) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackScorecardLedgerValidator) RequireValid(item *FallbackScorecardLedger) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackScorecardLedgerValidator) ValidateAll(items []*FallbackScorecardLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackScorecardLedgerValidator() *FallbackScorecardLedgerValidator {
	return &FallbackScorecardLedgerValidator{
		Rules: []FallbackScorecardLedgerRule{
			&FallbackScorecardLedgerAllowedTitleRule{Allowed: []string{"rolling"}},
			&FallbackScorecardLedgerRequiredPhoneRule{Message: "fallback scorecard ledger needs this field"},
			&FallbackScorecardLedgerCodeLengthRule{MaxLength: 255},
			&FallbackScorecardLedgerTitleLengthRule{MaxLength: 255},
			&FallbackScorecardLedgerExternalRefLengthRule{MaxLength: 86400},
			&FallbackScorecardLedgerMarginRangeRule{Min: 1.5, Max: 3490.1},
		},
	}
}

// FallbackScorecardLedgerStore keeps fallback scorecard ledgers by code.
type FallbackScorecardLedgerStore interface {
	Find(code string) (*FallbackScorecardLedger, bool)
	Save(item *FallbackScorecardLedger)
	Remove(code string) bool
	List() []*FallbackScorecardLedger
}

// MemoryFallbackScorecardLedgerStore keeps records in memory, in the order they were first saved.
type MemoryFallbackScorecardLedgerStore struct {
	Items map[string]*FallbackScorecardLedger
	Order []string
}

var _ FallbackScorecardLedgerStore = (*MemoryFallbackScorecardLedgerStore)(nil)

func (m *MemoryFallbackScorecardLedgerStore) Find(code string) (*FallbackScorecardLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackScorecardLedgerStore) Save(item *FallbackScorecardLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackScorecardLedgerStore) Remove(code string) bool {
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

func (m *MemoryFallbackScorecardLedgerStore) List() []*FallbackScorecardLedger {
	out := []*FallbackScorecardLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackScorecardLedgerStore() FallbackScorecardLedgerStore {
	return &MemoryFallbackScorecardLedgerStore{Items: map[string]*FallbackScorecardLedger{}, Order: []string{}}
}

// CachedFallbackScorecardLedgerStore serves reads from a short-lived cache in front of another store.
type CachedFallbackScorecardLedgerStore struct {
	Inner  FallbackScorecardLedgerStore
	Cache  *cache.TTLCache[*FallbackScorecardLedger]
	Hits   int
	Misses int
}

var _ FallbackScorecardLedgerStore = (*CachedFallbackScorecardLedgerStore)(nil)

func (c *CachedFallbackScorecardLedgerStore) Find(code string) (*FallbackScorecardLedger, bool) {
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

func (c *CachedFallbackScorecardLedgerStore) Save(item *FallbackScorecardLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackScorecardLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackScorecardLedgerStore) List() []*FallbackScorecardLedger {
	return c.Inner.List()
}

func NewCachedFallbackScorecardLedgerStore(inner FallbackScorecardLedgerStore, ttl int, clockValue clock.Clock) FallbackScorecardLedgerStore {
	return &CachedFallbackScorecardLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackScorecardLedger](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackScorecardLedgerQuery selects fallback scorecard ledgers. Empty fields match all.
type FallbackScorecardLedgerQuery struct {
	Title      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (f *FallbackScorecardLedgerQuery) Matches(item *FallbackScorecardLedger) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.Retries < f.MinRetries {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackScorecardLedgerQuery) Apply(items []*FallbackScorecardLedger) []*FallbackScorecardLedger {
	matched := collections.Filter(items, func(candidate *FallbackScorecardLedger) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackScorecardLedgers(store FallbackScorecardLedgerStore, query *FallbackScorecardLedgerQuery) []*FallbackScorecardLedger {
	return query.Apply(store.List())
}

func MergeFallbackScorecardLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyFallbackScorecardLedger names the band a fallback scorecard ledger score falls in.
func ClassifyFallbackScorecardLedger(score float64) string {
	if score < 8.8 {
		return "ok"
	}
	if score < 76.4 {
		return "critical"
	}
	if score < 76.5 {
		return "minimal"
	}
	if score < 85.4 {
		return "watch"
	}
	return "high"
}

func FallbackScorecardLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
