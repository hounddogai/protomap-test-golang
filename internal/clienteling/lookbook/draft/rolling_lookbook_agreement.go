package draft

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingLookbookAgreementStatus where a rolling lookbook agreement is in its life cycle.
type RollingLookbookAgreementStatus string

const (
	RollingLookbookAgreementStatusPlanned    RollingLookbookAgreementStatus = "planned"
	RollingLookbookAgreementStatusScheduled  RollingLookbookAgreementStatus = "scheduled"
	RollingLookbookAgreementStatusInProgress RollingLookbookAgreementStatus = "in_progress"
	RollingLookbookAgreementStatusCompleted  RollingLookbookAgreementStatus = "completed"
	RollingLookbookAgreementStatusCancelled  RollingLookbookAgreementStatus = "cancelled"
)

// RollingLookbookAgreement is a rolling lookbook agreement. Its code is unique within a tenant.
type RollingLookbookAgreement struct {
	Code         string
	Label        string
	VendorID     string
	Name         string
	ReorderPoint int
	Reviewer     string
	Priority     int
	Aisle        string
	Status       RollingLookbookAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingLookbookAgreement) IsTerminal() bool {
	switch r.Status {
	case RollingLookbookAgreementStatusCancelled:
		return true
	}
	return false
}

func (r *RollingLookbookAgreement) CanMoveTo(next RollingLookbookAgreementStatus) bool {
	switch r.Status {
	case RollingLookbookAgreementStatusPlanned:
		return next == RollingLookbookAgreementStatusCancelled
	case RollingLookbookAgreementStatusScheduled:
		switch next {
		case RollingLookbookAgreementStatusInProgress:
			return true
		}
		return false
	case RollingLookbookAgreementStatusInProgress:
		switch next {
		case RollingLookbookAgreementStatusCancelled:
			return true
		}
		return false
	case RollingLookbookAgreementStatusCompleted:
		switch next {
		case RollingLookbookAgreementStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (r *RollingLookbookAgreement) MoveTo(next RollingLookbookAgreementStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling lookbook agreement %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingLookbookAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Label)
}

func (r *RollingLookbookAgreement) NetValue() float64 {
	return math.Round((float64(r.Priority)+float64(r.ReorderPoint))*100) / 100
}

func (r *RollingLookbookAgreement) Copy() *RollingLookbookAgreement {
	return &RollingLookbookAgreement{
		Code:         r.Code,
		Label:        r.Label,
		VendorID:     r.VendorID,
		Name:         r.Name,
		ReorderPoint: r.ReorderPoint,
		Reviewer:     r.Reviewer,
		Priority:     r.Priority,
		Aisle:        r.Aisle,
		Status:       r.Status,
	}
}

func (r *RollingLookbookAgreement) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRollingLookbookAgreement starts a rolling lookbook agreement in status planned.
func NewRollingLookbookAgreement(code string, label string) *RollingLookbookAgreement {
	return &RollingLookbookAgreement{
		Code:         code,
		Label:        label,
		VendorID:     "",
		Name:         "",
		ReorderPoint: 0,
		Reviewer:     "",
		Priority:     0,
		Aisle:        "",
		Status:       RollingLookbookAgreementStatusPlanned,
	}
}

// RollingLookbookAgreementRule is a rule a rolling lookbook agreement must pass. Check returns its problems,
// or none.
type RollingLookbookAgreementRule interface {
	Check(item *RollingLookbookAgreement) []string
}

type RollingLookbookAgreementReorderPointRangeRule struct {
	Min int
	Max int
}

var _ RollingLookbookAgreementRule = (*RollingLookbookAgreementReorderPointRangeRule)(nil)

func (r *RollingLookbookAgreementReorderPointRangeRule) Check(item *RollingLookbookAgreement) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, r.Max))
	}
	return problems
}

type RollingLookbookAgreementRequiredNameRule struct {
	Message string
}

var _ RollingLookbookAgreementRule = (*RollingLookbookAgreementRequiredNameRule)(nil)

func (r *RollingLookbookAgreementRequiredNameRule) Check(item *RollingLookbookAgreement) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingLookbookAgreementCodePrefixRule struct {
	Prefix string
}

var _ RollingLookbookAgreementRule = (*RollingLookbookAgreementCodePrefixRule)(nil)

func (r *RollingLookbookAgreementCodePrefixRule) Check(item *RollingLookbookAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RollingLookbookAgreementRequiredCodeRule struct {
	Message string
}

var _ RollingLookbookAgreementRule = (*RollingLookbookAgreementRequiredCodeRule)(nil)

func (r *RollingLookbookAgreementRequiredCodeRule) Check(item *RollingLookbookAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RollingLookbookAgreementValidator runs every rule of a rolling lookbook agreement.
type RollingLookbookAgreementValidator struct {
	Rules []RollingLookbookAgreementRule
}

func (r *RollingLookbookAgreementValidator) Validate(item *RollingLookbookAgreement) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingLookbookAgreementValidator) RequireValid(item *RollingLookbookAgreement) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingLookbookAgreementValidator) ValidateAll(items []*RollingLookbookAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingLookbookAgreementValidator() *RollingLookbookAgreementValidator {
	return &RollingLookbookAgreementValidator{
		Rules: []RollingLookbookAgreementRule{
			&RollingLookbookAgreementReorderPointRangeRule{Min: 255, Max: 3600},
			&RollingLookbookAgreementRequiredNameRule{Message: "rolling lookbook agreement needs a value"},
			&RollingLookbookAgreementCodePrefixRule{Prefix: "ACM"},
			&RollingLookbookAgreementRequiredCodeRule{Message: "rolling lookbook agreement needs an entry"},
		},
	}
}

// RollingLookbookAgreementStore keeps rolling lookbook agreements by code.
type RollingLookbookAgreementStore interface {
	Find(code string) (*RollingLookbookAgreement, bool)
	Save(item *RollingLookbookAgreement)
	Remove(code string) bool
	List() []*RollingLookbookAgreement
}

// MemoryRollingLookbookAgreementStore keeps records in memory, in the order they were first saved.
type MemoryRollingLookbookAgreementStore struct {
	Items map[string]*RollingLookbookAgreement
	Order []string
}

var _ RollingLookbookAgreementStore = (*MemoryRollingLookbookAgreementStore)(nil)

func (m *MemoryRollingLookbookAgreementStore) Find(code string) (*RollingLookbookAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingLookbookAgreementStore) Save(item *RollingLookbookAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingLookbookAgreementStore) Remove(code string) bool {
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

func (m *MemoryRollingLookbookAgreementStore) List() []*RollingLookbookAgreement {
	out := []*RollingLookbookAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingLookbookAgreementStore() RollingLookbookAgreementStore {
	return &MemoryRollingLookbookAgreementStore{
		Items: map[string]*RollingLookbookAgreement{},
		Order: []string{},
	}
}

// CachedRollingLookbookAgreementStore serves reads from a short-lived cache in front of another store.
type CachedRollingLookbookAgreementStore struct {
	Inner  RollingLookbookAgreementStore
	Cache  *cache.TTLCache[*RollingLookbookAgreement]
	Hits   int
	Misses int
}

var _ RollingLookbookAgreementStore = (*CachedRollingLookbookAgreementStore)(nil)

func (c *CachedRollingLookbookAgreementStore) Find(code string) (*RollingLookbookAgreement, bool) {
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

func (c *CachedRollingLookbookAgreementStore) Save(item *RollingLookbookAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingLookbookAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingLookbookAgreementStore) List() []*RollingLookbookAgreement {
	return c.Inner.List()
}

func NewCachedRollingLookbookAgreementStore(inner RollingLookbookAgreementStore, ttl int, clockValue clock.Clock) RollingLookbookAgreementStore {
	return &CachedRollingLookbookAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingLookbookAgreement](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingLookbookAgreementQuery selects rolling lookbook agreements. Empty fields match all.
type RollingLookbookAgreementQuery struct {
	Label           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (r *RollingLookbookAgreementQuery) Matches(item *RollingLookbookAgreement) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.ReorderPoint < r.MinReorderPoint {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingLookbookAgreementQuery) Apply(items []*RollingLookbookAgreement) []*RollingLookbookAgreement {
	matched := collections.Filter(items, func(candidate *RollingLookbookAgreement) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingLookbookAgreements(store RollingLookbookAgreementStore, query *RollingLookbookAgreementQuery) []*RollingLookbookAgreement {
	return query.Apply(store.List())
}

// RollingLookbookAgreementManager moves rolling lookbook agreements through their life cycle and keeps a
// journal of what it did.
type RollingLookbookAgreementManager struct {
	Store     RollingLookbookAgreementStore
	Validator *RollingLookbookAgreementValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RollingLookbookAgreementManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingLookbookAgreementManager) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling lookbook agreement %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingLookbookAgreementStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (r *RollingLookbookAgreementManager) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling lookbook agreement %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingLookbookAgreementStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (r *RollingLookbookAgreementManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRollingLookbookAgreementManager(store RollingLookbookAgreementStore, clockValue clock.Clock) *RollingLookbookAgreementManager {
	return &RollingLookbookAgreementManager{
		Store:     store,
		Validator: DefaultRollingLookbookAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyRollingLookbookAgreement names the band a rolling lookbook agreement score falls in.
func ClassifyRollingLookbookAgreement(score float64) string {
	if score < 1.8 {
		return "low"
	}
	if score < 2.4 {
		return "watch"
	}
	if score < 64.0 {
		return "critical"
	}
	if score < 87.7 {
		return "elevated"
	}
	return "ok"
}

func RollingLookbookAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func RollingLookbookAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func RollingLookbookAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.41
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
