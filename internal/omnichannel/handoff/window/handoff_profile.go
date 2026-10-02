package window

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffProfileStatus where a handoff profile is in its life cycle.
type HandoffProfileStatus string

const (
	HandoffProfileStatusDraft     HandoffProfileStatus = "draft"
	HandoffProfileStatusPending   HandoffProfileStatus = "pending"
	HandoffProfileStatusActive    HandoffProfileStatus = "active"
	HandoffProfileStatusSuspended HandoffProfileStatus = "suspended"
	HandoffProfileStatusClosed    HandoffProfileStatus = "closed"
)

// HandoffProfile is one handoff profile, with what the planners need to act on it.
type HandoffProfile struct {
	Code         string
	Label        string
	Weight       float64
	Currency     string
	Region       string
	DiscountRate float64
	Status       HandoffProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffProfile) IsTerminal() bool {
	switch h.Status {
	case HandoffProfileStatusClosed:
		return true
	}
	return false
}

func (h *HandoffProfile) CanMoveTo(next HandoffProfileStatus) bool {
	switch h.Status {
	case HandoffProfileStatusDraft:
		switch next {
		case HandoffProfileStatusActive:
			return true
		}
		return false
	case HandoffProfileStatusPending:
		return next == HandoffProfileStatusClosed
	case HandoffProfileStatusActive:
		switch next {
		case HandoffProfileStatusSuspended, HandoffProfileStatusClosed:
			return true
		}
		return false
	case HandoffProfileStatusSuspended:
		switch next {
		case HandoffProfileStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffProfile) MoveTo(next HandoffProfileStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff profile %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoffProfile) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", h.Code, h.Label)
}

func (h *HandoffProfile) WeightedTotal() float64 {
	return math.Round(h.Weight*h.DiscountRate*100) / 100
}

func (h *HandoffProfile) Copy() *HandoffProfile {
	return &HandoffProfile{
		Code:         h.Code,
		Label:        h.Label,
		Weight:       h.Weight,
		Currency:     h.Currency,
		Region:       h.Region,
		DiscountRate: h.DiscountRate,
		Status:       h.Status,
	}
}

func (h *HandoffProfile) GroupKey() string {
	return text.Normalize(h.Region)
}

// NewHandoffProfile starts a handoff profile in status draft.
func NewHandoffProfile(code string, label string) *HandoffProfile {
	return &HandoffProfile{
		Code:         code,
		Label:        label,
		Weight:       0.0,
		Currency:     "",
		Region:       "",
		DiscountRate: 0.0,
		Status:       HandoffProfileStatusDraft,
	}
}

// HandoffProfileRule is a rule a handoff profile must pass. Check returns its problems, or none.
type HandoffProfileRule interface {
	Check(item *HandoffProfile) []string
}

type HandoffProfileRequiredLabelRule struct {
	Message string
}

var _ HandoffProfileRule = (*HandoffProfileRequiredLabelRule)(nil)

func (h *HandoffProfileRequiredLabelRule) Check(item *HandoffProfile) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffProfileCurrencyLengthRule struct {
	MaxLength int
}

var _ HandoffProfileRule = (*HandoffProfileCurrencyLengthRule)(nil)

func (h *HandoffProfileCurrencyLengthRule) Check(item *HandoffProfile) []string {
	size := len(item.Currency)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffProfileCodeLengthRule struct {
	MaxLength int
}

var _ HandoffProfileRule = (*HandoffProfileCodeLengthRule)(nil)

func (h *HandoffProfileCodeLengthRule) Check(item *HandoffProfile) []string {
	size := len(item.Code)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

// HandoffProfileValidator runs every rule of a handoff profile.
type HandoffProfileValidator struct {
	Rules []HandoffProfileRule
}

func (h *HandoffProfileValidator) Validate(item *HandoffProfile) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoffProfileValidator) RequireValid(item *HandoffProfile) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffProfileValidator) ValidateAll(items []*HandoffProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffProfileValidator() *HandoffProfileValidator {
	return &HandoffProfileValidator{
		Rules: []HandoffProfileRule{
			&HandoffProfileRequiredLabelRule{Message: "handoff profile needs this field"},
			&HandoffProfileCurrencyLengthRule{MaxLength: 64},
			&HandoffProfileCodeLengthRule{MaxLength: 120},
		},
	}
}

// HandoffProfileStore keeps handoff profiles by code.
type HandoffProfileStore interface {
	Find(code string) (*HandoffProfile, bool)
	Save(item *HandoffProfile)
	Remove(code string) bool
	List() []*HandoffProfile
}

// MemoryHandoffProfileStore keeps records in memory, in the order they were first saved.
type MemoryHandoffProfileStore struct {
	Items map[string]*HandoffProfile
	Order []string
}

var _ HandoffProfileStore = (*MemoryHandoffProfileStore)(nil)

func (m *MemoryHandoffProfileStore) Find(code string) (*HandoffProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffProfileStore) Save(item *HandoffProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffProfileStore) Remove(code string) bool {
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

func (m *MemoryHandoffProfileStore) List() []*HandoffProfile {
	out := []*HandoffProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffProfileStore() HandoffProfileStore {
	return &MemoryHandoffProfileStore{Items: map[string]*HandoffProfile{}, Order: []string{}}
}

// CachedHandoffProfileStore serves reads from a short-lived cache in front of another store.
type CachedHandoffProfileStore struct {
	Inner  HandoffProfileStore
	Cache  *cache.TTLCache[*HandoffProfile]
	Hits   int
	Misses int
}

var _ HandoffProfileStore = (*CachedHandoffProfileStore)(nil)

func (c *CachedHandoffProfileStore) Find(code string) (*HandoffProfile, bool) {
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

func (c *CachedHandoffProfileStore) Save(item *HandoffProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffProfileStore) List() []*HandoffProfile {
	return c.Inner.List()
}

func NewCachedHandoffProfileStore(inner HandoffProfileStore, ttl int, clockValue clock.Clock) HandoffProfileStore {
	return &CachedHandoffProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffProfile](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffProfileQuery selects handoff profiles. Empty fields match all.
type HandoffProfileQuery struct {
	Region    string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (h *HandoffProfileQuery) Matches(item *HandoffProfile) bool {
	if h.Region != "" && text.Normalize(item.Region) != text.Normalize(h.Region) {
		return false
	}
	if item.Weight < h.MinWeight {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffProfileQuery) Apply(items []*HandoffProfile) []*HandoffProfile {
	matched := collections.Filter(items, func(candidate *HandoffProfile) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffProfiles(store HandoffProfileStore, query *HandoffProfileQuery) []*HandoffProfile {
	return query.Apply(store.List())
}

// HandoffProfileView how screens and exports show a handoff profile.
type HandoffProfileView struct {
	Code         string
	LabelText    string
	Weight       string
	Currency     string
	Region       string
	DiscountRate string
	StatusLabel  string
}

func ToHandoffProfileView(item *HandoffProfile) *HandoffProfileView {
	return &HandoffProfileView{
		Code:         text.Truncate(item.Code, 80),
		LabelText:    item.Label,
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Currency:     text.Truncate(item.Currency, 120),
		Region:       item.Region,
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToHandoffProfileViews(items []*HandoffProfile) []*HandoffProfileView {
	views := []*HandoffProfileView{}
	for _, item := range items {
		views = append(views, ToHandoffProfileView(item))
	}
	return views
}

func SumHandoffProfileView(view *HandoffProfileView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return parsedWeight + parsedDiscountRate, nil
}

// HandoffProfileService moves handoff profiles through their life cycle and keeps a journal of what it did.
type HandoffProfileService struct {
	Store     HandoffProfileStore
	Validator *HandoffProfileValidator
	Clock     clock.Clock
	Journal   []string
}

func (h *HandoffProfileService) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoffProfileService) Open(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff profile %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoffProfileStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (h *HandoffProfileService) Close(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff profile %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoffProfileStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (h *HandoffProfileService) ReviewStale(cutoff int) int {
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

func NewHandoffProfileService(store HandoffProfileStore, clockValue clock.Clock) *HandoffProfileService {
	return &HandoffProfileService{
		Store:     store,
		Validator: DefaultHandoffProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func HandoffProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.77
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func HandoffProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeHandoffProfileLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeHandoffProfile runs the default retry policy against a probe that succeeds late.
func ProbeHandoffProfile() int {
	policy := retry.DefaultPolicy("handoff-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
