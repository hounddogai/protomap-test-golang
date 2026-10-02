// Package reserverecord holds the strict click reserve record records of omnichannel's click reserve work,
// and the rules, stores, and calculations around them.
package reserverecord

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

// StrictClickReserveRecordStatus where a strict click reserve record is in its life cycle.
type StrictClickReserveRecordStatus string

const (
	StrictClickReserveRecordStatusNew     StrictClickReserveRecordStatus = "new"
	StrictClickReserveRecordStatusQueued  StrictClickReserveRecordStatus = "queued"
	StrictClickReserveRecordStatusRunning StrictClickReserveRecordStatus = "running"
	StrictClickReserveRecordStatusDone    StrictClickReserveRecordStatus = "done"
	StrictClickReserveRecordStatusFailed  StrictClickReserveRecordStatus = "failed"
)

// StrictClickReserveRecord is a strict click reserve record as the click reserve team keeps it.
type StrictClickReserveRecord struct {
	Code      string
	Label     string
	Checksum  string
	OwnerID   string
	ListPrice float64
	Name      string
	Tags      []string
	Score     float64
	Status    StrictClickReserveRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictClickReserveRecord) IsTerminal() bool {
	switch s.Status {
	case StrictClickReserveRecordStatusFailed:
		return true
	}
	return false
}

func (s *StrictClickReserveRecord) CanMoveTo(next StrictClickReserveRecordStatus) bool {
	switch s.Status {
	case StrictClickReserveRecordStatusNew:
		return next == StrictClickReserveRecordStatusQueued || next == StrictClickReserveRecordStatusFailed
	case StrictClickReserveRecordStatusQueued:
		switch next {
		case StrictClickReserveRecordStatusDone:
			return true
		}
		return false
	case StrictClickReserveRecordStatusRunning:
		return next == StrictClickReserveRecordStatusFailed
	case StrictClickReserveRecordStatusDone:
		return next == StrictClickReserveRecordStatusFailed
	}
	return false
}

func (s *StrictClickReserveRecord) MoveTo(next StrictClickReserveRecordStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict click reserve record %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictClickReserveRecord) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "strict click reserve record", s.Code)
}

func (s *StrictClickReserveRecord) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *StrictClickReserveRecord) ProjectedExposure() float64 {
	return math.Round((s.ListPrice-s.Score)*100) / 100
}

func (s *StrictClickReserveRecord) Copy() *StrictClickReserveRecord {
	return &StrictClickReserveRecord{
		Code:      s.Code,
		Label:     s.Label,
		Checksum:  s.Checksum,
		OwnerID:   s.OwnerID,
		ListPrice: s.ListPrice,
		Name:      s.Name,
		Tags:      s.Tags,
		Score:     s.Score,
		Status:    s.Status,
	}
}

func (s *StrictClickReserveRecord) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewStrictClickReserveRecord starts a strict click reserve record in status new.
func NewStrictClickReserveRecord(code string, label string) *StrictClickReserveRecord {
	return &StrictClickReserveRecord{
		Code:      code,
		Label:     label,
		Checksum:  "",
		OwnerID:   "",
		ListPrice: 0.0,
		Name:      "",
		Tags:      []string{},
		Score:     0.0,
		Status:    StrictClickReserveRecordStatusNew,
	}
}

// StrictClickReserveRecordRule is a rule a strict click reserve record must pass. Check returns its problems,
// or none.
type StrictClickReserveRecordRule interface {
	Check(item *StrictClickReserveRecord) []string
}

type StrictClickReserveRecordTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ StrictClickReserveRecordRule = (*StrictClickReserveRecordTagsLimitRule)(nil)

func (s *StrictClickReserveRecordTagsLimitRule) Check(item *StrictClickReserveRecord) []string {
	problems := []string{}
	if len(item.Tags) > s.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), s.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(s.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type StrictClickReserveRecordChecksumLengthRule struct {
	MaxLength int
}

var _ StrictClickReserveRecordRule = (*StrictClickReserveRecordChecksumLengthRule)(nil)

func (s *StrictClickReserveRecordChecksumLengthRule) Check(item *StrictClickReserveRecord) []string {
	size := len(item.Checksum)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictClickReserveRecordOwnerIDLengthRule struct {
	MaxLength int
}

var _ StrictClickReserveRecordRule = (*StrictClickReserveRecordOwnerIDLengthRule)(nil)

func (s *StrictClickReserveRecordOwnerIDLengthRule) Check(item *StrictClickReserveRecord) []string {
	size := len(item.OwnerID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictClickReserveRecordRequiredOwnerIDRule struct {
	Message string
}

var _ StrictClickReserveRecordRule = (*StrictClickReserveRecordRequiredOwnerIDRule)(nil)

func (s *StrictClickReserveRecordRequiredOwnerIDRule) Check(item *StrictClickReserveRecord) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// StrictClickReserveRecordValidator runs every rule of a strict click reserve record.
type StrictClickReserveRecordValidator struct {
	Rules []StrictClickReserveRecordRule
}

func (s *StrictClickReserveRecordValidator) Validate(item *StrictClickReserveRecord) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StrictClickReserveRecordValidator) RequireValid(item *StrictClickReserveRecord) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictClickReserveRecordValidator) ValidateAll(items []*StrictClickReserveRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictClickReserveRecordValidator() *StrictClickReserveRecordValidator {
	return &StrictClickReserveRecordValidator{
		Rules: []StrictClickReserveRecordRule{
			&StrictClickReserveRecordTagsLimitRule{MaxCount: 80, Banned: []string{"global", "manual"}},
			&StrictClickReserveRecordChecksumLengthRule{MaxLength: 32},
			&StrictClickReserveRecordOwnerIDLengthRule{MaxLength: 255},
			&StrictClickReserveRecordRequiredOwnerIDRule{Message: "strict click reserve record needs an entry"},
		},
	}
}

// StrictClickReserveRecordStore keeps strict click reserve records by code.
type StrictClickReserveRecordStore interface {
	Find(code string) (*StrictClickReserveRecord, bool)
	Save(item *StrictClickReserveRecord)
	Remove(code string) bool
	List() []*StrictClickReserveRecord
}

// MemoryStrictClickReserveRecordStore keeps records in memory, in the order they were first saved.
type MemoryStrictClickReserveRecordStore struct {
	Items map[string]*StrictClickReserveRecord
	Order []string
}

var _ StrictClickReserveRecordStore = (*MemoryStrictClickReserveRecordStore)(nil)

func (m *MemoryStrictClickReserveRecordStore) Find(code string) (*StrictClickReserveRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictClickReserveRecordStore) Save(item *StrictClickReserveRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictClickReserveRecordStore) Remove(code string) bool {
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

func (m *MemoryStrictClickReserveRecordStore) List() []*StrictClickReserveRecord {
	out := []*StrictClickReserveRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictClickReserveRecordStore() StrictClickReserveRecordStore {
	return &MemoryStrictClickReserveRecordStore{
		Items: map[string]*StrictClickReserveRecord{},
		Order: []string{},
	}
}

// CachedStrictClickReserveRecordStore serves reads from a short-lived cache in front of another store.
type CachedStrictClickReserveRecordStore struct {
	Inner  StrictClickReserveRecordStore
	Cache  *cache.TTLCache[*StrictClickReserveRecord]
	Hits   int
	Misses int
}

var _ StrictClickReserveRecordStore = (*CachedStrictClickReserveRecordStore)(nil)

func (c *CachedStrictClickReserveRecordStore) Find(code string) (*StrictClickReserveRecord, bool) {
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

func (c *CachedStrictClickReserveRecordStore) Save(item *StrictClickReserveRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictClickReserveRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictClickReserveRecordStore) List() []*StrictClickReserveRecord {
	return c.Inner.List()
}

func NewCachedStrictClickReserveRecordStore(inner StrictClickReserveRecordStore, ttl int, clockValue clock.Clock) StrictClickReserveRecordStore {
	return &CachedStrictClickReserveRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictClickReserveRecord](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictClickReserveRecordQuery selects strict click reserve records. Empty fields match all.
type StrictClickReserveRecordQuery struct {
	Label    string
	MinScore float64
	Statuses []string
	Limit    int
}

func (s *StrictClickReserveRecordQuery) Matches(item *StrictClickReserveRecord) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Score < s.MinScore {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictClickReserveRecordQuery) Apply(items []*StrictClickReserveRecord) []*StrictClickReserveRecord {
	matched := collections.Filter(items, func(candidate *StrictClickReserveRecord) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictClickReserveRecords(store StrictClickReserveRecordStore, query *StrictClickReserveRecordQuery) []*StrictClickReserveRecord {
	return query.Apply(store.List())
}

// StrictClickReserveRecordManager moves strict click reserve records through their life cycle and keeps a
// journal of what it did.
type StrictClickReserveRecordManager struct {
	Store     StrictClickReserveRecordStore
	Validator *StrictClickReserveRecordValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *StrictClickReserveRecordManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StrictClickReserveRecordManager) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict click reserve record %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StrictClickReserveRecordStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (s *StrictClickReserveRecordManager) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict click reserve record %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StrictClickReserveRecordStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (s *StrictClickReserveRecordManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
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

func NewStrictClickReserveRecordManager(store StrictClickReserveRecordStore, clockValue clock.Clock) *StrictClickReserveRecordManager {
	return &StrictClickReserveRecordManager{
		Store:     store,
		Validator: DefaultStrictClickReserveRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func StrictClickReserveRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func StrictClickReserveRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.32
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeStrictClickReserveRecordCode puts a strict click reserve record code in its canonical SCRR- form.
func NormalizeStrictClickReserveRecordCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SCRR-") {
		return clean
	}
	return fmt.Sprintf("SCRR-%v", strings.ReplaceAll(clean, " ", "-"))
}
