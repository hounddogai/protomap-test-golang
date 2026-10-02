package allocation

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

// ForecastRunRecordStatus where a forecast run record is in its life cycle.
type ForecastRunRecordStatus string

const (
	ForecastRunRecordStatusDraft     ForecastRunRecordStatus = "draft"
	ForecastRunRecordStatusPending   ForecastRunRecordStatus = "pending"
	ForecastRunRecordStatusActive    ForecastRunRecordStatus = "active"
	ForecastRunRecordStatusSuspended ForecastRunRecordStatus = "suspended"
	ForecastRunRecordStatusClosed    ForecastRunRecordStatus = "closed"
)

// ForecastRunRecord is a forecast run record. Its code is unique within a tenant.
type ForecastRunRecord struct {
	Code        string
	Name        string
	ExpiresAt   int
	ListPrice   float64
	Attributes  map[string]string
	Category    string
	Description string
	Rate        float64
	Status      ForecastRunRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunRecord) IsTerminal() bool {
	switch f.Status {
	case ForecastRunRecordStatusClosed:
		return true
	}
	return false
}

func (f *ForecastRunRecord) CanMoveTo(next ForecastRunRecordStatus) bool {
	switch f.Status {
	case ForecastRunRecordStatusDraft:
		switch next {
		case ForecastRunRecordStatusSuspended:
			return true
		}
		return false
	case ForecastRunRecordStatusPending:
		return next == ForecastRunRecordStatusActive || next == ForecastRunRecordStatusSuspended
	case ForecastRunRecordStatusActive:
		switch next {
		case ForecastRunRecordStatusClosed:
			return true
		}
		return false
	case ForecastRunRecordStatusSuspended:
		switch next {
		case ForecastRunRecordStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (f *ForecastRunRecord) MoveTo(next ForecastRunRecordStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run record %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (f *ForecastRunRecord) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Name)
}

func (f *ForecastRunRecord) Attribute(key string, fallback string) string {
	found, ok := f.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (f *ForecastRunRecord) WeightedVolume() float64 {
	return math.Round((f.ListPrice+float64(f.ExpiresAt))*100) / 100
}

func (f *ForecastRunRecord) Copy() *ForecastRunRecord {
	return &ForecastRunRecord{
		Code:        f.Code,
		Name:        f.Name,
		ExpiresAt:   f.ExpiresAt,
		ListPrice:   f.ListPrice,
		Attributes:  f.Attributes,
		Category:    f.Category,
		Description: f.Description,
		Rate:        f.Rate,
		Status:      f.Status,
	}
}

func (f *ForecastRunRecord) GroupKey() string {
	return text.Normalize(f.Category)
}

// NewForecastRunRecord starts a forecast run record in status draft.
func NewForecastRunRecord(code string, name string) *ForecastRunRecord {
	return &ForecastRunRecord{
		Code:        code,
		Name:        name,
		ExpiresAt:   0,
		ListPrice:   0.0,
		Attributes:  map[string]string{},
		Category:    "",
		Description: "",
		Rate:        0.0,
		Status:      ForecastRunRecordStatusDraft,
	}
}

// ForecastRunRecordRule is a rule a forecast run record must pass. Check returns its problems, or none.
type ForecastRunRecordRule interface {
	Check(item *ForecastRunRecord) []string
}

type ForecastRunRecordNameLengthRule struct {
	MaxLength int
}

var _ ForecastRunRecordRule = (*ForecastRunRecordNameLengthRule)(nil)

func (f *ForecastRunRecordNameLengthRule) Check(item *ForecastRunRecord) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunRecordRequiredDescriptionRule struct {
	Message string
}

var _ ForecastRunRecordRule = (*ForecastRunRecordRequiredDescriptionRule)(nil)

func (f *ForecastRunRecordRequiredDescriptionRule) Check(item *ForecastRunRecord) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunRecordListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ ForecastRunRecordRule = (*ForecastRunRecordListPriceRangeRule)(nil)

func (f *ForecastRunRecordListPriceRangeRule) Check(item *ForecastRunRecord) []string {
	value := item.ListPrice
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

// ForecastRunRecordValidator runs every rule of a forecast run record.
type ForecastRunRecordValidator struct {
	Rules []ForecastRunRecordRule
}

func (f *ForecastRunRecordValidator) Validate(item *ForecastRunRecord) []string {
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

func (f *ForecastRunRecordValidator) RequireValid(item *ForecastRunRecord) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunRecordValidator) ValidateAll(items []*ForecastRunRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunRecordValidator() *ForecastRunRecordValidator {
	return &ForecastRunRecordValidator{
		Rules: []ForecastRunRecordRule{
			&ForecastRunRecordNameLengthRule{MaxLength: 120},
			&ForecastRunRecordRequiredDescriptionRule{Message: "forecast run record needs a value"},
			&ForecastRunRecordListPriceRangeRule{Min: 6.2, Max: 1142.9},
		},
	}
}

// ForecastRunRecordStore keeps forecast run records by code.
type ForecastRunRecordStore interface {
	Find(code string) (*ForecastRunRecord, bool)
	Save(item *ForecastRunRecord)
	Remove(code string) bool
	List() []*ForecastRunRecord
}

// MemoryForecastRunRecordStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunRecordStore struct {
	Items map[string]*ForecastRunRecord
	Order []string
}

var _ ForecastRunRecordStore = (*MemoryForecastRunRecordStore)(nil)

func (m *MemoryForecastRunRecordStore) Find(code string) (*ForecastRunRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunRecordStore) Save(item *ForecastRunRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunRecordStore) Remove(code string) bool {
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

func (m *MemoryForecastRunRecordStore) List() []*ForecastRunRecord {
	out := []*ForecastRunRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunRecordStore() ForecastRunRecordStore {
	return &MemoryForecastRunRecordStore{Items: map[string]*ForecastRunRecord{}, Order: []string{}}
}

// CachedForecastRunRecordStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunRecordStore struct {
	Inner  ForecastRunRecordStore
	Cache  *cache.TTLCache[*ForecastRunRecord]
	Hits   int
	Misses int
}

var _ ForecastRunRecordStore = (*CachedForecastRunRecordStore)(nil)

func (c *CachedForecastRunRecordStore) Find(code string) (*ForecastRunRecord, bool) {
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

func (c *CachedForecastRunRecordStore) Save(item *ForecastRunRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunRecordStore) List() []*ForecastRunRecord {
	return c.Inner.List()
}

func NewCachedForecastRunRecordStore(inner ForecastRunRecordStore, ttl int, clockValue clock.Clock) ForecastRunRecordStore {
	return &CachedForecastRunRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunRecord](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunRecordQuery selects forecast run records. Empty fields match all.
type ForecastRunRecordQuery struct {
	Category     string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (f *ForecastRunRecordQuery) Matches(item *ForecastRunRecord) bool {
	if f.Category != "" && text.Normalize(item.Category) != text.Normalize(f.Category) {
		return false
	}
	if item.ListPrice < f.MinListPrice {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunRecordQuery) Apply(items []*ForecastRunRecord) []*ForecastRunRecord {
	matched := collections.Filter(items, func(candidate *ForecastRunRecord) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunRecords(store ForecastRunRecordStore, query *ForecastRunRecordQuery) []*ForecastRunRecord {
	return query.Apply(store.List())
}

// ForecastRunRecordView how screens and exports show a forecast run record.
type ForecastRunRecordView struct {
	Code          string
	Name          string
	ExpiresAt     string
	ListPriceText string
	Category      string
	Description   string
	Rate          string
	StatusLabel   string
}

func ToForecastRunRecordView(item *ForecastRunRecord) *ForecastRunRecordView {
	return &ForecastRunRecordView{
		Code:          item.Code,
		Name:          text.Truncate(item.Name, 40),
		ExpiresAt:     strconv.Itoa(item.ExpiresAt),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Category:      item.Category,
		Description:   item.Description,
		Rate:          strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToForecastRunRecordViews(items []*ForecastRunRecord) []*ForecastRunRecordView {
	views := []*ForecastRunRecordView{}
	for _, item := range items {
		views = append(views, ToForecastRunRecordView(item))
	}
	return views
}

func SumForecastRunRecordView(view *ForecastRunRecordView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return float64(parsedExpiresAt) + parsedListPrice + parsedRate, nil
}

// ForecastRunRecordReport totals of forecast run records by category.
type ForecastRunRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *ForecastRunRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *ForecastRunRecordReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"category", "count", "total", "share"})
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

func BuildForecastRunRecordReport(title string, items []*ForecastRunRecord, clockValue clock.Clock) *ForecastRunRecordReport {
	groups := collections.GroupBy(items, func(entry *ForecastRunRecord) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ForecastRunRecord) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ForecastRunRecordReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ForecastRunRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.43
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeForecastRunRecordLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ForecastRunRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// ForecastRunRecordBudgetFit counts how many amounts fit in a budget of 81048.0, in order.
func ForecastRunRecordBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 81048.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
