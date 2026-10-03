package agreement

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

// HandoverNoticeStatus where a handover notice is in its life cycle.
type HandoverNoticeStatus string

const (
	HandoverNoticeStatusProposed  HandoverNoticeStatus = "proposed"
	HandoverNoticeStatusApproved  HandoverNoticeStatus = "approved"
	HandoverNoticeStatusRejected  HandoverNoticeStatus = "rejected"
	HandoverNoticeStatusWithdrawn HandoverNoticeStatus = "withdrawn"
)

// HandoverNotice is a handover notice. Its code is unique within a tenant.
type HandoverNotice struct {
	Code            string
	Name            string
	DurationMinutes int
	LeadTimeDays    int
	Country         string
	Minimum         float64
	PromoCode       string
	TaxCode         string
	DiscountRate    float64
	Archived        bool
	FloorValue      float64
	Status          HandoverNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverNotice) IsTerminal() bool {
	switch h.Status {
	case HandoverNoticeStatusWithdrawn:
		return true
	}
	return false
}

func (h *HandoverNotice) CanMoveTo(next HandoverNoticeStatus) bool {
	switch h.Status {
	case HandoverNoticeStatusProposed:
		switch next {
		case HandoverNoticeStatusApproved:
			return true
		}
		return false
	case HandoverNoticeStatusApproved:
		return next == HandoverNoticeStatusRejected || next == HandoverNoticeStatusWithdrawn
	case HandoverNoticeStatusRejected:
		switch next {
		case HandoverNoticeStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverNotice) MoveTo(next HandoverNoticeStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover notice %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoverNotice) Label() string {
	return fmt.Sprintf("%v %v", "handover notice", h.Code)
}

func (h *HandoverNotice) ProjectedExposure() float64 {
	return math.Round((float64(h.LeadTimeDays)-h.FloorValue)*100) / 100
}

func (h *HandoverNotice) Copy() *HandoverNotice {
	return &HandoverNotice{
		Code:            h.Code,
		Name:            h.Name,
		DurationMinutes: h.DurationMinutes,
		LeadTimeDays:    h.LeadTimeDays,
		Country:         h.Country,
		Minimum:         h.Minimum,
		PromoCode:       h.PromoCode,
		TaxCode:         h.TaxCode,
		DiscountRate:    h.DiscountRate,
		Archived:        h.Archived,
		FloorValue:      h.FloorValue,
		Status:          h.Status,
	}
}

func (h *HandoverNotice) GroupKey() string {
	return text.Normalize(h.Country)
}

// NewHandoverNotice starts a handover notice in status proposed.
func NewHandoverNotice(code string, name string) *HandoverNotice {
	return &HandoverNotice{
		Code:            code,
		Name:            name,
		DurationMinutes: 0,
		LeadTimeDays:    0,
		Country:         "",
		Minimum:         0.0,
		PromoCode:       "",
		TaxCode:         "",
		DiscountRate:    0.0,
		Archived:        false,
		FloorValue:      0.0,
		Status:          HandoverNoticeStatusProposed,
	}
}

// HandoverNoticeRule is a rule a handover notice must pass. Check returns its problems, or none.
type HandoverNoticeRule interface {
	Check(item *HandoverNotice) []string
}

type HandoverNoticeRequiredPromoCodeRule struct {
	Message string
}

var _ HandoverNoticeRule = (*HandoverNoticeRequiredPromoCodeRule)(nil)

func (h *HandoverNoticeRequiredPromoCodeRule) Check(item *HandoverNotice) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverNoticeAllowedPromoCodeRule struct {
	Allowed []string
}

var _ HandoverNoticeRule = (*HandoverNoticeAllowedPromoCodeRule)(nil)

func (h *HandoverNoticeAllowedPromoCodeRule) Check(item *HandoverNotice) []string {
	if len(h.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(h.Allowed, text.Normalize(item.PromoCode)) {
		return []string{fmt.Sprintf("promo code %v is blocked", item.PromoCode)}
	}
	return []string{}
}

type HandoverNoticeDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ HandoverNoticeRule = (*HandoverNoticeDiscountRateRangeRule)(nil)

func (h *HandoverNoticeDiscountRateRangeRule) Check(item *HandoverNotice) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, h.Max))
	}
	return problems
}

type HandoverNoticeDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ HandoverNoticeRule = (*HandoverNoticeDurationMinutesRangeRule)(nil)

func (h *HandoverNoticeDurationMinutesRangeRule) Check(item *HandoverNotice) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, h.Max))
	}
	return problems
}

type HandoverNoticeNameLengthRule struct {
	MaxLength int
}

var _ HandoverNoticeRule = (*HandoverNoticeNameLengthRule)(nil)

func (h *HandoverNoticeNameLengthRule) Check(item *HandoverNotice) []string {
	size := len(item.Name)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverNoticeLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ HandoverNoticeRule = (*HandoverNoticeLeadTimeDaysRangeRule)(nil)

func (h *HandoverNoticeLeadTimeDaysRangeRule) Check(item *HandoverNotice) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, h.Max))
	}
	return problems
}

// HandoverNoticeValidator runs every rule of a handover notice.
type HandoverNoticeValidator struct {
	Rules []HandoverNoticeRule
}

func (h *HandoverNoticeValidator) Validate(item *HandoverNotice) []string {
	problems := []string{}
	for _, rule := range h.Rules {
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

func (h *HandoverNoticeValidator) RequireValid(item *HandoverNotice) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverNoticeValidator) ValidateAll(items []*HandoverNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverNoticeValidator() *HandoverNoticeValidator {
	return &HandoverNoticeValidator{
		Rules: []HandoverNoticeRule{
			&HandoverNoticeRequiredPromoCodeRule{Message: "handover notice needs a value"},
			&HandoverNoticeAllowedPromoCodeRule{Allowed: []string{}},
			&HandoverNoticeDiscountRateRangeRule{Min: 4.7, Max: 2993.2},
			&HandoverNoticeDurationMinutesRangeRule{Min: 16, Max: 86400},
			&HandoverNoticeNameLengthRule{MaxLength: 16},
			&HandoverNoticeLeadTimeDaysRangeRule{Min: 16, Max: 255},
		},
	}
}

// HandoverNoticeStore keeps handover notices by code.
type HandoverNoticeStore interface {
	Find(code string) (*HandoverNotice, bool)
	Save(item *HandoverNotice)
	Remove(code string) bool
	List() []*HandoverNotice
}

// MemoryHandoverNoticeStore keeps records in memory, in the order they were first saved.
type MemoryHandoverNoticeStore struct {
	Items map[string]*HandoverNotice
	Order []string
}

var _ HandoverNoticeStore = (*MemoryHandoverNoticeStore)(nil)

func (m *MemoryHandoverNoticeStore) Find(code string) (*HandoverNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoverNoticeStore) Save(item *HandoverNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoverNoticeStore) Remove(code string) bool {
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

func (m *MemoryHandoverNoticeStore) List() []*HandoverNotice {
	out := []*HandoverNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoverNoticeStore() HandoverNoticeStore {
	return &MemoryHandoverNoticeStore{Items: map[string]*HandoverNotice{}, Order: []string{}}
}

// CachedHandoverNoticeStore serves reads from a short-lived cache in front of another store.
type CachedHandoverNoticeStore struct {
	Inner  HandoverNoticeStore
	Cache  *cache.TTLCache[*HandoverNotice]
	Hits   int
	Misses int
}

var _ HandoverNoticeStore = (*CachedHandoverNoticeStore)(nil)

func (c *CachedHandoverNoticeStore) Find(code string) (*HandoverNotice, bool) {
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

func (c *CachedHandoverNoticeStore) Save(item *HandoverNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoverNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoverNoticeStore) List() []*HandoverNotice {
	return c.Inner.List()
}

func NewCachedHandoverNoticeStore(inner HandoverNoticeStore, ttl int, clockValue clock.Clock) HandoverNoticeStore {
	return &CachedHandoverNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoverNotice](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoverNoticeQuery selects handover notices. Empty fields match all.
type HandoverNoticeQuery struct {
	Country       string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (h *HandoverNoticeQuery) Matches(item *HandoverNotice) bool {
	if h.Country != "" && text.Normalize(item.Country) != text.Normalize(h.Country) {
		return false
	}
	if item.FloorValue < h.MinFloorValue {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoverNoticeQuery) Apply(items []*HandoverNotice) []*HandoverNotice {
	matched := collections.Filter(items, func(candidate *HandoverNotice) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoverNotices(store HandoverNoticeStore, query *HandoverNoticeQuery) []*HandoverNotice {
	return query.Apply(store.List())
}

// HandoverNoticeService moves handover notices through their life cycle and keeps a journal of what it did.
type HandoverNoticeService struct {
	Store     HandoverNoticeStore
	Validator *HandoverNoticeValidator
	Clock     clock.Clock
	Journal   []string
}

func (h *HandoverNoticeService) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoverNoticeService) Open(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover notice %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoverNoticeStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (h *HandoverNoticeService) Settle(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover notice %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoverNoticeStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (h *HandoverNoticeService) Scan(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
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

func NewHandoverNoticeService(store HandoverNoticeStore, clockValue clock.Clock) *HandoverNoticeService {
	return &HandoverNoticeService{
		Store:     store,
		Validator: DefaultHandoverNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyHandoverNotice names the band a handover notice score falls in.
func ClassifyHandoverNotice(score float64) string {
	if score < 38.9 {
		return "high"
	}
	if score < 47.2 {
		return "low"
	}
	if score < 51.4 {
		return "elevated"
	}
	return "ok"
}

func HandoverNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func HandoverNoticeSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
