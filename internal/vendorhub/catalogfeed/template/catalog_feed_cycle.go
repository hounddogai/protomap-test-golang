package template

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CatalogFeedCycleStatus where a catalog feed cycle is in its life cycle.
type CatalogFeedCycleStatus string

const (
	CatalogFeedCycleStatusCreated   CatalogFeedCycleStatus = "created"
	CatalogFeedCycleStatusValidated CatalogFeedCycleStatus = "validated"
	CatalogFeedCycleStatusPublished CatalogFeedCycleStatus = "published"
	CatalogFeedCycleStatusRetired   CatalogFeedCycleStatus = "retired"
)

// CatalogFeedCycle is a catalog feed cycle as the catalog feed team keeps it.
type CatalogFeedCycle struct {
	Code       string
	Label      string
	VendorID   string
	Reviewer   string
	Channel    string
	BasketSize int
	Title      string
	Status     CatalogFeedCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedCycle) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedCycleStatusRetired:
		return true
	}
	return false
}

func (c *CatalogFeedCycle) CanMoveTo(next CatalogFeedCycleStatus) bool {
	switch c.Status {
	case CatalogFeedCycleStatusCreated:
		return next == CatalogFeedCycleStatusValidated || next == CatalogFeedCycleStatusRetired
	case CatalogFeedCycleStatusValidated:
		return next == CatalogFeedCycleStatusPublished
	case CatalogFeedCycleStatusPublished:
		switch next {
		case CatalogFeedCycleStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CatalogFeedCycle) MoveTo(next CatalogFeedCycleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed cycle %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CatalogFeedCycle) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CatalogFeedCycle) MeasuredValue() float64 {
	return float64(c.BasketSize)
}

func (c *CatalogFeedCycle) Copy() *CatalogFeedCycle {
	return &CatalogFeedCycle{
		Code:       c.Code,
		Label:      c.Label,
		VendorID:   c.VendorID,
		Reviewer:   c.Reviewer,
		Channel:    c.Channel,
		BasketSize: c.BasketSize,
		Title:      c.Title,
		Status:     c.Status,
	}
}

func (c *CatalogFeedCycle) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewCatalogFeedCycle starts a catalog feed cycle in status created.
func NewCatalogFeedCycle(code string, label string) *CatalogFeedCycle {
	return &CatalogFeedCycle{
		Code:       code,
		Label:      label,
		VendorID:   "",
		Reviewer:   "",
		Channel:    "",
		BasketSize: 0,
		Title:      "",
		Status:     CatalogFeedCycleStatusCreated,
	}
}

// CatalogFeedCycleRule is a rule a catalog feed cycle must pass. Check returns its problems, or none.
type CatalogFeedCycleRule interface {
	Check(item *CatalogFeedCycle) []string
}

type CatalogFeedCycleRequiredVendorIDRule struct {
	Message string
}

var _ CatalogFeedCycleRule = (*CatalogFeedCycleRequiredVendorIDRule)(nil)

func (c *CatalogFeedCycleRequiredVendorIDRule) Check(item *CatalogFeedCycle) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedCycleCodePrefixRule struct {
	Prefix string
}

var _ CatalogFeedCycleRule = (*CatalogFeedCycleCodePrefixRule)(nil)

func (c *CatalogFeedCycleCodePrefixRule) Check(item *CatalogFeedCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CatalogFeedCycleReviewerLengthRule struct {
	MaxLength int
}

var _ CatalogFeedCycleRule = (*CatalogFeedCycleReviewerLengthRule)(nil)

func (c *CatalogFeedCycleReviewerLengthRule) Check(item *CatalogFeedCycle) []string {
	size := len(item.Reviewer)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedCycleCodeLengthRule struct {
	MaxLength int
}

var _ CatalogFeedCycleRule = (*CatalogFeedCycleCodeLengthRule)(nil)

func (c *CatalogFeedCycleCodeLengthRule) Check(item *CatalogFeedCycle) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CatalogFeedCycleValidator runs every rule of a catalog feed cycle.
type CatalogFeedCycleValidator struct {
	Rules []CatalogFeedCycleRule
}

func (c *CatalogFeedCycleValidator) Validate(item *CatalogFeedCycle) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CatalogFeedCycleValidator) RequireValid(item *CatalogFeedCycle) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedCycleValidator) ValidateAll(items []*CatalogFeedCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedCycleValidator() *CatalogFeedCycleValidator {
	return &CatalogFeedCycleValidator{
		Rules: []CatalogFeedCycleRule{
			&CatalogFeedCycleRequiredVendorIDRule{Message: "catalog feed cycle needs an entry"},
			&CatalogFeedCycleCodePrefixRule{Prefix: "OPS"},
			&CatalogFeedCycleReviewerLengthRule{MaxLength: 32},
			&CatalogFeedCycleCodeLengthRule{MaxLength: 3600},
		},
	}
}

// CatalogFeedCycleStore keeps catalog feed cycles by code.
type CatalogFeedCycleStore interface {
	Find(code string) (*CatalogFeedCycle, bool)
	Save(item *CatalogFeedCycle)
	Remove(code string) bool
	List() []*CatalogFeedCycle
}

// MemoryCatalogFeedCycleStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedCycleStore struct {
	Items map[string]*CatalogFeedCycle
	Order []string
}

var _ CatalogFeedCycleStore = (*MemoryCatalogFeedCycleStore)(nil)

func (m *MemoryCatalogFeedCycleStore) Find(code string) (*CatalogFeedCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedCycleStore) Save(item *CatalogFeedCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedCycleStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedCycleStore) List() []*CatalogFeedCycle {
	out := []*CatalogFeedCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedCycleStore() CatalogFeedCycleStore {
	return &MemoryCatalogFeedCycleStore{Items: map[string]*CatalogFeedCycle{}, Order: []string{}}
}

// CachedCatalogFeedCycleStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedCycleStore struct {
	Inner  CatalogFeedCycleStore
	Cache  *cache.TTLCache[*CatalogFeedCycle]
	Hits   int
	Misses int
}

var _ CatalogFeedCycleStore = (*CachedCatalogFeedCycleStore)(nil)

func (c *CachedCatalogFeedCycleStore) Find(code string) (*CatalogFeedCycle, bool) {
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

func (c *CachedCatalogFeedCycleStore) Save(item *CatalogFeedCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedCycleStore) List() []*CatalogFeedCycle {
	return c.Inner.List()
}

func NewCachedCatalogFeedCycleStore(inner CatalogFeedCycleStore, ttl int, clockValue clock.Clock) CatalogFeedCycleStore {
	return &CachedCatalogFeedCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedCycle](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedCycleQuery selects catalog feed cycles. Empty fields match all.
type CatalogFeedCycleQuery struct {
	Channel       string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (c *CatalogFeedCycleQuery) Matches(item *CatalogFeedCycle) bool {
	if c.Channel != "" && text.Normalize(item.Channel) != text.Normalize(c.Channel) {
		return false
	}
	if item.BasketSize < c.MinBasketSize {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedCycleQuery) Apply(items []*CatalogFeedCycle) []*CatalogFeedCycle {
	matched := collections.Filter(items, func(candidate *CatalogFeedCycle) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedCycles(store CatalogFeedCycleStore, query *CatalogFeedCycleQuery) []*CatalogFeedCycle {
	return query.Apply(store.List())
}

// CatalogFeedCycleModifier is one step of the catalog feed cycle calculation.
type CatalogFeedCycleModifier interface {
	Describe() string
	Adjust(item *CatalogFeedCycle, value float64) float64
}

type RoundingCatalogFeedCycleAdjuster struct {
	Step float64
}

var _ CatalogFeedCycleModifier = (*RoundingCatalogFeedCycleAdjuster)(nil)

func (r *RoundingCatalogFeedCycleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCatalogFeedCycleAdjuster) Adjust(item *CatalogFeedCycle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentCatalogFeedCycleAdjuster struct {
	Percent float64
}

var _ CatalogFeedCycleModifier = (*PercentCatalogFeedCycleAdjuster)(nil)

func (p *PercentCatalogFeedCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCatalogFeedCycleAdjuster) Adjust(item *CatalogFeedCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CatalogFeedCycleBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ CatalogFeedCycleModifier = (*CatalogFeedCycleBasketSizeOffsetAdjuster)(nil)

func (c *CatalogFeedCycleBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", c.Weight)
}

func (c *CatalogFeedCycleBasketSizeOffsetAdjuster) Adjust(item *CatalogFeedCycle, value float64) float64 {
	return value + float64(item.BasketSize)*c.Weight
}

// CatalogFeedCycleEngine runs the catalog feed cycle steps in order and keeps a trace of each.
type CatalogFeedCycleEngine struct {
	Steps   []CatalogFeedCycleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedCycleEngine) Price(item *CatalogFeedCycle) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CatalogFeedCycleEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedCycleEngine) EvaluateAll(items []*CatalogFeedCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCatalogFeedCycleEngine() *CatalogFeedCycleEngine {
	return &CatalogFeedCycleEngine{
		Steps: []CatalogFeedCycleModifier{
			&RoundingCatalogFeedCycleAdjuster{Step: 5.0},
			&PercentCatalogFeedCycleAdjuster{Percent: -4.0},
			&CatalogFeedCycleBasketSizeOffsetAdjuster{Weight: 1.83},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 34234.0,
	}
}

// CatalogFeedCycleService moves catalog feed cycles through their life cycle and keeps a journal of what it
// did.
type CatalogFeedCycleService struct {
	Store     CatalogFeedCycleStore
	Validator *CatalogFeedCycleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CatalogFeedCycleEngine
}

func (c *CatalogFeedCycleService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CatalogFeedCycleService) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed cycle %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CatalogFeedCycleStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (c *CatalogFeedCycleService) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed cycle %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CatalogFeedCycleStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (c *CatalogFeedCycleService) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("catalog feed cycle %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CatalogFeedCycleService) Audit(cutoff int) int {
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

func NewCatalogFeedCycleService(store CatalogFeedCycleStore, clockValue clock.Clock) *CatalogFeedCycleService {
	return &CatalogFeedCycleService{
		Store:     store,
		Validator: DefaultCatalogFeedCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCatalogFeedCycleEngine(),
	}
}

// ProbeCatalogFeedCycle runs the default retry policy against a probe that succeeds late.
func ProbeCatalogFeedCycle() int {
	policy := retry.DefaultPolicy("catalog-feed-cycle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeCatalogFeedCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
