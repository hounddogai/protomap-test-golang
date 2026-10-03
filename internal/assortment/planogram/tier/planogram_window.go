package tier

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

// PlanogramWindowStatus where a planogram window is in its life cycle.
type PlanogramWindowStatus string

const (
	PlanogramWindowStatusDraft     PlanogramWindowStatus = "draft"
	PlanogramWindowStatusPending   PlanogramWindowStatus = "pending"
	PlanogramWindowStatusActive    PlanogramWindowStatus = "active"
	PlanogramWindowStatusSuspended PlanogramWindowStatus = "suspended"
	PlanogramWindowStatusClosed    PlanogramWindowStatus = "closed"
)

// PlanogramWindow is the record of a planogram window and its current status.
type PlanogramWindow struct {
	Code        string
	Name        string
	FloorValue  float64
	Margin      float64
	ExternalRef string
	Reviewer    string
	Status      PlanogramWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramWindow) IsTerminal() bool {
	switch p.Status {
	case PlanogramWindowStatusClosed:
		return true
	}
	return false
}

func (p *PlanogramWindow) CanMoveTo(next PlanogramWindowStatus) bool {
	switch p.Status {
	case PlanogramWindowStatusDraft:
		return next == PlanogramWindowStatusPending
	case PlanogramWindowStatusPending:
		switch next {
		case PlanogramWindowStatusSuspended, PlanogramWindowStatusClosed:
			return true
		}
		return false
	case PlanogramWindowStatusActive:
		return next == PlanogramWindowStatusClosed
	case PlanogramWindowStatusSuspended:
		switch next {
		case PlanogramWindowStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PlanogramWindow) MoveTo(next PlanogramWindowStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram window %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PlanogramWindow) Label() string {
	return fmt.Sprintf("%v %v", "planogram window", p.Code)
}

func (p *PlanogramWindow) ProjectedValue() float64 {
	return math.Round((p.FloorValue+p.Margin)*100) / 100
}

func (p *PlanogramWindow) Copy() *PlanogramWindow {
	return &PlanogramWindow{
		Code:        p.Code,
		Name:        p.Name,
		FloorValue:  p.FloorValue,
		Margin:      p.Margin,
		ExternalRef: p.ExternalRef,
		Reviewer:    p.Reviewer,
		Status:      p.Status,
	}
}

func (p *PlanogramWindow) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPlanogramWindow starts a planogram window in status draft.
func NewPlanogramWindow(code string, name string) *PlanogramWindow {
	return &PlanogramWindow{
		Code:        code,
		Name:        name,
		FloorValue:  0.0,
		Margin:      0.0,
		ExternalRef: "",
		Reviewer:    "",
		Status:      PlanogramWindowStatusDraft,
	}
}

// PlanogramWindowRule is a rule a planogram window must pass. Check returns its problems, or none.
type PlanogramWindowRule interface {
	Check(item *PlanogramWindow) []string
}

type PlanogramWindowMarginRangeRule struct {
	Min float64
	Max float64
}

var _ PlanogramWindowRule = (*PlanogramWindowMarginRangeRule)(nil)

func (p *PlanogramWindowMarginRangeRule) Check(item *PlanogramWindow) []string {
	value := item.Margin
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, p.Max))
	}
	return problems
}

type PlanogramWindowReviewerLengthRule struct {
	MaxLength int
}

var _ PlanogramWindowRule = (*PlanogramWindowReviewerLengthRule)(nil)

func (p *PlanogramWindowReviewerLengthRule) Check(item *PlanogramWindow) []string {
	size := len(item.Reviewer)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramWindowRequiredReviewerRule struct {
	Message string
}

var _ PlanogramWindowRule = (*PlanogramWindowRequiredReviewerRule)(nil)

func (p *PlanogramWindowRequiredReviewerRule) Check(item *PlanogramWindow) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramWindowCodeLengthRule struct {
	MaxLength int
}

var _ PlanogramWindowRule = (*PlanogramWindowCodeLengthRule)(nil)

func (p *PlanogramWindowCodeLengthRule) Check(item *PlanogramWindow) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramWindowRequiredExternalRefRule struct {
	Message string
}

var _ PlanogramWindowRule = (*PlanogramWindowRequiredExternalRefRule)(nil)

func (p *PlanogramWindowRequiredExternalRefRule) Check(item *PlanogramWindow) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PlanogramWindowValidator runs every rule of a planogram window.
type PlanogramWindowValidator struct {
	Rules []PlanogramWindowRule
}

func (p *PlanogramWindowValidator) Validate(item *PlanogramWindow) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PlanogramWindowValidator) RequireValid(item *PlanogramWindow) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramWindowValidator) ValidateAll(items []*PlanogramWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramWindowValidator() *PlanogramWindowValidator {
	return &PlanogramWindowValidator{
		Rules: []PlanogramWindowRule{
			&PlanogramWindowMarginRangeRule{Min: 9.4, Max: 1767.7},
			&PlanogramWindowReviewerLengthRule{MaxLength: 80},
			&PlanogramWindowRequiredReviewerRule{Message: "planogram window needs a value"},
			&PlanogramWindowCodeLengthRule{MaxLength: 120},
			&PlanogramWindowRequiredExternalRefRule{Message: "planogram window needs an entry"},
		},
	}
}

// PlanogramWindowStore keeps planogram windows by code.
type PlanogramWindowStore interface {
	Find(code string) (*PlanogramWindow, bool)
	Save(item *PlanogramWindow)
	Remove(code string) bool
	List() []*PlanogramWindow
}

// MemoryPlanogramWindowStore keeps records in memory, in the order they were first saved.
type MemoryPlanogramWindowStore struct {
	Items map[string]*PlanogramWindow
	Order []string
}

var _ PlanogramWindowStore = (*MemoryPlanogramWindowStore)(nil)

func (m *MemoryPlanogramWindowStore) Find(code string) (*PlanogramWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPlanogramWindowStore) Save(item *PlanogramWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPlanogramWindowStore) Remove(code string) bool {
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

func (m *MemoryPlanogramWindowStore) List() []*PlanogramWindow {
	out := []*PlanogramWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPlanogramWindowStore() PlanogramWindowStore {
	return &MemoryPlanogramWindowStore{Items: map[string]*PlanogramWindow{}, Order: []string{}}
}

// CachedPlanogramWindowStore serves reads from a short-lived cache in front of another store.
type CachedPlanogramWindowStore struct {
	Inner  PlanogramWindowStore
	Cache  *cache.TTLCache[*PlanogramWindow]
	Hits   int
	Misses int
}

var _ PlanogramWindowStore = (*CachedPlanogramWindowStore)(nil)

func (c *CachedPlanogramWindowStore) Find(code string) (*PlanogramWindow, bool) {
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

func (c *CachedPlanogramWindowStore) Save(item *PlanogramWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPlanogramWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPlanogramWindowStore) List() []*PlanogramWindow {
	return c.Inner.List()
}

func NewCachedPlanogramWindowStore(inner PlanogramWindowStore, ttl int, clockValue clock.Clock) PlanogramWindowStore {
	return &CachedPlanogramWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PlanogramWindow](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PlanogramWindowQuery selects planogram windows. Empty fields match all.
type PlanogramWindowQuery struct {
	Name      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (p *PlanogramWindowQuery) Matches(item *PlanogramWindow) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.Margin < p.MinMargin {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PlanogramWindowQuery) Apply(items []*PlanogramWindow) []*PlanogramWindow {
	matched := collections.Filter(items, func(candidate *PlanogramWindow) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPlanogramWindows(store PlanogramWindowStore, query *PlanogramWindowQuery) []*PlanogramWindow {
	return query.Apply(store.List())
}

// PlanogramWindowView how screens and exports show a planogram window.
type PlanogramWindowView struct {
	CodeText    string
	Name        string
	FloorValue  string
	MarginText  string
	ExternalRef string
	Reviewer    string
	StatusLabel string
}

func ToPlanogramWindowView(item *PlanogramWindow) *PlanogramWindowView {
	return &PlanogramWindowView{
		CodeText:    text.Truncate(item.Code, 80),
		Name:        text.Truncate(item.Name, 64),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		MarginText:  strconv.FormatFloat(item.Margin, 'f', 2, 64),
		ExternalRef: item.ExternalRef,
		Reviewer:    item.Reviewer,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramWindowViews(items []*PlanogramWindow) []*PlanogramWindowView {
	views := []*PlanogramWindowView{}
	for _, item := range items {
		views = append(views, ToPlanogramWindowView(item))
	}
	return views
}

func SumPlanogramWindowView(view *PlanogramWindowView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedFloorValue + parsedMargin, nil
}

// ClassifyPlanogramWindow names the band a planogram window score falls in.
func ClassifyPlanogramWindow(score float64) string {
	if score < 8.1 {
		return "critical"
	}
	if score < 77.5 {
		return "high"
	}
	return "ok"
}

// PlanogramWindowBudgetFit counts how many amounts fit in a budget of 57829.0, in order.
func PlanogramWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 57829.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PlanogramWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergePlanogramWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
