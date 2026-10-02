package snapshot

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

// ChurnTargetStatus where a churn target is in its life cycle.
type ChurnTargetStatus string

const (
	ChurnTargetStatusOpen     ChurnTargetStatus = "open"
	ChurnTargetStatusInReview ChurnTargetStatus = "in_review"
	ChurnTargetStatusResolved ChurnTargetStatus = "resolved"
	ChurnTargetStatusReopened ChurnTargetStatus = "reopened"
	ChurnTargetStatusArchived ChurnTargetStatus = "archived"
)

// ChurnTarget is one churn target, with what the planners need to act on it.
type ChurnTarget struct {
	Code            string
	Label           string
	Currency        string
	Weight          float64
	Checksum        string
	DurationMinutes int
	Aisle           string
	ReorderPoint    int
	Version         int
	ExternalRef     string
	Quantity        int
	Status          ChurnTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnTarget) IsTerminal() bool {
	switch c.Status {
	case ChurnTargetStatusArchived:
		return true
	}
	return false
}

func (c *ChurnTarget) CanMoveTo(next ChurnTargetStatus) bool {
	switch c.Status {
	case ChurnTargetStatusOpen:
		return next == ChurnTargetStatusInReview
	case ChurnTargetStatusInReview:
		switch next {
		case ChurnTargetStatusArchived:
			return true
		}
		return false
	case ChurnTargetStatusResolved:
		switch next {
		case ChurnTargetStatusArchived:
			return true
		}
		return false
	case ChurnTargetStatusReopened:
		switch next {
		case ChurnTargetStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (c *ChurnTarget) MoveTo(next ChurnTargetStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn target %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Version += 1
	return nil
}

func (c *ChurnTarget) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Label)
}

func (c *ChurnTarget) NetExposure() float64 {
	return math.Round((float64(c.ReorderPoint)+float64(c.Version))*100) / 100
}

func (c *ChurnTarget) Copy() *ChurnTarget {
	return &ChurnTarget{
		Code:            c.Code,
		Label:           c.Label,
		Currency:        c.Currency,
		Weight:          c.Weight,
		Checksum:        c.Checksum,
		DurationMinutes: c.DurationMinutes,
		Aisle:           c.Aisle,
		ReorderPoint:    c.ReorderPoint,
		Version:         c.Version,
		ExternalRef:     c.ExternalRef,
		Quantity:        c.Quantity,
		Status:          c.Status,
	}
}

func (c *ChurnTarget) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewChurnTarget starts a churn target in status open.
func NewChurnTarget(code string, label string) *ChurnTarget {
	return &ChurnTarget{
		Code:            code,
		Label:           label,
		Currency:        "",
		Weight:          0.0,
		Checksum:        "",
		DurationMinutes: 0,
		Aisle:           "",
		ReorderPoint:    0,
		Version:         0,
		ExternalRef:     "",
		Quantity:        0,
		Status:          ChurnTargetStatusOpen,
	}
}

// ChurnTargetRule is a rule a churn target must pass. Check returns its problems, or none.
type ChurnTargetRule interface {
	Check(item *ChurnTarget) []string
}

type ChurnTargetWeightRangeRule struct {
	Min float64
	Max float64
}

var _ ChurnTargetRule = (*ChurnTargetWeightRangeRule)(nil)

func (c *ChurnTargetWeightRangeRule) Check(item *ChurnTarget) []string {
	value := item.Weight
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, c.Max))
	}
	return problems
}

type ChurnTargetRequiredCurrencyRule struct {
	Message string
}

var _ ChurnTargetRule = (*ChurnTargetRequiredCurrencyRule)(nil)

func (c *ChurnTargetRequiredCurrencyRule) Check(item *ChurnTarget) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnTargetCurrencyLengthRule struct {
	MaxLength int
}

var _ ChurnTargetRule = (*ChurnTargetCurrencyLengthRule)(nil)

func (c *ChurnTargetCurrencyLengthRule) Check(item *ChurnTarget) []string {
	size := len(item.Currency)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnTargetVersionRangeRule struct {
	Min int
	Max int
}

var _ ChurnTargetRule = (*ChurnTargetVersionRangeRule)(nil)

func (c *ChurnTargetVersionRangeRule) Check(item *ChurnTarget) []string {
	value := item.Version
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ChurnTargetCodePrefixRule struct {
	Prefix string
}

var _ ChurnTargetRule = (*ChurnTargetCodePrefixRule)(nil)

func (c *ChurnTargetCodePrefixRule) Check(item *ChurnTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// ChurnTargetValidator runs every rule of a churn target.
type ChurnTargetValidator struct {
	Rules []ChurnTargetRule
}

func (c *ChurnTargetValidator) Validate(item *ChurnTarget) []string {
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

func (c *ChurnTargetValidator) RequireValid(item *ChurnTarget) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnTargetValidator) ValidateAll(items []*ChurnTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnTargetValidator() *ChurnTargetValidator {
	return &ChurnTargetValidator{
		Rules: []ChurnTargetRule{
			&ChurnTargetWeightRangeRule{Min: 7.4, Max: 1595.1},
			&ChurnTargetRequiredCurrencyRule{Message: "churn target needs this field"},
			&ChurnTargetCurrencyLengthRule{MaxLength: 86400},
			&ChurnTargetVersionRangeRule{Min: 16, Max: 32},
			&ChurnTargetCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// ChurnTargetStore keeps churn targets by code.
type ChurnTargetStore interface {
	Find(code string) (*ChurnTarget, bool)
	Save(item *ChurnTarget)
	Remove(code string) bool
	List() []*ChurnTarget
}

// MemoryChurnTargetStore keeps records in memory, in the order they were first saved.
type MemoryChurnTargetStore struct {
	Items map[string]*ChurnTarget
	Order []string
}

var _ ChurnTargetStore = (*MemoryChurnTargetStore)(nil)

func (m *MemoryChurnTargetStore) Find(code string) (*ChurnTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnTargetStore) Save(item *ChurnTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnTargetStore) Remove(code string) bool {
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

func (m *MemoryChurnTargetStore) List() []*ChurnTarget {
	out := []*ChurnTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnTargetStore() ChurnTargetStore {
	return &MemoryChurnTargetStore{Items: map[string]*ChurnTarget{}, Order: []string{}}
}

// CachedChurnTargetStore serves reads from a short-lived cache in front of another store.
type CachedChurnTargetStore struct {
	Inner  ChurnTargetStore
	Cache  *cache.TTLCache[*ChurnTarget]
	Hits   int
	Misses int
}

var _ ChurnTargetStore = (*CachedChurnTargetStore)(nil)

func (c *CachedChurnTargetStore) Find(code string) (*ChurnTarget, bool) {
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

func (c *CachedChurnTargetStore) Save(item *ChurnTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnTargetStore) List() []*ChurnTarget {
	return c.Inner.List()
}

func NewCachedChurnTargetStore(inner ChurnTargetStore, ttl int, clockValue clock.Clock) ChurnTargetStore {
	return &CachedChurnTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnTarget](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnTargetQuery selects churn targets. Empty fields match all.
type ChurnTargetQuery struct {
	Label      string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (c *ChurnTargetQuery) Matches(item *ChurnTarget) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Version < c.MinVersion {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnTargetQuery) Apply(items []*ChurnTarget) []*ChurnTarget {
	matched := collections.Filter(items, func(candidate *ChurnTarget) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnTargets(store ChurnTargetStore, query *ChurnTargetQuery) []*ChurnTarget {
	return query.Apply(store.List())
}

// ChurnTargetView how screens and exports show a churn target.
type ChurnTargetView struct {
	Code            string
	Label           string
	Currency        string
	WeightText      string
	ChecksumText    string
	DurationMinutes string
	Aisle           string
	ReorderPoint    string
	Version         string
	ExternalRef     string
	QuantityText    string
	StatusLabel     string
}

func ToChurnTargetView(item *ChurnTarget) *ChurnTargetView {
	return &ChurnTargetView{
		Code:            text.Truncate(item.Code, 80),
		Label:           text.Truncate(item.Label, 80),
		Currency:        item.Currency,
		WeightText:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		ChecksumText:    item.Checksum,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Aisle:           text.Truncate(item.Aisle, 80),
		ReorderPoint:    strconv.Itoa(item.ReorderPoint),
		Version:         strconv.Itoa(item.Version),
		ExternalRef:     item.ExternalRef,
		QuantityText:    strconv.Itoa(item.Quantity),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToChurnTargetViews(items []*ChurnTarget) []*ChurnTargetView {
	views := []*ChurnTargetView{}
	for _, item := range items {
		views = append(views, ToChurnTargetView(item))
	}
	return views
}

func SumChurnTargetView(view *ChurnTargetView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedWeight + float64(parsedDurationMinutes) + float64(parsedReorderPoint), nil
}

// ChurnTargetCoordinator moves churn targets through their life cycle and keeps a journal of what it did.
type ChurnTargetCoordinator struct {
	Store     ChurnTargetStore
	Validator *ChurnTargetValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *ChurnTargetCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChurnTargetCoordinator) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn target %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChurnTargetStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *ChurnTargetCoordinator) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn target %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChurnTargetStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *ChurnTargetCoordinator) Audit(cutoff int) int {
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

func NewChurnTargetCoordinator(store ChurnTargetStore, clockValue clock.Clock) *ChurnTargetCoordinator {
	return &ChurnTargetCoordinator{
		Store:     store,
		Validator: DefaultChurnTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ChurnTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func ChurnTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.36
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ChurnTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
