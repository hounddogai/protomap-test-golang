// Package recorditem holds the funnel record records of insights's funnel work, and the rules, stores, and
// calculations around them.
package recorditem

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

// FunnelRecordStatus where a funnel record is in its life cycle.
type FunnelRecordStatus string

const (
	FunnelRecordStatusNew     FunnelRecordStatus = "new"
	FunnelRecordStatusQueued  FunnelRecordStatus = "queued"
	FunnelRecordStatusRunning FunnelRecordStatus = "running"
	FunnelRecordStatusDone    FunnelRecordStatus = "done"
	FunnelRecordStatusFailed  FunnelRecordStatus = "failed"
)

// FunnelRecord is a funnel record as the funnel team keeps it.
type FunnelRecord struct {
	Code        string
	Label       string
	Reviewer    string
	Currency    string
	Description string
	BatchSize   int
	Score       float64
	MarginRate  float64
	Status      FunnelRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelRecord) IsTerminal() bool {
	switch f.Status {
	case FunnelRecordStatusFailed:
		return true
	}
	return false
}

func (f *FunnelRecord) CanMoveTo(next FunnelRecordStatus) bool {
	switch f.Status {
	case FunnelRecordStatusNew:
		return next == FunnelRecordStatusRunning || next == FunnelRecordStatusFailed
	case FunnelRecordStatusQueued:
		switch next {
		case FunnelRecordStatusDone, FunnelRecordStatusFailed:
			return true
		}
		return false
	case FunnelRecordStatusRunning:
		return next == FunnelRecordStatusDone || next == FunnelRecordStatusFailed
	case FunnelRecordStatusDone:
		return next == FunnelRecordStatusFailed
	}
	return false
}

func (f *FunnelRecord) MoveTo(next FunnelRecordStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel record %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FunnelRecord) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Label)
}

func (f *FunnelRecord) NetVolume() float64 {
	return math.Round(float64(f.BatchSize)*f.Score*100) / 100
}

func (f *FunnelRecord) Copy() *FunnelRecord {
	return &FunnelRecord{
		Code:        f.Code,
		Label:       f.Label,
		Reviewer:    f.Reviewer,
		Currency:    f.Currency,
		Description: f.Description,
		BatchSize:   f.BatchSize,
		Score:       f.Score,
		MarginRate:  f.MarginRate,
		Status:      f.Status,
	}
}

func (f *FunnelRecord) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFunnelRecord starts a funnel record in status new.
func NewFunnelRecord(code string, label string) *FunnelRecord {
	return &FunnelRecord{
		Code:        code,
		Label:       label,
		Reviewer:    "",
		Currency:    "",
		Description: "",
		BatchSize:   0,
		Score:       0.0,
		MarginRate:  0.0,
		Status:      FunnelRecordStatusNew,
	}
}

// FunnelRecordRule is a rule a funnel record must pass. Check returns its problems, or none.
type FunnelRecordRule interface {
	Check(item *FunnelRecord) []string
}

type FunnelRecordBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ FunnelRecordRule = (*FunnelRecordBatchSizeRangeRule)(nil)

func (f *FunnelRecordBatchSizeRangeRule) Check(item *FunnelRecord) []string {
	value := item.BatchSize
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FunnelRecordCodeLengthRule struct {
	MaxLength int
}

var _ FunnelRecordRule = (*FunnelRecordCodeLengthRule)(nil)

func (f *FunnelRecordCodeLengthRule) Check(item *FunnelRecord) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelRecordReviewerLengthRule struct {
	MaxLength int
}

var _ FunnelRecordRule = (*FunnelRecordReviewerLengthRule)(nil)

func (f *FunnelRecordReviewerLengthRule) Check(item *FunnelRecord) []string {
	size := len(item.Reviewer)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelRecordAllowedCodeRule struct {
	Allowed []string
}

var _ FunnelRecordRule = (*FunnelRecordAllowedCodeRule)(nil)

func (f *FunnelRecordAllowedCodeRule) Check(item *FunnelRecord) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is above maximum", item.Code)}
	}
	return []string{}
}

// FunnelRecordValidator runs every rule of a funnel record.
type FunnelRecordValidator struct {
	Rules []FunnelRecordRule
}

func (f *FunnelRecordValidator) Validate(item *FunnelRecord) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FunnelRecordValidator) RequireValid(item *FunnelRecord) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelRecordValidator) ValidateAll(items []*FunnelRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelRecordValidator() *FunnelRecordValidator {
	return &FunnelRecordValidator{
		Rules: []FunnelRecordRule{
			&FunnelRecordBatchSizeRangeRule{Min: 16, Max: 120},
			&FunnelRecordCodeLengthRule{MaxLength: 32},
			&FunnelRecordReviewerLengthRule{MaxLength: 86400},
			&FunnelRecordAllowedCodeRule{Allowed: []string{}},
		},
	}
}

// FunnelRecordStore keeps funnel records by code.
type FunnelRecordStore interface {
	Find(code string) (*FunnelRecord, bool)
	Save(item *FunnelRecord)
	Remove(code string) bool
	List() []*FunnelRecord
}

// MemoryFunnelRecordStore keeps records in memory, in the order they were first saved.
type MemoryFunnelRecordStore struct {
	Items map[string]*FunnelRecord
	Order []string
}

var _ FunnelRecordStore = (*MemoryFunnelRecordStore)(nil)

func (m *MemoryFunnelRecordStore) Find(code string) (*FunnelRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelRecordStore) Save(item *FunnelRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelRecordStore) Remove(code string) bool {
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

func (m *MemoryFunnelRecordStore) List() []*FunnelRecord {
	out := []*FunnelRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelRecordStore() FunnelRecordStore {
	return &MemoryFunnelRecordStore{Items: map[string]*FunnelRecord{}, Order: []string{}}
}

// CachedFunnelRecordStore serves reads from a short-lived cache in front of another store.
type CachedFunnelRecordStore struct {
	Inner  FunnelRecordStore
	Cache  *cache.TTLCache[*FunnelRecord]
	Hits   int
	Misses int
}

var _ FunnelRecordStore = (*CachedFunnelRecordStore)(nil)

func (c *CachedFunnelRecordStore) Find(code string) (*FunnelRecord, bool) {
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

func (c *CachedFunnelRecordStore) Save(item *FunnelRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelRecordStore) List() []*FunnelRecord {
	return c.Inner.List()
}

func NewCachedFunnelRecordStore(inner FunnelRecordStore, ttl int, clockValue clock.Clock) FunnelRecordStore {
	return &CachedFunnelRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelRecord](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelRecordQuery selects funnel records. Empty fields match all.
type FunnelRecordQuery struct {
	Label         string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (f *FunnelRecordQuery) Matches(item *FunnelRecord) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.MarginRate < f.MinMarginRate {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelRecordQuery) Apply(items []*FunnelRecord) []*FunnelRecord {
	matched := collections.Filter(items, func(candidate *FunnelRecord) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelRecords(store FunnelRecordStore, query *FunnelRecordQuery) []*FunnelRecord {
	return query.Apply(store.List())
}

// FunnelRecordView how screens and exports show a funnel record.
type FunnelRecordView struct {
	CodeText     string
	LabelText    string
	Reviewer     string
	CurrencyText string
	Description  string
	BatchSize    string
	ScoreText    string
	MarginRate   string
	StatusLabel  string
}

func ToFunnelRecordView(item *FunnelRecord) *FunnelRecordView {
	return &FunnelRecordView{
		CodeText:     item.Code,
		LabelText:    item.Label,
		Reviewer:     text.Truncate(item.Reviewer, 80),
		CurrencyText: text.Truncate(item.Currency, 120),
		Description:  text.Truncate(item.Description, 40),
		BatchSize:    strconv.Itoa(item.BatchSize),
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFunnelRecordViews(items []*FunnelRecord) []*FunnelRecordView {
	views := []*FunnelRecordView{}
	for _, item := range items {
		views = append(views, ToFunnelRecordView(item))
	}
	return views
}

func SumFunnelRecordView(view *FunnelRecordView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedBatchSize) + parsedScore + parsedMarginRate, nil
}

// FunnelRecordReport totals of funnel records by label.
type FunnelRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FunnelRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FunnelRecordReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFunnelRecordReport(title string, items []*FunnelRecord, clockValue clock.Clock) *FunnelRecordReport {
	groups := collections.GroupBy(items, func(entry *FunnelRecord) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FunnelRecord) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &FunnelRecordReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FunnelRecordDesk moves funnel records through their life cycle and keeps a journal of what it did.
type FunnelRecordDesk struct {
	Store     FunnelRecordStore
	Validator *FunnelRecordValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *FunnelRecordDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FunnelRecordDesk) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel record %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FunnelRecordStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (f *FunnelRecordDesk) Finish(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel record %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FunnelRecordStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (f *FunnelRecordDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFunnelRecordDesk(store FunnelRecordStore, clockValue clock.Clock) *FunnelRecordDesk {
	return &FunnelRecordDesk{
		Store:     store,
		Validator: DefaultFunnelRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func FunnelRecordBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func FunnelRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.68
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeFunnelRecord runs the default retry policy against a probe that succeeds late.
func ProbeFunnelRecord() int {
	policy := retry.DefaultPolicy("funnel-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
