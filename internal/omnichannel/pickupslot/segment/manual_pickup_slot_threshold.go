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

// ManualPickupSlotThresholdStatus where a manual pickup slot threshold is in its life cycle.
type ManualPickupSlotThresholdStatus string

const (
	ManualPickupSlotThresholdStatusOpen     ManualPickupSlotThresholdStatus = "open"
	ManualPickupSlotThresholdStatusInReview ManualPickupSlotThresholdStatus = "in_review"
	ManualPickupSlotThresholdStatusResolved ManualPickupSlotThresholdStatus = "resolved"
	ManualPickupSlotThresholdStatusReopened ManualPickupSlotThresholdStatus = "reopened"
	ManualPickupSlotThresholdStatusArchived ManualPickupSlotThresholdStatus = "archived"
)

// ManualPickupSlotThreshold is a manual pickup slot threshold. Its code is unique within a tenant.
type ManualPickupSlotThreshold struct {
	Code      string
	Name      string
	Attempts  int
	Category  string
	Quantity  int
	UnitPrice float64
	EndsAt    int
	Ceiling   float64
	Version   int
	Threshold float64
	Maximum   float64
	Status    ManualPickupSlotThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualPickupSlotThreshold) IsTerminal() bool {
	switch m.Status {
	case ManualPickupSlotThresholdStatusArchived:
		return true
	}
	return false
}

func (m *ManualPickupSlotThreshold) CanMoveTo(next ManualPickupSlotThresholdStatus) bool {
	switch m.Status {
	case ManualPickupSlotThresholdStatusOpen:
		switch next {
		case ManualPickupSlotThresholdStatusReopened, ManualPickupSlotThresholdStatusArchived:
			return true
		}
		return false
	case ManualPickupSlotThresholdStatusInReview:
		return next == ManualPickupSlotThresholdStatusReopened || next == ManualPickupSlotThresholdStatusArchived
	case ManualPickupSlotThresholdStatusResolved:
		switch next {
		case ManualPickupSlotThresholdStatusArchived:
			return true
		}
		return false
	case ManualPickupSlotThresholdStatusReopened:
		return next == ManualPickupSlotThresholdStatusArchived
	}
	return false
}

func (m *ManualPickupSlotThreshold) MoveTo(next ManualPickupSlotThresholdStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual pickup slot threshold %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.EndsAt = int(time.Now().Unix())
	m.Version += 1
	return nil
}

func (m *ManualPickupSlotThreshold) Label() string {
	return fmt.Sprintf("%v (%v)", m.Code, m.Name)
}

func (m *ManualPickupSlotThreshold) EffectiveValue() float64 {
	return math.Round((m.Ceiling-m.Threshold)*100) / 100
}

func (m *ManualPickupSlotThreshold) Copy() *ManualPickupSlotThreshold {
	return &ManualPickupSlotThreshold{
		Code:      m.Code,
		Name:      m.Name,
		Attempts:  m.Attempts,
		Category:  m.Category,
		Quantity:  m.Quantity,
		UnitPrice: m.UnitPrice,
		EndsAt:    m.EndsAt,
		Ceiling:   m.Ceiling,
		Version:   m.Version,
		Threshold: m.Threshold,
		Maximum:   m.Maximum,
		Status:    m.Status,
	}
}

func (m *ManualPickupSlotThreshold) GroupKey() string {
	return text.Normalize(m.Category)
}

// NewManualPickupSlotThreshold starts a manual pickup slot threshold in status open.
func NewManualPickupSlotThreshold(code string, name string) *ManualPickupSlotThreshold {
	return &ManualPickupSlotThreshold{
		Code:      code,
		Name:      name,
		Attempts:  0,
		Category:  "",
		Quantity:  0,
		UnitPrice: 0.0,
		EndsAt:    0,
		Ceiling:   0.0,
		Version:   0,
		Threshold: 0.0,
		Maximum:   0.0,
		Status:    ManualPickupSlotThresholdStatusOpen,
	}
}

// ManualPickupSlotThresholdRule is a rule a manual pickup slot threshold must pass. Check returns its
// problems, or none.
type ManualPickupSlotThresholdRule interface {
	Check(item *ManualPickupSlotThreshold) []string
}

type ManualPickupSlotThresholdQuantityRangeRule struct {
	Min int
	Max int
}

var _ ManualPickupSlotThresholdRule = (*ManualPickupSlotThresholdQuantityRangeRule)(nil)

func (m *ManualPickupSlotThresholdQuantityRangeRule) Check(item *ManualPickupSlotThreshold) []string {
	value := item.Quantity
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, m.Max))
	}
	return problems
}

type ManualPickupSlotThresholdAttemptsRangeRule struct {
	Min int
	Max int
}

var _ ManualPickupSlotThresholdRule = (*ManualPickupSlotThresholdAttemptsRangeRule)(nil)

func (m *ManualPickupSlotThresholdAttemptsRangeRule) Check(item *ManualPickupSlotThreshold) []string {
	value := item.Attempts
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualPickupSlotThresholdRequiredCategoryRule struct {
	Message string
}

var _ ManualPickupSlotThresholdRule = (*ManualPickupSlotThresholdRequiredCategoryRule)(nil)

func (m *ManualPickupSlotThresholdRequiredCategoryRule) Check(item *ManualPickupSlotThreshold) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualPickupSlotThresholdRequiredNameRule struct {
	Message string
}

var _ ManualPickupSlotThresholdRule = (*ManualPickupSlotThresholdRequiredNameRule)(nil)

func (m *ManualPickupSlotThresholdRequiredNameRule) Check(item *ManualPickupSlotThreshold) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualPickupSlotThresholdUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ ManualPickupSlotThresholdRule = (*ManualPickupSlotThresholdUnitPriceRangeRule)(nil)

func (m *ManualPickupSlotThresholdUnitPriceRangeRule) Check(item *ManualPickupSlotThreshold) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, m.Max))
	}
	return problems
}

// ManualPickupSlotThresholdValidator runs every rule of a manual pickup slot threshold.
type ManualPickupSlotThresholdValidator struct {
	Rules []ManualPickupSlotThresholdRule
}

func (m *ManualPickupSlotThresholdValidator) Validate(item *ManualPickupSlotThreshold) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualPickupSlotThresholdValidator) RequireValid(item *ManualPickupSlotThreshold) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualPickupSlotThresholdValidator) ValidateAll(items []*ManualPickupSlotThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualPickupSlotThresholdValidator() *ManualPickupSlotThresholdValidator {
	return &ManualPickupSlotThresholdValidator{
		Rules: []ManualPickupSlotThresholdRule{
			&ManualPickupSlotThresholdQuantityRangeRule{Min: 120, Max: 3600},
			&ManualPickupSlotThresholdAttemptsRangeRule{Min: 80, Max: 120},
			&ManualPickupSlotThresholdRequiredCategoryRule{
				Message: "manual pickup slot threshold needs an entry",
			},
			&ManualPickupSlotThresholdRequiredNameRule{Message: "manual pickup slot threshold needs a value"},
			&ManualPickupSlotThresholdUnitPriceRangeRule{Min: 7.6, Max: 3039.0},
		},
	}
}

// ManualPickupSlotThresholdStore keeps manual pickup slot thresholds by code.
type ManualPickupSlotThresholdStore interface {
	Find(code string) (*ManualPickupSlotThreshold, bool)
	Save(item *ManualPickupSlotThreshold)
	Remove(code string) bool
	List() []*ManualPickupSlotThreshold
}

// MemoryManualPickupSlotThresholdStore keeps records in memory, in the order they were first saved.
type MemoryManualPickupSlotThresholdStore struct {
	Items map[string]*ManualPickupSlotThreshold
	Order []string
}

var _ ManualPickupSlotThresholdStore = (*MemoryManualPickupSlotThresholdStore)(nil)

func (m *MemoryManualPickupSlotThresholdStore) Find(code string) (*ManualPickupSlotThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualPickupSlotThresholdStore) Save(item *ManualPickupSlotThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualPickupSlotThresholdStore) Remove(code string) bool {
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

func (m *MemoryManualPickupSlotThresholdStore) List() []*ManualPickupSlotThreshold {
	out := []*ManualPickupSlotThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualPickupSlotThresholdStore() ManualPickupSlotThresholdStore {
	return &MemoryManualPickupSlotThresholdStore{
		Items: map[string]*ManualPickupSlotThreshold{},
		Order: []string{},
	}
}

// CachedManualPickupSlotThresholdStore serves reads from a short-lived cache in front of another store.
type CachedManualPickupSlotThresholdStore struct {
	Inner  ManualPickupSlotThresholdStore
	Cache  *cache.TTLCache[*ManualPickupSlotThreshold]
	Hits   int
	Misses int
}

var _ ManualPickupSlotThresholdStore = (*CachedManualPickupSlotThresholdStore)(nil)

func (c *CachedManualPickupSlotThresholdStore) Find(code string) (*ManualPickupSlotThreshold, bool) {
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

func (c *CachedManualPickupSlotThresholdStore) Save(item *ManualPickupSlotThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualPickupSlotThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualPickupSlotThresholdStore) List() []*ManualPickupSlotThreshold {
	return c.Inner.List()
}

func NewCachedManualPickupSlotThresholdStore(inner ManualPickupSlotThresholdStore, ttl int, clockValue clock.Clock) ManualPickupSlotThresholdStore {
	return &CachedManualPickupSlotThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualPickupSlotThreshold](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualPickupSlotThresholdQuery selects manual pickup slot thresholds. Empty fields match all.
type ManualPickupSlotThresholdQuery struct {
	Category    string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (m *ManualPickupSlotThresholdQuery) Matches(item *ManualPickupSlotThreshold) bool {
	if m.Category != "" && text.Normalize(item.Category) != text.Normalize(m.Category) {
		return false
	}
	if item.Quantity < m.MinQuantity {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualPickupSlotThresholdQuery) Apply(items []*ManualPickupSlotThreshold) []*ManualPickupSlotThreshold {
	matched := collections.Filter(items, func(candidate *ManualPickupSlotThreshold) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualPickupSlotThresholds(store ManualPickupSlotThresholdStore, query *ManualPickupSlotThresholdQuery) []*ManualPickupSlotThreshold {
	return query.Apply(store.List())
}

// ManualPickupSlotThresholdView how screens and exports show a manual pickup slot threshold.
type ManualPickupSlotThresholdView struct {
	CodeText     string
	Name         string
	Attempts     string
	CategoryText string
	Quantity     string
	UnitPrice    string
	EndsAt       string
	CeilingText  string
	Version      string
	Threshold    string
	Maximum      string
	StatusLabel  string
}

func ToManualPickupSlotThresholdView(item *ManualPickupSlotThreshold) *ManualPickupSlotThresholdView {
	return &ManualPickupSlotThresholdView{
		CodeText:     text.Truncate(item.Code, 80),
		Name:         item.Name,
		Attempts:     strconv.Itoa(item.Attempts),
		CategoryText: item.Category,
		Quantity:     strconv.Itoa(item.Quantity),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		EndsAt:       strconv.Itoa(item.EndsAt),
		CeilingText:  strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Version:      strconv.Itoa(item.Version),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToManualPickupSlotThresholdViews(items []*ManualPickupSlotThreshold) []*ManualPickupSlotThresholdView {
	views := []*ManualPickupSlotThresholdView{}
	for _, item := range items {
		views = append(views, ToManualPickupSlotThresholdView(item))
	}
	return views
}

func SumManualPickupSlotThresholdView(view *ManualPickupSlotThresholdView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedQuantity) + parsedUnitPrice, nil
}

// ProbeManualPickupSlotThreshold runs the default retry policy against a probe that succeeds late.
func ProbeManualPickupSlotThreshold() int {
	policy := retry.DefaultPolicy("manual-pickup-slot-threshold")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ManualPickupSlotThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ManualPickupSlotThresholdBudgetFit counts how many amounts fit in a budget of 69643.0, in order.
func ManualPickupSlotThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 69643.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
