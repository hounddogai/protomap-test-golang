// Package milestone holds the transfer milestone records of replenishment's transfer work, and the rules,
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferMilestoneStatus where a transfer milestone is in its life cycle.
type TransferMilestoneStatus string

const (
	TransferMilestoneStatusPlanned    TransferMilestoneStatus = "planned"
	TransferMilestoneStatusScheduled  TransferMilestoneStatus = "scheduled"
	TransferMilestoneStatusInProgress TransferMilestoneStatus = "in_progress"
	TransferMilestoneStatusCompleted  TransferMilestoneStatus = "completed"
	TransferMilestoneStatusCancelled  TransferMilestoneStatus = "cancelled"
)

// TransferMilestone is a transfer milestone. Its code is unique within a tenant.
type TransferMilestone struct {
	Code        string
	Title       string
	Category    string
	VendorID    string
	Description string
	Unit        string
	Attempts    int
	UpdatedAt   int
	Status      TransferMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tm *TransferMilestone) IsTerminal() bool {
	switch tm.Status {
	case TransferMilestoneStatusCancelled:
		return true
	}
	return false
}

func (tm *TransferMilestone) CanMoveTo(next TransferMilestoneStatus) bool {
	switch tm.Status {
	case TransferMilestoneStatusPlanned:
		return next == TransferMilestoneStatusCancelled
	case TransferMilestoneStatusScheduled:
		switch next {
		case TransferMilestoneStatusInProgress, TransferMilestoneStatusCancelled:
			return true
		}
		return false
	case TransferMilestoneStatusInProgress:
		switch next {
		case TransferMilestoneStatusCancelled:
			return true
		}
		return false
	case TransferMilestoneStatusCompleted:
		switch next {
		case TransferMilestoneStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (tm *TransferMilestone) MoveTo(next TransferMilestoneStatus) error {
	if !tm.CanMoveTo(next) {
		return fmt.Errorf("transfer milestone %v cannot move from %v to %v", tm.Code, tm.Status, next)
	}
	tm.Status = next
	tm.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (tm *TransferMilestone) Label() string {
	return fmt.Sprintf("%v (%v)", tm.Code, tm.Title)
}

func (tm *TransferMilestone) ProjectedTotal() float64 {
	return math.Round((float64(tm.UpdatedAt)-float64(tm.Attempts))*100) / 100
}

func (tm *TransferMilestone) Copy() *TransferMilestone {
	return &TransferMilestone{
		Code:        tm.Code,
		Title:       tm.Title,
		Category:    tm.Category,
		VendorID:    tm.VendorID,
		Description: tm.Description,
		Unit:        tm.Unit,
		Attempts:    tm.Attempts,
		UpdatedAt:   tm.UpdatedAt,
		Status:      tm.Status,
	}
}

func (tm *TransferMilestone) GroupKey() string {
	return text.Normalize(tm.Category)
}

// NewTransferMilestone starts a transfer milestone in status planned.
func NewTransferMilestone(code string, title string) *TransferMilestone {
	return &TransferMilestone{
		Code:        code,
		Title:       title,
		Category:    "",
		VendorID:    "",
		Description: "",
		Unit:        "",
		Attempts:    0,
		UpdatedAt:   0,
		Status:      TransferMilestoneStatusPlanned,
	}
}

// TransferMilestoneRule is a rule a transfer milestone must pass. Check returns its problems, or none.
type TransferMilestoneRule interface {
	Check(item *TransferMilestone) []string
}

type TransferMilestoneAllowedCodeRule struct {
	Allowed []string
}

var _ TransferMilestoneRule = (*TransferMilestoneAllowedCodeRule)(nil)

func (tmacr *TransferMilestoneAllowedCodeRule) Check(item *TransferMilestone) []string {
	if len(tmacr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tmacr.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is expired", item.Code)}
	}
	return []string{}
}

type TransferMilestoneUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ TransferMilestoneRule = (*TransferMilestoneUpdatedAtRangeRule)(nil)

func (tmuarr *TransferMilestoneUpdatedAtRangeRule) Check(item *TransferMilestone) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < tmuarr.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, tmuarr.Min))
	}
	if value > tmuarr.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, tmuarr.Max))
	}
	return problems
}

type TransferMilestoneRequiredCategoryRule struct {
	Message string
}

var _ TransferMilestoneRule = (*TransferMilestoneRequiredCategoryRule)(nil)

func (tmrcr *TransferMilestoneRequiredCategoryRule) Check(item *TransferMilestone) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{tmrcr.Message}
	}
	return []string{}
}

// TransferMilestoneValidator runs every rule of a transfer milestone.
type TransferMilestoneValidator struct {
	Rules []TransferMilestoneRule
}

func (tmv *TransferMilestoneValidator) Validate(item *TransferMilestone) []string {
	problems := []string{}
	for _, rule := range tmv.Rules {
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

func (tmv *TransferMilestoneValidator) RequireValid(item *TransferMilestone) error {
	problems := tmv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tmv *TransferMilestoneValidator) ValidateAll(items []*TransferMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tmv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferMilestoneValidator() *TransferMilestoneValidator {
	return &TransferMilestoneValidator{
		Rules: []TransferMilestoneRule{
			&TransferMilestoneAllowedCodeRule{Allowed: []string{}},
			&TransferMilestoneUpdatedAtRangeRule{Min: 32, Max: 3600},
			&TransferMilestoneRequiredCategoryRule{Message: "transfer milestone needs an entry"},
		},
	}
}

// TransferMilestoneStore keeps transfer milestones by code.
type TransferMilestoneStore interface {
	Find(code string) (*TransferMilestone, bool)
	Save(item *TransferMilestone)
	Remove(code string) bool
	List() []*TransferMilestone
}

// MemoryTransferMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryTransferMilestoneStore struct {
	Items map[string]*TransferMilestone
	Order []string
}

var _ TransferMilestoneStore = (*MemoryTransferMilestoneStore)(nil)

func (m *MemoryTransferMilestoneStore) Find(code string) (*TransferMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferMilestoneStore) Save(item *TransferMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferMilestoneStore) Remove(code string) bool {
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

func (m *MemoryTransferMilestoneStore) List() []*TransferMilestone {
	out := []*TransferMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferMilestoneStore() TransferMilestoneStore {
	return &MemoryTransferMilestoneStore{Items: map[string]*TransferMilestone{}, Order: []string{}}
}

// CachedTransferMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedTransferMilestoneStore struct {
	Inner  TransferMilestoneStore
	Cache  *cache.TTLCache[*TransferMilestone]
	Hits   int
	Misses int
}

var _ TransferMilestoneStore = (*CachedTransferMilestoneStore)(nil)

func (c *CachedTransferMilestoneStore) Find(code string) (*TransferMilestone, bool) {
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

func (c *CachedTransferMilestoneStore) Save(item *TransferMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferMilestoneStore) List() []*TransferMilestone {
	return c.Inner.List()
}

func NewCachedTransferMilestoneStore(inner TransferMilestoneStore, ttl int, clockValue clock.Clock) TransferMilestoneStore {
	return &CachedTransferMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferMilestoneQuery selects transfer milestones. Empty fields match all.
type TransferMilestoneQuery struct {
	Category     string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (tmq *TransferMilestoneQuery) Matches(item *TransferMilestone) bool {
	if tmq.Category != "" && text.Normalize(item.Category) != text.Normalize(tmq.Category) {
		return false
	}
	if item.UpdatedAt < tmq.MinUpdatedAt {
		return false
	}
	if len(tmq.Statuses) > 0 && !slices.Contains(tmq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tmq *TransferMilestoneQuery) Apply(items []*TransferMilestone) []*TransferMilestone {
	matched := collections.Filter(items, func(candidate *TransferMilestone) bool { return tmq.Matches(candidate) })
	if tmq.Limit > 0 && len(matched) > tmq.Limit {
		return collections.Take(matched, tmq.Limit)
	}
	return matched
}

func FindTransferMilestones(store TransferMilestoneStore, query *TransferMilestoneQuery) []*TransferMilestone {
	return query.Apply(store.List())
}

// TransferMilestoneView how screens and exports show a transfer milestone.
type TransferMilestoneView struct {
	Code         string
	Title        string
	Category     string
	VendorIDText string
	Description  string
	Unit         string
	Attempts     string
	UpdatedAt    string
	StatusLabel  string
}

func ToTransferMilestoneView(item *TransferMilestone) *TransferMilestoneView {
	return &TransferMilestoneView{
		Code:         text.Truncate(item.Code, 80),
		Title:        item.Title,
		Category:     item.Category,
		VendorIDText: item.VendorID,
		Description:  item.Description,
		Unit:         item.Unit,
		Attempts:     strconv.Itoa(item.Attempts),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTransferMilestoneViews(items []*TransferMilestone) []*TransferMilestoneView {
	views := []*TransferMilestoneView{}
	for _, item := range items {
		views = append(views, ToTransferMilestoneView(item))
	}
	return views
}

func SumTransferMilestoneView(view *TransferMilestoneView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedUpdatedAt), nil
}

func TransferMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.75
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// TransferMilestoneBudgetFit counts how many amounts fit in a budget of 37098.0, in order.
func TransferMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 37098.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
