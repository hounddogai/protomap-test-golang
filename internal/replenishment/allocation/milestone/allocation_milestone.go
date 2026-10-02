// Package milestone holds the allocation milestone records of replenishment's allocation work, and the rules,
// stores, and calculations around them.
package milestone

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationMilestoneStatus where a allocation milestone is in its life cycle.
type AllocationMilestoneStatus string

const (
	AllocationMilestoneStatusOpen     AllocationMilestoneStatus = "open"
	AllocationMilestoneStatusInReview AllocationMilestoneStatus = "in_review"
	AllocationMilestoneStatusResolved AllocationMilestoneStatus = "resolved"
	AllocationMilestoneStatusReopened AllocationMilestoneStatus = "reopened"
	AllocationMilestoneStatusArchived AllocationMilestoneStatus = "archived"
)

// AllocationMilestone is a allocation milestone as the allocation team keeps it.
type AllocationMilestone struct {
	Code        string
	Name        string
	BasketSize  int
	Quantity    int
	ExternalRef string
	Brand       string
	StoreID     string
	UpdatedAt   int
	TaxCode     string
	EndsAt      int
	Ceiling     float64
	Status      AllocationMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationMilestone) IsTerminal() bool {
	switch a.Status {
	case AllocationMilestoneStatusArchived:
		return true
	}
	return false
}

func (a *AllocationMilestone) CanMoveTo(next AllocationMilestoneStatus) bool {
	switch a.Status {
	case AllocationMilestoneStatusOpen:
		switch next {
		case AllocationMilestoneStatusResolved, AllocationMilestoneStatusArchived:
			return true
		}
		return false
	case AllocationMilestoneStatusInReview:
		return next == AllocationMilestoneStatusReopened || next == AllocationMilestoneStatusArchived
	case AllocationMilestoneStatusResolved:
		return next == AllocationMilestoneStatusReopened
	case AllocationMilestoneStatusReopened:
		return next == AllocationMilestoneStatusArchived
	}
	return false
}

func (a *AllocationMilestone) MoveTo(next AllocationMilestoneStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation milestone %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (a *AllocationMilestone) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Name)
}

func (a *AllocationMilestone) NetLoad() float64 {
	return math.Round((float64(a.UpdatedAt)-float64(a.EndsAt))*100) / 100
}

func (a *AllocationMilestone) Copy() *AllocationMilestone {
	return &AllocationMilestone{
		Code:        a.Code,
		Name:        a.Name,
		BasketSize:  a.BasketSize,
		Quantity:    a.Quantity,
		ExternalRef: a.ExternalRef,
		Brand:       a.Brand,
		StoreID:     a.StoreID,
		UpdatedAt:   a.UpdatedAt,
		TaxCode:     a.TaxCode,
		EndsAt:      a.EndsAt,
		Ceiling:     a.Ceiling,
		Status:      a.Status,
	}
}

func (a *AllocationMilestone) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAllocationMilestone starts a allocation milestone in status open.
func NewAllocationMilestone(code string, name string) *AllocationMilestone {
	return &AllocationMilestone{
		Code:        code,
		Name:        name,
		BasketSize:  0,
		Quantity:    0,
		ExternalRef: "",
		Brand:       "",
		StoreID:     "",
		UpdatedAt:   0,
		TaxCode:     "",
		EndsAt:      0,
		Ceiling:     0.0,
		Status:      AllocationMilestoneStatusOpen,
	}
}

// AllocationMilestoneRule is a rule a allocation milestone must pass. Check returns its problems, or none.
type AllocationMilestoneRule interface {
	Check(item *AllocationMilestone) []string
}

type AllocationMilestoneExternalRefLengthRule struct {
	MaxLength int
}

var _ AllocationMilestoneRule = (*AllocationMilestoneExternalRefLengthRule)(nil)

func (a *AllocationMilestoneExternalRefLengthRule) Check(item *AllocationMilestone) []string {
	size := len(item.ExternalRef)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationMilestoneEndsAtRangeRule struct {
	Min int
	Max int
}

var _ AllocationMilestoneRule = (*AllocationMilestoneEndsAtRangeRule)(nil)

func (a *AllocationMilestoneEndsAtRangeRule) Check(item *AllocationMilestone) []string {
	value := item.EndsAt
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, a.Max))
	}
	return problems
}

type AllocationMilestoneUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ AllocationMilestoneRule = (*AllocationMilestoneUpdatedAtRangeRule)(nil)

func (a *AllocationMilestoneUpdatedAtRangeRule) Check(item *AllocationMilestone) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, a.Max))
	}
	return problems
}

// AllocationMilestoneValidator runs every rule of a allocation milestone.
type AllocationMilestoneValidator struct {
	Rules []AllocationMilestoneRule
}

func (a *AllocationMilestoneValidator) Validate(item *AllocationMilestone) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AllocationMilestoneValidator) RequireValid(item *AllocationMilestone) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationMilestoneValidator) ValidateAll(items []*AllocationMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationMilestoneValidator() *AllocationMilestoneValidator {
	return &AllocationMilestoneValidator{
		Rules: []AllocationMilestoneRule{
			&AllocationMilestoneExternalRefLengthRule{MaxLength: 120},
			&AllocationMilestoneEndsAtRangeRule{Min: 64, Max: 255},
			&AllocationMilestoneUpdatedAtRangeRule{Min: 1000, Max: 86400},
		},
	}
}

// AllocationMilestoneStore keeps allocation milestones by code.
type AllocationMilestoneStore interface {
	Find(code string) (*AllocationMilestone, bool)
	Save(item *AllocationMilestone)
	Remove(code string) bool
	List() []*AllocationMilestone
}

// MemoryAllocationMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryAllocationMilestoneStore struct {
	Items map[string]*AllocationMilestone
	Order []string
}

var _ AllocationMilestoneStore = (*MemoryAllocationMilestoneStore)(nil)

func (m *MemoryAllocationMilestoneStore) Find(code string) (*AllocationMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationMilestoneStore) Save(item *AllocationMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationMilestoneStore) Remove(code string) bool {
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

func (m *MemoryAllocationMilestoneStore) List() []*AllocationMilestone {
	out := []*AllocationMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationMilestoneStore() AllocationMilestoneStore {
	return &MemoryAllocationMilestoneStore{Items: map[string]*AllocationMilestone{}, Order: []string{}}
}

// CachedAllocationMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedAllocationMilestoneStore struct {
	Inner  AllocationMilestoneStore
	Cache  *cache.TTLCache[*AllocationMilestone]
	Hits   int
	Misses int
}

var _ AllocationMilestoneStore = (*CachedAllocationMilestoneStore)(nil)

func (c *CachedAllocationMilestoneStore) Find(code string) (*AllocationMilestone, bool) {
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

func (c *CachedAllocationMilestoneStore) Save(item *AllocationMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationMilestoneStore) List() []*AllocationMilestone {
	return c.Inner.List()
}

func NewCachedAllocationMilestoneStore(inner AllocationMilestoneStore, ttl int, clockValue clock.Clock) AllocationMilestoneStore {
	return &CachedAllocationMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationMilestone](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationMilestoneQuery selects allocation milestones. Empty fields match all.
type AllocationMilestoneQuery struct {
	Name      string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (a *AllocationMilestoneQuery) Matches(item *AllocationMilestone) bool {
	if a.Name != "" && text.Normalize(item.Name) != text.Normalize(a.Name) {
		return false
	}
	if item.EndsAt < a.MinEndsAt {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationMilestoneQuery) Apply(items []*AllocationMilestone) []*AllocationMilestone {
	matched := collections.Filter(items, func(candidate *AllocationMilestone) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationMilestones(store AllocationMilestoneStore, query *AllocationMilestoneQuery) []*AllocationMilestone {
	return query.Apply(store.List())
}

// AllocationMilestoneView how screens and exports show a allocation milestone.
type AllocationMilestoneView struct {
	CodeText       string
	NameText       string
	BasketSizeText string
	Quantity       string
	ExternalRef    string
	Brand          string
	StoreID        string
	UpdatedAt      string
	TaxCode        string
	EndsAt         string
	Ceiling        string
	StatusLabel    string
}

func ToAllocationMilestoneView(item *AllocationMilestone) *AllocationMilestoneView {
	return &AllocationMilestoneView{
		CodeText:       text.Truncate(item.Code, 120),
		NameText:       item.Name,
		BasketSizeText: strconv.Itoa(item.BasketSize),
		Quantity:       strconv.Itoa(item.Quantity),
		ExternalRef:    item.ExternalRef,
		Brand:          item.Brand,
		StoreID:        item.StoreID,
		UpdatedAt:      strconv.Itoa(item.UpdatedAt),
		TaxCode:        text.Truncate(item.TaxCode, 40),
		EndsAt:         strconv.Itoa(item.EndsAt),
		Ceiling:        strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationMilestoneViews(items []*AllocationMilestone) []*AllocationMilestoneView {
	views := []*AllocationMilestoneView{}
	for _, item := range items {
		views = append(views, ToAllocationMilestoneView(item))
	}
	return views
}

func SumAllocationMilestoneView(view *AllocationMilestoneView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedBasketSize) + float64(parsedQuantity) + float64(parsedUpdatedAt), nil
}

// AllocationMilestoneService moves allocation milestones through their life cycle and keeps a journal of what
// it did.
type AllocationMilestoneService struct {
	Store     AllocationMilestoneStore
	Validator *AllocationMilestoneValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AllocationMilestoneService) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AllocationMilestoneService) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation milestone %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AllocationMilestoneStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (a *AllocationMilestoneService) Finish(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation milestone %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AllocationMilestoneStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (a *AllocationMilestoneService) Audit(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAllocationMilestoneService(store AllocationMilestoneStore, clockValue clock.Clock) *AllocationMilestoneService {
	return &AllocationMilestoneService{
		Store:     store,
		Validator: DefaultAllocationMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeAllocationMilestoneLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeAllocationMilestoneCode puts a allocation milestone code in its canonical AM- form.
func NormalizeAllocationMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AM-") {
		return clean
	}
	return fmt.Sprintf("AM-%v", strings.ReplaceAll(clean, " ", "-"))
}
