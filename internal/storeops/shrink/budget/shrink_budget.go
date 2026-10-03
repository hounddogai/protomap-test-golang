// Package budget holds the shrink budget records of storeops's shrink work, and the rules, stores, and
// calculations around them.
package budget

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShrinkBudgetStatus where a shrink budget is in its life cycle.
type ShrinkBudgetStatus string

const (
	ShrinkBudgetStatusCreated   ShrinkBudgetStatus = "created"
	ShrinkBudgetStatusValidated ShrinkBudgetStatus = "validated"
	ShrinkBudgetStatusPublished ShrinkBudgetStatus = "published"
	ShrinkBudgetStatusRetired   ShrinkBudgetStatus = "retired"
)

// ShrinkBudget is a shrink budget as the shrink team keeps it.
type ShrinkBudget struct {
	Code         string
	Title        string
	UnitPrice    float64
	Reviewer     string
	StartsAt     int
	Checksum     string
	Cost         float64
	Minimum      float64
	Quantity     int
	Retries      int
	ReorderPoint int
	Status       ShrinkBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkBudget) IsTerminal() bool {
	switch s.Status {
	case ShrinkBudgetStatusRetired:
		return true
	}
	return false
}

func (s *ShrinkBudget) CanMoveTo(next ShrinkBudgetStatus) bool {
	switch s.Status {
	case ShrinkBudgetStatusCreated:
		switch next {
		case ShrinkBudgetStatusPublished, ShrinkBudgetStatusRetired:
			return true
		}
		return false
	case ShrinkBudgetStatusValidated:
		switch next {
		case ShrinkBudgetStatusPublished, ShrinkBudgetStatusRetired:
			return true
		}
		return false
	case ShrinkBudgetStatusPublished:
		switch next {
		case ShrinkBudgetStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *ShrinkBudget) MoveTo(next ShrinkBudgetStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink budget %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *ShrinkBudget) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Title)
}

func (s *ShrinkBudget) AdjustedVolume() float64 {
	return math.Round(float64(s.Retries)*s.Minimum*100) / 100
}

func (s *ShrinkBudget) Copy() *ShrinkBudget {
	return &ShrinkBudget{
		Code:         s.Code,
		Title:        s.Title,
		UnitPrice:    s.UnitPrice,
		Reviewer:     s.Reviewer,
		StartsAt:     s.StartsAt,
		Checksum:     s.Checksum,
		Cost:         s.Cost,
		Minimum:      s.Minimum,
		Quantity:     s.Quantity,
		Retries:      s.Retries,
		ReorderPoint: s.ReorderPoint,
		Status:       s.Status,
	}
}

func (s *ShrinkBudget) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewShrinkBudget starts a shrink budget in status created.
func NewShrinkBudget(code string, title string) *ShrinkBudget {
	return &ShrinkBudget{
		Code:         code,
		Title:        title,
		UnitPrice:    0.0,
		Reviewer:     "",
		StartsAt:     0,
		Checksum:     "",
		Cost:         0.0,
		Minimum:      0.0,
		Quantity:     0,
		Retries:      0,
		ReorderPoint: 0,
		Status:       ShrinkBudgetStatusCreated,
	}
}

// ShrinkBudgetRule is a rule a shrink budget must pass. Check returns its problems, or none.
type ShrinkBudgetRule interface {
	Check(item *ShrinkBudget) []string
}

type ShrinkBudgetRequiredTitleRule struct {
	Message string
}

var _ ShrinkBudgetRule = (*ShrinkBudgetRequiredTitleRule)(nil)

func (s *ShrinkBudgetRequiredTitleRule) Check(item *ShrinkBudget) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShrinkBudgetReviewerLengthRule struct {
	MaxLength int
}

var _ ShrinkBudgetRule = (*ShrinkBudgetReviewerLengthRule)(nil)

func (s *ShrinkBudgetReviewerLengthRule) Check(item *ShrinkBudget) []string {
	size := len(item.Reviewer)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkBudgetMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ ShrinkBudgetRule = (*ShrinkBudgetMinimumRangeRule)(nil)

func (s *ShrinkBudgetMinimumRangeRule) Check(item *ShrinkBudget) []string {
	value := item.Minimum
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, s.Max))
	}
	return problems
}

type ShrinkBudgetTitleLengthRule struct {
	MaxLength int
}

var _ ShrinkBudgetRule = (*ShrinkBudgetTitleLengthRule)(nil)

func (s *ShrinkBudgetTitleLengthRule) Check(item *ShrinkBudget) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkBudgetStartsAtRangeRule struct {
	Min int
	Max int
}

var _ ShrinkBudgetRule = (*ShrinkBudgetStartsAtRangeRule)(nil)

func (s *ShrinkBudgetStartsAtRangeRule) Check(item *ShrinkBudget) []string {
	value := item.StartsAt
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, s.Max))
	}
	return problems
}

// ShrinkBudgetValidator runs every rule of a shrink budget.
type ShrinkBudgetValidator struct {
	Rules []ShrinkBudgetRule
}

func (s *ShrinkBudgetValidator) Validate(item *ShrinkBudget) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShrinkBudgetValidator) RequireValid(item *ShrinkBudget) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkBudgetValidator) ValidateAll(items []*ShrinkBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkBudgetValidator() *ShrinkBudgetValidator {
	return &ShrinkBudgetValidator{
		Rules: []ShrinkBudgetRule{
			&ShrinkBudgetRequiredTitleRule{Message: "shrink budget needs this field"},
			&ShrinkBudgetReviewerLengthRule{MaxLength: 80},
			&ShrinkBudgetMinimumRangeRule{Min: 5.2, Max: 4613.2},
			&ShrinkBudgetTitleLengthRule{MaxLength: 120},
			&ShrinkBudgetStartsAtRangeRule{Min: 80, Max: 255},
		},
	}
}

// ShrinkBudgetStore keeps shrink budgets by code.
type ShrinkBudgetStore interface {
	Find(code string) (*ShrinkBudget, bool)
	Save(item *ShrinkBudget)
	Remove(code string) bool
	List() []*ShrinkBudget
}

// MemoryShrinkBudgetStore keeps records in memory, in the order they were first saved.
type MemoryShrinkBudgetStore struct {
	Items map[string]*ShrinkBudget
	Order []string
}

var _ ShrinkBudgetStore = (*MemoryShrinkBudgetStore)(nil)

func (m *MemoryShrinkBudgetStore) Find(code string) (*ShrinkBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkBudgetStore) Save(item *ShrinkBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkBudgetStore) Remove(code string) bool {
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

func (m *MemoryShrinkBudgetStore) List() []*ShrinkBudget {
	out := []*ShrinkBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkBudgetStore() ShrinkBudgetStore {
	return &MemoryShrinkBudgetStore{Items: map[string]*ShrinkBudget{}, Order: []string{}}
}

// CachedShrinkBudgetStore serves reads from a short-lived cache in front of another store.
type CachedShrinkBudgetStore struct {
	Inner  ShrinkBudgetStore
	Cache  *cache.TTLCache[*ShrinkBudget]
	Hits   int
	Misses int
}

var _ ShrinkBudgetStore = (*CachedShrinkBudgetStore)(nil)

func (c *CachedShrinkBudgetStore) Find(code string) (*ShrinkBudget, bool) {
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

func (c *CachedShrinkBudgetStore) Save(item *ShrinkBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkBudgetStore) List() []*ShrinkBudget {
	return c.Inner.List()
}

func NewCachedShrinkBudgetStore(inner ShrinkBudgetStore, ttl int, clockValue clock.Clock) ShrinkBudgetStore {
	return &CachedShrinkBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkBudget](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkBudgetQuery selects shrink budgets. Empty fields match all.
type ShrinkBudgetQuery struct {
	Title           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (s *ShrinkBudgetQuery) Matches(item *ShrinkBudget) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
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

func (s *ShrinkBudgetQuery) Apply(items []*ShrinkBudget) []*ShrinkBudget {
	matched := collections.Filter(items, func(candidate *ShrinkBudget) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkBudgets(store ShrinkBudgetStore, query *ShrinkBudgetQuery) []*ShrinkBudget {
	return query.Apply(store.List())
}

// ShrinkBudgetFactor is one step of the shrink budget calculation.
type ShrinkBudgetFactor interface {
	Describe() string
	Adjust(item *ShrinkBudget, value float64) float64
}

type TieredShrinkBudgetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ShrinkBudgetFactor = (*TieredShrinkBudgetAdjuster)(nil)

func (tsba *TieredShrinkBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsba.Bounds))
}

func (tsba *TieredShrinkBudgetAdjuster) Adjust(item *ShrinkBudget, value float64) float64 {
	for index := range len(tsba.Bounds) {
		if value <= tsba.Bounds[index] && index < len(tsba.Rates) {
			return value * tsba.Rates[index]
		}
	}
	return value
}

type CapShrinkBudgetAdjuster struct {
	Cap float64
}

var _ ShrinkBudgetFactor = (*CapShrinkBudgetAdjuster)(nil)

func (c *CapShrinkBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShrinkBudgetAdjuster) Adjust(item *ShrinkBudget, value float64) float64 {
	return min(value, c.Cap)
}

type TitleShrinkBudgetAdjuster struct {
	Factors map[string]float64
}

var _ ShrinkBudgetFactor = (*TitleShrinkBudgetAdjuster)(nil)

func (tsba *TitleShrinkBudgetAdjuster) Describe() string {
	return "by title"
}

func (tsba *TitleShrinkBudgetAdjuster) Adjust(item *ShrinkBudget, value float64) float64 {
	factor, ok := tsba.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingShrinkBudgetAdjuster struct {
	Step float64
}

var _ ShrinkBudgetFactor = (*RoundingShrinkBudgetAdjuster)(nil)

func (r *RoundingShrinkBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShrinkBudgetAdjuster) Adjust(item *ShrinkBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ShrinkBudgetEngine runs the shrink budget steps in order and keeps a trace of each.
type ShrinkBudgetEngine struct {
	Steps   []ShrinkBudgetFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShrinkBudgetEngine) Compute(item *ShrinkBudget) float64 {
	current := item.AdjustedVolume()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShrinkBudgetEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShrinkBudgetEngine) EvaluateAll(items []*ShrinkBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultShrinkBudgetEngine() *ShrinkBudgetEngine {
	return &ShrinkBudgetEngine{
		Steps: []ShrinkBudgetFactor{
			&TieredShrinkBudgetAdjuster{
				Bounds: []float64{2109.0, 4746.0, 6876.0, 8390.0},
				Rates:  []float64{1.02, 0.89, 1.16, 1.13},
			},
			&CapShrinkBudgetAdjuster{Cap: 3420.0},
			&TitleShrinkBudgetAdjuster{Factors: map[string]float64{"north": 0.75, "south": 1.08, "east": 1.14}},
			&RoundingShrinkBudgetAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 55195.1,
	}
}

// ShrinkBudgetView how screens and exports show a shrink budget.
type ShrinkBudgetView struct {
	CodeText      string
	Title         string
	UnitPriceText string
	ReviewerText  string
	StartsAt      string
	Checksum      string
	CostText      string
	Minimum       string
	Quantity      string
	Retries       string
	ReorderPoint  string
	StatusLabel   string
}

func ToShrinkBudgetView(item *ShrinkBudget) *ShrinkBudgetView {
	return &ShrinkBudgetView{
		CodeText:      item.Code,
		Title:         text.Truncate(item.Title, 64),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		ReviewerText:  text.Truncate(item.Reviewer, 64),
		StartsAt:      strconv.Itoa(item.StartsAt),
		Checksum:      item.Checksum,
		CostText:      strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Minimum:       strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Quantity:      strconv.Itoa(item.Quantity),
		Retries:       strconv.Itoa(item.Retries),
		ReorderPoint:  strconv.Itoa(item.ReorderPoint),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToShrinkBudgetViews(items []*ShrinkBudget) []*ShrinkBudgetView {
	views := []*ShrinkBudgetView{}
	for _, item := range items {
		views = append(views, ToShrinkBudgetView(item))
	}
	return views
}

func SumShrinkBudgetView(view *ShrinkBudgetView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedUnitPrice + float64(parsedStartsAt) + parsedCost, nil
}

func ShrinkBudgetBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyShrinkBudget names the band a shrink budget score falls in.
func ClassifyShrinkBudget(score float64) string {
	if score < 4.8 {
		return "high"
	}
	if score < 54.3 {
		return "medium"
	}
	return "ok"
}

func ShrinkBudgetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.51
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
