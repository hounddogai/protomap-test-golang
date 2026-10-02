package overrideitem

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

// TieredPickupSlotExceptionStatus where a tiered pickup slot exception is in its life cycle.
type TieredPickupSlotExceptionStatus string

const (
	TieredPickupSlotExceptionStatusDraft     TieredPickupSlotExceptionStatus = "draft"
	TieredPickupSlotExceptionStatusPending   TieredPickupSlotExceptionStatus = "pending"
	TieredPickupSlotExceptionStatusActive    TieredPickupSlotExceptionStatus = "active"
	TieredPickupSlotExceptionStatusSuspended TieredPickupSlotExceptionStatus = "suspended"
	TieredPickupSlotExceptionStatusClosed    TieredPickupSlotExceptionStatus = "closed"
)

// TieredPickupSlotException is a tiered pickup slot exception as the pickup slot team keeps it.
type TieredPickupSlotException struct {
	Code         string
	Title        string
	Minimum      float64
	Pinned       bool
	LeadTimeDays int
	Status       TieredPickupSlotExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tpse *TieredPickupSlotException) IsTerminal() bool {
	switch tpse.Status {
	case TieredPickupSlotExceptionStatusClosed:
		return true
	}
	return false
}

func (tpse *TieredPickupSlotException) CanMoveTo(next TieredPickupSlotExceptionStatus) bool {
	switch tpse.Status {
	case TieredPickupSlotExceptionStatusDraft:
		switch next {
		case TieredPickupSlotExceptionStatusSuspended:
			return true
		}
		return false
	case TieredPickupSlotExceptionStatusPending:
		switch next {
		case TieredPickupSlotExceptionStatusActive, TieredPickupSlotExceptionStatusSuspended:
			return true
		}
		return false
	case TieredPickupSlotExceptionStatusActive:
		return next == TieredPickupSlotExceptionStatusSuspended
	case TieredPickupSlotExceptionStatusSuspended:
		return next == TieredPickupSlotExceptionStatusClosed
	}
	return false
}

func (tpse *TieredPickupSlotException) MoveTo(next TieredPickupSlotExceptionStatus) error {
	if !tpse.CanMoveTo(next) {
		return fmt.Errorf("tiered pickup slot exception %v cannot move from %v to %v", tpse.Code, tpse.Status, next)
	}
	tpse.Status = next
	return nil
}

func (tpse *TieredPickupSlotException) Label() string {
	return fmt.Sprintf("%v [%v]", tpse.Code, tpse.Title)
}

func (tpse *TieredPickupSlotException) NetLoad() float64 {
	return math.Round((tpse.Minimum+float64(tpse.LeadTimeDays))*100) / 100
}

func (tpse *TieredPickupSlotException) Copy() *TieredPickupSlotException {
	return &TieredPickupSlotException{
		Code:         tpse.Code,
		Title:        tpse.Title,
		Minimum:      tpse.Minimum,
		Pinned:       tpse.Pinned,
		LeadTimeDays: tpse.LeadTimeDays,
		Status:       tpse.Status,
	}
}

func (tpse *TieredPickupSlotException) GroupKey() string {
	return text.Normalize(tpse.Title)
}

// NewTieredPickupSlotException starts a tiered pickup slot exception in status draft.
func NewTieredPickupSlotException(code string, title string) *TieredPickupSlotException {
	return &TieredPickupSlotException{
		Code:         code,
		Title:        title,
		Minimum:      0.0,
		Pinned:       false,
		LeadTimeDays: 0,
		Status:       TieredPickupSlotExceptionStatusDraft,
	}
}

// TieredPickupSlotExceptionRule is a rule a tiered pickup slot exception must pass. Check returns its
// problems, or none.
type TieredPickupSlotExceptionRule interface {
	Check(item *TieredPickupSlotException) []string
}

type TieredPickupSlotExceptionTitleLengthRule struct {
	MaxLength int
}

var _ TieredPickupSlotExceptionRule = (*TieredPickupSlotExceptionTitleLengthRule)(nil)

func (tpsetlr *TieredPickupSlotExceptionTitleLengthRule) Check(item *TieredPickupSlotException) []string {
	size := len(item.Title)
	if size > tpsetlr.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, tpsetlr.MaxLength)}
	}
	return []string{}
}

type TieredPickupSlotExceptionPinnedGuardRule struct {
	Limit float64
}

var _ TieredPickupSlotExceptionRule = (*TieredPickupSlotExceptionPinnedGuardRule)(nil)

func (tpsepgr *TieredPickupSlotExceptionPinnedGuardRule) Check(item *TieredPickupSlotException) []string {
	if item.Pinned && item.Minimum > tpsepgr.Limit {
		return []string{fmt.Sprintf("minimum %v exceeds %v while pinned", item.Minimum, tpsepgr.Limit)}
	}
	return []string{}
}

type TieredPickupSlotExceptionAllowedCodeRule struct {
	Allowed []string
}

var _ TieredPickupSlotExceptionRule = (*TieredPickupSlotExceptionAllowedCodeRule)(nil)

func (tpseacr *TieredPickupSlotExceptionAllowedCodeRule) Check(item *TieredPickupSlotException) []string {
	if len(tpseacr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tpseacr.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is above maximum", item.Code)}
	}
	return []string{}
}

type TieredPickupSlotExceptionLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ TieredPickupSlotExceptionRule = (*TieredPickupSlotExceptionLeadTimeDaysRangeRule)(nil)

func (tpseltdrr *TieredPickupSlotExceptionLeadTimeDaysRangeRule) Check(item *TieredPickupSlotException) []string {
	value := item.LeadTimeDays
	if value < tpseltdrr.Min || value > tpseltdrr.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, tpseltdrr.Min, tpseltdrr.Max)}
	}
	return []string{}
}

type TieredPickupSlotExceptionMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ TieredPickupSlotExceptionRule = (*TieredPickupSlotExceptionMinimumRangeRule)(nil)

func (tpsemrr *TieredPickupSlotExceptionMinimumRangeRule) Check(item *TieredPickupSlotException) []string {
	value := item.Minimum
	problems := []string{}
	if value < tpsemrr.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, tpsemrr.Min))
	}
	if value > tpsemrr.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, tpsemrr.Max))
	}
	return problems
}

// TieredPickupSlotExceptionValidator runs every rule of a tiered pickup slot exception.
type TieredPickupSlotExceptionValidator struct {
	Rules []TieredPickupSlotExceptionRule
}

func (tpsev *TieredPickupSlotExceptionValidator) Validate(item *TieredPickupSlotException) []string {
	problems := []string{}
	for _, rule := range tpsev.Rules {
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

func (tpsev *TieredPickupSlotExceptionValidator) RequireValid(item *TieredPickupSlotException) error {
	problems := tpsev.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tpsev *TieredPickupSlotExceptionValidator) ValidateAll(items []*TieredPickupSlotException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tpsev.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredPickupSlotExceptionValidator() *TieredPickupSlotExceptionValidator {
	return &TieredPickupSlotExceptionValidator{
		Rules: []TieredPickupSlotExceptionRule{
			&TieredPickupSlotExceptionTitleLengthRule{MaxLength: 3600},
			&TieredPickupSlotExceptionPinnedGuardRule{Limit: 7.2},
			&TieredPickupSlotExceptionAllowedCodeRule{Allowed: []string{"batched", "strict"}},
			&TieredPickupSlotExceptionLeadTimeDaysRangeRule{Min: 80, Max: 120},
			&TieredPickupSlotExceptionMinimumRangeRule{Min: 1.8, Max: 3073.6},
		},
	}
}

// TieredPickupSlotExceptionStore keeps tiered pickup slot exceptions by code.
type TieredPickupSlotExceptionStore interface {
	Find(code string) (*TieredPickupSlotException, bool)
	Save(item *TieredPickupSlotException)
	Remove(code string) bool
	List() []*TieredPickupSlotException
}

// MemoryTieredPickupSlotExceptionStore keeps records in memory, in the order they were first saved.
type MemoryTieredPickupSlotExceptionStore struct {
	Items map[string]*TieredPickupSlotException
	Order []string
}

var _ TieredPickupSlotExceptionStore = (*MemoryTieredPickupSlotExceptionStore)(nil)

func (m *MemoryTieredPickupSlotExceptionStore) Find(code string) (*TieredPickupSlotException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredPickupSlotExceptionStore) Save(item *TieredPickupSlotException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredPickupSlotExceptionStore) Remove(code string) bool {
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

func (m *MemoryTieredPickupSlotExceptionStore) List() []*TieredPickupSlotException {
	out := []*TieredPickupSlotException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredPickupSlotExceptionStore() TieredPickupSlotExceptionStore {
	return &MemoryTieredPickupSlotExceptionStore{
		Items: map[string]*TieredPickupSlotException{},
		Order: []string{},
	}
}

// CachedTieredPickupSlotExceptionStore serves reads from a short-lived cache in front of another store.
type CachedTieredPickupSlotExceptionStore struct {
	Inner  TieredPickupSlotExceptionStore
	Cache  *cache.TTLCache[*TieredPickupSlotException]
	Hits   int
	Misses int
}

var _ TieredPickupSlotExceptionStore = (*CachedTieredPickupSlotExceptionStore)(nil)

func (c *CachedTieredPickupSlotExceptionStore) Find(code string) (*TieredPickupSlotException, bool) {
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

func (c *CachedTieredPickupSlotExceptionStore) Save(item *TieredPickupSlotException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredPickupSlotExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredPickupSlotExceptionStore) List() []*TieredPickupSlotException {
	return c.Inner.List()
}

func NewCachedTieredPickupSlotExceptionStore(inner TieredPickupSlotExceptionStore, ttl int, clockValue clock.Clock) TieredPickupSlotExceptionStore {
	return &CachedTieredPickupSlotExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredPickupSlotException](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredPickupSlotExceptionQuery selects tiered pickup slot exceptions. Empty fields match all.
type TieredPickupSlotExceptionQuery struct {
	Title           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (tpseq *TieredPickupSlotExceptionQuery) Matches(item *TieredPickupSlotException) bool {
	if tpseq.Title != "" && text.Normalize(item.Title) != text.Normalize(tpseq.Title) {
		return false
	}
	if item.LeadTimeDays < tpseq.MinLeadTimeDays {
		return false
	}
	if len(tpseq.Statuses) > 0 && !slices.Contains(tpseq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tpseq *TieredPickupSlotExceptionQuery) Apply(items []*TieredPickupSlotException) []*TieredPickupSlotException {
	matched := collections.Filter(items, func(candidate *TieredPickupSlotException) bool { return tpseq.Matches(candidate) })
	if tpseq.Limit > 0 && len(matched) > tpseq.Limit {
		return collections.Take(matched, tpseq.Limit)
	}
	return matched
}

func FindTieredPickupSlotExceptions(store TieredPickupSlotExceptionStore, query *TieredPickupSlotExceptionQuery) []*TieredPickupSlotException {
	return query.Apply(store.List())
}

func TieredPickupSlotExceptionWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.07
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeTieredPickupSlotException runs the default retry policy against a probe that succeeds late.
func ProbeTieredPickupSlotException() int {
	policy := retry.DefaultPolicy("tiered-pickup-slot-exception")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeTieredPickupSlotExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
