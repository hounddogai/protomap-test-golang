// Package segment holds the manual promo plan segment records of pricingops's promo plan work, and the rules,
// stores, and calculations around them.
package segment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualPromoPlanSegmentStatus where a manual promo plan segment is in its life cycle.
type ManualPromoPlanSegmentStatus string

const (
	ManualPromoPlanSegmentStatusIdle     ManualPromoPlanSegmentStatus = "idle"
	ManualPromoPlanSegmentStatusWarming  ManualPromoPlanSegmentStatus = "warming"
	ManualPromoPlanSegmentStatusReady    ManualPromoPlanSegmentStatus = "ready"
	ManualPromoPlanSegmentStatusDraining ManualPromoPlanSegmentStatus = "draining"
	ManualPromoPlanSegmentStatusStopped  ManualPromoPlanSegmentStatus = "stopped"
)

// ManualPromoPlanSegment is one manual promo plan segment, with what the planners need to act on it.
type ManualPromoPlanSegment struct {
	Code      string
	Label     string
	Locale    string
	OwnerID   string
	CreatedAt int
	Status    ManualPromoPlanSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualPromoPlanSegment) IsTerminal() bool {
	switch m.Status {
	case ManualPromoPlanSegmentStatusStopped:
		return true
	}
	return false
}

func (m *ManualPromoPlanSegment) CanMoveTo(next ManualPromoPlanSegmentStatus) bool {
	switch m.Status {
	case ManualPromoPlanSegmentStatusIdle:
		return next == ManualPromoPlanSegmentStatusReady || next == ManualPromoPlanSegmentStatusStopped
	case ManualPromoPlanSegmentStatusWarming:
		switch next {
		case ManualPromoPlanSegmentStatusDraining:
			return true
		}
		return false
	case ManualPromoPlanSegmentStatusReady:
		switch next {
		case ManualPromoPlanSegmentStatusDraining:
			return true
		}
		return false
	case ManualPromoPlanSegmentStatusDraining:
		return next == ManualPromoPlanSegmentStatusStopped
	}
	return false
}

func (m *ManualPromoPlanSegment) MoveTo(next ManualPromoPlanSegmentStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual promo plan segment %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.CreatedAt = int(time.Now().Unix())
	return nil
}

func (m *ManualPromoPlanSegment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "manual promo plan segment", m.Code)
}

func (m *ManualPromoPlanSegment) MeasuredValue() float64 {
	return float64(m.CreatedAt)
}

func (m *ManualPromoPlanSegment) Copy() *ManualPromoPlanSegment {
	return &ManualPromoPlanSegment{
		Code:      m.Code,
		Label:     m.Label,
		Locale:    m.Locale,
		OwnerID:   m.OwnerID,
		CreatedAt: m.CreatedAt,
		Status:    m.Status,
	}
}

func (m *ManualPromoPlanSegment) GroupKey() string {
	return text.Normalize(m.Locale)
}

// NewManualPromoPlanSegment starts a manual promo plan segment in status idle.
func NewManualPromoPlanSegment(code string, label string) *ManualPromoPlanSegment {
	return &ManualPromoPlanSegment{
		Code:      code,
		Label:     label,
		Locale:    "",
		OwnerID:   "",
		CreatedAt: 0,
		Status:    ManualPromoPlanSegmentStatusIdle,
	}
}

// ManualPromoPlanSegmentRule is a rule a manual promo plan segment must pass. Check returns its problems, or
// none.
type ManualPromoPlanSegmentRule interface {
	Check(item *ManualPromoPlanSegment) []string
}

type ManualPromoPlanSegmentLabelLengthRule struct {
	MaxLength int
}

var _ ManualPromoPlanSegmentRule = (*ManualPromoPlanSegmentLabelLengthRule)(nil)

func (m *ManualPromoPlanSegmentLabelLengthRule) Check(item *ManualPromoPlanSegment) []string {
	size := len(item.Label)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualPromoPlanSegmentRequiredLocaleRule struct {
	Message string
}

var _ ManualPromoPlanSegmentRule = (*ManualPromoPlanSegmentRequiredLocaleRule)(nil)

func (m *ManualPromoPlanSegmentRequiredLocaleRule) Check(item *ManualPromoPlanSegment) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualPromoPlanSegmentCodePrefixRule struct {
	Prefix string
}

var _ ManualPromoPlanSegmentRule = (*ManualPromoPlanSegmentCodePrefixRule)(nil)

func (m *ManualPromoPlanSegmentCodePrefixRule) Check(item *ManualPromoPlanSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

// ManualPromoPlanSegmentValidator runs every rule of a manual promo plan segment.
type ManualPromoPlanSegmentValidator struct {
	Rules []ManualPromoPlanSegmentRule
}

func (m *ManualPromoPlanSegmentValidator) Validate(item *ManualPromoPlanSegment) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualPromoPlanSegmentValidator) RequireValid(item *ManualPromoPlanSegment) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualPromoPlanSegmentValidator) ValidateAll(items []*ManualPromoPlanSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualPromoPlanSegmentValidator() *ManualPromoPlanSegmentValidator {
	return &ManualPromoPlanSegmentValidator{
		Rules: []ManualPromoPlanSegmentRule{
			&ManualPromoPlanSegmentLabelLengthRule{MaxLength: 86400},
			&ManualPromoPlanSegmentRequiredLocaleRule{Message: "manual promo plan segment needs an entry"},
			&ManualPromoPlanSegmentCodePrefixRule{Prefix: "Q"},
		},
	}
}

// ManualPromoPlanSegmentStore keeps manual promo plan segments by code.
type ManualPromoPlanSegmentStore interface {
	Find(code string) (*ManualPromoPlanSegment, bool)
	Save(item *ManualPromoPlanSegment)
	Remove(code string) bool
	List() []*ManualPromoPlanSegment
}

// MemoryManualPromoPlanSegmentStore keeps records in memory, in the order they were first saved.
type MemoryManualPromoPlanSegmentStore struct {
	Items map[string]*ManualPromoPlanSegment
	Order []string
}

var _ ManualPromoPlanSegmentStore = (*MemoryManualPromoPlanSegmentStore)(nil)

func (m *MemoryManualPromoPlanSegmentStore) Find(code string) (*ManualPromoPlanSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualPromoPlanSegmentStore) Save(item *ManualPromoPlanSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualPromoPlanSegmentStore) Remove(code string) bool {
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

func (m *MemoryManualPromoPlanSegmentStore) List() []*ManualPromoPlanSegment {
	out := []*ManualPromoPlanSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualPromoPlanSegmentStore() ManualPromoPlanSegmentStore {
	return &MemoryManualPromoPlanSegmentStore{Items: map[string]*ManualPromoPlanSegment{}, Order: []string{}}
}

// CachedManualPromoPlanSegmentStore serves reads from a short-lived cache in front of another store.
type CachedManualPromoPlanSegmentStore struct {
	Inner  ManualPromoPlanSegmentStore
	Cache  *cache.TTLCache[*ManualPromoPlanSegment]
	Hits   int
	Misses int
}

var _ ManualPromoPlanSegmentStore = (*CachedManualPromoPlanSegmentStore)(nil)

func (c *CachedManualPromoPlanSegmentStore) Find(code string) (*ManualPromoPlanSegment, bool) {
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

func (c *CachedManualPromoPlanSegmentStore) Save(item *ManualPromoPlanSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualPromoPlanSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualPromoPlanSegmentStore) List() []*ManualPromoPlanSegment {
	return c.Inner.List()
}

func NewCachedManualPromoPlanSegmentStore(inner ManualPromoPlanSegmentStore, ttl int, clockValue clock.Clock) ManualPromoPlanSegmentStore {
	return &CachedManualPromoPlanSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualPromoPlanSegment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualPromoPlanSegmentQuery selects manual promo plan segments. Empty fields match all.
type ManualPromoPlanSegmentQuery struct {
	Locale       string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (m *ManualPromoPlanSegmentQuery) Matches(item *ManualPromoPlanSegment) bool {
	if m.Locale != "" && text.Normalize(item.Locale) != text.Normalize(m.Locale) {
		return false
	}
	if item.CreatedAt < m.MinCreatedAt {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualPromoPlanSegmentQuery) Apply(items []*ManualPromoPlanSegment) []*ManualPromoPlanSegment {
	matched := collections.Filter(items, func(candidate *ManualPromoPlanSegment) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualPromoPlanSegments(store ManualPromoPlanSegmentStore, query *ManualPromoPlanSegmentQuery) []*ManualPromoPlanSegment {
	return query.Apply(store.List())
}

// ManualPromoPlanSegmentView how screens and exports show a manual promo plan segment.
type ManualPromoPlanSegmentView struct {
	Code        string
	LabelText   string
	Locale      string
	OwnerID     string
	CreatedAt   string
	StatusLabel string
}

func ToManualPromoPlanSegmentView(item *ManualPromoPlanSegment) *ManualPromoPlanSegmentView {
	return &ManualPromoPlanSegmentView{
		Code:        item.Code,
		LabelText:   text.Truncate(item.Label, 80),
		Locale:      text.Truncate(item.Locale, 120),
		OwnerID:     item.OwnerID,
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToManualPromoPlanSegmentViews(items []*ManualPromoPlanSegment) []*ManualPromoPlanSegmentView {
	views := []*ManualPromoPlanSegmentView{}
	for _, item := range items {
		views = append(views, ToManualPromoPlanSegmentView(item))
	}
	return views
}

func SumManualPromoPlanSegmentView(view *ManualPromoPlanSegmentView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedCreatedAt), nil
}

func ManualPromoPlanSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.7
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeManualPromoPlanSegment runs the default retry policy against a probe that succeeds late.
func ProbeManualPromoPlanSegment() int {
	policy := retry.DefaultPolicy("manual-promo-plan-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ManualPromoPlanSegmentBudgetFit counts how many amounts fit in a budget of 54822.0, in order.
func ManualPromoPlanSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 54822.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeManualPromoPlanSegmentCode puts a manual promo plan segment code in its canonical MPPS- form.
func NormalizeManualPromoPlanSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MPPS-") {
		return clean
	}
	return fmt.Sprintf("MPPS-%v", strings.ReplaceAll(clean, " ", "-"))
}
