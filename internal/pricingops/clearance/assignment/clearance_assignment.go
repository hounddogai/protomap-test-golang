// Package assignment holds the clearance assignment records of pricingops's clearance work, and the rules,
// stores, and calculations around them.
package assignment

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

// ClearanceAssignmentStatus where a clearance assignment is in its life cycle.
type ClearanceAssignmentStatus string

const (
	ClearanceAssignmentStatusCreated   ClearanceAssignmentStatus = "created"
	ClearanceAssignmentStatusValidated ClearanceAssignmentStatus = "validated"
	ClearanceAssignmentStatusPublished ClearanceAssignmentStatus = "published"
	ClearanceAssignmentStatusRetired   ClearanceAssignmentStatus = "retired"
)

// ClearanceAssignment is a clearance assignment as the clearance team keeps it.
type ClearanceAssignment struct {
	Code        string
	Name        string
	Maximum     float64
	Channel     string
	Pinned      bool
	Visible     bool
	UnitPrice   float64
	ExternalRef string
	ShelfCode   string
	Country     string
	Status      ClearanceAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceAssignment) IsTerminal() bool {
	switch c.Status {
	case ClearanceAssignmentStatusRetired:
		return true
	}
	return false
}

func (c *ClearanceAssignment) CanMoveTo(next ClearanceAssignmentStatus) bool {
	switch c.Status {
	case ClearanceAssignmentStatusCreated:
		return next == ClearanceAssignmentStatusPublished
	case ClearanceAssignmentStatusValidated:
		return next == ClearanceAssignmentStatusPublished
	case ClearanceAssignmentStatusPublished:
		return next == ClearanceAssignmentStatusRetired
	}
	return false
}

func (c *ClearanceAssignment) MoveTo(next ClearanceAssignmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance assignment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceAssignment) Label() string {
	return fmt.Sprintf("%v %v", "clearance assignment", c.Code)
}

func (c *ClearanceAssignment) NetExposure() float64 {
	return math.Round((c.UnitPrice-c.Maximum)*100) / 100
}

func (c *ClearanceAssignment) Copy() *ClearanceAssignment {
	return &ClearanceAssignment{
		Code:        c.Code,
		Name:        c.Name,
		Maximum:     c.Maximum,
		Channel:     c.Channel,
		Pinned:      c.Pinned,
		Visible:     c.Visible,
		UnitPrice:   c.UnitPrice,
		ExternalRef: c.ExternalRef,
		ShelfCode:   c.ShelfCode,
		Country:     c.Country,
		Status:      c.Status,
	}
}

func (c *ClearanceAssignment) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewClearanceAssignment starts a clearance assignment in status created.
func NewClearanceAssignment(code string, name string) *ClearanceAssignment {
	return &ClearanceAssignment{
		Code:        code,
		Name:        name,
		Maximum:     0.0,
		Channel:     "",
		Pinned:      false,
		Visible:     false,
		UnitPrice:   0.0,
		ExternalRef: "",
		ShelfCode:   "",
		Country:     "",
		Status:      ClearanceAssignmentStatusCreated,
	}
}

// ClearanceAssignmentRule is a rule a clearance assignment must pass. Check returns its problems, or none.
type ClearanceAssignmentRule interface {
	Check(item *ClearanceAssignment) []string
}

type ClearanceAssignmentRequiredNameRule struct {
	Message string
}

var _ ClearanceAssignmentRule = (*ClearanceAssignmentRequiredNameRule)(nil)

func (c *ClearanceAssignmentRequiredNameRule) Check(item *ClearanceAssignment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceAssignmentRequiredExternalRefRule struct {
	Message string
}

var _ ClearanceAssignmentRule = (*ClearanceAssignmentRequiredExternalRefRule)(nil)

func (c *ClearanceAssignmentRequiredExternalRefRule) Check(item *ClearanceAssignment) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceAssignmentRequiredChannelRule struct {
	Message string
}

var _ ClearanceAssignmentRule = (*ClearanceAssignmentRequiredChannelRule)(nil)

func (c *ClearanceAssignmentRequiredChannelRule) Check(item *ClearanceAssignment) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceAssignmentCodeLengthRule struct {
	MaxLength int
}

var _ ClearanceAssignmentRule = (*ClearanceAssignmentCodeLengthRule)(nil)

func (c *ClearanceAssignmentCodeLengthRule) Check(item *ClearanceAssignment) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClearanceAssignmentValidator runs every rule of a clearance assignment.
type ClearanceAssignmentValidator struct {
	Rules []ClearanceAssignmentRule
}

func (c *ClearanceAssignmentValidator) Validate(item *ClearanceAssignment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *ClearanceAssignmentValidator) RequireValid(item *ClearanceAssignment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceAssignmentValidator) ValidateAll(items []*ClearanceAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceAssignmentValidator() *ClearanceAssignmentValidator {
	return &ClearanceAssignmentValidator{
		Rules: []ClearanceAssignmentRule{
			&ClearanceAssignmentRequiredNameRule{Message: "clearance assignment needs this field"},
			&ClearanceAssignmentRequiredExternalRefRule{Message: "clearance assignment needs an entry"},
			&ClearanceAssignmentRequiredChannelRule{Message: "clearance assignment needs an entry"},
			&ClearanceAssignmentCodeLengthRule{MaxLength: 64},
		},
	}
}

// ClearanceAssignmentStore keeps clearance assignments by code.
type ClearanceAssignmentStore interface {
	Find(code string) (*ClearanceAssignment, bool)
	Save(item *ClearanceAssignment)
	Remove(code string) bool
	List() []*ClearanceAssignment
}

// MemoryClearanceAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryClearanceAssignmentStore struct {
	Items map[string]*ClearanceAssignment
	Order []string
}

var _ ClearanceAssignmentStore = (*MemoryClearanceAssignmentStore)(nil)

func (m *MemoryClearanceAssignmentStore) Find(code string) (*ClearanceAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClearanceAssignmentStore) Save(item *ClearanceAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClearanceAssignmentStore) Remove(code string) bool {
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

func (m *MemoryClearanceAssignmentStore) List() []*ClearanceAssignment {
	out := []*ClearanceAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClearanceAssignmentStore() ClearanceAssignmentStore {
	return &MemoryClearanceAssignmentStore{Items: map[string]*ClearanceAssignment{}, Order: []string{}}
}

// CachedClearanceAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedClearanceAssignmentStore struct {
	Inner  ClearanceAssignmentStore
	Cache  *cache.TTLCache[*ClearanceAssignment]
	Hits   int
	Misses int
}

var _ ClearanceAssignmentStore = (*CachedClearanceAssignmentStore)(nil)

func (c *CachedClearanceAssignmentStore) Find(code string) (*ClearanceAssignment, bool) {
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

func (c *CachedClearanceAssignmentStore) Save(item *ClearanceAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClearanceAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClearanceAssignmentStore) List() []*ClearanceAssignment {
	return c.Inner.List()
}

func NewCachedClearanceAssignmentStore(inner ClearanceAssignmentStore, ttl int, clockValue clock.Clock) ClearanceAssignmentStore {
	return &CachedClearanceAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClearanceAssignment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClearanceAssignmentQuery selects clearance assignments. Empty fields match all.
type ClearanceAssignmentQuery struct {
	Channel      string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (c *ClearanceAssignmentQuery) Matches(item *ClearanceAssignment) bool {
	if c.Channel != "" && text.Normalize(item.Channel) != text.Normalize(c.Channel) {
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

func (c *ClearanceAssignmentQuery) Apply(items []*ClearanceAssignment) []*ClearanceAssignment {
	matched := collections.Filter(items, func(candidate *ClearanceAssignment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClearanceAssignments(store ClearanceAssignmentStore, query *ClearanceAssignmentQuery) []*ClearanceAssignment {
	return query.Apply(store.List())
}

// ClearanceAssignmentView how screens and exports show a clearance assignment.
type ClearanceAssignmentView struct {
	Code            string
	Name            string
	MaximumText     string
	Channel         string
	PinnedText      string
	Visible         string
	UnitPrice       string
	ExternalRefText string
	ShelfCodeText   string
	Country         string
	StatusLabel     string
}

func ToClearanceAssignmentView(item *ClearanceAssignment) *ClearanceAssignmentView {
	return &ClearanceAssignmentView{
		Code:            item.Code,
		Name:            item.Name,
		MaximumText:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Channel:         item.Channel,
		PinnedText:      fmt.Sprintf("%v", item.Pinned),
		Visible:         fmt.Sprintf("%v", item.Visible),
		UnitPrice:       strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		ExternalRefText: item.ExternalRef,
		ShelfCodeText:   text.Truncate(item.ShelfCode, 80),
		Country:         item.Country,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToClearanceAssignmentViews(items []*ClearanceAssignment) []*ClearanceAssignmentView {
	views := []*ClearanceAssignmentView{}
	for _, item := range items {
		views = append(views, ToClearanceAssignmentView(item))
	}
	return views
}

func SumClearanceAssignmentView(view *ClearanceAssignmentView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedMaximum + parsedUnitPrice, nil
}

// ClassifyClearanceAssignment names the band a clearance assignment score falls in.
func ClassifyClearanceAssignment(score float64) string {
	if score < 73.1 {
		return "medium"
	}
	if score < 98.9 {
		return "high"
	}
	return "low"
}

func ClearanceAssignmentBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbeClearanceAssignment runs the default retry policy against a probe that succeeds late.
func ProbeClearanceAssignment() int {
	policy := retry.DefaultPolicy("clearance-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
