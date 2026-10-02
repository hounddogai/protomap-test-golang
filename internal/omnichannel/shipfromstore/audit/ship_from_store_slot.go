package audit

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShipFromStoreSlotStatus where a ship from store slot is in its life cycle.
type ShipFromStoreSlotStatus string

const (
	ShipFromStoreSlotStatusOpen     ShipFromStoreSlotStatus = "open"
	ShipFromStoreSlotStatusInReview ShipFromStoreSlotStatus = "in_review"
	ShipFromStoreSlotStatusResolved ShipFromStoreSlotStatus = "resolved"
	ShipFromStoreSlotStatusReopened ShipFromStoreSlotStatus = "reopened"
	ShipFromStoreSlotStatusArchived ShipFromStoreSlotStatus = "archived"
)

// ShipFromStoreSlot is the record of a ship from store slot and its current status.
type ShipFromStoreSlot struct {
	Code       string
	Name       string
	Score      float64
	Label      string
	Quantity   int
	Attempts   int
	Weight     float64
	MarginRate float64
	Approved   bool
	Tags       []string
	Status     ShipFromStoreSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreSlot) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreSlotStatusArchived:
		return true
	}
	return false
}

func (s *ShipFromStoreSlot) CanMoveTo(next ShipFromStoreSlotStatus) bool {
	switch s.Status {
	case ShipFromStoreSlotStatusOpen:
		switch next {
		case ShipFromStoreSlotStatusInReview, ShipFromStoreSlotStatusReopened:
			return true
		}
		return false
	case ShipFromStoreSlotStatusInReview:
		switch next {
		case ShipFromStoreSlotStatusResolved:
			return true
		}
		return false
	case ShipFromStoreSlotStatusResolved:
		return next == ShipFromStoreSlotStatusReopened
	case ShipFromStoreSlotStatusReopened:
		return next == ShipFromStoreSlotStatusArchived
	}
	return false
}

func (s *ShipFromStoreSlot) MoveTo(next ShipFromStoreSlotStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store slot %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShipFromStoreSlot) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "ship from store slot", s.Code)
}

func (s *ShipFromStoreSlot) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ShipFromStoreSlot) WeightedExposure() float64 {
	return math.Round(s.Score*float64(s.Quantity)*100) / 100
}

func (s *ShipFromStoreSlot) Copy() *ShipFromStoreSlot {
	return &ShipFromStoreSlot{
		Code:       s.Code,
		Name:       s.Name,
		Score:      s.Score,
		Label:      s.Label,
		Quantity:   s.Quantity,
		Attempts:   s.Attempts,
		Weight:     s.Weight,
		MarginRate: s.MarginRate,
		Approved:   s.Approved,
		Tags:       s.Tags,
		Status:     s.Status,
	}
}

func (s *ShipFromStoreSlot) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShipFromStoreSlot starts a ship from store slot in status open.
func NewShipFromStoreSlot(code string, name string) *ShipFromStoreSlot {
	return &ShipFromStoreSlot{
		Code:       code,
		Name:       name,
		Score:      0.0,
		Label:      "",
		Quantity:   0,
		Attempts:   0,
		Weight:     0.0,
		MarginRate: 0.0,
		Approved:   false,
		Tags:       []string{},
		Status:     ShipFromStoreSlotStatusOpen,
	}
}

// ShipFromStoreSlotRule is a rule a ship from store slot must pass. Check returns its problems, or none.
type ShipFromStoreSlotRule interface {
	Check(item *ShipFromStoreSlot) []string
}

type ShipFromStoreSlotRequiredLabelRule struct {
	Message string
}

var _ ShipFromStoreSlotRule = (*ShipFromStoreSlotRequiredLabelRule)(nil)

func (s *ShipFromStoreSlotRequiredLabelRule) Check(item *ShipFromStoreSlot) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreSlotCodePrefixRule struct {
	Prefix string
}

var _ ShipFromStoreSlotRule = (*ShipFromStoreSlotCodePrefixRule)(nil)

func (s *ShipFromStoreSlotCodePrefixRule) Check(item *ShipFromStoreSlot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShipFromStoreSlotTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ ShipFromStoreSlotRule = (*ShipFromStoreSlotTagsLimitRule)(nil)

func (s *ShipFromStoreSlotTagsLimitRule) Check(item *ShipFromStoreSlot) []string {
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

type ShipFromStoreSlotLabelLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreSlotRule = (*ShipFromStoreSlotLabelLengthRule)(nil)

func (s *ShipFromStoreSlotLabelLengthRule) Check(item *ShipFromStoreSlot) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShipFromStoreSlotValidator runs every rule of a ship from store slot.
type ShipFromStoreSlotValidator struct {
	Rules []ShipFromStoreSlotRule
}

func (s *ShipFromStoreSlotValidator) Validate(item *ShipFromStoreSlot) []string {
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

func (s *ShipFromStoreSlotValidator) RequireValid(item *ShipFromStoreSlot) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreSlotValidator) ValidateAll(items []*ShipFromStoreSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreSlotValidator() *ShipFromStoreSlotValidator {
	return &ShipFromStoreSlotValidator{
		Rules: []ShipFromStoreSlotRule{
			&ShipFromStoreSlotRequiredLabelRule{Message: "ship from store slot needs a value"},
			&ShipFromStoreSlotCodePrefixRule{Prefix: "Q"},
			&ShipFromStoreSlotTagsLimitRule{MaxCount: 255, Banned: []string{"seasonal", "primary", "regional"}},
			&ShipFromStoreSlotLabelLengthRule{MaxLength: 32},
		},
	}
}

// ShipFromStoreSlotStore keeps ship from store slots by code.
type ShipFromStoreSlotStore interface {
	Find(code string) (*ShipFromStoreSlot, bool)
	Save(item *ShipFromStoreSlot)
	Remove(code string) bool
	List() []*ShipFromStoreSlot
}

// MemoryShipFromStoreSlotStore keeps records in memory, in the order they were first saved.
type MemoryShipFromStoreSlotStore struct {
	Items map[string]*ShipFromStoreSlot
	Order []string
}

var _ ShipFromStoreSlotStore = (*MemoryShipFromStoreSlotStore)(nil)

func (m *MemoryShipFromStoreSlotStore) Find(code string) (*ShipFromStoreSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShipFromStoreSlotStore) Save(item *ShipFromStoreSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShipFromStoreSlotStore) Remove(code string) bool {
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

func (m *MemoryShipFromStoreSlotStore) List() []*ShipFromStoreSlot {
	out := []*ShipFromStoreSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShipFromStoreSlotStore() ShipFromStoreSlotStore {
	return &MemoryShipFromStoreSlotStore{Items: map[string]*ShipFromStoreSlot{}, Order: []string{}}
}

// CachedShipFromStoreSlotStore serves reads from a short-lived cache in front of another store.
type CachedShipFromStoreSlotStore struct {
	Inner  ShipFromStoreSlotStore
	Cache  *cache.TTLCache[*ShipFromStoreSlot]
	Hits   int
	Misses int
}

var _ ShipFromStoreSlotStore = (*CachedShipFromStoreSlotStore)(nil)

func (c *CachedShipFromStoreSlotStore) Find(code string) (*ShipFromStoreSlot, bool) {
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

func (c *CachedShipFromStoreSlotStore) Save(item *ShipFromStoreSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShipFromStoreSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShipFromStoreSlotStore) List() []*ShipFromStoreSlot {
	return c.Inner.List()
}

func NewCachedShipFromStoreSlotStore(inner ShipFromStoreSlotStore, ttl int, clockValue clock.Clock) ShipFromStoreSlotStore {
	return &CachedShipFromStoreSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShipFromStoreSlot](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShipFromStoreSlotQuery selects ship from store slots. Empty fields match all.
type ShipFromStoreSlotQuery struct {
	Name      string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (s *ShipFromStoreSlotQuery) Matches(item *ShipFromStoreSlot) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Weight < s.MinWeight {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShipFromStoreSlotQuery) Apply(items []*ShipFromStoreSlot) []*ShipFromStoreSlot {
	matched := collections.Filter(items, func(candidate *ShipFromStoreSlot) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShipFromStoreSlots(store ShipFromStoreSlotStore, query *ShipFromStoreSlotQuery) []*ShipFromStoreSlot {
	return query.Apply(store.List())
}

// ShipFromStoreSlotView how screens and exports show a ship from store slot.
type ShipFromStoreSlotView struct {
	Code         string
	Name         string
	ScoreText    string
	Label        string
	QuantityText string
	Attempts     string
	Weight       string
	MarginRate   string
	ApprovedText string
	StatusLabel  string
}

func ToShipFromStoreSlotView(item *ShipFromStoreSlot) *ShipFromStoreSlotView {
	return &ShipFromStoreSlotView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 120),
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		Label:        item.Label,
		QuantityText: strconv.Itoa(item.Quantity),
		Attempts:     strconv.Itoa(item.Attempts),
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToShipFromStoreSlotViews(items []*ShipFromStoreSlot) []*ShipFromStoreSlotView {
	views := []*ShipFromStoreSlotView{}
	for _, item := range items {
		views = append(views, ToShipFromStoreSlotView(item))
	}
	return views
}

func SumShipFromStoreSlotView(view *ShipFromStoreSlotView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return parsedScore + float64(parsedQuantity) + float64(parsedAttempts), nil
}

// ShipFromStoreSlotManager moves ship from store slots through their life cycle and keeps a journal of what
// it did.
type ShipFromStoreSlotManager struct {
	Store     ShipFromStoreSlotStore
	Validator *ShipFromStoreSlotValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ShipFromStoreSlotManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShipFromStoreSlotManager) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store slot %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShipFromStoreSlotStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (s *ShipFromStoreSlotManager) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store slot %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShipFromStoreSlotStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (s *ShipFromStoreSlotManager) Audit(cutoff int) int {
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

func NewShipFromStoreSlotManager(store ShipFromStoreSlotStore, clockValue clock.Clock) *ShipFromStoreSlotManager {
	return &ShipFromStoreSlotManager{
		Store:     store,
		Validator: DefaultShipFromStoreSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeShipFromStoreSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeShipFromStoreSlotCode puts a ship from store slot code in its canonical SFSS- form.
func NormalizeShipFromStoreSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SFSS-") {
		return clean
	}
	return fmt.Sprintf("SFSS-%v", strings.ReplaceAll(clean, " ", "-"))
}
