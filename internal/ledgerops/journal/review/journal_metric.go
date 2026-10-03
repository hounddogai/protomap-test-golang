package review

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// JournalMetricStatus where a journal metric is in its life cycle.
type JournalMetricStatus string

const (
	JournalMetricStatusOpen     JournalMetricStatus = "open"
	JournalMetricStatusInReview JournalMetricStatus = "in_review"
	JournalMetricStatusResolved JournalMetricStatus = "resolved"
	JournalMetricStatusReopened JournalMetricStatus = "reopened"
	JournalMetricStatusArchived JournalMetricStatus = "archived"
)

// JournalMetric is the record of a journal metric and its current status.
type JournalMetric struct {
	Code     string
	Title    string
	Checksum string
	Aisle    string
	EndsAt   int
	Status   JournalMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalMetric) IsTerminal() bool {
	switch j.Status {
	case JournalMetricStatusArchived:
		return true
	}
	return false
}

func (j *JournalMetric) CanMoveTo(next JournalMetricStatus) bool {
	switch j.Status {
	case JournalMetricStatusOpen:
		switch next {
		case JournalMetricStatusInReview, JournalMetricStatusReopened:
			return true
		}
		return false
	case JournalMetricStatusInReview:
		switch next {
		case JournalMetricStatusResolved, JournalMetricStatusArchived:
			return true
		}
		return false
	case JournalMetricStatusResolved:
		switch next {
		case JournalMetricStatusArchived:
			return true
		}
		return false
	case JournalMetricStatusReopened:
		return next == JournalMetricStatusArchived
	}
	return false
}

func (j *JournalMetric) MoveTo(next JournalMetricStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal metric %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	j.EndsAt = int(time.Now().Unix())
	return nil
}

func (j *JournalMetric) Label() string {
	return fmt.Sprintf("%v %v", "journal metric", j.Code)
}

func (j *JournalMetric) MeasuredValue() float64 {
	return float64(j.EndsAt)
}

func (j *JournalMetric) Copy() *JournalMetric {
	return &JournalMetric{
		Code:     j.Code,
		Title:    j.Title,
		Checksum: j.Checksum,
		Aisle:    j.Aisle,
		EndsAt:   j.EndsAt,
		Status:   j.Status,
	}
}

func (j *JournalMetric) GroupKey() string {
	return text.Normalize(j.Title)
}

// NewJournalMetric starts a journal metric in status open.
func NewJournalMetric(code string, title string) *JournalMetric {
	return &JournalMetric{
		Code:     code,
		Title:    title,
		Checksum: "",
		Aisle:    "",
		EndsAt:   0,
		Status:   JournalMetricStatusOpen,
	}
}

// JournalMetricRule is a rule a journal metric must pass. Check returns its problems, or none.
type JournalMetricRule interface {
	Check(item *JournalMetric) []string
}

type JournalMetricCodePrefixRule struct {
	Prefix string
}

var _ JournalMetricRule = (*JournalMetricCodePrefixRule)(nil)

func (j *JournalMetricCodePrefixRule) Check(item *JournalMetric) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(j.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", j.Prefix)}
	}
	return []string{}
}

type JournalMetricRequiredAisleRule struct {
	Message string
}

var _ JournalMetricRule = (*JournalMetricRequiredAisleRule)(nil)

func (j *JournalMetricRequiredAisleRule) Check(item *JournalMetric) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalMetricAllowedCodeRule struct {
	Allowed []string
}

var _ JournalMetricRule = (*JournalMetricAllowedCodeRule)(nil)

func (j *JournalMetricAllowedCodeRule) Check(item *JournalMetric) []string {
	if len(j.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(j.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type JournalMetricTitleLengthRule struct {
	MaxLength int
}

var _ JournalMetricRule = (*JournalMetricTitleLengthRule)(nil)

func (j *JournalMetricTitleLengthRule) Check(item *JournalMetric) []string {
	size := len(item.Title)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalMetricCodeLengthRule struct {
	MaxLength int
}

var _ JournalMetricRule = (*JournalMetricCodeLengthRule)(nil)

func (j *JournalMetricCodeLengthRule) Check(item *JournalMetric) []string {
	size := len(item.Code)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalMetricChecksumLengthRule struct {
	MaxLength int
}

var _ JournalMetricRule = (*JournalMetricChecksumLengthRule)(nil)

func (j *JournalMetricChecksumLengthRule) Check(item *JournalMetric) []string {
	size := len(item.Checksum)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

// JournalMetricValidator runs every rule of a journal metric.
type JournalMetricValidator struct {
	Rules []JournalMetricRule
}

func (j *JournalMetricValidator) Validate(item *JournalMetric) []string {
	problems := []string{}
	for _, rule := range j.Rules {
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

func (j *JournalMetricValidator) RequireValid(item *JournalMetric) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalMetricValidator) ValidateAll(items []*JournalMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalMetricValidator() *JournalMetricValidator {
	return &JournalMetricValidator{
		Rules: []JournalMetricRule{
			&JournalMetricCodePrefixRule{Prefix: "X"},
			&JournalMetricRequiredAisleRule{Message: "journal metric needs a value"},
			&JournalMetricAllowedCodeRule{Allowed: []string{"rolling", "adaptive", "legacy"}},
			&JournalMetricTitleLengthRule{MaxLength: 32},
			&JournalMetricCodeLengthRule{MaxLength: 80},
			&JournalMetricChecksumLengthRule{MaxLength: 80},
		},
	}
}

// JournalMetricStore keeps journal metrics by code.
type JournalMetricStore interface {
	Find(code string) (*JournalMetric, bool)
	Save(item *JournalMetric)
	Remove(code string) bool
	List() []*JournalMetric
}

// MemoryJournalMetricStore keeps records in memory, in the order they were first saved.
type MemoryJournalMetricStore struct {
	Items map[string]*JournalMetric
	Order []string
}

var _ JournalMetricStore = (*MemoryJournalMetricStore)(nil)

func (m *MemoryJournalMetricStore) Find(code string) (*JournalMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalMetricStore) Save(item *JournalMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalMetricStore) Remove(code string) bool {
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

func (m *MemoryJournalMetricStore) List() []*JournalMetric {
	out := []*JournalMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalMetricStore() JournalMetricStore {
	return &MemoryJournalMetricStore{Items: map[string]*JournalMetric{}, Order: []string{}}
}

// CachedJournalMetricStore serves reads from a short-lived cache in front of another store.
type CachedJournalMetricStore struct {
	Inner  JournalMetricStore
	Cache  *cache.TTLCache[*JournalMetric]
	Hits   int
	Misses int
}

var _ JournalMetricStore = (*CachedJournalMetricStore)(nil)

func (c *CachedJournalMetricStore) Find(code string) (*JournalMetric, bool) {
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

func (c *CachedJournalMetricStore) Save(item *JournalMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalMetricStore) List() []*JournalMetric {
	return c.Inner.List()
}

func NewCachedJournalMetricStore(inner JournalMetricStore, ttl int, clockValue clock.Clock) JournalMetricStore {
	return &CachedJournalMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalMetric](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalMetricQuery selects journal metrics. Empty fields match all.
type JournalMetricQuery struct {
	Title     string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (j *JournalMetricQuery) Matches(item *JournalMetric) bool {
	if j.Title != "" && text.Normalize(item.Title) != text.Normalize(j.Title) {
		return false
	}
	if item.EndsAt < j.MinEndsAt {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalMetricQuery) Apply(items []*JournalMetric) []*JournalMetric {
	matched := collections.Filter(items, func(candidate *JournalMetric) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalMetrics(store JournalMetricStore, query *JournalMetricQuery) []*JournalMetric {
	return query.Apply(store.List())
}

func MergeJournalMetricLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func JournalMetricWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.62
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
