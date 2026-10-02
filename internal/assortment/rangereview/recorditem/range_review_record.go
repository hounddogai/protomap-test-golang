// Package recorditem holds the range review record records of assortment's range review work, and the rules,
// stores, and calculations around them.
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RangeReviewRecordStatus where a range review record is in its life cycle.
type RangeReviewRecordStatus string

const (
	RangeReviewRecordStatusCreated   RangeReviewRecordStatus = "created"
	RangeReviewRecordStatusValidated RangeReviewRecordStatus = "validated"
	RangeReviewRecordStatusPublished RangeReviewRecordStatus = "published"
	RangeReviewRecordStatusRetired   RangeReviewRecordStatus = "retired"
)

// RangeReviewRecord is a range review record as the range review team keeps it.
type RangeReviewRecord struct {
	Code      string
	Title     string
	Priority  int
	Ratio     float64
	BatchSize int
	PromoCode string
	TaxCode   string
	Pinned    bool
	Margin    float64
	Score     float64
	Status    RangeReviewRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewRecord) IsTerminal() bool {
	switch r.Status {
	case RangeReviewRecordStatusRetired:
		return true
	}
	return false
}

func (r *RangeReviewRecord) CanMoveTo(next RangeReviewRecordStatus) bool {
	switch r.Status {
	case RangeReviewRecordStatusCreated:
		return next == RangeReviewRecordStatusValidated || next == RangeReviewRecordStatusPublished
	case RangeReviewRecordStatusValidated:
		switch next {
		case RangeReviewRecordStatusPublished, RangeReviewRecordStatusRetired:
			return true
		}
		return false
	case RangeReviewRecordStatusPublished:
		return next == RangeReviewRecordStatusRetired
	}
	return false
}

func (r *RangeReviewRecord) MoveTo(next RangeReviewRecordStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review record %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewRecord) Label() string {
	return fmt.Sprintf("%v %v", "range review record", r.Code)
}

func (r *RangeReviewRecord) EffectiveLoad() float64 {
	return math.Round((float64(r.BatchSize)+r.Margin)*100) / 100
}

func (r *RangeReviewRecord) Copy() *RangeReviewRecord {
	return &RangeReviewRecord{
		Code:      r.Code,
		Title:     r.Title,
		Priority:  r.Priority,
		Ratio:     r.Ratio,
		BatchSize: r.BatchSize,
		PromoCode: r.PromoCode,
		TaxCode:   r.TaxCode,
		Pinned:    r.Pinned,
		Margin:    r.Margin,
		Score:     r.Score,
		Status:    r.Status,
	}
}

func (r *RangeReviewRecord) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRangeReviewRecord starts a range review record in status created.
func NewRangeReviewRecord(code string, title string) *RangeReviewRecord {
	return &RangeReviewRecord{
		Code:      code,
		Title:     title,
		Priority:  0,
		Ratio:     0.0,
		BatchSize: 0,
		PromoCode: "",
		TaxCode:   "",
		Pinned:    false,
		Margin:    0.0,
		Score:     0.0,
		Status:    RangeReviewRecordStatusCreated,
	}
}

// RangeReviewRecordRule is a rule a range review record must pass. Check returns its problems, or none.
type RangeReviewRecordRule interface {
	Check(item *RangeReviewRecord) []string
}

type RangeReviewRecordRatioRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewRecordRule = (*RangeReviewRecordRatioRangeRule)(nil)

func (r *RangeReviewRecordRatioRangeRule) Check(item *RangeReviewRecord) []string {
	value := item.Ratio
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, r.Max))
	}
	return problems
}

type RangeReviewRecordPromoCodeLengthRule struct {
	MaxLength int
}

var _ RangeReviewRecordRule = (*RangeReviewRecordPromoCodeLengthRule)(nil)

func (r *RangeReviewRecordPromoCodeLengthRule) Check(item *RangeReviewRecord) []string {
	size := len(item.PromoCode)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewRecordMarginRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewRecordRule = (*RangeReviewRecordMarginRangeRule)(nil)

func (r *RangeReviewRecordMarginRangeRule) Check(item *RangeReviewRecord) []string {
	value := item.Margin
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, r.Max))
	}
	return problems
}

type RangeReviewRecordRequiredCodeRule struct {
	Message string
}

var _ RangeReviewRecordRule = (*RangeReviewRecordRequiredCodeRule)(nil)

func (r *RangeReviewRecordRequiredCodeRule) Check(item *RangeReviewRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewRecordCodePrefixRule struct {
	Prefix string
}

var _ RangeReviewRecordRule = (*RangeReviewRecordCodePrefixRule)(nil)

func (r *RangeReviewRecordCodePrefixRule) Check(item *RangeReviewRecord) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RangeReviewRecordPinnedGuardRule struct {
	Limit int
}

var _ RangeReviewRecordRule = (*RangeReviewRecordPinnedGuardRule)(nil)

func (r *RangeReviewRecordPinnedGuardRule) Check(item *RangeReviewRecord) []string {
	if item.Pinned && item.Priority > r.Limit {
		return []string{fmt.Sprintf("priority %v exceeds %v while pinned", item.Priority, r.Limit)}
	}
	return []string{}
}

// RangeReviewRecordValidator runs every rule of a range review record.
type RangeReviewRecordValidator struct {
	Rules []RangeReviewRecordRule
}

func (r *RangeReviewRecordValidator) Validate(item *RangeReviewRecord) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewRecordValidator) RequireValid(item *RangeReviewRecord) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewRecordValidator) ValidateAll(items []*RangeReviewRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewRecordValidator() *RangeReviewRecordValidator {
	return &RangeReviewRecordValidator{
		Rules: []RangeReviewRecordRule{
			&RangeReviewRecordRatioRangeRule{Min: 4.2, Max: 4769.8},
			&RangeReviewRecordPromoCodeLengthRule{MaxLength: 86400},
			&RangeReviewRecordMarginRangeRule{Min: 4.5, Max: 4619.8},
			&RangeReviewRecordRequiredCodeRule{Message: "range review record needs a value"},
			&RangeReviewRecordCodePrefixRule{Prefix: "REF"},
			&RangeReviewRecordPinnedGuardRule{Limit: 255},
		},
	}
}

// RangeReviewRecordStore keeps range review records by code.
type RangeReviewRecordStore interface {
	Find(code string) (*RangeReviewRecord, bool)
	Save(item *RangeReviewRecord)
	Remove(code string) bool
	List() []*RangeReviewRecord
}

// MemoryRangeReviewRecordStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewRecordStore struct {
	Items map[string]*RangeReviewRecord
	Order []string
}

var _ RangeReviewRecordStore = (*MemoryRangeReviewRecordStore)(nil)

func (m *MemoryRangeReviewRecordStore) Find(code string) (*RangeReviewRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewRecordStore) Save(item *RangeReviewRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewRecordStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewRecordStore) List() []*RangeReviewRecord {
	out := []*RangeReviewRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewRecordStore() RangeReviewRecordStore {
	return &MemoryRangeReviewRecordStore{Items: map[string]*RangeReviewRecord{}, Order: []string{}}
}

// CachedRangeReviewRecordStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewRecordStore struct {
	Inner  RangeReviewRecordStore
	Cache  *cache.TTLCache[*RangeReviewRecord]
	Hits   int
	Misses int
}

var _ RangeReviewRecordStore = (*CachedRangeReviewRecordStore)(nil)

func (c *CachedRangeReviewRecordStore) Find(code string) (*RangeReviewRecord, bool) {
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

func (c *CachedRangeReviewRecordStore) Save(item *RangeReviewRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewRecordStore) List() []*RangeReviewRecord {
	return c.Inner.List()
}

func NewCachedRangeReviewRecordStore(inner RangeReviewRecordStore, ttl int, clockValue clock.Clock) RangeReviewRecordStore {
	return &CachedRangeReviewRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewRecord](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewRecordQuery selects range review records. Empty fields match all.
type RangeReviewRecordQuery struct {
	Title       string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (r *RangeReviewRecordQuery) Matches(item *RangeReviewRecord) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Priority < r.MinPriority {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewRecordQuery) Apply(items []*RangeReviewRecord) []*RangeReviewRecord {
	matched := collections.Filter(items, func(candidate *RangeReviewRecord) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewRecords(store RangeReviewRecordStore, query *RangeReviewRecordQuery) []*RangeReviewRecord {
	return query.Apply(store.List())
}

// RangeReviewRecordView how screens and exports show a range review record.
type RangeReviewRecordView struct {
	CodeText      string
	Title         string
	Priority      string
	Ratio         string
	BatchSizeText string
	PromoCode     string
	TaxCode       string
	Pinned        string
	MarginText    string
	Score         string
	StatusLabel   string
}

func ToRangeReviewRecordView(item *RangeReviewRecord) *RangeReviewRecordView {
	return &RangeReviewRecordView{
		CodeText:      text.Truncate(item.Code, 120),
		Title:         text.Truncate(item.Title, 40),
		Priority:      strconv.Itoa(item.Priority),
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		BatchSizeText: strconv.Itoa(item.BatchSize),
		PromoCode:     item.PromoCode,
		TaxCode:       text.Truncate(item.TaxCode, 80),
		Pinned:        fmt.Sprintf("%v", item.Pinned),
		MarginText:    strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Score:         strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewRecordViews(items []*RangeReviewRecord) []*RangeReviewRecordView {
	views := []*RangeReviewRecordView{}
	for _, item := range items {
		views = append(views, ToRangeReviewRecordView(item))
	}
	return views
}

func SumRangeReviewRecordView(view *RangeReviewRecordView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedPriority) + parsedRatio + float64(parsedBatchSize), nil
}

// RangeReviewRecordReport totals of range review records by title.
type RangeReviewRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RangeReviewRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RangeReviewRecordReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRangeReviewRecordReport(title string, items []*RangeReviewRecord, clockValue clock.Clock) *RangeReviewRecordReport {
	groups := collections.GroupBy(items, func(entry *RangeReviewRecord) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RangeReviewRecord) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &RangeReviewRecordReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeRangeReviewRecordCode puts a range review record code in its canonical RRR- form.
func NormalizeRangeReviewRecordCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RRR-") {
		return clean
	}
	return fmt.Sprintf("RRR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RangeReviewRecordBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
