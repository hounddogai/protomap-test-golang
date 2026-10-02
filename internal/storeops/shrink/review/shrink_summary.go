package review

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShrinkSummaryStatus where a shrink summary is in its life cycle.
type ShrinkSummaryStatus string

const (
	ShrinkSummaryStatusProposed  ShrinkSummaryStatus = "proposed"
	ShrinkSummaryStatusApproved  ShrinkSummaryStatus = "approved"
	ShrinkSummaryStatusRejected  ShrinkSummaryStatus = "rejected"
	ShrinkSummaryStatusWithdrawn ShrinkSummaryStatus = "withdrawn"
)

// ShrinkSummary is the record of a shrink summary and its current status.
type ShrinkSummary struct {
	Code            string
	Name            string
	Retries         int
	Label           string
	DiscountRate    float64
	UpdatedAt       int
	EndsAt          int
	DurationMinutes int
	Archived        bool
	Amount          float64
	Status          ShrinkSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkSummary) IsTerminal() bool {
	switch s.Status {
	case ShrinkSummaryStatusWithdrawn:
		return true
	}
	return false
}

func (s *ShrinkSummary) CanMoveTo(next ShrinkSummaryStatus) bool {
	switch s.Status {
	case ShrinkSummaryStatusProposed:
		return next == ShrinkSummaryStatusWithdrawn
	case ShrinkSummaryStatusApproved:
		switch next {
		case ShrinkSummaryStatusWithdrawn:
			return true
		}
		return false
	case ShrinkSummaryStatusRejected:
		return next == ShrinkSummaryStatusWithdrawn
	}
	return false
}

func (s *ShrinkSummary) MoveTo(next ShrinkSummaryStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink summary %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *ShrinkSummary) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *ShrinkSummary) EffectiveTotal() float64 {
	return math.Round(float64(s.UpdatedAt)*float64(s.EndsAt)*100) / 100
}

func (s *ShrinkSummary) Copy() *ShrinkSummary {
	return &ShrinkSummary{
		Code:            s.Code,
		Name:            s.Name,
		Retries:         s.Retries,
		Label:           s.Label,
		DiscountRate:    s.DiscountRate,
		UpdatedAt:       s.UpdatedAt,
		EndsAt:          s.EndsAt,
		DurationMinutes: s.DurationMinutes,
		Archived:        s.Archived,
		Amount:          s.Amount,
		Status:          s.Status,
	}
}

func (s *ShrinkSummary) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShrinkSummary starts a shrink summary in status proposed.
func NewShrinkSummary(code string, name string) *ShrinkSummary {
	return &ShrinkSummary{
		Code:            code,
		Name:            name,
		Retries:         0,
		Label:           "",
		DiscountRate:    0.0,
		UpdatedAt:       0,
		EndsAt:          0,
		DurationMinutes: 0,
		Archived:        false,
		Amount:          0.0,
		Status:          ShrinkSummaryStatusProposed,
	}
}

// ShrinkSummaryRule is a rule a shrink summary must pass. Check returns its problems, or none.
type ShrinkSummaryRule interface {
	Check(item *ShrinkSummary) []string
}

type ShrinkSummaryRequiredLabelRule struct {
	Message string
}

var _ ShrinkSummaryRule = (*ShrinkSummaryRequiredLabelRule)(nil)

func (s *ShrinkSummaryRequiredLabelRule) Check(item *ShrinkSummary) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShrinkSummaryAllowedCodeRule struct {
	Allowed []string
}

var _ ShrinkSummaryRule = (*ShrinkSummaryAllowedCodeRule)(nil)

func (s *ShrinkSummaryAllowedCodeRule) Check(item *ShrinkSummary) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

type ShrinkSummaryLabelLengthRule struct {
	MaxLength int
}

var _ ShrinkSummaryRule = (*ShrinkSummaryLabelLengthRule)(nil)

func (s *ShrinkSummaryLabelLengthRule) Check(item *ShrinkSummary) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShrinkSummaryValidator runs every rule of a shrink summary.
type ShrinkSummaryValidator struct {
	Rules []ShrinkSummaryRule
}

func (s *ShrinkSummaryValidator) Validate(item *ShrinkSummary) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShrinkSummaryValidator) RequireValid(item *ShrinkSummary) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkSummaryValidator) ValidateAll(items []*ShrinkSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkSummaryValidator() *ShrinkSummaryValidator {
	return &ShrinkSummaryValidator{
		Rules: []ShrinkSummaryRule{
			&ShrinkSummaryRequiredLabelRule{Message: "shrink summary needs this field"},
			&ShrinkSummaryAllowedCodeRule{Allowed: []string{}},
			&ShrinkSummaryLabelLengthRule{MaxLength: 32},
		},
	}
}

// ShrinkSummaryStore keeps shrink summaries by code.
type ShrinkSummaryStore interface {
	Find(code string) (*ShrinkSummary, bool)
	Save(item *ShrinkSummary)
	Remove(code string) bool
	List() []*ShrinkSummary
}

// MemoryShrinkSummaryStore keeps records in memory, in the order they were first saved.
type MemoryShrinkSummaryStore struct {
	Items map[string]*ShrinkSummary
	Order []string
}

var _ ShrinkSummaryStore = (*MemoryShrinkSummaryStore)(nil)

func (m *MemoryShrinkSummaryStore) Find(code string) (*ShrinkSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkSummaryStore) Save(item *ShrinkSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkSummaryStore) Remove(code string) bool {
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

func (m *MemoryShrinkSummaryStore) List() []*ShrinkSummary {
	out := []*ShrinkSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkSummaryStore() ShrinkSummaryStore {
	return &MemoryShrinkSummaryStore{Items: map[string]*ShrinkSummary{}, Order: []string{}}
}

// CachedShrinkSummaryStore serves reads from a short-lived cache in front of another store.
type CachedShrinkSummaryStore struct {
	Inner  ShrinkSummaryStore
	Cache  *cache.TTLCache[*ShrinkSummary]
	Hits   int
	Misses int
}

var _ ShrinkSummaryStore = (*CachedShrinkSummaryStore)(nil)

func (c *CachedShrinkSummaryStore) Find(code string) (*ShrinkSummary, bool) {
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

func (c *CachedShrinkSummaryStore) Save(item *ShrinkSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkSummaryStore) List() []*ShrinkSummary {
	return c.Inner.List()
}

func NewCachedShrinkSummaryStore(inner ShrinkSummaryStore, ttl int, clockValue clock.Clock) ShrinkSummaryStore {
	return &CachedShrinkSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkSummary](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkSummaryQuery selects shrink summaries. Empty fields match all.
type ShrinkSummaryQuery struct {
	Name               string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (s *ShrinkSummaryQuery) Matches(item *ShrinkSummary) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.DurationMinutes < s.MinDurationMinutes {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkSummaryQuery) Apply(items []*ShrinkSummary) []*ShrinkSummary {
	matched := collections.Filter(items, func(candidate *ShrinkSummary) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkSummaries(store ShrinkSummaryStore, query *ShrinkSummaryQuery) []*ShrinkSummary {
	return query.Apply(store.List())
}

// ShrinkSummaryReport totals of shrink summaries by name.
type ShrinkSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShrinkSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShrinkSummaryReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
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

func BuildShrinkSummaryReport(title string, items []*ShrinkSummary, clockValue clock.Clock) *ShrinkSummaryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &ShrinkSummaryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeShrinkSummaryCode puts a shrink summary code in its canonical SS- form.
func NormalizeShrinkSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SS-") {
		return clean
	}
	return fmt.Sprintf("SS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeShrinkSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ShrinkSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
