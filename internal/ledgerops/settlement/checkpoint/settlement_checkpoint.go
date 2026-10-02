// Package checkpoint holds the settlement checkpoint records of ledgerops's settlement work, and the rules,
// stores, and calculations around them.
package checkpoint

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementCheckpointStatus where a settlement checkpoint is in its life cycle.
type SettlementCheckpointStatus string

const (
	SettlementCheckpointStatusOpen     SettlementCheckpointStatus = "open"
	SettlementCheckpointStatusInReview SettlementCheckpointStatus = "in_review"
	SettlementCheckpointStatusResolved SettlementCheckpointStatus = "resolved"
	SettlementCheckpointStatusReopened SettlementCheckpointStatus = "reopened"
	SettlementCheckpointStatusArchived SettlementCheckpointStatus = "archived"
)

// SettlementCheckpoint is the record of a settlement checkpoint and its current status.
type SettlementCheckpoint struct {
	Code      string
	Label     string
	Ratio     float64
	Capacity  int
	Archived  bool
	Retries   int
	Checksum  string
	OwnerID   string
	UpdatedAt int
	Phone     string
	StoreID   string
	Status    SettlementCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementCheckpoint) IsTerminal() bool {
	switch s.Status {
	case SettlementCheckpointStatusArchived:
		return true
	}
	return false
}

func (s *SettlementCheckpoint) CanMoveTo(next SettlementCheckpointStatus) bool {
	switch s.Status {
	case SettlementCheckpointStatusOpen:
		return next == SettlementCheckpointStatusResolved || next == SettlementCheckpointStatusArchived
	case SettlementCheckpointStatusInReview:
		return next == SettlementCheckpointStatusReopened || next == SettlementCheckpointStatusArchived
	case SettlementCheckpointStatusResolved:
		switch next {
		case SettlementCheckpointStatusArchived:
			return true
		}
		return false
	case SettlementCheckpointStatusReopened:
		return next == SettlementCheckpointStatusArchived
	}
	return false
}

func (s *SettlementCheckpoint) MoveTo(next SettlementCheckpointStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement checkpoint %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *SettlementCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Label)
}

func (s *SettlementCheckpoint) NetVolume() float64 {
	return math.Round(float64(s.Capacity)*float64(s.UpdatedAt)*100) / 100
}

func (s *SettlementCheckpoint) Copy() *SettlementCheckpoint {
	return &SettlementCheckpoint{
		Code:      s.Code,
		Label:     s.Label,
		Ratio:     s.Ratio,
		Capacity:  s.Capacity,
		Archived:  s.Archived,
		Retries:   s.Retries,
		Checksum:  s.Checksum,
		OwnerID:   s.OwnerID,
		UpdatedAt: s.UpdatedAt,
		Phone:     s.Phone,
		StoreID:   s.StoreID,
		Status:    s.Status,
	}
}

func (s *SettlementCheckpoint) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSettlementCheckpoint starts a settlement checkpoint in status open.
func NewSettlementCheckpoint(code string, label string) *SettlementCheckpoint {
	return &SettlementCheckpoint{
		Code:      code,
		Label:     label,
		Ratio:     0.0,
		Capacity:  0,
		Archived:  false,
		Retries:   0,
		Checksum:  "",
		OwnerID:   "",
		UpdatedAt: 0,
		Phone:     "",
		StoreID:   "",
		Status:    SettlementCheckpointStatusOpen,
	}
}

// SettlementCheckpointRule is a rule a settlement checkpoint must pass. Check returns its problems, or none.
type SettlementCheckpointRule interface {
	Check(item *SettlementCheckpoint) []string
}

type SettlementCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ SettlementCheckpointRule = (*SettlementCheckpointCodeLengthRule)(nil)

func (s *SettlementCheckpointCodeLengthRule) Check(item *SettlementCheckpoint) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementCheckpointRequiredOwnerIDRule struct {
	Message string
}

var _ SettlementCheckpointRule = (*SettlementCheckpointRequiredOwnerIDRule)(nil)

func (s *SettlementCheckpointRequiredOwnerIDRule) Check(item *SettlementCheckpoint) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SettlementCheckpointCapacityRangeRule struct {
	Min int
	Max int
}

var _ SettlementCheckpointRule = (*SettlementCheckpointCapacityRangeRule)(nil)

func (s *SettlementCheckpointCapacityRangeRule) Check(item *SettlementCheckpoint) []string {
	value := item.Capacity
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, s.Max))
	}
	return problems
}

type SettlementCheckpointRequiredCodeRule struct {
	Message string
}

var _ SettlementCheckpointRule = (*SettlementCheckpointRequiredCodeRule)(nil)

func (s *SettlementCheckpointRequiredCodeRule) Check(item *SettlementCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SettlementCheckpointValidator runs every rule of a settlement checkpoint.
type SettlementCheckpointValidator struct {
	Rules []SettlementCheckpointRule
}

func (s *SettlementCheckpointValidator) Validate(item *SettlementCheckpoint) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SettlementCheckpointValidator) RequireValid(item *SettlementCheckpoint) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementCheckpointValidator) ValidateAll(items []*SettlementCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementCheckpointValidator() *SettlementCheckpointValidator {
	return &SettlementCheckpointValidator{
		Rules: []SettlementCheckpointRule{
			&SettlementCheckpointCodeLengthRule{MaxLength: 80},
			&SettlementCheckpointRequiredOwnerIDRule{Message: "settlement checkpoint needs a value"},
			&SettlementCheckpointCapacityRangeRule{Min: 255, Max: 3600},
			&SettlementCheckpointRequiredCodeRule{Message: "settlement checkpoint needs a value"},
		},
	}
}

// SettlementCheckpointStore keeps settlement checkpoints by code.
type SettlementCheckpointStore interface {
	Find(code string) (*SettlementCheckpoint, bool)
	Save(item *SettlementCheckpoint)
	Remove(code string) bool
	List() []*SettlementCheckpoint
}

// MemorySettlementCheckpointStore keeps records in memory, in the order they were first saved.
type MemorySettlementCheckpointStore struct {
	Items map[string]*SettlementCheckpoint
	Order []string
}

var _ SettlementCheckpointStore = (*MemorySettlementCheckpointStore)(nil)

func (m *MemorySettlementCheckpointStore) Find(code string) (*SettlementCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementCheckpointStore) Save(item *SettlementCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementCheckpointStore) Remove(code string) bool {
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

func (m *MemorySettlementCheckpointStore) List() []*SettlementCheckpoint {
	out := []*SettlementCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementCheckpointStore() SettlementCheckpointStore {
	return &MemorySettlementCheckpointStore{Items: map[string]*SettlementCheckpoint{}, Order: []string{}}
}

// CachedSettlementCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedSettlementCheckpointStore struct {
	Inner  SettlementCheckpointStore
	Cache  *cache.TTLCache[*SettlementCheckpoint]
	Hits   int
	Misses int
}

var _ SettlementCheckpointStore = (*CachedSettlementCheckpointStore)(nil)

func (c *CachedSettlementCheckpointStore) Find(code string) (*SettlementCheckpoint, bool) {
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

func (c *CachedSettlementCheckpointStore) Save(item *SettlementCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementCheckpointStore) List() []*SettlementCheckpoint {
	return c.Inner.List()
}

func NewCachedSettlementCheckpointStore(inner SettlementCheckpointStore, ttl int, clockValue clock.Clock) SettlementCheckpointStore {
	return &CachedSettlementCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementCheckpoint](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementCheckpointQuery selects settlement checkpoints. Empty fields match all.
type SettlementCheckpointQuery struct {
	Label       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (s *SettlementCheckpointQuery) Matches(item *SettlementCheckpoint) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Capacity < s.MinCapacity {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementCheckpointQuery) Apply(items []*SettlementCheckpoint) []*SettlementCheckpoint {
	matched := collections.Filter(items, func(candidate *SettlementCheckpoint) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementCheckpoints(store SettlementCheckpointStore, query *SettlementCheckpointQuery) []*SettlementCheckpoint {
	return query.Apply(store.List())
}

// SettlementCheckpointView how screens and exports show a settlement checkpoint.
type SettlementCheckpointView struct {
	Code         string
	Label        string
	Ratio        string
	CapacityText string
	Archived     string
	RetriesText  string
	Checksum     string
	OwnerID      string
	UpdatedAt    string
	Phone        string
	StoreID      string
	StatusLabel  string
}

func ToSettlementCheckpointView(item *SettlementCheckpoint) *SettlementCheckpointView {
	return &SettlementCheckpointView{
		Code:         item.Code,
		Label:        text.Truncate(item.Label, 80),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		CapacityText: strconv.Itoa(item.Capacity),
		Archived:     fmt.Sprintf("%v", item.Archived),
		RetriesText:  strconv.Itoa(item.Retries),
		Checksum:     item.Checksum,
		OwnerID:      item.OwnerID,
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		Phone:        item.Phone,
		StoreID:      item.StoreID,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementCheckpointViews(items []*SettlementCheckpoint) []*SettlementCheckpointView {
	views := []*SettlementCheckpointView{}
	for _, item := range items {
		views = append(views, ToSettlementCheckpointView(item))
	}
	return views
}

func SumSettlementCheckpointView(view *SettlementCheckpointView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.CapacityText)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return parsedRatio + float64(parsedCapacity) + float64(parsedRetries), nil
}

// SettlementCheckpointWorkflow moves settlement checkpoints through their life cycle and keeps a journal of
// what it did.
type SettlementCheckpointWorkflow struct {
	Store     SettlementCheckpointStore
	Validator *SettlementCheckpointValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *SettlementCheckpointWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SettlementCheckpointWorkflow) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement checkpoint %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SettlementCheckpointStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (s *SettlementCheckpointWorkflow) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("settlement checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SettlementCheckpointStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (s *SettlementCheckpointWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewSettlementCheckpointWorkflow(store SettlementCheckpointStore, clockValue clock.Clock) *SettlementCheckpointWorkflow {
	return &SettlementCheckpointWorkflow{
		Store:     store,
		Validator: DefaultSettlementCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// SettlementCheckpointBudgetFit counts how many amounts fit in a budget of 51460.0, in order.
func SettlementCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 51460.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SettlementCheckpointSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
