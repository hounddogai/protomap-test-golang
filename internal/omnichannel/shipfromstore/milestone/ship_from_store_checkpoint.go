package milestone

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

// ShipFromStoreCheckpointStatus where a ship from store checkpoint is in its life cycle.
type ShipFromStoreCheckpointStatus string

const (
	ShipFromStoreCheckpointStatusProposed  ShipFromStoreCheckpointStatus = "proposed"
	ShipFromStoreCheckpointStatusApproved  ShipFromStoreCheckpointStatus = "approved"
	ShipFromStoreCheckpointStatusRejected  ShipFromStoreCheckpointStatus = "rejected"
	ShipFromStoreCheckpointStatusWithdrawn ShipFromStoreCheckpointStatus = "withdrawn"
)

// ShipFromStoreCheckpoint is one ship from store checkpoint, with what the planners need to act on it.
type ShipFromStoreCheckpoint struct {
	Code         string
	Name         string
	ReorderPoint int
	ListPrice    float64
	Label        string
	Checksum     string
	Retries      int
	Status       ShipFromStoreCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreCheckpoint) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreCheckpointStatusWithdrawn:
		return true
	}
	return false
}

func (s *ShipFromStoreCheckpoint) CanMoveTo(next ShipFromStoreCheckpointStatus) bool {
	switch s.Status {
	case ShipFromStoreCheckpointStatusProposed:
		return next == ShipFromStoreCheckpointStatusRejected || next == ShipFromStoreCheckpointStatusWithdrawn
	case ShipFromStoreCheckpointStatusApproved:
		return next == ShipFromStoreCheckpointStatusRejected || next == ShipFromStoreCheckpointStatusWithdrawn
	case ShipFromStoreCheckpointStatusRejected:
		return next == ShipFromStoreCheckpointStatusWithdrawn
	}
	return false
}

func (s *ShipFromStoreCheckpoint) MoveTo(next ShipFromStoreCheckpointStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store checkpoint %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShipFromStoreCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Name)
}

func (s *ShipFromStoreCheckpoint) NetLoad() float64 {
	return math.Round((float64(s.ReorderPoint)-s.ListPrice)*100) / 100
}

func (s *ShipFromStoreCheckpoint) Copy() *ShipFromStoreCheckpoint {
	return &ShipFromStoreCheckpoint{
		Code:         s.Code,
		Name:         s.Name,
		ReorderPoint: s.ReorderPoint,
		ListPrice:    s.ListPrice,
		Label:        s.Label,
		Checksum:     s.Checksum,
		Retries:      s.Retries,
		Status:       s.Status,
	}
}

func (s *ShipFromStoreCheckpoint) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShipFromStoreCheckpoint starts a ship from store checkpoint in status proposed.
func NewShipFromStoreCheckpoint(code string, name string) *ShipFromStoreCheckpoint {
	return &ShipFromStoreCheckpoint{
		Code:         code,
		Name:         name,
		ReorderPoint: 0,
		ListPrice:    0.0,
		Label:        "",
		Checksum:     "",
		Retries:      0,
		Status:       ShipFromStoreCheckpointStatusProposed,
	}
}

// ShipFromStoreCheckpointRule is a rule a ship from store checkpoint must pass. Check returns its problems,
// or none.
type ShipFromStoreCheckpointRule interface {
	Check(item *ShipFromStoreCheckpoint) []string
}

type ShipFromStoreCheckpointNameLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreCheckpointRule = (*ShipFromStoreCheckpointNameLengthRule)(nil)

func (s *ShipFromStoreCheckpointNameLengthRule) Check(item *ShipFromStoreCheckpoint) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreCheckpointRequiredLabelRule struct {
	Message string
}

var _ ShipFromStoreCheckpointRule = (*ShipFromStoreCheckpointRequiredLabelRule)(nil)

func (s *ShipFromStoreCheckpointRequiredLabelRule) Check(item *ShipFromStoreCheckpoint) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreCheckpointRule = (*ShipFromStoreCheckpointCodeLengthRule)(nil)

func (s *ShipFromStoreCheckpointCodeLengthRule) Check(item *ShipFromStoreCheckpoint) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreCheckpointCodePrefixRule struct {
	Prefix string
}

var _ ShipFromStoreCheckpointRule = (*ShipFromStoreCheckpointCodePrefixRule)(nil)

func (s *ShipFromStoreCheckpointCodePrefixRule) Check(item *ShipFromStoreCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// ShipFromStoreCheckpointValidator runs every rule of a ship from store checkpoint.
type ShipFromStoreCheckpointValidator struct {
	Rules []ShipFromStoreCheckpointRule
}

func (s *ShipFromStoreCheckpointValidator) Validate(item *ShipFromStoreCheckpoint) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShipFromStoreCheckpointValidator) RequireValid(item *ShipFromStoreCheckpoint) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreCheckpointValidator) ValidateAll(items []*ShipFromStoreCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreCheckpointValidator() *ShipFromStoreCheckpointValidator {
	return &ShipFromStoreCheckpointValidator{
		Rules: []ShipFromStoreCheckpointRule{
			&ShipFromStoreCheckpointNameLengthRule{MaxLength: 86400},
			&ShipFromStoreCheckpointRequiredLabelRule{Message: "ship from store checkpoint needs this field"},
			&ShipFromStoreCheckpointCodeLengthRule{MaxLength: 3600},
			&ShipFromStoreCheckpointCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// ShipFromStoreCheckpointStore keeps ship from store checkpoints by code.
type ShipFromStoreCheckpointStore interface {
	Find(code string) (*ShipFromStoreCheckpoint, bool)
	Save(item *ShipFromStoreCheckpoint)
	Remove(code string) bool
	List() []*ShipFromStoreCheckpoint
}

// MemoryShipFromStoreCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryShipFromStoreCheckpointStore struct {
	Items map[string]*ShipFromStoreCheckpoint
	Order []string
}

var _ ShipFromStoreCheckpointStore = (*MemoryShipFromStoreCheckpointStore)(nil)

func (m *MemoryShipFromStoreCheckpointStore) Find(code string) (*ShipFromStoreCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShipFromStoreCheckpointStore) Save(item *ShipFromStoreCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShipFromStoreCheckpointStore) Remove(code string) bool {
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

func (m *MemoryShipFromStoreCheckpointStore) List() []*ShipFromStoreCheckpoint {
	out := []*ShipFromStoreCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShipFromStoreCheckpointStore() ShipFromStoreCheckpointStore {
	return &MemoryShipFromStoreCheckpointStore{Items: map[string]*ShipFromStoreCheckpoint{}, Order: []string{}}
}

// CachedShipFromStoreCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedShipFromStoreCheckpointStore struct {
	Inner  ShipFromStoreCheckpointStore
	Cache  *cache.TTLCache[*ShipFromStoreCheckpoint]
	Hits   int
	Misses int
}

var _ ShipFromStoreCheckpointStore = (*CachedShipFromStoreCheckpointStore)(nil)

func (c *CachedShipFromStoreCheckpointStore) Find(code string) (*ShipFromStoreCheckpoint, bool) {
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

func (c *CachedShipFromStoreCheckpointStore) Save(item *ShipFromStoreCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShipFromStoreCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShipFromStoreCheckpointStore) List() []*ShipFromStoreCheckpoint {
	return c.Inner.List()
}

func NewCachedShipFromStoreCheckpointStore(inner ShipFromStoreCheckpointStore, ttl int, clockValue clock.Clock) ShipFromStoreCheckpointStore {
	return &CachedShipFromStoreCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShipFromStoreCheckpoint](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShipFromStoreCheckpointQuery selects ship from store checkpoints. Empty fields match all.
type ShipFromStoreCheckpointQuery struct {
	Name            string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (s *ShipFromStoreCheckpointQuery) Matches(item *ShipFromStoreCheckpoint) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.ReorderPoint < s.MinReorderPoint {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShipFromStoreCheckpointQuery) Apply(items []*ShipFromStoreCheckpoint) []*ShipFromStoreCheckpoint {
	matched := collections.Filter(items, func(candidate *ShipFromStoreCheckpoint) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShipFromStoreCheckpoints(store ShipFromStoreCheckpointStore, query *ShipFromStoreCheckpointQuery) []*ShipFromStoreCheckpoint {
	return query.Apply(store.List())
}

// ShipFromStoreCheckpointBudgetFit counts how many amounts fit in a budget of 72352.0, in order.
func ShipFromStoreCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 72352.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyShipFromStoreCheckpoint names the band a ship from store checkpoint score falls in.
func ClassifyShipFromStoreCheckpoint(score float64) string {
	if score < 28.1 {
		return "watch"
	}
	if score < 79.9 {
		return "low"
	}
	if score < 98.7 {
		return "critical"
	}
	return "high"
}

func ShipFromStoreCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.55
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
