// Package manifest holds the shrink manifest records of storeops's shrink work, and the rules, stores, and
// calculations around them.
package manifest

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShrinkManifestStatus where a shrink manifest is in its life cycle.
type ShrinkManifestStatus string

const (
	ShrinkManifestStatusCreated   ShrinkManifestStatus = "created"
	ShrinkManifestStatusValidated ShrinkManifestStatus = "validated"
	ShrinkManifestStatusPublished ShrinkManifestStatus = "published"
	ShrinkManifestStatusRetired   ShrinkManifestStatus = "retired"
)

// ShrinkManifest is the record of a shrink manifest and its current status.
type ShrinkManifest struct {
	Code         string
	Label        string
	ReorderPoint int
	Discount     float64
	Quantity     int
	Channel      string
	Status       ShrinkManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkManifest) IsTerminal() bool {
	switch s.Status {
	case ShrinkManifestStatusRetired:
		return true
	}
	return false
}

func (s *ShrinkManifest) CanMoveTo(next ShrinkManifestStatus) bool {
	switch s.Status {
	case ShrinkManifestStatusCreated:
		switch next {
		case ShrinkManifestStatusValidated:
			return true
		}
		return false
	case ShrinkManifestStatusValidated:
		switch next {
		case ShrinkManifestStatusPublished, ShrinkManifestStatusRetired:
			return true
		}
		return false
	case ShrinkManifestStatusPublished:
		return next == ShrinkManifestStatusRetired
	}
	return false
}

func (s *ShrinkManifest) MoveTo(next ShrinkManifestStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink manifest %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShrinkManifest) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *ShrinkManifest) WeightedValue() float64 {
	return math.Round((float64(s.ReorderPoint)-s.Discount)*100) / 100
}

func (s *ShrinkManifest) Copy() *ShrinkManifest {
	return &ShrinkManifest{
		Code:         s.Code,
		Label:        s.Label,
		ReorderPoint: s.ReorderPoint,
		Discount:     s.Discount,
		Quantity:     s.Quantity,
		Channel:      s.Channel,
		Status:       s.Status,
	}
}

func (s *ShrinkManifest) GroupKey() string {
	return text.Normalize(s.Channel)
}

// NewShrinkManifest starts a shrink manifest in status created.
func NewShrinkManifest(code string, label string) *ShrinkManifest {
	return &ShrinkManifest{
		Code:         code,
		Label:        label,
		ReorderPoint: 0,
		Discount:     0.0,
		Quantity:     0,
		Channel:      "",
		Status:       ShrinkManifestStatusCreated,
	}
}

// ShrinkManifestRule is a rule a shrink manifest must pass. Check returns its problems, or none.
type ShrinkManifestRule interface {
	Check(item *ShrinkManifest) []string
}

type ShrinkManifestCodeLengthRule struct {
	MaxLength int
}

var _ ShrinkManifestRule = (*ShrinkManifestCodeLengthRule)(nil)

func (s *ShrinkManifestCodeLengthRule) Check(item *ShrinkManifest) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkManifestQuantityRangeRule struct {
	Min int
	Max int
}

var _ ShrinkManifestRule = (*ShrinkManifestQuantityRangeRule)(nil)

func (s *ShrinkManifestQuantityRangeRule) Check(item *ShrinkManifest) []string {
	value := item.Quantity
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShrinkManifestAllowedChannelRule struct {
	Allowed []string
}

var _ ShrinkManifestRule = (*ShrinkManifestAllowedChannelRule)(nil)

func (s *ShrinkManifestAllowedChannelRule) Check(item *ShrinkManifest) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Channel)) {
		return []string{fmt.Sprintf("channel %v is inconsistent", item.Channel)}
	}
	return []string{}
}

// ShrinkManifestValidator runs every rule of a shrink manifest.
type ShrinkManifestValidator struct {
	Rules []ShrinkManifestRule
}

func (s *ShrinkManifestValidator) Validate(item *ShrinkManifest) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShrinkManifestValidator) RequireValid(item *ShrinkManifest) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkManifestValidator) ValidateAll(items []*ShrinkManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkManifestValidator() *ShrinkManifestValidator {
	return &ShrinkManifestValidator{
		Rules: []ShrinkManifestRule{
			&ShrinkManifestCodeLengthRule{MaxLength: 64},
			&ShrinkManifestQuantityRangeRule{Min: 1000, Max: 86400},
			&ShrinkManifestAllowedChannelRule{Allowed: []string{"primary", "primary"}},
		},
	}
}

// ShrinkManifestStore keeps shrink manifests by code.
type ShrinkManifestStore interface {
	Find(code string) (*ShrinkManifest, bool)
	Save(item *ShrinkManifest)
	Remove(code string) bool
	List() []*ShrinkManifest
}

// MemoryShrinkManifestStore keeps records in memory, in the order they were first saved.
type MemoryShrinkManifestStore struct {
	Items map[string]*ShrinkManifest
	Order []string
}

var _ ShrinkManifestStore = (*MemoryShrinkManifestStore)(nil)

func (m *MemoryShrinkManifestStore) Find(code string) (*ShrinkManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkManifestStore) Save(item *ShrinkManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkManifestStore) Remove(code string) bool {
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

func (m *MemoryShrinkManifestStore) List() []*ShrinkManifest {
	out := []*ShrinkManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkManifestStore() ShrinkManifestStore {
	return &MemoryShrinkManifestStore{Items: map[string]*ShrinkManifest{}, Order: []string{}}
}

// CachedShrinkManifestStore serves reads from a short-lived cache in front of another store.
type CachedShrinkManifestStore struct {
	Inner  ShrinkManifestStore
	Cache  *cache.TTLCache[*ShrinkManifest]
	Hits   int
	Misses int
}

var _ ShrinkManifestStore = (*CachedShrinkManifestStore)(nil)

func (c *CachedShrinkManifestStore) Find(code string) (*ShrinkManifest, bool) {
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

func (c *CachedShrinkManifestStore) Save(item *ShrinkManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkManifestStore) List() []*ShrinkManifest {
	return c.Inner.List()
}

func NewCachedShrinkManifestStore(inner ShrinkManifestStore, ttl int, clockValue clock.Clock) ShrinkManifestStore {
	return &CachedShrinkManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkManifest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkManifestQuery selects shrink manifests. Empty fields match all.
type ShrinkManifestQuery struct {
	Channel     string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (s *ShrinkManifestQuery) Matches(item *ShrinkManifest) bool {
	if s.Channel != "" && text.Normalize(item.Channel) != text.Normalize(s.Channel) {
		return false
	}
	if item.Discount < s.MinDiscount {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkManifestQuery) Apply(items []*ShrinkManifest) []*ShrinkManifest {
	matched := collections.Filter(items, func(candidate *ShrinkManifest) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkManifests(store ShrinkManifestStore, query *ShrinkManifestQuery) []*ShrinkManifest {
	return query.Apply(store.List())
}

// ShrinkManifestReport totals of shrink manifests by channel.
type ShrinkManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShrinkManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShrinkManifestReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildShrinkManifestReport(title string, items []*ShrinkManifest, clockValue clock.Clock) *ShrinkManifestReport {
	groups := collections.GroupBy(items, func(entry *ShrinkManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ShrinkManifest) float64 { return entry.WeightedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ShrinkManifestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ShrinkManifestCoordinator moves shrink manifests through their life cycle and keeps a journal of what it
// did.
type ShrinkManifestCoordinator struct {
	Store     ShrinkManifestStore
	Validator *ShrinkManifestValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ShrinkManifestCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShrinkManifestCoordinator) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink manifest %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShrinkManifestStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *ShrinkManifestCoordinator) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink manifest %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShrinkManifestStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *ShrinkManifestCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewShrinkManifestCoordinator(store ShrinkManifestStore, clockValue clock.Clock) *ShrinkManifestCoordinator {
	return &ShrinkManifestCoordinator{
		Store:     store,
		Validator: DefaultShrinkManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyShrinkManifest names the band a shrink manifest score falls in.
func ClassifyShrinkManifest(score float64) string {
	if score < 15.4 {
		return "critical"
	}
	if score < 18.9 {
		return "high"
	}
	if score < 74.2 {
		return "watch"
	}
	return "medium"
}

func ShrinkManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ProbeShrinkManifest runs the default retry policy against a probe that succeeds late.
func ProbeShrinkManifest() int {
	policy := retry.DefaultPolicy("shrink-manifest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
