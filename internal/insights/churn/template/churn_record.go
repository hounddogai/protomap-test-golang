package template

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnRecordStatus where a churn record is in its life cycle.
type ChurnRecordStatus string

const (
	ChurnRecordStatusOpen     ChurnRecordStatus = "open"
	ChurnRecordStatusInReview ChurnRecordStatus = "in_review"
	ChurnRecordStatusResolved ChurnRecordStatus = "resolved"
	ChurnRecordStatusReopened ChurnRecordStatus = "reopened"
	ChurnRecordStatusArchived ChurnRecordStatus = "archived"
)

// ChurnRecord is a churn record. Its code is unique within a tenant.
type ChurnRecord struct {
	Code      string
	Title     string
	UpdatedAt int
	Visible   bool
	Weight    float64
	Status    ChurnRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnRecord) IsTerminal() bool {
	switch c.Status {
	case ChurnRecordStatusArchived:
		return true
	}
	return false
}

func (c *ChurnRecord) CanMoveTo(next ChurnRecordStatus) bool {
	switch c.Status {
	case ChurnRecordStatusOpen:
		switch next {
		case ChurnRecordStatusArchived:
			return true
		}
		return false
	case ChurnRecordStatusInReview:
		switch next {
		case ChurnRecordStatusResolved, ChurnRecordStatusArchived:
			return true
		}
		return false
	case ChurnRecordStatusResolved:
		return next == ChurnRecordStatusReopened
	case ChurnRecordStatusReopened:
		return next == ChurnRecordStatusArchived
	}
	return false
}

func (c *ChurnRecord) MoveTo(next ChurnRecordStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn record %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *ChurnRecord) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Title)
}

func (c *ChurnRecord) ProjectedLoad() float64 {
	return math.Round((float64(c.UpdatedAt)+c.Weight)*100) / 100
}

func (c *ChurnRecord) Copy() *ChurnRecord {
	return &ChurnRecord{
		Code:      c.Code,
		Title:     c.Title,
		UpdatedAt: c.UpdatedAt,
		Visible:   c.Visible,
		Weight:    c.Weight,
		Status:    c.Status,
	}
}

func (c *ChurnRecord) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewChurnRecord starts a churn record in status open.
func NewChurnRecord(code string, title string) *ChurnRecord {
	return &ChurnRecord{
		Code:      code,
		Title:     title,
		UpdatedAt: 0,
		Visible:   false,
		Weight:    0.0,
		Status:    ChurnRecordStatusOpen,
	}
}

// ChurnRecordRule is a rule a churn record must pass. Check returns its problems, or none.
type ChurnRecordRule interface {
	Check(item *ChurnRecord) []string
}

type ChurnRecordUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ ChurnRecordRule = (*ChurnRecordUpdatedAtRangeRule)(nil)

func (c *ChurnRecordUpdatedAtRangeRule) Check(item *ChurnRecord) []string {
	value := item.UpdatedAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ChurnRecordVisibleGuardRule struct {
	Limit int
}

var _ ChurnRecordRule = (*ChurnRecordVisibleGuardRule)(nil)

func (c *ChurnRecordVisibleGuardRule) Check(item *ChurnRecord) []string {
	if item.Visible && item.UpdatedAt > c.Limit {
		return []string{fmt.Sprintf("updated at %v exceeds %v while visible", item.UpdatedAt, c.Limit)}
	}
	return []string{}
}

type ChurnRecordCodeLengthRule struct {
	MaxLength int
}

var _ ChurnRecordRule = (*ChurnRecordCodeLengthRule)(nil)

func (c *ChurnRecordCodeLengthRule) Check(item *ChurnRecord) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnRecordAllowedCodeRule struct {
	Allowed []string
}

var _ ChurnRecordRule = (*ChurnRecordAllowedCodeRule)(nil)

func (c *ChurnRecordAllowedCodeRule) Check(item *ChurnRecord) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

type ChurnRecordWeightRangeRule struct {
	Min float64
	Max float64
}

var _ ChurnRecordRule = (*ChurnRecordWeightRangeRule)(nil)

func (c *ChurnRecordWeightRangeRule) Check(item *ChurnRecord) []string {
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

// ChurnRecordValidator runs every rule of a churn record.
type ChurnRecordValidator struct {
	Rules []ChurnRecordRule
}

func (c *ChurnRecordValidator) Validate(item *ChurnRecord) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChurnRecordValidator) RequireValid(item *ChurnRecord) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnRecordValidator) ValidateAll(items []*ChurnRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnRecordValidator() *ChurnRecordValidator {
	return &ChurnRecordValidator{
		Rules: []ChurnRecordRule{
			&ChurnRecordUpdatedAtRangeRule{Min: 16, Max: 86400},
			&ChurnRecordVisibleGuardRule{Limit: 80},
			&ChurnRecordCodeLengthRule{MaxLength: 1000},
			&ChurnRecordAllowedCodeRule{Allowed: []string{}},
			&ChurnRecordWeightRangeRule{Min: 6.7, Max: 3657.2},
		},
	}
}

// ChurnRecordStore keeps churn records by code.
type ChurnRecordStore interface {
	Find(code string) (*ChurnRecord, bool)
	Save(item *ChurnRecord)
	Remove(code string) bool
	List() []*ChurnRecord
}

// MemoryChurnRecordStore keeps records in memory, in the order they were first saved.
type MemoryChurnRecordStore struct {
	Items map[string]*ChurnRecord
	Order []string
}

var _ ChurnRecordStore = (*MemoryChurnRecordStore)(nil)

func (m *MemoryChurnRecordStore) Find(code string) (*ChurnRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnRecordStore) Save(item *ChurnRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnRecordStore) Remove(code string) bool {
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

func (m *MemoryChurnRecordStore) List() []*ChurnRecord {
	out := []*ChurnRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnRecordStore() ChurnRecordStore {
	return &MemoryChurnRecordStore{Items: map[string]*ChurnRecord{}, Order: []string{}}
}

// CachedChurnRecordStore serves reads from a short-lived cache in front of another store.
type CachedChurnRecordStore struct {
	Inner  ChurnRecordStore
	Cache  *cache.TTLCache[*ChurnRecord]
	Hits   int
	Misses int
}

var _ ChurnRecordStore = (*CachedChurnRecordStore)(nil)

func (c *CachedChurnRecordStore) Find(code string) (*ChurnRecord, bool) {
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

func (c *CachedChurnRecordStore) Save(item *ChurnRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnRecordStore) List() []*ChurnRecord {
	return c.Inner.List()
}

func NewCachedChurnRecordStore(inner ChurnRecordStore, ttl int, clockValue clock.Clock) ChurnRecordStore {
	return &CachedChurnRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnRecord](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnRecordQuery selects churn records. Empty fields match all.
type ChurnRecordQuery struct {
	Title        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (c *ChurnRecordQuery) Matches(item *ChurnRecord) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.UpdatedAt < c.MinUpdatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnRecordQuery) Apply(items []*ChurnRecord) []*ChurnRecord {
	matched := collections.Filter(items, func(candidate *ChurnRecord) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnRecords(store ChurnRecordStore, query *ChurnRecordQuery) []*ChurnRecord {
	return query.Apply(store.List())
}

// ChurnRecordView how screens and exports show a churn record.
type ChurnRecordView struct {
	CodeText      string
	Title         string
	UpdatedAtText string
	Visible       string
	Weight        string
	StatusLabel   string
}

func ToChurnRecordView(item *ChurnRecord) *ChurnRecordView {
	return &ChurnRecordView{
		CodeText:      text.Truncate(item.Code, 120),
		Title:         text.Truncate(item.Title, 40),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		Visible:       fmt.Sprintf("%v", item.Visible),
		Weight:        strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToChurnRecordViews(items []*ChurnRecord) []*ChurnRecordView {
	views := []*ChurnRecordView{}
	for _, item := range items {
		views = append(views, ToChurnRecordView(item))
	}
	return views
}

func SumChurnRecordView(view *ChurnRecordView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedWeight, nil
}

// NormalizeChurnRecordCode puts a churn record code in its canonical CR- form.
func NormalizeChurnRecordCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CR-") {
		return clean
	}
	return fmt.Sprintf("CR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeChurnRecord runs the default retry policy against a probe that succeeds late.
func ProbeChurnRecord() int {
	policy := retry.DefaultPolicy("churn-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ChurnRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func ChurnRecordBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
