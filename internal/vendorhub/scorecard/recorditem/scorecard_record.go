// Package recorditem holds the scorecard record records of vendorhub's scorecard work, and the rules, stores,
// and calculations around them.
package recorditem

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScorecardRecordStatus where a scorecard record is in its life cycle.
type ScorecardRecordStatus string

const (
	ScorecardRecordStatusRequested ScorecardRecordStatus = "requested"
	ScorecardRecordStatusGranted   ScorecardRecordStatus = "granted"
	ScorecardRecordStatusRevoked   ScorecardRecordStatus = "revoked"
	ScorecardRecordStatusExpired   ScorecardRecordStatus = "expired"
)

// ScorecardRecord is a scorecard record. Its code is unique within a tenant.
type ScorecardRecord struct {
	Code      string
	Title     string
	EndsAt    int
	Timezone  string
	ShelfCode string
	Currency  string
	Summary   string
	Reviewer  string
	UnitPrice float64
	Aisle     string
	Status    ScorecardRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardRecord) IsTerminal() bool {
	switch s.Status {
	case ScorecardRecordStatusExpired:
		return true
	}
	return false
}

func (s *ScorecardRecord) CanMoveTo(next ScorecardRecordStatus) bool {
	switch s.Status {
	case ScorecardRecordStatusRequested:
		switch next {
		case ScorecardRecordStatusGranted, ScorecardRecordStatusRevoked:
			return true
		}
		return false
	case ScorecardRecordStatusGranted:
		switch next {
		case ScorecardRecordStatusExpired:
			return true
		}
		return false
	case ScorecardRecordStatusRevoked:
		return next == ScorecardRecordStatusExpired
	}
	return false
}

func (s *ScorecardRecord) MoveTo(next ScorecardRecordStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard record %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	return nil
}

func (s *ScorecardRecord) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Title)
}

func (s *ScorecardRecord) ProjectedLoad() float64 {
	return math.Round((s.UnitPrice-float64(s.EndsAt))*100) / 100
}

func (s *ScorecardRecord) Copy() *ScorecardRecord {
	return &ScorecardRecord{
		Code:      s.Code,
		Title:     s.Title,
		EndsAt:    s.EndsAt,
		Timezone:  s.Timezone,
		ShelfCode: s.ShelfCode,
		Currency:  s.Currency,
		Summary:   s.Summary,
		Reviewer:  s.Reviewer,
		UnitPrice: s.UnitPrice,
		Aisle:     s.Aisle,
		Status:    s.Status,
	}
}

func (s *ScorecardRecord) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewScorecardRecord starts a scorecard record in status requested.
func NewScorecardRecord(code string, title string) *ScorecardRecord {
	return &ScorecardRecord{
		Code:      code,
		Title:     title,
		EndsAt:    0,
		Timezone:  "",
		ShelfCode: "",
		Currency:  "",
		Summary:   "",
		Reviewer:  "",
		UnitPrice: 0.0,
		Aisle:     "",
		Status:    ScorecardRecordStatusRequested,
	}
}

// ScorecardRecordRule is a rule a scorecard record must pass. Check returns its problems, or none.
type ScorecardRecordRule interface {
	Check(item *ScorecardRecord) []string
}

type ScorecardRecordRequiredShelfCodeRule struct {
	Message string
}

var _ ScorecardRecordRule = (*ScorecardRecordRequiredShelfCodeRule)(nil)

func (s *ScorecardRecordRequiredShelfCodeRule) Check(item *ScorecardRecord) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardRecordRequiredTimezoneRule struct {
	Message string
}

var _ ScorecardRecordRule = (*ScorecardRecordRequiredTimezoneRule)(nil)

func (s *ScorecardRecordRequiredTimezoneRule) Check(item *ScorecardRecord) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardRecordRequiredCodeRule struct {
	Message string
}

var _ ScorecardRecordRule = (*ScorecardRecordRequiredCodeRule)(nil)

func (s *ScorecardRecordRequiredCodeRule) Check(item *ScorecardRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardRecordEndsAtRangeRule struct {
	Min int
	Max int
}

var _ ScorecardRecordRule = (*ScorecardRecordEndsAtRangeRule)(nil)

func (s *ScorecardRecordEndsAtRangeRule) Check(item *ScorecardRecord) []string {
	value := item.EndsAt
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, s.Max))
	}
	return problems
}

type ScorecardRecordTitleLengthRule struct {
	MaxLength int
}

var _ ScorecardRecordRule = (*ScorecardRecordTitleLengthRule)(nil)

func (s *ScorecardRecordTitleLengthRule) Check(item *ScorecardRecord) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardRecordUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ ScorecardRecordRule = (*ScorecardRecordUnitPriceRangeRule)(nil)

func (s *ScorecardRecordUnitPriceRangeRule) Check(item *ScorecardRecord) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, s.Max))
	}
	return problems
}

// ScorecardRecordValidator runs every rule of a scorecard record.
type ScorecardRecordValidator struct {
	Rules []ScorecardRecordRule
}

func (s *ScorecardRecordValidator) Validate(item *ScorecardRecord) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScorecardRecordValidator) RequireValid(item *ScorecardRecord) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardRecordValidator) ValidateAll(items []*ScorecardRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardRecordValidator() *ScorecardRecordValidator {
	return &ScorecardRecordValidator{
		Rules: []ScorecardRecordRule{
			&ScorecardRecordRequiredShelfCodeRule{Message: "scorecard record needs a value"},
			&ScorecardRecordRequiredTimezoneRule{Message: "scorecard record needs an entry"},
			&ScorecardRecordRequiredCodeRule{Message: "scorecard record needs a value"},
			&ScorecardRecordEndsAtRangeRule{Min: 64, Max: 1000},
			&ScorecardRecordTitleLengthRule{MaxLength: 255},
			&ScorecardRecordUnitPriceRangeRule{Min: 9.7, Max: 1154.8},
		},
	}
}

// ScorecardRecordStore keeps scorecard records by code.
type ScorecardRecordStore interface {
	Find(code string) (*ScorecardRecord, bool)
	Save(item *ScorecardRecord)
	Remove(code string) bool
	List() []*ScorecardRecord
}

// MemoryScorecardRecordStore keeps records in memory, in the order they were first saved.
type MemoryScorecardRecordStore struct {
	Items map[string]*ScorecardRecord
	Order []string
}

var _ ScorecardRecordStore = (*MemoryScorecardRecordStore)(nil)

func (m *MemoryScorecardRecordStore) Find(code string) (*ScorecardRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScorecardRecordStore) Save(item *ScorecardRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScorecardRecordStore) Remove(code string) bool {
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

func (m *MemoryScorecardRecordStore) List() []*ScorecardRecord {
	out := []*ScorecardRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScorecardRecordStore() ScorecardRecordStore {
	return &MemoryScorecardRecordStore{Items: map[string]*ScorecardRecord{}, Order: []string{}}
}

// CachedScorecardRecordStore serves reads from a short-lived cache in front of another store.
type CachedScorecardRecordStore struct {
	Inner  ScorecardRecordStore
	Cache  *cache.TTLCache[*ScorecardRecord]
	Hits   int
	Misses int
}

var _ ScorecardRecordStore = (*CachedScorecardRecordStore)(nil)

func (c *CachedScorecardRecordStore) Find(code string) (*ScorecardRecord, bool) {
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

func (c *CachedScorecardRecordStore) Save(item *ScorecardRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScorecardRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScorecardRecordStore) List() []*ScorecardRecord {
	return c.Inner.List()
}

func NewCachedScorecardRecordStore(inner ScorecardRecordStore, ttl int, clockValue clock.Clock) ScorecardRecordStore {
	return &CachedScorecardRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScorecardRecord](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScorecardRecordQuery selects scorecard records. Empty fields match all.
type ScorecardRecordQuery struct {
	Title        string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (s *ScorecardRecordQuery) Matches(item *ScorecardRecord) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.UnitPrice < s.MinUnitPrice {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScorecardRecordQuery) Apply(items []*ScorecardRecord) []*ScorecardRecord {
	matched := collections.Filter(items, func(candidate *ScorecardRecord) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScorecardRecords(store ScorecardRecordStore, query *ScorecardRecordQuery) []*ScorecardRecord {
	return query.Apply(store.List())
}

// ScorecardRecordDesk moves scorecard records through their life cycle and keeps a journal of what it did.
type ScorecardRecordDesk struct {
	Store     ScorecardRecordStore
	Validator *ScorecardRecordValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ScorecardRecordDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScorecardRecordDesk) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scorecard record %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScorecardRecordStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *ScorecardRecordDesk) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scorecard record %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScorecardRecordStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *ScorecardRecordDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewScorecardRecordDesk(store ScorecardRecordStore, clockValue clock.Clock) *ScorecardRecordDesk {
	return &ScorecardRecordDesk{
		Store:     store,
		Validator: DefaultScorecardRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeScorecardRecord runs the default retry policy against a probe that succeeds late.
func ProbeScorecardRecord() int {
	policy := retry.DefaultPolicy("scorecard-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ScorecardRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
