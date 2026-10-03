package batch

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

// DemandScheduleStatus where a demand schedule is in its life cycle.
type DemandScheduleStatus string

const (
	DemandScheduleStatusProposed  DemandScheduleStatus = "proposed"
	DemandScheduleStatusApproved  DemandScheduleStatus = "approved"
	DemandScheduleStatusRejected  DemandScheduleStatus = "rejected"
	DemandScheduleStatusWithdrawn DemandScheduleStatus = "withdrawn"
)

// DemandSchedule is the record of a demand schedule and its current status.
type DemandSchedule struct {
	Code     string
	Title    string
	Capacity int
	Attempts int
	Label    string
	Category string
	StoreID  string
	Maximum  float64
	Brand    string
	Region   string
	Status   DemandScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandSchedule) IsTerminal() bool {
	switch d.Status {
	case DemandScheduleStatusWithdrawn:
		return true
	}
	return false
}

func (d *DemandSchedule) CanMoveTo(next DemandScheduleStatus) bool {
	switch d.Status {
	case DemandScheduleStatusProposed:
		switch next {
		case DemandScheduleStatusApproved, DemandScheduleStatusWithdrawn:
			return true
		}
		return false
	case DemandScheduleStatusApproved:
		switch next {
		case DemandScheduleStatusWithdrawn:
			return true
		}
		return false
	case DemandScheduleStatusRejected:
		switch next {
		case DemandScheduleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (d *DemandSchedule) MoveTo(next DemandScheduleStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand schedule %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DemandSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Title)
}

func (d *DemandSchedule) WeightedExposure() float64 {
	return math.Round((d.Maximum+float64(d.Capacity))*100) / 100
}

func (d *DemandSchedule) Copy() *DemandSchedule {
	return &DemandSchedule{
		Code:     d.Code,
		Title:    d.Title,
		Capacity: d.Capacity,
		Attempts: d.Attempts,
		Label:    d.Label,
		Category: d.Category,
		StoreID:  d.StoreID,
		Maximum:  d.Maximum,
		Brand:    d.Brand,
		Region:   d.Region,
		Status:   d.Status,
	}
}

func (d *DemandSchedule) GroupKey() string {
	return text.Normalize(d.Category)
}

// NewDemandSchedule starts a demand schedule in status proposed.
func NewDemandSchedule(code string, title string) *DemandSchedule {
	return &DemandSchedule{
		Code:     code,
		Title:    title,
		Capacity: 0,
		Attempts: 0,
		Label:    "",
		Category: "",
		StoreID:  "",
		Maximum:  0.0,
		Brand:    "",
		Region:   "",
		Status:   DemandScheduleStatusProposed,
	}
}

// DemandScheduleRule is a rule a demand schedule must pass. Check returns its problems, or none.
type DemandScheduleRule interface {
	Check(item *DemandSchedule) []string
}

type DemandScheduleCodeLengthRule struct {
	MaxLength int
}

var _ DemandScheduleRule = (*DemandScheduleCodeLengthRule)(nil)

func (d *DemandScheduleCodeLengthRule) Check(item *DemandSchedule) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DemandScheduleRequiredTitleRule struct {
	Message string
}

var _ DemandScheduleRule = (*DemandScheduleRequiredTitleRule)(nil)

func (d *DemandScheduleRequiredTitleRule) Check(item *DemandSchedule) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandScheduleRequiredCodeRule struct {
	Message string
}

var _ DemandScheduleRule = (*DemandScheduleRequiredCodeRule)(nil)

func (d *DemandScheduleRequiredCodeRule) Check(item *DemandSchedule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandScheduleCodePrefixRule struct {
	Prefix string
}

var _ DemandScheduleRule = (*DemandScheduleCodePrefixRule)(nil)

func (d *DemandScheduleCodePrefixRule) Check(item *DemandSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

// DemandScheduleValidator runs every rule of a demand schedule.
type DemandScheduleValidator struct {
	Rules []DemandScheduleRule
}

func (d *DemandScheduleValidator) Validate(item *DemandSchedule) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DemandScheduleValidator) RequireValid(item *DemandSchedule) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandScheduleValidator) ValidateAll(items []*DemandSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandScheduleValidator() *DemandScheduleValidator {
	return &DemandScheduleValidator{
		Rules: []DemandScheduleRule{
			&DemandScheduleCodeLengthRule{MaxLength: 1000},
			&DemandScheduleRequiredTitleRule{Message: "demand schedule needs a value"},
			&DemandScheduleRequiredCodeRule{Message: "demand schedule needs this field"},
			&DemandScheduleCodePrefixRule{Prefix: "X"},
		},
	}
}

// DemandScheduleStore keeps demand schedules by code.
type DemandScheduleStore interface {
	Find(code string) (*DemandSchedule, bool)
	Save(item *DemandSchedule)
	Remove(code string) bool
	List() []*DemandSchedule
}

// MemoryDemandScheduleStore keeps records in memory, in the order they were first saved.
type MemoryDemandScheduleStore struct {
	Items map[string]*DemandSchedule
	Order []string
}

var _ DemandScheduleStore = (*MemoryDemandScheduleStore)(nil)

func (m *MemoryDemandScheduleStore) Find(code string) (*DemandSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandScheduleStore) Save(item *DemandSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandScheduleStore) Remove(code string) bool {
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

func (m *MemoryDemandScheduleStore) List() []*DemandSchedule {
	out := []*DemandSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandScheduleStore() DemandScheduleStore {
	return &MemoryDemandScheduleStore{Items: map[string]*DemandSchedule{}, Order: []string{}}
}

// CachedDemandScheduleStore serves reads from a short-lived cache in front of another store.
type CachedDemandScheduleStore struct {
	Inner  DemandScheduleStore
	Cache  *cache.TTLCache[*DemandSchedule]
	Hits   int
	Misses int
}

var _ DemandScheduleStore = (*CachedDemandScheduleStore)(nil)

func (c *CachedDemandScheduleStore) Find(code string) (*DemandSchedule, bool) {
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

func (c *CachedDemandScheduleStore) Save(item *DemandSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandScheduleStore) List() []*DemandSchedule {
	return c.Inner.List()
}

func NewCachedDemandScheduleStore(inner DemandScheduleStore, ttl int, clockValue clock.Clock) DemandScheduleStore {
	return &CachedDemandScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandSchedule](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandScheduleQuery selects demand schedules. Empty fields match all.
type DemandScheduleQuery struct {
	Category    string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (d *DemandScheduleQuery) Matches(item *DemandSchedule) bool {
	if d.Category != "" && text.Normalize(item.Category) != text.Normalize(d.Category) {
		return false
	}
	if item.Capacity < d.MinCapacity {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandScheduleQuery) Apply(items []*DemandSchedule) []*DemandSchedule {
	matched := collections.Filter(items, func(candidate *DemandSchedule) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandSchedules(store DemandScheduleStore, query *DemandScheduleQuery) []*DemandSchedule {
	return query.Apply(store.List())
}

func MergeDemandScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func DemandScheduleBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeDemandScheduleCode puts a demand schedule code in its canonical DS- form.
func NormalizeDemandScheduleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DS-") {
		return clean
	}
	return fmt.Sprintf("DS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func DemandScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
