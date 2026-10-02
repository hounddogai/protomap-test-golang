package allocation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedSafetyStockMilestoneStatus where a capped safety stock milestone is in its life cycle.
type CappedSafetyStockMilestoneStatus string

const (
	CappedSafetyStockMilestoneStatusPlanned    CappedSafetyStockMilestoneStatus = "planned"
	CappedSafetyStockMilestoneStatusScheduled  CappedSafetyStockMilestoneStatus = "scheduled"
	CappedSafetyStockMilestoneStatusInProgress CappedSafetyStockMilestoneStatus = "in_progress"
	CappedSafetyStockMilestoneStatusCompleted  CappedSafetyStockMilestoneStatus = "completed"
	CappedSafetyStockMilestoneStatusCancelled  CappedSafetyStockMilestoneStatus = "cancelled"
)

// CappedSafetyStockMilestone is one capped safety stock milestone, with what the planners need to act on it.
type CappedSafetyStockMilestone struct {
	Code         string
	Title        string
	LeadTimeDays int
	Capacity     int
	Revision     int
	Name         string
	Score        float64
	UnitPrice    float64
	Category     string
	Ratio        float64
	Status       CappedSafetyStockMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedSafetyStockMilestone) IsTerminal() bool {
	switch c.Status {
	case CappedSafetyStockMilestoneStatusCancelled:
		return true
	}
	return false
}

func (c *CappedSafetyStockMilestone) CanMoveTo(next CappedSafetyStockMilestoneStatus) bool {
	switch c.Status {
	case CappedSafetyStockMilestoneStatusPlanned:
		return next == CappedSafetyStockMilestoneStatusInProgress || next == CappedSafetyStockMilestoneStatusCancelled
	case CappedSafetyStockMilestoneStatusScheduled:
		switch next {
		case CappedSafetyStockMilestoneStatusInProgress:
			return true
		}
		return false
	case CappedSafetyStockMilestoneStatusInProgress:
		switch next {
		case CappedSafetyStockMilestoneStatusCompleted, CappedSafetyStockMilestoneStatusCancelled:
			return true
		}
		return false
	case CappedSafetyStockMilestoneStatusCompleted:
		switch next {
		case CappedSafetyStockMilestoneStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CappedSafetyStockMilestone) MoveTo(next CappedSafetyStockMilestoneStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped safety stock milestone %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Revision += 1
	return nil
}

func (c *CappedSafetyStockMilestone) Label() string {
	return fmt.Sprintf("%v %v", "capped safety stock milestone", c.Code)
}

func (c *CappedSafetyStockMilestone) WeightedLoad() float64 {
	return math.Round((float64(c.Capacity)+float64(c.Revision))*100) / 100
}

func (c *CappedSafetyStockMilestone) Copy() *CappedSafetyStockMilestone {
	return &CappedSafetyStockMilestone{
		Code:         c.Code,
		Title:        c.Title,
		LeadTimeDays: c.LeadTimeDays,
		Capacity:     c.Capacity,
		Revision:     c.Revision,
		Name:         c.Name,
		Score:        c.Score,
		UnitPrice:    c.UnitPrice,
		Category:     c.Category,
		Ratio:        c.Ratio,
		Status:       c.Status,
	}
}

func (c *CappedSafetyStockMilestone) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewCappedSafetyStockMilestone starts a capped safety stock milestone in status planned.
func NewCappedSafetyStockMilestone(code string, title string) *CappedSafetyStockMilestone {
	return &CappedSafetyStockMilestone{
		Code:         code,
		Title:        title,
		LeadTimeDays: 0,
		Capacity:     0,
		Revision:     0,
		Name:         "",
		Score:        0.0,
		UnitPrice:    0.0,
		Category:     "",
		Ratio:        0.0,
		Status:       CappedSafetyStockMilestoneStatusPlanned,
	}
}

// CappedSafetyStockMilestoneRule is a rule a capped safety stock milestone must pass. Check returns its
// problems, or none.
type CappedSafetyStockMilestoneRule interface {
	Check(item *CappedSafetyStockMilestone) []string
}

type CappedSafetyStockMilestoneLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ CappedSafetyStockMilestoneRule = (*CappedSafetyStockMilestoneLeadTimeDaysRangeRule)(nil)

func (c *CappedSafetyStockMilestoneLeadTimeDaysRangeRule) Check(item *CappedSafetyStockMilestone) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, c.Max))
	}
	return problems
}

type CappedSafetyStockMilestoneScoreRangeRule struct {
	Min float64
	Max float64
}

var _ CappedSafetyStockMilestoneRule = (*CappedSafetyStockMilestoneScoreRangeRule)(nil)

func (c *CappedSafetyStockMilestoneScoreRangeRule) Check(item *CappedSafetyStockMilestone) []string {
	value := item.Score
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedSafetyStockMilestoneNameLengthRule struct {
	MaxLength int
}

var _ CappedSafetyStockMilestoneRule = (*CappedSafetyStockMilestoneNameLengthRule)(nil)

func (c *CappedSafetyStockMilestoneNameLengthRule) Check(item *CappedSafetyStockMilestone) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedSafetyStockMilestoneRequiredCodeRule struct {
	Message string
}

var _ CappedSafetyStockMilestoneRule = (*CappedSafetyStockMilestoneRequiredCodeRule)(nil)

func (c *CappedSafetyStockMilestoneRequiredCodeRule) Check(item *CappedSafetyStockMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedSafetyStockMilestoneCapacityRangeRule struct {
	Min int
	Max int
}

var _ CappedSafetyStockMilestoneRule = (*CappedSafetyStockMilestoneCapacityRangeRule)(nil)

func (c *CappedSafetyStockMilestoneCapacityRangeRule) Check(item *CappedSafetyStockMilestone) []string {
	value := item.Capacity
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, c.Max))
	}
	return problems
}

// CappedSafetyStockMilestoneValidator runs every rule of a capped safety stock milestone.
type CappedSafetyStockMilestoneValidator struct {
	Rules []CappedSafetyStockMilestoneRule
}

func (c *CappedSafetyStockMilestoneValidator) Validate(item *CappedSafetyStockMilestone) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedSafetyStockMilestoneValidator) RequireValid(item *CappedSafetyStockMilestone) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedSafetyStockMilestoneValidator) ValidateAll(items []*CappedSafetyStockMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedSafetyStockMilestoneValidator() *CappedSafetyStockMilestoneValidator {
	return &CappedSafetyStockMilestoneValidator{
		Rules: []CappedSafetyStockMilestoneRule{
			&CappedSafetyStockMilestoneLeadTimeDaysRangeRule{Min: 16, Max: 32},
			&CappedSafetyStockMilestoneScoreRangeRule{Min: 7.7, Max: 1262.0},
			&CappedSafetyStockMilestoneNameLengthRule{MaxLength: 86400},
			&CappedSafetyStockMilestoneRequiredCodeRule{Message: "capped safety stock milestone needs an entry"},
			&CappedSafetyStockMilestoneCapacityRangeRule{Min: 64, Max: 255},
		},
	}
}

// CappedSafetyStockMilestoneStore keeps capped safety stock milestones by code.
type CappedSafetyStockMilestoneStore interface {
	Find(code string) (*CappedSafetyStockMilestone, bool)
	Save(item *CappedSafetyStockMilestone)
	Remove(code string) bool
	List() []*CappedSafetyStockMilestone
}

// MemoryCappedSafetyStockMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryCappedSafetyStockMilestoneStore struct {
	Items map[string]*CappedSafetyStockMilestone
	Order []string
}

var _ CappedSafetyStockMilestoneStore = (*MemoryCappedSafetyStockMilestoneStore)(nil)

func (m *MemoryCappedSafetyStockMilestoneStore) Find(code string) (*CappedSafetyStockMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedSafetyStockMilestoneStore) Save(item *CappedSafetyStockMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedSafetyStockMilestoneStore) Remove(code string) bool {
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

func (m *MemoryCappedSafetyStockMilestoneStore) List() []*CappedSafetyStockMilestone {
	out := []*CappedSafetyStockMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedSafetyStockMilestoneStore() CappedSafetyStockMilestoneStore {
	return &MemoryCappedSafetyStockMilestoneStore{
		Items: map[string]*CappedSafetyStockMilestone{},
		Order: []string{},
	}
}

// CachedCappedSafetyStockMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedCappedSafetyStockMilestoneStore struct {
	Inner  CappedSafetyStockMilestoneStore
	Cache  *cache.TTLCache[*CappedSafetyStockMilestone]
	Hits   int
	Misses int
}

var _ CappedSafetyStockMilestoneStore = (*CachedCappedSafetyStockMilestoneStore)(nil)

func (c *CachedCappedSafetyStockMilestoneStore) Find(code string) (*CappedSafetyStockMilestone, bool) {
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

func (c *CachedCappedSafetyStockMilestoneStore) Save(item *CappedSafetyStockMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedSafetyStockMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedSafetyStockMilestoneStore) List() []*CappedSafetyStockMilestone {
	return c.Inner.List()
}

func NewCachedCappedSafetyStockMilestoneStore(inner CappedSafetyStockMilestoneStore, ttl int, clockValue clock.Clock) CappedSafetyStockMilestoneStore {
	return &CachedCappedSafetyStockMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedSafetyStockMilestone](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedSafetyStockMilestoneQuery selects capped safety stock milestones. Empty fields match all.
type CappedSafetyStockMilestoneQuery struct {
	Category     string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (c *CappedSafetyStockMilestoneQuery) Matches(item *CappedSafetyStockMilestone) bool {
	if c.Category != "" && text.Normalize(item.Category) != text.Normalize(c.Category) {
		return false
	}
	if item.UnitPrice < c.MinUnitPrice {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedSafetyStockMilestoneQuery) Apply(items []*CappedSafetyStockMilestone) []*CappedSafetyStockMilestone {
	matched := collections.Filter(items, func(candidate *CappedSafetyStockMilestone) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedSafetyStockMilestones(store CappedSafetyStockMilestoneStore, query *CappedSafetyStockMilestoneQuery) []*CappedSafetyStockMilestone {
	return query.Apply(store.List())
}

// CappedSafetyStockMilestoneView how screens and exports show a capped safety stock milestone.
type CappedSafetyStockMilestoneView struct {
	Code             string
	TitleText        string
	LeadTimeDaysText string
	Capacity         string
	RevisionText     string
	Name             string
	ScoreText        string
	UnitPrice        string
	CategoryText     string
	RatioText        string
	StatusLabel      string
}

func ToCappedSafetyStockMilestoneView(item *CappedSafetyStockMilestone) *CappedSafetyStockMilestoneView {
	return &CappedSafetyStockMilestoneView{
		Code:             text.Truncate(item.Code, 80),
		TitleText:        item.Title,
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Capacity:         strconv.Itoa(item.Capacity),
		RevisionText:     strconv.Itoa(item.Revision),
		Name:             item.Name,
		ScoreText:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		UnitPrice:        strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		CategoryText:     item.Category,
		RatioText:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToCappedSafetyStockMilestoneViews(items []*CappedSafetyStockMilestone) []*CappedSafetyStockMilestoneView {
	views := []*CappedSafetyStockMilestoneView{}
	for _, item := range items {
		views = append(views, ToCappedSafetyStockMilestoneView(item))
	}
	return views
}

func SumCappedSafetyStockMilestoneView(view *CappedSafetyStockMilestoneView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return float64(parsedLeadTimeDays) + float64(parsedCapacity) + float64(parsedRevision), nil
}

// CappedSafetyStockMilestoneCoordinator moves capped safety stock milestones through their life cycle and
// keeps a journal of what it did.
type CappedSafetyStockMilestoneCoordinator struct {
	Store     CappedSafetyStockMilestoneStore
	Validator *CappedSafetyStockMilestoneValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CappedSafetyStockMilestoneCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedSafetyStockMilestoneCoordinator) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped safety stock milestone %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedSafetyStockMilestoneStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *CappedSafetyStockMilestoneCoordinator) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped safety stock milestone %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedSafetyStockMilestoneStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *CappedSafetyStockMilestoneCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCappedSafetyStockMilestoneCoordinator(store CappedSafetyStockMilestoneStore, clockValue clock.Clock) *CappedSafetyStockMilestoneCoordinator {
	return &CappedSafetyStockMilestoneCoordinator{
		Store:     store,
		Validator: DefaultCappedSafetyStockMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func CappedSafetyStockMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeCappedSafetyStockMilestoneLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
