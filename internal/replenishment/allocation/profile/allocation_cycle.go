package profile

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationCycleStatus where a allocation cycle is in its life cycle.
type AllocationCycleStatus string

const (
	AllocationCycleStatusDraft     AllocationCycleStatus = "draft"
	AllocationCycleStatusPending   AllocationCycleStatus = "pending"
	AllocationCycleStatusActive    AllocationCycleStatus = "active"
	AllocationCycleStatusSuspended AllocationCycleStatus = "suspended"
	AllocationCycleStatusClosed    AllocationCycleStatus = "closed"
)

// AllocationCycle is a allocation cycle as the allocation team keeps it.
type AllocationCycle struct {
	Code     string
	Name     string
	OwnerID  string
	Reviewer string
	Unit     string
	Margin   float64
	Status   AllocationCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationCycle) IsTerminal() bool {
	switch a.Status {
	case AllocationCycleStatusClosed:
		return true
	}
	return false
}

func (a *AllocationCycle) CanMoveTo(next AllocationCycleStatus) bool {
	switch a.Status {
	case AllocationCycleStatusDraft:
		switch next {
		case AllocationCycleStatusActive:
			return true
		}
		return false
	case AllocationCycleStatusPending:
		switch next {
		case AllocationCycleStatusActive, AllocationCycleStatusClosed:
			return true
		}
		return false
	case AllocationCycleStatusActive:
		switch next {
		case AllocationCycleStatusSuspended:
			return true
		}
		return false
	case AllocationCycleStatusSuspended:
		switch next {
		case AllocationCycleStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationCycle) MoveTo(next AllocationCycleStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation cycle %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationCycle) Label() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Name)
}

func (a *AllocationCycle) MeasuredValue() float64 {
	return a.Margin
}

func (a *AllocationCycle) Copy() *AllocationCycle {
	return &AllocationCycle{
		Code:     a.Code,
		Name:     a.Name,
		OwnerID:  a.OwnerID,
		Reviewer: a.Reviewer,
		Unit:     a.Unit,
		Margin:   a.Margin,
		Status:   a.Status,
	}
}

func (a *AllocationCycle) GroupKey() string {
	return text.Normalize(a.Unit)
}

// NewAllocationCycle starts a allocation cycle in status draft.
func NewAllocationCycle(code string, name string) *AllocationCycle {
	return &AllocationCycle{
		Code:     code,
		Name:     name,
		OwnerID:  "",
		Reviewer: "",
		Unit:     "",
		Margin:   0.0,
		Status:   AllocationCycleStatusDraft,
	}
}

// AllocationCycleRule is a rule a allocation cycle must pass. Check returns its problems, or none.
type AllocationCycleRule interface {
	Check(item *AllocationCycle) []string
}

type AllocationCycleReviewerLengthRule struct {
	MaxLength int
}

var _ AllocationCycleRule = (*AllocationCycleReviewerLengthRule)(nil)

func (a *AllocationCycleReviewerLengthRule) Check(item *AllocationCycle) []string {
	size := len(item.Reviewer)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationCycleAllowedCodeRule struct {
	Allowed []string
}

var _ AllocationCycleRule = (*AllocationCycleAllowedCodeRule)(nil)

func (a *AllocationCycleAllowedCodeRule) Check(item *AllocationCycle) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type AllocationCycleOwnerIDLengthRule struct {
	MaxLength int
}

var _ AllocationCycleRule = (*AllocationCycleOwnerIDLengthRule)(nil)

func (a *AllocationCycleOwnerIDLengthRule) Check(item *AllocationCycle) []string {
	size := len(item.OwnerID)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationCycleCodeLengthRule struct {
	MaxLength int
}

var _ AllocationCycleRule = (*AllocationCycleCodeLengthRule)(nil)

func (a *AllocationCycleCodeLengthRule) Check(item *AllocationCycle) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationCycleRequiredOwnerIDRule struct {
	Message string
}

var _ AllocationCycleRule = (*AllocationCycleRequiredOwnerIDRule)(nil)

func (a *AllocationCycleRequiredOwnerIDRule) Check(item *AllocationCycle) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationCycleCodePrefixRule struct {
	Prefix string
}

var _ AllocationCycleRule = (*AllocationCycleCodePrefixRule)(nil)

func (a *AllocationCycleCodePrefixRule) Check(item *AllocationCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

// AllocationCycleValidator runs every rule of a allocation cycle.
type AllocationCycleValidator struct {
	Rules []AllocationCycleRule
}

func (a *AllocationCycleValidator) Validate(item *AllocationCycle) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AllocationCycleValidator) RequireValid(item *AllocationCycle) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationCycleValidator) ValidateAll(items []*AllocationCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationCycleValidator() *AllocationCycleValidator {
	return &AllocationCycleValidator{
		Rules: []AllocationCycleRule{
			&AllocationCycleReviewerLengthRule{MaxLength: 86400},
			&AllocationCycleAllowedCodeRule{Allowed: []string{"lenient", "legacy", "seasonal"}},
			&AllocationCycleOwnerIDLengthRule{MaxLength: 1000},
			&AllocationCycleCodeLengthRule{MaxLength: 1000},
			&AllocationCycleRequiredOwnerIDRule{Message: "allocation cycle needs a value"},
			&AllocationCycleCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// AllocationCycleStore keeps allocation cycles by code.
type AllocationCycleStore interface {
	Find(code string) (*AllocationCycle, bool)
	Save(item *AllocationCycle)
	Remove(code string) bool
	List() []*AllocationCycle
}

// MemoryAllocationCycleStore keeps records in memory, in the order they were first saved.
type MemoryAllocationCycleStore struct {
	Items map[string]*AllocationCycle
	Order []string
}

var _ AllocationCycleStore = (*MemoryAllocationCycleStore)(nil)

func (m *MemoryAllocationCycleStore) Find(code string) (*AllocationCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationCycleStore) Save(item *AllocationCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationCycleStore) Remove(code string) bool {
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

func (m *MemoryAllocationCycleStore) List() []*AllocationCycle {
	out := []*AllocationCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationCycleStore() AllocationCycleStore {
	return &MemoryAllocationCycleStore{Items: map[string]*AllocationCycle{}, Order: []string{}}
}

// CachedAllocationCycleStore serves reads from a short-lived cache in front of another store.
type CachedAllocationCycleStore struct {
	Inner  AllocationCycleStore
	Cache  *cache.TTLCache[*AllocationCycle]
	Hits   int
	Misses int
}

var _ AllocationCycleStore = (*CachedAllocationCycleStore)(nil)

func (c *CachedAllocationCycleStore) Find(code string) (*AllocationCycle, bool) {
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

func (c *CachedAllocationCycleStore) Save(item *AllocationCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationCycleStore) List() []*AllocationCycle {
	return c.Inner.List()
}

func NewCachedAllocationCycleStore(inner AllocationCycleStore, ttl int, clockValue clock.Clock) AllocationCycleStore {
	return &CachedAllocationCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationCycle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationCycleQuery selects allocation cycles. Empty fields match all.
type AllocationCycleQuery struct {
	Unit      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (a *AllocationCycleQuery) Matches(item *AllocationCycle) bool {
	if a.Unit != "" && text.Normalize(item.Unit) != text.Normalize(a.Unit) {
		return false
	}
	if item.Margin < a.MinMargin {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationCycleQuery) Apply(items []*AllocationCycle) []*AllocationCycle {
	matched := collections.Filter(items, func(candidate *AllocationCycle) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationCycles(store AllocationCycleStore, query *AllocationCycleQuery) []*AllocationCycle {
	return query.Apply(store.List())
}

// AllocationCycleView how screens and exports show a allocation cycle.
type AllocationCycleView struct {
	Code        string
	Name        string
	OwnerID     string
	Reviewer    string
	UnitText    string
	Margin      string
	StatusLabel string
}

func ToAllocationCycleView(item *AllocationCycle) *AllocationCycleView {
	return &AllocationCycleView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 80),
		OwnerID:     item.OwnerID,
		Reviewer:    item.Reviewer,
		UnitText:    text.Truncate(item.Unit, 40),
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationCycleViews(items []*AllocationCycle) []*AllocationCycleView {
	views := []*AllocationCycleView{}
	for _, item := range items {
		views = append(views, ToAllocationCycleView(item))
	}
	return views
}

func SumAllocationCycleView(view *AllocationCycleView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedMargin, nil
}

func AllocationCycleBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// AllocationCycleBudgetFit counts how many amounts fit in a budget of 46539.0, in order.
func AllocationCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 46539.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyAllocationCycle names the band a allocation cycle score falls in.
func ClassifyAllocationCycle(score float64) string {
	if score < 11.5 {
		return "medium"
	}
	if score < 65.3 {
		return "low"
	}
	if score < 84.2 {
		return "high"
	}
	if score < 85.7 {
		return "critical"
	}
	return "watch"
}

func AllocationCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
