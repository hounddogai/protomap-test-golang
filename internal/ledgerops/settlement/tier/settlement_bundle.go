package tier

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementBundleStatus where a settlement bundle is in its life cycle.
type SettlementBundleStatus string

const (
	SettlementBundleStatusProposed  SettlementBundleStatus = "proposed"
	SettlementBundleStatusApproved  SettlementBundleStatus = "approved"
	SettlementBundleStatusRejected  SettlementBundleStatus = "rejected"
	SettlementBundleStatusWithdrawn SettlementBundleStatus = "withdrawn"
)

// SettlementBundle is the record of a settlement bundle and its current status.
type SettlementBundle struct {
	Code      string
	Name      string
	Priority  int
	Aisle     string
	ListPrice float64
	StartsAt  int
	Status    SettlementBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementBundle) IsTerminal() bool {
	switch s.Status {
	case SettlementBundleStatusWithdrawn:
		return true
	}
	return false
}

func (s *SettlementBundle) CanMoveTo(next SettlementBundleStatus) bool {
	switch s.Status {
	case SettlementBundleStatusProposed:
		switch next {
		case SettlementBundleStatusApproved, SettlementBundleStatusWithdrawn:
			return true
		}
		return false
	case SettlementBundleStatusApproved:
		switch next {
		case SettlementBundleStatusRejected:
			return true
		}
		return false
	case SettlementBundleStatusRejected:
		switch next {
		case SettlementBundleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (s *SettlementBundle) MoveTo(next SettlementBundleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement bundle %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *SettlementBundle) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *SettlementBundle) EffectiveLoad() float64 {
	return math.Round((float64(s.Priority)-float64(s.StartsAt))*100) / 100
}

func (s *SettlementBundle) Copy() *SettlementBundle {
	return &SettlementBundle{
		Code:      s.Code,
		Name:      s.Name,
		Priority:  s.Priority,
		Aisle:     s.Aisle,
		ListPrice: s.ListPrice,
		StartsAt:  s.StartsAt,
		Status:    s.Status,
	}
}

func (s *SettlementBundle) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSettlementBundle starts a settlement bundle in status proposed.
func NewSettlementBundle(code string, name string) *SettlementBundle {
	return &SettlementBundle{
		Code:      code,
		Name:      name,
		Priority:  0,
		Aisle:     "",
		ListPrice: 0.0,
		StartsAt:  0,
		Status:    SettlementBundleStatusProposed,
	}
}

// SettlementBundleRule is a rule a settlement bundle must pass. Check returns its problems, or none.
type SettlementBundleRule interface {
	Check(item *SettlementBundle) []string
}

type SettlementBundleAisleLengthRule struct {
	MaxLength int
}

var _ SettlementBundleRule = (*SettlementBundleAisleLengthRule)(nil)

func (s *SettlementBundleAisleLengthRule) Check(item *SettlementBundle) []string {
	size := len(item.Aisle)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SettlementBundlePriorityRangeRule struct {
	Min int
	Max int
}

var _ SettlementBundleRule = (*SettlementBundlePriorityRangeRule)(nil)

func (s *SettlementBundlePriorityRangeRule) Check(item *SettlementBundle) []string {
	value := item.Priority
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SettlementBundleCodePrefixRule struct {
	Prefix string
}

var _ SettlementBundleRule = (*SettlementBundleCodePrefixRule)(nil)

func (s *SettlementBundleCodePrefixRule) Check(item *SettlementBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type SettlementBundleListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ SettlementBundleRule = (*SettlementBundleListPriceRangeRule)(nil)

func (s *SettlementBundleListPriceRangeRule) Check(item *SettlementBundle) []string {
	value := item.ListPrice
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, s.Max))
	}
	return problems
}

type SettlementBundleStartsAtRangeRule struct {
	Min int
	Max int
}

var _ SettlementBundleRule = (*SettlementBundleStartsAtRangeRule)(nil)

func (s *SettlementBundleStartsAtRangeRule) Check(item *SettlementBundle) []string {
	value := item.StartsAt
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// SettlementBundleValidator runs every rule of a settlement bundle.
type SettlementBundleValidator struct {
	Rules []SettlementBundleRule
}

func (s *SettlementBundleValidator) Validate(item *SettlementBundle) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SettlementBundleValidator) RequireValid(item *SettlementBundle) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SettlementBundleValidator) ValidateAll(items []*SettlementBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSettlementBundleValidator() *SettlementBundleValidator {
	return &SettlementBundleValidator{
		Rules: []SettlementBundleRule{
			&SettlementBundleAisleLengthRule{MaxLength: 16},
			&SettlementBundlePriorityRangeRule{Min: 255, Max: 86400},
			&SettlementBundleCodePrefixRule{Prefix: "REF"},
			&SettlementBundleListPriceRangeRule{Min: 4.6, Max: 905.0},
			&SettlementBundleStartsAtRangeRule{Min: 1000, Max: 1000},
		},
	}
}

// SettlementBundleStore keeps settlement bundles by code.
type SettlementBundleStore interface {
	Find(code string) (*SettlementBundle, bool)
	Save(item *SettlementBundle)
	Remove(code string) bool
	List() []*SettlementBundle
}

// MemorySettlementBundleStore keeps records in memory, in the order they were first saved.
type MemorySettlementBundleStore struct {
	Items map[string]*SettlementBundle
	Order []string
}

var _ SettlementBundleStore = (*MemorySettlementBundleStore)(nil)

func (m *MemorySettlementBundleStore) Find(code string) (*SettlementBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementBundleStore) Save(item *SettlementBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementBundleStore) Remove(code string) bool {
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

func (m *MemorySettlementBundleStore) List() []*SettlementBundle {
	out := []*SettlementBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementBundleStore() SettlementBundleStore {
	return &MemorySettlementBundleStore{Items: map[string]*SettlementBundle{}, Order: []string{}}
}

// CachedSettlementBundleStore serves reads from a short-lived cache in front of another store.
type CachedSettlementBundleStore struct {
	Inner  SettlementBundleStore
	Cache  *cache.TTLCache[*SettlementBundle]
	Hits   int
	Misses int
}

var _ SettlementBundleStore = (*CachedSettlementBundleStore)(nil)

func (c *CachedSettlementBundleStore) Find(code string) (*SettlementBundle, bool) {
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

func (c *CachedSettlementBundleStore) Save(item *SettlementBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementBundleStore) List() []*SettlementBundle {
	return c.Inner.List()
}

func NewCachedSettlementBundleStore(inner SettlementBundleStore, ttl int, clockValue clock.Clock) SettlementBundleStore {
	return &CachedSettlementBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementBundle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementBundleQuery selects settlement bundles. Empty fields match all.
type SettlementBundleQuery struct {
	Name        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (s *SettlementBundleQuery) Matches(item *SettlementBundle) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.StartsAt < s.MinStartsAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementBundleQuery) Apply(items []*SettlementBundle) []*SettlementBundle {
	matched := collections.Filter(items, func(candidate *SettlementBundle) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementBundles(store SettlementBundleStore, query *SettlementBundleQuery) []*SettlementBundle {
	return query.Apply(store.List())
}

// SettlementBundleView how screens and exports show a settlement bundle.
type SettlementBundleView struct {
	Code          string
	Name          string
	Priority      string
	AisleText     string
	ListPriceText string
	StartsAt      string
	StatusLabel   string
}

func ToSettlementBundleView(item *SettlementBundle) *SettlementBundleView {
	return &SettlementBundleView{
		Code:          text.Truncate(item.Code, 120),
		Name:          item.Name,
		Priority:      strconv.Itoa(item.Priority),
		AisleText:     text.Truncate(item.Aisle, 80),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StartsAt:      strconv.Itoa(item.StartsAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementBundleViews(items []*SettlementBundle) []*SettlementBundleView {
	views := []*SettlementBundleView{}
	for _, item := range items {
		views = append(views, ToSettlementBundleView(item))
	}
	return views
}

func SumSettlementBundleView(view *SettlementBundleView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedPriority) + parsedListPrice + float64(parsedStartsAt), nil
}

func SettlementBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// ProbeSettlementBundle runs the default retry policy against a probe that succeeds late.
func ProbeSettlementBundle() int {
	policy := retry.DefaultPolicy("settlement-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
