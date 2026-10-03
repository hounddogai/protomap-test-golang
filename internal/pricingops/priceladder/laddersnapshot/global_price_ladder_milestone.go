package laddersnapshot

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

// GlobalPriceLadderMilestoneStatus where a global price ladder milestone is in its life cycle.
type GlobalPriceLadderMilestoneStatus string

const (
	GlobalPriceLadderMilestoneStatusOpen     GlobalPriceLadderMilestoneStatus = "open"
	GlobalPriceLadderMilestoneStatusInReview GlobalPriceLadderMilestoneStatus = "in_review"
	GlobalPriceLadderMilestoneStatusResolved GlobalPriceLadderMilestoneStatus = "resolved"
	GlobalPriceLadderMilestoneStatusReopened GlobalPriceLadderMilestoneStatus = "reopened"
	GlobalPriceLadderMilestoneStatusArchived GlobalPriceLadderMilestoneStatus = "archived"
)

// GlobalPriceLadderMilestone is one global price ladder milestone, with what the planners need to act on it.
type GlobalPriceLadderMilestone struct {
	Code         string
	Name         string
	MarginRate   float64
	ContactEmail string
	Summary      string
	Unit         string
	DiscountRate float64
	Source       string
	StartsAt     int
	Status       GlobalPriceLadderMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalPriceLadderMilestone) IsTerminal() bool {
	switch g.Status {
	case GlobalPriceLadderMilestoneStatusArchived:
		return true
	}
	return false
}

func (g *GlobalPriceLadderMilestone) CanMoveTo(next GlobalPriceLadderMilestoneStatus) bool {
	switch g.Status {
	case GlobalPriceLadderMilestoneStatusOpen:
		switch next {
		case GlobalPriceLadderMilestoneStatusReopened:
			return true
		}
		return false
	case GlobalPriceLadderMilestoneStatusInReview:
		switch next {
		case GlobalPriceLadderMilestoneStatusArchived:
			return true
		}
		return false
	case GlobalPriceLadderMilestoneStatusResolved:
		return next == GlobalPriceLadderMilestoneStatusReopened || next == GlobalPriceLadderMilestoneStatusArchived
	case GlobalPriceLadderMilestoneStatusReopened:
		return next == GlobalPriceLadderMilestoneStatusArchived
	}
	return false
}

func (g *GlobalPriceLadderMilestone) MoveTo(next GlobalPriceLadderMilestoneStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global price ladder milestone %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.StartsAt = int(time.Now().Unix())
	return nil
}

func (g *GlobalPriceLadderMilestone) Label() string {
	return fmt.Sprintf("%v %v", "global price ladder milestone", g.Code)
}

func (g *GlobalPriceLadderMilestone) NetLoad() float64 {
	return math.Round(g.MarginRate*g.DiscountRate*100) / 100
}

func (g *GlobalPriceLadderMilestone) Copy() *GlobalPriceLadderMilestone {
	return &GlobalPriceLadderMilestone{
		Code:         g.Code,
		Name:         g.Name,
		MarginRate:   g.MarginRate,
		ContactEmail: g.ContactEmail,
		Summary:      g.Summary,
		Unit:         g.Unit,
		DiscountRate: g.DiscountRate,
		Source:       g.Source,
		StartsAt:     g.StartsAt,
		Status:       g.Status,
	}
}

func (g *GlobalPriceLadderMilestone) GroupKey() string {
	return text.Normalize(g.Unit)
}

// NewGlobalPriceLadderMilestone starts a global price ladder milestone in status open.
func NewGlobalPriceLadderMilestone(code string, name string) *GlobalPriceLadderMilestone {
	return &GlobalPriceLadderMilestone{
		Code:         code,
		Name:         name,
		MarginRate:   0.0,
		ContactEmail: "",
		Summary:      "",
		Unit:         "",
		DiscountRate: 0.0,
		Source:       "",
		StartsAt:     0,
		Status:       GlobalPriceLadderMilestoneStatusOpen,
	}
}

// GlobalPriceLadderMilestoneRule is a rule a global price ladder milestone must pass. Check returns its
// problems, or none.
type GlobalPriceLadderMilestoneRule interface {
	Check(item *GlobalPriceLadderMilestone) []string
}

type GlobalPriceLadderMilestoneMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalPriceLadderMilestoneRule = (*GlobalPriceLadderMilestoneMarginRateRangeRule)(nil)

func (g *GlobalPriceLadderMilestoneMarginRateRangeRule) Check(item *GlobalPriceLadderMilestone) []string {
	value := item.MarginRate
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

type GlobalPriceLadderMilestoneRequiredSummaryRule struct {
	Message string
}

var _ GlobalPriceLadderMilestoneRule = (*GlobalPriceLadderMilestoneRequiredSummaryRule)(nil)

func (g *GlobalPriceLadderMilestoneRequiredSummaryRule) Check(item *GlobalPriceLadderMilestone) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalPriceLadderMilestoneRequiredCodeRule struct {
	Message string
}

var _ GlobalPriceLadderMilestoneRule = (*GlobalPriceLadderMilestoneRequiredCodeRule)(nil)

func (g *GlobalPriceLadderMilestoneRequiredCodeRule) Check(item *GlobalPriceLadderMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

// GlobalPriceLadderMilestoneValidator runs every rule of a global price ladder milestone.
type GlobalPriceLadderMilestoneValidator struct {
	Rules []GlobalPriceLadderMilestoneRule
}

func (g *GlobalPriceLadderMilestoneValidator) Validate(item *GlobalPriceLadderMilestone) []string {
	problems := []string{}
	for _, rule := range g.Rules {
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

func (g *GlobalPriceLadderMilestoneValidator) RequireValid(item *GlobalPriceLadderMilestone) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalPriceLadderMilestoneValidator) ValidateAll(items []*GlobalPriceLadderMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalPriceLadderMilestoneValidator() *GlobalPriceLadderMilestoneValidator {
	return &GlobalPriceLadderMilestoneValidator{
		Rules: []GlobalPriceLadderMilestoneRule{
			&GlobalPriceLadderMilestoneMarginRateRangeRule{Min: 5.3, Max: 2300.1},
			&GlobalPriceLadderMilestoneRequiredSummaryRule{
				Message: "global price ladder milestone needs a value",
			},
			&GlobalPriceLadderMilestoneRequiredCodeRule{Message: "global price ladder milestone needs an entry"},
		},
	}
}

// GlobalPriceLadderMilestoneStore keeps global price ladder milestones by code.
type GlobalPriceLadderMilestoneStore interface {
	Find(code string) (*GlobalPriceLadderMilestone, bool)
	Save(item *GlobalPriceLadderMilestone)
	Remove(code string) bool
	List() []*GlobalPriceLadderMilestone
}

// MemoryGlobalPriceLadderMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryGlobalPriceLadderMilestoneStore struct {
	Items map[string]*GlobalPriceLadderMilestone
	Order []string
}

var _ GlobalPriceLadderMilestoneStore = (*MemoryGlobalPriceLadderMilestoneStore)(nil)

func (m *MemoryGlobalPriceLadderMilestoneStore) Find(code string) (*GlobalPriceLadderMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalPriceLadderMilestoneStore) Save(item *GlobalPriceLadderMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalPriceLadderMilestoneStore) Remove(code string) bool {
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

func (m *MemoryGlobalPriceLadderMilestoneStore) List() []*GlobalPriceLadderMilestone {
	out := []*GlobalPriceLadderMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalPriceLadderMilestoneStore() GlobalPriceLadderMilestoneStore {
	return &MemoryGlobalPriceLadderMilestoneStore{
		Items: map[string]*GlobalPriceLadderMilestone{},
		Order: []string{},
	}
}

// CachedGlobalPriceLadderMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedGlobalPriceLadderMilestoneStore struct {
	Inner  GlobalPriceLadderMilestoneStore
	Cache  *cache.TTLCache[*GlobalPriceLadderMilestone]
	Hits   int
	Misses int
}

var _ GlobalPriceLadderMilestoneStore = (*CachedGlobalPriceLadderMilestoneStore)(nil)

func (c *CachedGlobalPriceLadderMilestoneStore) Find(code string) (*GlobalPriceLadderMilestone, bool) {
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

func (c *CachedGlobalPriceLadderMilestoneStore) Save(item *GlobalPriceLadderMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalPriceLadderMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalPriceLadderMilestoneStore) List() []*GlobalPriceLadderMilestone {
	return c.Inner.List()
}

func NewCachedGlobalPriceLadderMilestoneStore(inner GlobalPriceLadderMilestoneStore, ttl int, clockValue clock.Clock) GlobalPriceLadderMilestoneStore {
	return &CachedGlobalPriceLadderMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalPriceLadderMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalPriceLadderMilestoneQuery selects global price ladder milestones. Empty fields match all.
type GlobalPriceLadderMilestoneQuery struct {
	Unit            string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (g *GlobalPriceLadderMilestoneQuery) Matches(item *GlobalPriceLadderMilestone) bool {
	if g.Unit != "" && text.Normalize(item.Unit) != text.Normalize(g.Unit) {
		return false
	}
	if item.DiscountRate < g.MinDiscountRate {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalPriceLadderMilestoneQuery) Apply(items []*GlobalPriceLadderMilestone) []*GlobalPriceLadderMilestone {
	matched := collections.Filter(items, func(candidate *GlobalPriceLadderMilestone) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalPriceLadderMilestones(store GlobalPriceLadderMilestoneStore, query *GlobalPriceLadderMilestoneQuery) []*GlobalPriceLadderMilestone {
	return query.Apply(store.List())
}

// GlobalPriceLadderMilestoneView how screens and exports show a global price ladder milestone.
type GlobalPriceLadderMilestoneView struct {
	Code             string
	Name             string
	MarginRate       string
	ContactEmail     string
	SummaryText      string
	Unit             string
	DiscountRateText string
	Source           string
	StartsAt         string
	StatusLabel      string
}

func ToGlobalPriceLadderMilestoneView(item *GlobalPriceLadderMilestone) *GlobalPriceLadderMilestoneView {
	return &GlobalPriceLadderMilestoneView{
		Code:             text.Truncate(item.Code, 64),
		Name:             item.Name,
		MarginRate:       strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		ContactEmail:     text.Truncate(item.ContactEmail, 40),
		SummaryText:      item.Summary,
		Unit:             text.Truncate(item.Unit, 80),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Source:           text.Truncate(item.Source, 80),
		StartsAt:         strconv.Itoa(item.StartsAt),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalPriceLadderMilestoneViews(items []*GlobalPriceLadderMilestone) []*GlobalPriceLadderMilestoneView {
	views := []*GlobalPriceLadderMilestoneView{}
	for _, item := range items {
		views = append(views, ToGlobalPriceLadderMilestoneView(item))
	}
	return views
}

func SumGlobalPriceLadderMilestoneView(view *GlobalPriceLadderMilestoneView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedMarginRate + parsedDiscountRate + float64(parsedStartsAt), nil
}

func GlobalPriceLadderMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.13
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func GlobalPriceLadderMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// ClassifyGlobalPriceLadderMilestone names the band a global price ladder milestone score falls in.
func ClassifyGlobalPriceLadderMilestone(score float64) string {
	if score < 33.5 {
		return "high"
	}
	if score < 57.9 {
		return "ok"
	}
	if score < 82.9 {
		return "minimal"
	}
	return "elevated"
}
