package preference

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CatalogFeedTargetStatus where a catalog feed target is in its life cycle.
type CatalogFeedTargetStatus string

const (
	CatalogFeedTargetStatusCreated   CatalogFeedTargetStatus = "created"
	CatalogFeedTargetStatusValidated CatalogFeedTargetStatus = "validated"
	CatalogFeedTargetStatusPublished CatalogFeedTargetStatus = "published"
	CatalogFeedTargetStatusRetired   CatalogFeedTargetStatus = "retired"
)

// CatalogFeedTarget is the record of a catalog feed target and its current status.
type CatalogFeedTarget struct {
	Code         string
	Title        string
	Capacity     int
	TaxCode      string
	Priority     int
	ContactEmail string
	VendorID     string
	Summary      string
	Threshold    float64
	Status       CatalogFeedTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedTarget) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedTargetStatusRetired:
		return true
	}
	return false
}

func (c *CatalogFeedTarget) CanMoveTo(next CatalogFeedTargetStatus) bool {
	switch c.Status {
	case CatalogFeedTargetStatusCreated:
		switch next {
		case CatalogFeedTargetStatusPublished, CatalogFeedTargetStatusRetired:
			return true
		}
		return false
	case CatalogFeedTargetStatusValidated:
		return next == CatalogFeedTargetStatusPublished || next == CatalogFeedTargetStatusRetired
	case CatalogFeedTargetStatusPublished:
		return next == CatalogFeedTargetStatusRetired
	}
	return false
}

func (c *CatalogFeedTarget) MoveTo(next CatalogFeedTargetStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed target %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CatalogFeedTarget) Label() string {
	return fmt.Sprintf("%v %v", "catalog feed target", c.Code)
}

func (c *CatalogFeedTarget) AdjustedVolume() float64 {
	return math.Round((float64(c.Capacity)+c.Threshold)*100) / 100
}

func (c *CatalogFeedTarget) Copy() *CatalogFeedTarget {
	return &CatalogFeedTarget{
		Code:         c.Code,
		Title:        c.Title,
		Capacity:     c.Capacity,
		TaxCode:      c.TaxCode,
		Priority:     c.Priority,
		ContactEmail: c.ContactEmail,
		VendorID:     c.VendorID,
		Summary:      c.Summary,
		Threshold:    c.Threshold,
		Status:       c.Status,
	}
}

func (c *CatalogFeedTarget) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCatalogFeedTarget starts a catalog feed target in status created.
func NewCatalogFeedTarget(code string, title string) *CatalogFeedTarget {
	return &CatalogFeedTarget{
		Code:         code,
		Title:        title,
		Capacity:     0,
		TaxCode:      "",
		Priority:     0,
		ContactEmail: "",
		VendorID:     "",
		Summary:      "",
		Threshold:    0.0,
		Status:       CatalogFeedTargetStatusCreated,
	}
}

// CatalogFeedTargetRule is a rule a catalog feed target must pass. Check returns its problems, or none.
type CatalogFeedTargetRule interface {
	Check(item *CatalogFeedTarget) []string
}

type CatalogFeedTargetContactEmailLengthRule struct {
	MaxLength int
}

var _ CatalogFeedTargetRule = (*CatalogFeedTargetContactEmailLengthRule)(nil)

func (c *CatalogFeedTargetContactEmailLengthRule) Check(item *CatalogFeedTarget) []string {
	size := len(item.ContactEmail)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedTargetAllowedSummaryRule struct {
	Allowed []string
}

var _ CatalogFeedTargetRule = (*CatalogFeedTargetAllowedSummaryRule)(nil)

func (c *CatalogFeedTargetAllowedSummaryRule) Check(item *CatalogFeedTarget) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Summary)) {
		return []string{fmt.Sprintf("summary %v is below minimum", item.Summary)}
	}
	return []string{}
}

type CatalogFeedTargetRequiredContactEmailRule struct {
	Message string
}

var _ CatalogFeedTargetRule = (*CatalogFeedTargetRequiredContactEmailRule)(nil)

func (c *CatalogFeedTargetRequiredContactEmailRule) Check(item *CatalogFeedTarget) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedTargetPriorityRangeRule struct {
	Min int
	Max int
}

var _ CatalogFeedTargetRule = (*CatalogFeedTargetPriorityRangeRule)(nil)

func (c *CatalogFeedTargetPriorityRangeRule) Check(item *CatalogFeedTarget) []string {
	value := item.Priority
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, c.Max))
	}
	return problems
}

type CatalogFeedTargetRequiredTaxCodeRule struct {
	Message string
}

var _ CatalogFeedTargetRule = (*CatalogFeedTargetRequiredTaxCodeRule)(nil)

func (c *CatalogFeedTargetRequiredTaxCodeRule) Check(item *CatalogFeedTarget) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedTargetThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ CatalogFeedTargetRule = (*CatalogFeedTargetThresholdRangeRule)(nil)

func (c *CatalogFeedTargetThresholdRangeRule) Check(item *CatalogFeedTarget) []string {
	value := item.Threshold
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CatalogFeedTargetValidator runs every rule of a catalog feed target.
type CatalogFeedTargetValidator struct {
	Rules []CatalogFeedTargetRule
}

func (c *CatalogFeedTargetValidator) Validate(item *CatalogFeedTarget) []string {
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

func (c *CatalogFeedTargetValidator) RequireValid(item *CatalogFeedTarget) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedTargetValidator) ValidateAll(items []*CatalogFeedTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedTargetValidator() *CatalogFeedTargetValidator {
	return &CatalogFeedTargetValidator{
		Rules: []CatalogFeedTargetRule{
			&CatalogFeedTargetContactEmailLengthRule{MaxLength: 64},
			&CatalogFeedTargetAllowedSummaryRule{Allowed: []string{"lenient", "adaptive"}},
			&CatalogFeedTargetRequiredContactEmailRule{Message: "catalog feed target needs an entry"},
			&CatalogFeedTargetPriorityRangeRule{Min: 255, Max: 3600},
			&CatalogFeedTargetRequiredTaxCodeRule{Message: "catalog feed target needs an entry"},
			&CatalogFeedTargetThresholdRangeRule{Min: 6.3, Max: 1256.0},
		},
	}
}

// CatalogFeedTargetStore keeps catalog feed targets by code.
type CatalogFeedTargetStore interface {
	Find(code string) (*CatalogFeedTarget, bool)
	Save(item *CatalogFeedTarget)
	Remove(code string) bool
	List() []*CatalogFeedTarget
}

// MemoryCatalogFeedTargetStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedTargetStore struct {
	Items map[string]*CatalogFeedTarget
	Order []string
}

var _ CatalogFeedTargetStore = (*MemoryCatalogFeedTargetStore)(nil)

func (m *MemoryCatalogFeedTargetStore) Find(code string) (*CatalogFeedTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedTargetStore) Save(item *CatalogFeedTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedTargetStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedTargetStore) List() []*CatalogFeedTarget {
	out := []*CatalogFeedTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedTargetStore() CatalogFeedTargetStore {
	return &MemoryCatalogFeedTargetStore{Items: map[string]*CatalogFeedTarget{}, Order: []string{}}
}

// CachedCatalogFeedTargetStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedTargetStore struct {
	Inner  CatalogFeedTargetStore
	Cache  *cache.TTLCache[*CatalogFeedTarget]
	Hits   int
	Misses int
}

var _ CatalogFeedTargetStore = (*CachedCatalogFeedTargetStore)(nil)

func (c *CachedCatalogFeedTargetStore) Find(code string) (*CatalogFeedTarget, bool) {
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

func (c *CachedCatalogFeedTargetStore) Save(item *CatalogFeedTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedTargetStore) List() []*CatalogFeedTarget {
	return c.Inner.List()
}

func NewCachedCatalogFeedTargetStore(inner CatalogFeedTargetStore, ttl int, clockValue clock.Clock) CatalogFeedTargetStore {
	return &CachedCatalogFeedTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedTarget](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedTargetQuery selects catalog feed targets. Empty fields match all.
type CatalogFeedTargetQuery struct {
	Title        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (c *CatalogFeedTargetQuery) Matches(item *CatalogFeedTarget) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Threshold < c.MinThreshold {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedTargetQuery) Apply(items []*CatalogFeedTarget) []*CatalogFeedTarget {
	matched := collections.Filter(items, func(candidate *CatalogFeedTarget) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedTargets(store CatalogFeedTargetStore, query *CatalogFeedTargetQuery) []*CatalogFeedTarget {
	return query.Apply(store.List())
}

// CatalogFeedTargetService moves catalog feed targets through their life cycle and keeps a journal of what it
// did.
type CatalogFeedTargetService struct {
	Store     CatalogFeedTargetStore
	Validator *CatalogFeedTargetValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CatalogFeedTargetService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CatalogFeedTargetService) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed target %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CatalogFeedTargetStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (c *CatalogFeedTargetService) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed target %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CatalogFeedTargetStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (c *CatalogFeedTargetService) Scan(cutoff int) int {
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

func NewCatalogFeedTargetService(store CatalogFeedTargetStore, clockValue clock.Clock) *CatalogFeedTargetService {
	return &CatalogFeedTargetService{
		Store:     store,
		Validator: DefaultCatalogFeedTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeCatalogFeedTargetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeCatalogFeedTarget runs the default retry policy against a probe that succeeds late.
func ProbeCatalogFeedTarget() int {
	policy := retry.DefaultPolicy("catalog-feed-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
