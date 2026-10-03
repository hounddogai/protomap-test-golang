// Package rebatebaseline holds the legacy rebate baseline records of vendorhub's rebate work, and the rules,
// stores, and calculations around them.
package rebatebaseline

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

// LegacyRebateBaselineStatus where a legacy rebate baseline is in its life cycle.
type LegacyRebateBaselineStatus string

const (
	LegacyRebateBaselineStatusPlanned    LegacyRebateBaselineStatus = "planned"
	LegacyRebateBaselineStatusScheduled  LegacyRebateBaselineStatus = "scheduled"
	LegacyRebateBaselineStatusInProgress LegacyRebateBaselineStatus = "in_progress"
	LegacyRebateBaselineStatusCompleted  LegacyRebateBaselineStatus = "completed"
	LegacyRebateBaselineStatusCancelled  LegacyRebateBaselineStatus = "cancelled"
)

// LegacyRebateBaseline is one legacy rebate baseline, with what the planners need to act on it.
type LegacyRebateBaseline struct {
	Code      string
	Label     string
	Currency  string
	GraceDays int
	BatchSize int
	Phone     string
	Minimum   float64
	Retries   int
	Threshold float64
	CreatedAt int
	Priority  int
	Status    LegacyRebateBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyRebateBaseline) IsTerminal() bool {
	switch l.Status {
	case LegacyRebateBaselineStatusCancelled:
		return true
	}
	return false
}

func (l *LegacyRebateBaseline) CanMoveTo(next LegacyRebateBaselineStatus) bool {
	switch l.Status {
	case LegacyRebateBaselineStatusPlanned:
		switch next {
		case LegacyRebateBaselineStatusCancelled:
			return true
		}
		return false
	case LegacyRebateBaselineStatusScheduled:
		return next == LegacyRebateBaselineStatusInProgress
	case LegacyRebateBaselineStatusInProgress:
		return next == LegacyRebateBaselineStatusCompleted
	case LegacyRebateBaselineStatusCompleted:
		switch next {
		case LegacyRebateBaselineStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyRebateBaseline) MoveTo(next LegacyRebateBaselineStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy rebate baseline %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.CreatedAt = int(time.Now().Unix())
	return nil
}

func (l *LegacyRebateBaseline) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Label)
}

func (l *LegacyRebateBaseline) AdjustedLoad() float64 {
	return math.Round((float64(l.Priority)-l.Minimum)*100) / 100
}

func (l *LegacyRebateBaseline) Copy() *LegacyRebateBaseline {
	return &LegacyRebateBaseline{
		Code:      l.Code,
		Label:     l.Label,
		Currency:  l.Currency,
		GraceDays: l.GraceDays,
		BatchSize: l.BatchSize,
		Phone:     l.Phone,
		Minimum:   l.Minimum,
		Retries:   l.Retries,
		Threshold: l.Threshold,
		CreatedAt: l.CreatedAt,
		Priority:  l.Priority,
		Status:    l.Status,
	}
}

func (l *LegacyRebateBaseline) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLegacyRebateBaseline starts a legacy rebate baseline in status planned.
func NewLegacyRebateBaseline(code string, label string) *LegacyRebateBaseline {
	return &LegacyRebateBaseline{
		Code:      code,
		Label:     label,
		Currency:  "",
		GraceDays: 0,
		BatchSize: 0,
		Phone:     "",
		Minimum:   0.0,
		Retries:   0,
		Threshold: 0.0,
		CreatedAt: 0,
		Priority:  0,
		Status:    LegacyRebateBaselineStatusPlanned,
	}
}

// LegacyRebateBaselineRule is a rule a legacy rebate baseline must pass. Check returns its problems, or none.
type LegacyRebateBaselineRule interface {
	Check(item *LegacyRebateBaseline) []string
}

type LegacyRebateBaselineCodePrefixRule struct {
	Prefix string
}

var _ LegacyRebateBaselineRule = (*LegacyRebateBaselineCodePrefixRule)(nil)

func (l *LegacyRebateBaselineCodePrefixRule) Check(item *LegacyRebateBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LegacyRebateBaselineRetriesRangeRule struct {
	Min int
	Max int
}

var _ LegacyRebateBaselineRule = (*LegacyRebateBaselineRetriesRangeRule)(nil)

func (l *LegacyRebateBaselineRetriesRangeRule) Check(item *LegacyRebateBaseline) []string {
	value := item.Retries
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, l.Max))
	}
	return problems
}

type LegacyRebateBaselineBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ LegacyRebateBaselineRule = (*LegacyRebateBaselineBatchSizeRangeRule)(nil)

func (l *LegacyRebateBaselineBatchSizeRangeRule) Check(item *LegacyRebateBaseline) []string {
	value := item.BatchSize
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyRebateBaselinePhoneLengthRule struct {
	MaxLength int
}

var _ LegacyRebateBaselineRule = (*LegacyRebateBaselinePhoneLengthRule)(nil)

func (l *LegacyRebateBaselinePhoneLengthRule) Check(item *LegacyRebateBaseline) []string {
	size := len(item.Phone)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

// LegacyRebateBaselineValidator runs every rule of a legacy rebate baseline.
type LegacyRebateBaselineValidator struct {
	Rules []LegacyRebateBaselineRule
}

func (l *LegacyRebateBaselineValidator) Validate(item *LegacyRebateBaseline) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyRebateBaselineValidator) RequireValid(item *LegacyRebateBaseline) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyRebateBaselineValidator) ValidateAll(items []*LegacyRebateBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyRebateBaselineValidator() *LegacyRebateBaselineValidator {
	return &LegacyRebateBaselineValidator{
		Rules: []LegacyRebateBaselineRule{
			&LegacyRebateBaselineCodePrefixRule{Prefix: "OPS"},
			&LegacyRebateBaselineRetriesRangeRule{Min: 120, Max: 3600},
			&LegacyRebateBaselineBatchSizeRangeRule{Min: 120, Max: 86400},
			&LegacyRebateBaselinePhoneLengthRule{MaxLength: 120},
		},
	}
}

// LegacyRebateBaselineStore keeps legacy rebate baselines by code.
type LegacyRebateBaselineStore interface {
	Find(code string) (*LegacyRebateBaseline, bool)
	Save(item *LegacyRebateBaseline)
	Remove(code string) bool
	List() []*LegacyRebateBaseline
}

// MemoryLegacyRebateBaselineStore keeps records in memory, in the order they were first saved.
type MemoryLegacyRebateBaselineStore struct {
	Items map[string]*LegacyRebateBaseline
	Order []string
}

var _ LegacyRebateBaselineStore = (*MemoryLegacyRebateBaselineStore)(nil)

func (m *MemoryLegacyRebateBaselineStore) Find(code string) (*LegacyRebateBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyRebateBaselineStore) Save(item *LegacyRebateBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyRebateBaselineStore) Remove(code string) bool {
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

func (m *MemoryLegacyRebateBaselineStore) List() []*LegacyRebateBaseline {
	out := []*LegacyRebateBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyRebateBaselineStore() LegacyRebateBaselineStore {
	return &MemoryLegacyRebateBaselineStore{Items: map[string]*LegacyRebateBaseline{}, Order: []string{}}
}

// CachedLegacyRebateBaselineStore serves reads from a short-lived cache in front of another store.
type CachedLegacyRebateBaselineStore struct {
	Inner  LegacyRebateBaselineStore
	Cache  *cache.TTLCache[*LegacyRebateBaseline]
	Hits   int
	Misses int
}

var _ LegacyRebateBaselineStore = (*CachedLegacyRebateBaselineStore)(nil)

func (c *CachedLegacyRebateBaselineStore) Find(code string) (*LegacyRebateBaseline, bool) {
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

func (c *CachedLegacyRebateBaselineStore) Save(item *LegacyRebateBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyRebateBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyRebateBaselineStore) List() []*LegacyRebateBaseline {
	return c.Inner.List()
}

func NewCachedLegacyRebateBaselineStore(inner LegacyRebateBaselineStore, ttl int, clockValue clock.Clock) LegacyRebateBaselineStore {
	return &CachedLegacyRebateBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyRebateBaseline](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyRebateBaselineQuery selects legacy rebate baselines. Empty fields match all.
type LegacyRebateBaselineQuery struct {
	Label      string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (l *LegacyRebateBaselineQuery) Matches(item *LegacyRebateBaseline) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.Minimum < l.MinMinimum {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyRebateBaselineQuery) Apply(items []*LegacyRebateBaseline) []*LegacyRebateBaseline {
	matched := collections.Filter(items, func(candidate *LegacyRebateBaseline) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyRebateBaselines(store LegacyRebateBaselineStore, query *LegacyRebateBaselineQuery) []*LegacyRebateBaseline {
	return query.Apply(store.List())
}

// LegacyRebateBaselineView how screens and exports show a legacy rebate baseline.
type LegacyRebateBaselineView struct {
	Code        string
	Label       string
	Currency    string
	GraceDays   string
	BatchSize   string
	Phone       string
	MinimumText string
	Retries     string
	Threshold   string
	CreatedAt   string
	Priority    string
	StatusLabel string
}

func ToLegacyRebateBaselineView(item *LegacyRebateBaseline) *LegacyRebateBaselineView {
	return &LegacyRebateBaselineView{
		Code:        item.Code,
		Label:       text.Truncate(item.Label, 40),
		Currency:    item.Currency,
		GraceDays:   strconv.Itoa(item.GraceDays),
		BatchSize:   strconv.Itoa(item.BatchSize),
		Phone:       text.Truncate(item.Phone, 40),
		MinimumText: strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Retries:     strconv.Itoa(item.Retries),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Priority:    strconv.Itoa(item.Priority),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyRebateBaselineViews(items []*LegacyRebateBaseline) []*LegacyRebateBaselineView {
	views := []*LegacyRebateBaselineView{}
	for _, item := range items {
		views = append(views, ToLegacyRebateBaselineView(item))
	}
	return views
}

func SumLegacyRebateBaselineView(view *LegacyRebateBaselineView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedBatchSize) + parsedMinimum, nil
}

func MergeLegacyRebateBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeLegacyRebateBaselineCode puts a legacy rebate baseline code in its canonical LRB- form.
func NormalizeLegacyRebateBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LRB-") {
		return clean
	}
	return fmt.Sprintf("LRB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func LegacyRebateBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// ProbeLegacyRebateBaseline runs the default retry policy against a probe that succeeds late.
func ProbeLegacyRebateBaseline() int {
	policy := retry.DefaultPolicy("legacy-rebate-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
