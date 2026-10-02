package mapping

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

// SafetyStockPreferenceStatus where a safety stock preference is in its life cycle.
type SafetyStockPreferenceStatus string

const (
	SafetyStockPreferenceStatusOpen     SafetyStockPreferenceStatus = "open"
	SafetyStockPreferenceStatusInReview SafetyStockPreferenceStatus = "in_review"
	SafetyStockPreferenceStatusResolved SafetyStockPreferenceStatus = "resolved"
	SafetyStockPreferenceStatusReopened SafetyStockPreferenceStatus = "reopened"
	SafetyStockPreferenceStatusArchived SafetyStockPreferenceStatus = "archived"
)

// SafetyStockPreference is a safety stock preference. Its code is unique within a tenant.
type SafetyStockPreference struct {
	Code         string
	Name         string
	Label        string
	Region       string
	DiscountRate float64
	Cost         float64
	Locale       string
	PackSize     int
	Status       SafetyStockPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockPreference) IsTerminal() bool {
	switch s.Status {
	case SafetyStockPreferenceStatusArchived:
		return true
	}
	return false
}

func (s *SafetyStockPreference) CanMoveTo(next SafetyStockPreferenceStatus) bool {
	switch s.Status {
	case SafetyStockPreferenceStatusOpen:
		return next == SafetyStockPreferenceStatusInReview
	case SafetyStockPreferenceStatusInReview:
		return next == SafetyStockPreferenceStatusResolved
	case SafetyStockPreferenceStatusResolved:
		switch next {
		case SafetyStockPreferenceStatusArchived:
			return true
		}
		return false
	case SafetyStockPreferenceStatusReopened:
		return next == SafetyStockPreferenceStatusArchived
	}
	return false
}

func (s *SafetyStockPreference) MoveTo(next SafetyStockPreferenceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock preference %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SafetyStockPreference) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *SafetyStockPreference) EffectiveValue() float64 {
	return math.Round((s.DiscountRate+s.Cost)*100) / 100
}

func (s *SafetyStockPreference) Copy() *SafetyStockPreference {
	return &SafetyStockPreference{
		Code:         s.Code,
		Name:         s.Name,
		Label:        s.Label,
		Region:       s.Region,
		DiscountRate: s.DiscountRate,
		Cost:         s.Cost,
		Locale:       s.Locale,
		PackSize:     s.PackSize,
		Status:       s.Status,
	}
}

func (s *SafetyStockPreference) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewSafetyStockPreference starts a safety stock preference in status open.
func NewSafetyStockPreference(code string, name string) *SafetyStockPreference {
	return &SafetyStockPreference{
		Code:         code,
		Name:         name,
		Label:        "",
		Region:       "",
		DiscountRate: 0.0,
		Cost:         0.0,
		Locale:       "",
		PackSize:     0,
		Status:       SafetyStockPreferenceStatusOpen,
	}
}

// SafetyStockPreferenceRule is a rule a safety stock preference must pass. Check returns its problems, or
// none.
type SafetyStockPreferenceRule interface {
	Check(item *SafetyStockPreference) []string
}

type SafetyStockPreferenceRequiredRegionRule struct {
	Message string
}

var _ SafetyStockPreferenceRule = (*SafetyStockPreferenceRequiredRegionRule)(nil)

func (s *SafetyStockPreferenceRequiredRegionRule) Check(item *SafetyStockPreference) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockPreferenceCodeLengthRule struct {
	MaxLength int
}

var _ SafetyStockPreferenceRule = (*SafetyStockPreferenceCodeLengthRule)(nil)

func (s *SafetyStockPreferenceCodeLengthRule) Check(item *SafetyStockPreference) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockPreferenceCodePrefixRule struct {
	Prefix string
}

var _ SafetyStockPreferenceRule = (*SafetyStockPreferenceCodePrefixRule)(nil)

func (s *SafetyStockPreferenceCodePrefixRule) Check(item *SafetyStockPreference) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SafetyStockPreferenceNameLengthRule struct {
	MaxLength int
}

var _ SafetyStockPreferenceRule = (*SafetyStockPreferenceNameLengthRule)(nil)

func (s *SafetyStockPreferenceNameLengthRule) Check(item *SafetyStockPreference) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockPreferenceLabelLengthRule struct {
	MaxLength int
}

var _ SafetyStockPreferenceRule = (*SafetyStockPreferenceLabelLengthRule)(nil)

func (s *SafetyStockPreferenceLabelLengthRule) Check(item *SafetyStockPreference) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockPreferenceCostRangeRule struct {
	Min float64
	Max float64
}

var _ SafetyStockPreferenceRule = (*SafetyStockPreferenceCostRangeRule)(nil)

func (s *SafetyStockPreferenceCostRangeRule) Check(item *SafetyStockPreference) []string {
	value := item.Cost
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// SafetyStockPreferenceValidator runs every rule of a safety stock preference.
type SafetyStockPreferenceValidator struct {
	Rules []SafetyStockPreferenceRule
}

func (s *SafetyStockPreferenceValidator) Validate(item *SafetyStockPreference) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SafetyStockPreferenceValidator) RequireValid(item *SafetyStockPreference) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockPreferenceValidator) ValidateAll(items []*SafetyStockPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockPreferenceValidator() *SafetyStockPreferenceValidator {
	return &SafetyStockPreferenceValidator{
		Rules: []SafetyStockPreferenceRule{
			&SafetyStockPreferenceRequiredRegionRule{Message: "safety stock preference needs an entry"},
			&SafetyStockPreferenceCodeLengthRule{MaxLength: 3600},
			&SafetyStockPreferenceCodePrefixRule{Prefix: "X"},
			&SafetyStockPreferenceNameLengthRule{MaxLength: 120},
			&SafetyStockPreferenceLabelLengthRule{MaxLength: 120},
			&SafetyStockPreferenceCostRangeRule{Min: 10.0, Max: 1172.2},
		},
	}
}

// SafetyStockPreferenceStore keeps safety stock preferences by code.
type SafetyStockPreferenceStore interface {
	Find(code string) (*SafetyStockPreference, bool)
	Save(item *SafetyStockPreference)
	Remove(code string) bool
	List() []*SafetyStockPreference
}

// MemorySafetyStockPreferenceStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockPreferenceStore struct {
	Items map[string]*SafetyStockPreference
	Order []string
}

var _ SafetyStockPreferenceStore = (*MemorySafetyStockPreferenceStore)(nil)

func (m *MemorySafetyStockPreferenceStore) Find(code string) (*SafetyStockPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockPreferenceStore) Save(item *SafetyStockPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockPreferenceStore) Remove(code string) bool {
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

func (m *MemorySafetyStockPreferenceStore) List() []*SafetyStockPreference {
	out := []*SafetyStockPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockPreferenceStore() SafetyStockPreferenceStore {
	return &MemorySafetyStockPreferenceStore{Items: map[string]*SafetyStockPreference{}, Order: []string{}}
}

// CachedSafetyStockPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockPreferenceStore struct {
	Inner  SafetyStockPreferenceStore
	Cache  *cache.TTLCache[*SafetyStockPreference]
	Hits   int
	Misses int
}

var _ SafetyStockPreferenceStore = (*CachedSafetyStockPreferenceStore)(nil)

func (c *CachedSafetyStockPreferenceStore) Find(code string) (*SafetyStockPreference, bool) {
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

func (c *CachedSafetyStockPreferenceStore) Save(item *SafetyStockPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockPreferenceStore) List() []*SafetyStockPreference {
	return c.Inner.List()
}

func NewCachedSafetyStockPreferenceStore(inner SafetyStockPreferenceStore, ttl int, clockValue clock.Clock) SafetyStockPreferenceStore {
	return &CachedSafetyStockPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockPreference](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockPreferenceQuery selects safety stock preferences. Empty fields match all.
type SafetyStockPreferenceQuery struct {
	Region   string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (s *SafetyStockPreferenceQuery) Matches(item *SafetyStockPreference) bool {
	if s.Region != "" && text.Normalize(item.Region) != text.Normalize(s.Region) {
		return false
	}
	if item.Cost < s.MinCost {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockPreferenceQuery) Apply(items []*SafetyStockPreference) []*SafetyStockPreference {
	matched := collections.Filter(items, func(candidate *SafetyStockPreference) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockPreferences(store SafetyStockPreferenceStore, query *SafetyStockPreferenceQuery) []*SafetyStockPreference {
	return query.Apply(store.List())
}

// SafetyStockPreferenceView how screens and exports show a safety stock preference.
type SafetyStockPreferenceView struct {
	CodeText     string
	Name         string
	Label        string
	Region       string
	DiscountRate string
	Cost         string
	Locale       string
	PackSize     string
	StatusLabel  string
}

func ToSafetyStockPreferenceView(item *SafetyStockPreference) *SafetyStockPreferenceView {
	return &SafetyStockPreferenceView{
		CodeText:     item.Code,
		Name:         item.Name,
		Label:        item.Label,
		Region:       text.Truncate(item.Region, 64),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Locale:       item.Locale,
		PackSize:     strconv.Itoa(item.PackSize),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockPreferenceViews(items []*SafetyStockPreference) []*SafetyStockPreferenceView {
	views := []*SafetyStockPreferenceView{}
	for _, item := range items {
		views = append(views, ToSafetyStockPreferenceView(item))
	}
	return views
}

func SumSafetyStockPreferenceView(view *SafetyStockPreferenceView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return parsedDiscountRate + parsedCost + float64(parsedPackSize), nil
}

// SafetyStockPreferenceBudgetFit counts how many amounts fit in a budget of 91573.0, in order.
func SafetyStockPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 91573.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifySafetyStockPreference names the band a safety stock preference score falls in.
func ClassifySafetyStockPreference(score float64) string {
	if score < 44.6 {
		return "low"
	}
	if score < 49.2 {
		return "ok"
	}
	if score < 56.3 {
		return "elevated"
	}
	if score < 98.3 {
		return "medium"
	}
	return "watch"
}

func SafetyStockPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeSafetyStockPreference runs the default retry policy against a probe that succeeds late.
func ProbeSafetyStockPreference() int {
	policy := retry.DefaultPolicy("safety-stock-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
