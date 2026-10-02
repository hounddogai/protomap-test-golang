package rule

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffAgreementStatus where a handoff agreement is in its life cycle.
type HandoffAgreementStatus string

const (
	HandoffAgreementStatusOpen     HandoffAgreementStatus = "open"
	HandoffAgreementStatusInReview HandoffAgreementStatus = "in_review"
	HandoffAgreementStatusResolved HandoffAgreementStatus = "resolved"
	HandoffAgreementStatusReopened HandoffAgreementStatus = "reopened"
	HandoffAgreementStatusArchived HandoffAgreementStatus = "archived"
)

// HandoffAgreement is a handoff agreement. Its code is unique within a tenant.
type HandoffAgreement struct {
	Code       string
	Label      string
	Margin     float64
	BasketSize int
	Retries    int
	Version    int
	Checksum   string
	ExpiresAt  int
	Status     HandoffAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffAgreement) IsTerminal() bool {
	switch h.Status {
	case HandoffAgreementStatusArchived:
		return true
	}
	return false
}

func (h *HandoffAgreement) CanMoveTo(next HandoffAgreementStatus) bool {
	switch h.Status {
	case HandoffAgreementStatusOpen:
		return next == HandoffAgreementStatusInReview
	case HandoffAgreementStatusInReview:
		return next == HandoffAgreementStatusReopened || next == HandoffAgreementStatusArchived
	case HandoffAgreementStatusResolved:
		switch next {
		case HandoffAgreementStatusReopened:
			return true
		}
		return false
	case HandoffAgreementStatusReopened:
		return next == HandoffAgreementStatusArchived
	}
	return false
}

func (h *HandoffAgreement) MoveTo(next HandoffAgreementStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff agreement %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.ExpiresAt = int(time.Now().Unix())
	h.Version += 1
	return nil
}

func (h *HandoffAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "handoff agreement", h.Code)
}

func (h *HandoffAgreement) ProjectedVolume() float64 {
	return math.Round((float64(h.BasketSize)-float64(h.Version))*100) / 100
}

func (h *HandoffAgreement) Copy() *HandoffAgreement {
	return &HandoffAgreement{
		Code:       h.Code,
		Label:      h.Label,
		Margin:     h.Margin,
		BasketSize: h.BasketSize,
		Retries:    h.Retries,
		Version:    h.Version,
		Checksum:   h.Checksum,
		ExpiresAt:  h.ExpiresAt,
		Status:     h.Status,
	}
}

func (h *HandoffAgreement) GroupKey() string {
	return text.Normalize(h.Label)
}

// NewHandoffAgreement starts a handoff agreement in status open.
func NewHandoffAgreement(code string, label string) *HandoffAgreement {
	return &HandoffAgreement{
		Code:       code,
		Label:      label,
		Margin:     0.0,
		BasketSize: 0,
		Retries:    0,
		Version:    0,
		Checksum:   "",
		ExpiresAt:  0,
		Status:     HandoffAgreementStatusOpen,
	}
}

// HandoffAgreementRule is a rule a handoff agreement must pass. Check returns its problems, or none.
type HandoffAgreementRule interface {
	Check(item *HandoffAgreement) []string
}

type HandoffAgreementVersionRangeRule struct {
	Min int
	Max int
}

var _ HandoffAgreementRule = (*HandoffAgreementVersionRangeRule)(nil)

func (h *HandoffAgreementVersionRangeRule) Check(item *HandoffAgreement) []string {
	value := item.Version
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, h.Max))
	}
	return problems
}

type HandoffAgreementChecksumLengthRule struct {
	MaxLength int
}

var _ HandoffAgreementRule = (*HandoffAgreementChecksumLengthRule)(nil)

func (h *HandoffAgreementChecksumLengthRule) Check(item *HandoffAgreement) []string {
	size := len(item.Checksum)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffAgreementBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ HandoffAgreementRule = (*HandoffAgreementBasketSizeRangeRule)(nil)

func (h *HandoffAgreementBasketSizeRangeRule) Check(item *HandoffAgreement) []string {
	value := item.BasketSize
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, h.Max))
	}
	return problems
}

type HandoffAgreementRequiredChecksumRule struct {
	Message string
}

var _ HandoffAgreementRule = (*HandoffAgreementRequiredChecksumRule)(nil)

func (h *HandoffAgreementRequiredChecksumRule) Check(item *HandoffAgreement) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffAgreementRetriesRangeRule struct {
	Min int
	Max int
}

var _ HandoffAgreementRule = (*HandoffAgreementRetriesRangeRule)(nil)

func (h *HandoffAgreementRetriesRangeRule) Check(item *HandoffAgreement) []string {
	value := item.Retries
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

// HandoffAgreementValidator runs every rule of a handoff agreement.
type HandoffAgreementValidator struct {
	Rules []HandoffAgreementRule
}

func (h *HandoffAgreementValidator) Validate(item *HandoffAgreement) []string {
	problems := []string{}
	for _, ruleValue := range h.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoffAgreementValidator) RequireValid(item *HandoffAgreement) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffAgreementValidator) ValidateAll(items []*HandoffAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffAgreementValidator() *HandoffAgreementValidator {
	return &HandoffAgreementValidator{
		Rules: []HandoffAgreementRule{
			&HandoffAgreementVersionRangeRule{Min: 120, Max: 255},
			&HandoffAgreementChecksumLengthRule{MaxLength: 255},
			&HandoffAgreementBasketSizeRangeRule{Min: 16, Max: 1000},
			&HandoffAgreementRequiredChecksumRule{Message: "handoff agreement needs an entry"},
			&HandoffAgreementRetriesRangeRule{Min: 64, Max: 255},
		},
	}
}

// HandoffAgreementStore keeps handoff agreements by code.
type HandoffAgreementStore interface {
	Find(code string) (*HandoffAgreement, bool)
	Save(item *HandoffAgreement)
	Remove(code string) bool
	List() []*HandoffAgreement
}

// MemoryHandoffAgreementStore keeps records in memory, in the order they were first saved.
type MemoryHandoffAgreementStore struct {
	Items map[string]*HandoffAgreement
	Order []string
}

var _ HandoffAgreementStore = (*MemoryHandoffAgreementStore)(nil)

func (m *MemoryHandoffAgreementStore) Find(code string) (*HandoffAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffAgreementStore) Save(item *HandoffAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffAgreementStore) Remove(code string) bool {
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

func (m *MemoryHandoffAgreementStore) List() []*HandoffAgreement {
	out := []*HandoffAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffAgreementStore() HandoffAgreementStore {
	return &MemoryHandoffAgreementStore{Items: map[string]*HandoffAgreement{}, Order: []string{}}
}

// CachedHandoffAgreementStore serves reads from a short-lived cache in front of another store.
type CachedHandoffAgreementStore struct {
	Inner  HandoffAgreementStore
	Cache  *cache.TTLCache[*HandoffAgreement]
	Hits   int
	Misses int
}

var _ HandoffAgreementStore = (*CachedHandoffAgreementStore)(nil)

func (c *CachedHandoffAgreementStore) Find(code string) (*HandoffAgreement, bool) {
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

func (c *CachedHandoffAgreementStore) Save(item *HandoffAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffAgreementStore) List() []*HandoffAgreement {
	return c.Inner.List()
}

func NewCachedHandoffAgreementStore(inner HandoffAgreementStore, ttl int, clockValue clock.Clock) HandoffAgreementStore {
	return &CachedHandoffAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffAgreement](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffAgreementQuery selects handoff agreements. Empty fields match all.
type HandoffAgreementQuery struct {
	Label      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (h *HandoffAgreementQuery) Matches(item *HandoffAgreement) bool {
	if h.Label != "" && text.Normalize(item.Label) != text.Normalize(h.Label) {
		return false
	}
	if item.Retries < h.MinRetries {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffAgreementQuery) Apply(items []*HandoffAgreement) []*HandoffAgreement {
	matched := collections.Filter(items, func(candidate *HandoffAgreement) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffAgreements(store HandoffAgreementStore, query *HandoffAgreementQuery) []*HandoffAgreement {
	return query.Apply(store.List())
}

// HandoffAgreementManager moves handoff agreements through their life cycle and keeps a journal of what it
// did.
type HandoffAgreementManager struct {
	Store     HandoffAgreementStore
	Validator *HandoffAgreementValidator
	Clock     clock.Clock
	Journal   []string
}

func (h *HandoffAgreementManager) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoffAgreementManager) Start(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff agreement %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoffAgreementStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (h *HandoffAgreementManager) Complete(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff agreement %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoffAgreementStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (h *HandoffAgreementManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := h.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		h.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewHandoffAgreementManager(store HandoffAgreementStore, clockValue clock.Clock) *HandoffAgreementManager {
	return &HandoffAgreementManager{
		Store:     store,
		Validator: DefaultHandoffAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeHandoffAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyHandoffAgreement names the band a handoff agreement score falls in.
func ClassifyHandoffAgreement(score float64) string {
	if score < 54.4 {
		return "low"
	}
	if score < 65.3 {
		return "elevated"
	}
	if score < 76.5 {
		return "ok"
	}
	if score < 96.3 {
		return "high"
	}
	return "minimal"
}

// HandoffAgreementBudgetFit counts how many amounts fit in a budget of 4620.0, in order.
func HandoffAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 4620.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func HandoffAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
