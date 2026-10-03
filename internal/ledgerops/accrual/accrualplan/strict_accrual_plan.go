// Package accrualplan holds the strict accrual plan records of ledgerops's accrual work, and the rules,
// stores, and calculations around them.
package accrualplan

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StrictAccrualPlanStatus where a strict accrual plan is in its life cycle.
type StrictAccrualPlanStatus string

const (
	StrictAccrualPlanStatusDraft     StrictAccrualPlanStatus = "draft"
	StrictAccrualPlanStatusPending   StrictAccrualPlanStatus = "pending"
	StrictAccrualPlanStatusActive    StrictAccrualPlanStatus = "active"
	StrictAccrualPlanStatusSuspended StrictAccrualPlanStatus = "suspended"
	StrictAccrualPlanStatusClosed    StrictAccrualPlanStatus = "closed"
)

// StrictAccrualPlan is the record of a strict accrual plan and its current status.
type StrictAccrualPlan struct {
	Code       string
	Name       string
	Channel    string
	Quantity   int
	EndsAt     int
	Version    int
	MarginRate float64
	Locale     string
	Status     StrictAccrualPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictAccrualPlan) IsTerminal() bool {
	switch s.Status {
	case StrictAccrualPlanStatusClosed:
		return true
	}
	return false
}

func (s *StrictAccrualPlan) CanMoveTo(next StrictAccrualPlanStatus) bool {
	switch s.Status {
	case StrictAccrualPlanStatusDraft:
		switch next {
		case StrictAccrualPlanStatusSuspended:
			return true
		}
		return false
	case StrictAccrualPlanStatusPending:
		return next == StrictAccrualPlanStatusClosed
	case StrictAccrualPlanStatusActive:
		return next == StrictAccrualPlanStatusSuspended || next == StrictAccrualPlanStatusClosed
	case StrictAccrualPlanStatusSuspended:
		switch next {
		case StrictAccrualPlanStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *StrictAccrualPlan) MoveTo(next StrictAccrualPlanStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict accrual plan %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	s.Version += 1
	return nil
}

func (s *StrictAccrualPlan) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *StrictAccrualPlan) NetVolume() float64 {
	return math.Round((float64(s.Version)+float64(s.EndsAt))*100) / 100
}

func (s *StrictAccrualPlan) Copy() *StrictAccrualPlan {
	return &StrictAccrualPlan{
		Code:       s.Code,
		Name:       s.Name,
		Channel:    s.Channel,
		Quantity:   s.Quantity,
		EndsAt:     s.EndsAt,
		Version:    s.Version,
		MarginRate: s.MarginRate,
		Locale:     s.Locale,
		Status:     s.Status,
	}
}

func (s *StrictAccrualPlan) GroupKey() string {
	return text.Normalize(s.Channel)
}

// NewStrictAccrualPlan starts a strict accrual plan in status draft.
func NewStrictAccrualPlan(code string, name string) *StrictAccrualPlan {
	return &StrictAccrualPlan{
		Code:       code,
		Name:       name,
		Channel:    "",
		Quantity:   0,
		EndsAt:     0,
		Version:    0,
		MarginRate: 0.0,
		Locale:     "",
		Status:     StrictAccrualPlanStatusDraft,
	}
}

// StrictAccrualPlanRule is a rule a strict accrual plan must pass. Check returns its problems, or none.
type StrictAccrualPlanRule interface {
	Check(item *StrictAccrualPlan) []string
}

type StrictAccrualPlanRequiredChannelRule struct {
	Message string
}

var _ StrictAccrualPlanRule = (*StrictAccrualPlanRequiredChannelRule)(nil)

func (s *StrictAccrualPlanRequiredChannelRule) Check(item *StrictAccrualPlan) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictAccrualPlanMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ StrictAccrualPlanRule = (*StrictAccrualPlanMarginRateRangeRule)(nil)

func (s *StrictAccrualPlanMarginRateRangeRule) Check(item *StrictAccrualPlan) []string {
	value := item.MarginRate
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StrictAccrualPlanQuantityRangeRule struct {
	Min int
	Max int
}

var _ StrictAccrualPlanRule = (*StrictAccrualPlanQuantityRangeRule)(nil)

func (s *StrictAccrualPlanQuantityRangeRule) Check(item *StrictAccrualPlan) []string {
	value := item.Quantity
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, s.Max))
	}
	return problems
}

type StrictAccrualPlanRequiredLocaleRule struct {
	Message string
}

var _ StrictAccrualPlanRule = (*StrictAccrualPlanRequiredLocaleRule)(nil)

func (s *StrictAccrualPlanRequiredLocaleRule) Check(item *StrictAccrualPlan) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictAccrualPlanAllowedChannelRule struct {
	Allowed []string
}

var _ StrictAccrualPlanRule = (*StrictAccrualPlanAllowedChannelRule)(nil)

func (s *StrictAccrualPlanAllowedChannelRule) Check(item *StrictAccrualPlan) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Channel)) {
		return []string{fmt.Sprintf("channel %v is blocked", item.Channel)}
	}
	return []string{}
}

// StrictAccrualPlanValidator runs every rule of a strict accrual plan.
type StrictAccrualPlanValidator struct {
	Rules []StrictAccrualPlanRule
}

func (s *StrictAccrualPlanValidator) Validate(item *StrictAccrualPlan) []string {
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

func (s *StrictAccrualPlanValidator) RequireValid(item *StrictAccrualPlan) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictAccrualPlanValidator) ValidateAll(items []*StrictAccrualPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictAccrualPlanValidator() *StrictAccrualPlanValidator {
	return &StrictAccrualPlanValidator{
		Rules: []StrictAccrualPlanRule{
			&StrictAccrualPlanRequiredChannelRule{Message: "strict accrual plan needs this field"},
			&StrictAccrualPlanMarginRateRangeRule{Min: 6.1, Max: 4229.0},
			&StrictAccrualPlanQuantityRangeRule{Min: 120, Max: 86400},
			&StrictAccrualPlanRequiredLocaleRule{Message: "strict accrual plan needs an entry"},
			&StrictAccrualPlanAllowedChannelRule{Allowed: []string{"weighted", "rolling"}},
		},
	}
}

// StrictAccrualPlanStore keeps strict accrual plans by code.
type StrictAccrualPlanStore interface {
	Find(code string) (*StrictAccrualPlan, bool)
	Save(item *StrictAccrualPlan)
	Remove(code string) bool
	List() []*StrictAccrualPlan
}

// MemoryStrictAccrualPlanStore keeps records in memory, in the order they were first saved.
type MemoryStrictAccrualPlanStore struct {
	Items map[string]*StrictAccrualPlan
	Order []string
}

var _ StrictAccrualPlanStore = (*MemoryStrictAccrualPlanStore)(nil)

func (m *MemoryStrictAccrualPlanStore) Find(code string) (*StrictAccrualPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictAccrualPlanStore) Save(item *StrictAccrualPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictAccrualPlanStore) Remove(code string) bool {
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

func (m *MemoryStrictAccrualPlanStore) List() []*StrictAccrualPlan {
	out := []*StrictAccrualPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictAccrualPlanStore() StrictAccrualPlanStore {
	return &MemoryStrictAccrualPlanStore{Items: map[string]*StrictAccrualPlan{}, Order: []string{}}
}

// CachedStrictAccrualPlanStore serves reads from a short-lived cache in front of another store.
type CachedStrictAccrualPlanStore struct {
	Inner  StrictAccrualPlanStore
	Cache  *cache.TTLCache[*StrictAccrualPlan]
	Hits   int
	Misses int
}

var _ StrictAccrualPlanStore = (*CachedStrictAccrualPlanStore)(nil)

func (c *CachedStrictAccrualPlanStore) Find(code string) (*StrictAccrualPlan, bool) {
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

func (c *CachedStrictAccrualPlanStore) Save(item *StrictAccrualPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictAccrualPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictAccrualPlanStore) List() []*StrictAccrualPlan {
	return c.Inner.List()
}

func NewCachedStrictAccrualPlanStore(inner StrictAccrualPlanStore, ttl int, clockValue clock.Clock) StrictAccrualPlanStore {
	return &CachedStrictAccrualPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictAccrualPlan](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictAccrualPlanQuery selects strict accrual plans. Empty fields match all.
type StrictAccrualPlanQuery struct {
	Channel       string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (s *StrictAccrualPlanQuery) Matches(item *StrictAccrualPlan) bool {
	if s.Channel != "" && text.Normalize(item.Channel) != text.Normalize(s.Channel) {
		return false
	}
	if item.MarginRate < s.MinMarginRate {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictAccrualPlanQuery) Apply(items []*StrictAccrualPlan) []*StrictAccrualPlan {
	matched := collections.Filter(items, func(candidate *StrictAccrualPlan) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictAccrualPlans(store StrictAccrualPlanStore, query *StrictAccrualPlanQuery) []*StrictAccrualPlan {
	return query.Apply(store.List())
}

// StrictAccrualPlanReport totals of strict accrual plans by channel.
type StrictAccrualPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictAccrualPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictAccrualPlanReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildStrictAccrualPlanReport(title string, items []*StrictAccrualPlan, clockValue clock.Clock) *StrictAccrualPlanReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &StrictAccrualPlanReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func StrictAccrualPlanWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.53
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeStrictAccrualPlanCode puts a strict accrual plan code in its canonical SAP- form.
func NormalizeStrictAccrualPlanCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SAP-") {
		return clean
	}
	return fmt.Sprintf("SAP-%v", strings.ReplaceAll(clean, " ", "-"))
}
