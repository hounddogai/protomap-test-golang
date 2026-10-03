// Package reservation holds the transfer reservation records of replenishment's transfer work, and the rules,
// stores, and calculations around them.
package reservation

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

// TransferReservationStatus where a transfer reservation is in its life cycle.
type TransferReservationStatus string

const (
	TransferReservationStatusOpen     TransferReservationStatus = "open"
	TransferReservationStatusInReview TransferReservationStatus = "in_review"
	TransferReservationStatusResolved TransferReservationStatus = "resolved"
	TransferReservationStatusReopened TransferReservationStatus = "reopened"
	TransferReservationStatusArchived TransferReservationStatus = "archived"
)

// TransferReservation is a transfer reservation. Its code is unique within a tenant.
type TransferReservation struct {
	Code       string
	Label      string
	Approved   bool
	MarginRate float64
	FloorValue float64
	Attributes map[string]string
	StoreID    string
	Score      float64
	Source     string
	Rate       float64
	Status     TransferReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tr *TransferReservation) IsTerminal() bool {
	switch tr.Status {
	case TransferReservationStatusArchived:
		return true
	}
	return false
}

func (tr *TransferReservation) CanMoveTo(next TransferReservationStatus) bool {
	switch tr.Status {
	case TransferReservationStatusOpen:
		return next == TransferReservationStatusResolved
	case TransferReservationStatusInReview:
		return next == TransferReservationStatusResolved || next == TransferReservationStatusReopened
	case TransferReservationStatusResolved:
		switch next {
		case TransferReservationStatusReopened, TransferReservationStatusArchived:
			return true
		}
		return false
	case TransferReservationStatusReopened:
		switch next {
		case TransferReservationStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (tr *TransferReservation) MoveTo(next TransferReservationStatus) error {
	if !tr.CanMoveTo(next) {
		return fmt.Errorf("transfer reservation %v cannot move from %v to %v", tr.Code, tr.Status, next)
	}
	tr.Status = next
	return nil
}

func (tr *TransferReservation) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "transfer reservation", tr.Code)
}

func (tr *TransferReservation) Attribute(key string, fallback string) string {
	found, ok := tr.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (tr *TransferReservation) WeightedValue() float64 {
	return math.Round(tr.Rate*tr.MarginRate*100) / 100
}

func (tr *TransferReservation) Copy() *TransferReservation {
	return &TransferReservation{
		Code:       tr.Code,
		Label:      tr.Label,
		Approved:   tr.Approved,
		MarginRate: tr.MarginRate,
		FloorValue: tr.FloorValue,
		Attributes: tr.Attributes,
		StoreID:    tr.StoreID,
		Score:      tr.Score,
		Source:     tr.Source,
		Rate:       tr.Rate,
		Status:     tr.Status,
	}
}

func (tr *TransferReservation) GroupKey() string {
	return text.Normalize(tr.Source)
}

// NewTransferReservation starts a transfer reservation in status open.
func NewTransferReservation(code string, label string) *TransferReservation {
	return &TransferReservation{
		Code:       code,
		Label:      label,
		Approved:   false,
		MarginRate: 0.0,
		FloorValue: 0.0,
		Attributes: map[string]string{},
		StoreID:    "",
		Score:      0.0,
		Source:     "",
		Rate:       0.0,
		Status:     TransferReservationStatusOpen,
	}
}

// TransferReservationRule is a rule a transfer reservation must pass. Check returns its problems, or none.
type TransferReservationRule interface {
	Check(item *TransferReservation) []string
}

type TransferReservationStoreIDLengthRule struct {
	MaxLength int
}

var _ TransferReservationRule = (*TransferReservationStoreIDLengthRule)(nil)

func (trsilr *TransferReservationStoreIDLengthRule) Check(item *TransferReservation) []string {
	size := len(item.StoreID)
	if size > trsilr.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, trsilr.MaxLength)}
	}
	return []string{}
}

type TransferReservationAllowedStoreIDRule struct {
	Allowed []string
}

var _ TransferReservationRule = (*TransferReservationAllowedStoreIDRule)(nil)

func (trasir *TransferReservationAllowedStoreIDRule) Check(item *TransferReservation) []string {
	if len(trasir.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(trasir.Allowed, text.Normalize(item.StoreID)) {
		return []string{fmt.Sprintf("store id %v is duplicated", item.StoreID)}
	}
	return []string{}
}

type TransferReservationApprovedGuardRule struct {
	Limit float64
}

var _ TransferReservationRule = (*TransferReservationApprovedGuardRule)(nil)

func (tragr *TransferReservationApprovedGuardRule) Check(item *TransferReservation) []string {
	if item.Approved && item.MarginRate > tragr.Limit {
		return []string{fmt.Sprintf("margin rate %v exceeds %v while approved", item.MarginRate, tragr.Limit)}
	}
	return []string{}
}

type TransferReservationMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ TransferReservationRule = (*TransferReservationMarginRateRangeRule)(nil)

func (trmrrr *TransferReservationMarginRateRangeRule) Check(item *TransferReservation) []string {
	value := item.MarginRate
	problems := []string{}
	if value < trmrrr.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, trmrrr.Min))
	}
	if value > trmrrr.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, trmrrr.Max))
	}
	return problems
}

type TransferReservationRateRangeRule struct {
	Min float64
	Max float64
}

var _ TransferReservationRule = (*TransferReservationRateRangeRule)(nil)

func (trrrr *TransferReservationRateRangeRule) Check(item *TransferReservation) []string {
	value := item.Rate
	if value < trrrr.Min || value > trrrr.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, trrrr.Min, trrrr.Max)}
	}
	return []string{}
}

type TransferReservationRequiredSourceRule struct {
	Message string
}

var _ TransferReservationRule = (*TransferReservationRequiredSourceRule)(nil)

func (trrsr *TransferReservationRequiredSourceRule) Check(item *TransferReservation) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{trrsr.Message}
	}
	return []string{}
}

// TransferReservationValidator runs every rule of a transfer reservation.
type TransferReservationValidator struct {
	Rules []TransferReservationRule
}

func (trv *TransferReservationValidator) Validate(item *TransferReservation) []string {
	problems := []string{}
	for _, rule := range trv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (trv *TransferReservationValidator) RequireValid(item *TransferReservation) error {
	problems := trv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (trv *TransferReservationValidator) ValidateAll(items []*TransferReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := trv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferReservationValidator() *TransferReservationValidator {
	return &TransferReservationValidator{
		Rules: []TransferReservationRule{
			&TransferReservationStoreIDLengthRule{MaxLength: 3600},
			&TransferReservationAllowedStoreIDRule{Allowed: []string{"manual"}},
			&TransferReservationApprovedGuardRule{Limit: 4.4},
			&TransferReservationMarginRateRangeRule{Min: 1.4, Max: 1145.3},
			&TransferReservationRateRangeRule{Min: 4.5, Max: 348.9},
			&TransferReservationRequiredSourceRule{Message: "transfer reservation needs this field"},
		},
	}
}

// TransferReservationStore keeps transfer reservations by code.
type TransferReservationStore interface {
	Find(code string) (*TransferReservation, bool)
	Save(item *TransferReservation)
	Remove(code string) bool
	List() []*TransferReservation
}

// MemoryTransferReservationStore keeps records in memory, in the order they were first saved.
type MemoryTransferReservationStore struct {
	Items map[string]*TransferReservation
	Order []string
}

var _ TransferReservationStore = (*MemoryTransferReservationStore)(nil)

func (m *MemoryTransferReservationStore) Find(code string) (*TransferReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferReservationStore) Save(item *TransferReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferReservationStore) Remove(code string) bool {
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

func (m *MemoryTransferReservationStore) List() []*TransferReservation {
	out := []*TransferReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferReservationStore() TransferReservationStore {
	return &MemoryTransferReservationStore{Items: map[string]*TransferReservation{}, Order: []string{}}
}

// CachedTransferReservationStore serves reads from a short-lived cache in front of another store.
type CachedTransferReservationStore struct {
	Inner  TransferReservationStore
	Cache  *cache.TTLCache[*TransferReservation]
	Hits   int
	Misses int
}

var _ TransferReservationStore = (*CachedTransferReservationStore)(nil)

func (c *CachedTransferReservationStore) Find(code string) (*TransferReservation, bool) {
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

func (c *CachedTransferReservationStore) Save(item *TransferReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferReservationStore) List() []*TransferReservation {
	return c.Inner.List()
}

func NewCachedTransferReservationStore(inner TransferReservationStore, ttl int, clockValue clock.Clock) TransferReservationStore {
	return &CachedTransferReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferReservation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferReservationQuery selects transfer reservations. Empty fields match all.
type TransferReservationQuery struct {
	Source        string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (trq *TransferReservationQuery) Matches(item *TransferReservation) bool {
	if trq.Source != "" && text.Normalize(item.Source) != text.Normalize(trq.Source) {
		return false
	}
	if item.FloorValue < trq.MinFloorValue {
		return false
	}
	if len(trq.Statuses) > 0 && !slices.Contains(trq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (trq *TransferReservationQuery) Apply(items []*TransferReservation) []*TransferReservation {
	matched := collections.Filter(items, func(candidate *TransferReservation) bool { return trq.Matches(candidate) })
	if trq.Limit > 0 && len(matched) > trq.Limit {
		return collections.Take(matched, trq.Limit)
	}
	return matched
}

func FindTransferReservations(store TransferReservationStore, query *TransferReservationQuery) []*TransferReservation {
	return query.Apply(store.List())
}

// TransferReservationService moves transfer reservations through their life cycle and keeps a journal of what
// it did.
type TransferReservationService struct {
	Store     TransferReservationStore
	Validator *TransferReservationValidator
	Clock     clock.Clock
	Journal   []string
}

func (trs *TransferReservationService) note(message string) {
	trs.Journal = append(trs.Journal, fmt.Sprintf("%v %v", trs.Clock.Now(), message))
}

func (trs *TransferReservationService) Submit(code string) error {
	item, ok := trs.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer reservation %v not found", code)
	}
	if err := trs.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TransferReservationStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	trs.Store.Save(item)
	trs.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (trs *TransferReservationService) Retire(code string, reason string) error {
	item, ok := trs.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer reservation %v not found", code)
	}
	if item.IsTerminal() {
		trs.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TransferReservationStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	trs.Store.Save(item)
	trs.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (trs *TransferReservationService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range trs.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := trs.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		trs.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTransferReservationService(store TransferReservationStore, clockValue clock.Clock) *TransferReservationService {
	return &TransferReservationService{
		Store:     store,
		Validator: DefaultTransferReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyTransferReservation names the band a transfer reservation score falls in.
func ClassifyTransferReservation(score float64) string {
	if score < 44.8 {
		return "elevated"
	}
	if score < 53.9 {
		return "watch"
	}
	if score < 62.9 {
		return "low"
	}
	if score < 83.1 {
		return "high"
	}
	return "critical"
}

func MergeTransferReservationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func TransferReservationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.33
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
