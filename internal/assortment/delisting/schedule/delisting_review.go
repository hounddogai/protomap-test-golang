package schedule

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

// DelistingReviewStatus where a delisting review is in its life cycle.
type DelistingReviewStatus string

const (
	DelistingReviewStatusCreated   DelistingReviewStatus = "created"
	DelistingReviewStatusValidated DelistingReviewStatus = "validated"
	DelistingReviewStatusPublished DelistingReviewStatus = "published"
	DelistingReviewStatusRetired   DelistingReviewStatus = "retired"
)

// DelistingReview is a delisting review as the delisting team keeps it.
type DelistingReview struct {
	Code     string
	Label    string
	Quantity int
	Active   bool
	Margin   float64
	Status   DelistingReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingReview) IsTerminal() bool {
	switch d.Status {
	case DelistingReviewStatusRetired:
		return true
	}
	return false
}

func (d *DelistingReview) CanMoveTo(next DelistingReviewStatus) bool {
	switch d.Status {
	case DelistingReviewStatusCreated:
		return next == DelistingReviewStatusPublished
	case DelistingReviewStatusValidated:
		switch next {
		case DelistingReviewStatusPublished, DelistingReviewStatusRetired:
			return true
		}
		return false
	case DelistingReviewStatusPublished:
		return next == DelistingReviewStatusRetired
	}
	return false
}

func (d *DelistingReview) MoveTo(next DelistingReviewStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting review %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingReview) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Label)
}

func (d *DelistingReview) WeightedTotal() float64 {
	return math.Round((float64(d.Quantity)+d.Margin)*100) / 100
}

func (d *DelistingReview) Copy() *DelistingReview {
	return &DelistingReview{
		Code:     d.Code,
		Label:    d.Label,
		Quantity: d.Quantity,
		Active:   d.Active,
		Margin:   d.Margin,
		Status:   d.Status,
	}
}

func (d *DelistingReview) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDelistingReview starts a delisting review in status created.
func NewDelistingReview(code string, label string) *DelistingReview {
	return &DelistingReview{
		Code:     code,
		Label:    label,
		Quantity: 0,
		Active:   false,
		Margin:   0.0,
		Status:   DelistingReviewStatusCreated,
	}
}

// DelistingReviewRule is a rule a delisting review must pass. Check returns its problems, or none.
type DelistingReviewRule interface {
	Check(item *DelistingReview) []string
}

type DelistingReviewLabelLengthRule struct {
	MaxLength int
}

var _ DelistingReviewRule = (*DelistingReviewLabelLengthRule)(nil)

func (d *DelistingReviewLabelLengthRule) Check(item *DelistingReview) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingReviewRequiredCodeRule struct {
	Message string
}

var _ DelistingReviewRule = (*DelistingReviewRequiredCodeRule)(nil)

func (d *DelistingReviewRequiredCodeRule) Check(item *DelistingReview) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingReviewRequiredLabelRule struct {
	Message string
}

var _ DelistingReviewRule = (*DelistingReviewRequiredLabelRule)(nil)

func (d *DelistingReviewRequiredLabelRule) Check(item *DelistingReview) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingReviewActiveGuardRule struct {
	Limit int
}

var _ DelistingReviewRule = (*DelistingReviewActiveGuardRule)(nil)

func (d *DelistingReviewActiveGuardRule) Check(item *DelistingReview) []string {
	if item.Active && item.Quantity > d.Limit {
		return []string{fmt.Sprintf("quantity %v exceeds %v while active", item.Quantity, d.Limit)}
	}
	return []string{}
}

// DelistingReviewValidator runs every rule of a delisting review.
type DelistingReviewValidator struct {
	Rules []DelistingReviewRule
}

func (d *DelistingReviewValidator) Validate(item *DelistingReview) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DelistingReviewValidator) RequireValid(item *DelistingReview) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingReviewValidator) ValidateAll(items []*DelistingReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingReviewValidator() *DelistingReviewValidator {
	return &DelistingReviewValidator{
		Rules: []DelistingReviewRule{
			&DelistingReviewLabelLengthRule{MaxLength: 80},
			&DelistingReviewRequiredCodeRule{Message: "delisting review needs an entry"},
			&DelistingReviewRequiredLabelRule{Message: "delisting review needs this field"},
			&DelistingReviewActiveGuardRule{Limit: 86400},
		},
	}
}

// DelistingReviewStore keeps delisting reviews by code.
type DelistingReviewStore interface {
	Find(code string) (*DelistingReview, bool)
	Save(item *DelistingReview)
	Remove(code string) bool
	List() []*DelistingReview
}

// MemoryDelistingReviewStore keeps records in memory, in the order they were first saved.
type MemoryDelistingReviewStore struct {
	Items map[string]*DelistingReview
	Order []string
}

var _ DelistingReviewStore = (*MemoryDelistingReviewStore)(nil)

func (m *MemoryDelistingReviewStore) Find(code string) (*DelistingReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingReviewStore) Save(item *DelistingReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingReviewStore) Remove(code string) bool {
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

func (m *MemoryDelistingReviewStore) List() []*DelistingReview {
	out := []*DelistingReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingReviewStore() DelistingReviewStore {
	return &MemoryDelistingReviewStore{Items: map[string]*DelistingReview{}, Order: []string{}}
}

// CachedDelistingReviewStore serves reads from a short-lived cache in front of another store.
type CachedDelistingReviewStore struct {
	Inner  DelistingReviewStore
	Cache  *cache.TTLCache[*DelistingReview]
	Hits   int
	Misses int
}

var _ DelistingReviewStore = (*CachedDelistingReviewStore)(nil)

func (c *CachedDelistingReviewStore) Find(code string) (*DelistingReview, bool) {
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

func (c *CachedDelistingReviewStore) Save(item *DelistingReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingReviewStore) List() []*DelistingReview {
	return c.Inner.List()
}

func NewCachedDelistingReviewStore(inner DelistingReviewStore, ttl int, clockValue clock.Clock) DelistingReviewStore {
	return &CachedDelistingReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingReview](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingReviewQuery selects delisting reviews. Empty fields match all.
type DelistingReviewQuery struct {
	Label     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (d *DelistingReviewQuery) Matches(item *DelistingReview) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.Margin < d.MinMargin {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingReviewQuery) Apply(items []*DelistingReview) []*DelistingReview {
	matched := collections.Filter(items, func(candidate *DelistingReview) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingReviews(store DelistingReviewStore, query *DelistingReviewQuery) []*DelistingReview {
	return query.Apply(store.List())
}

// DelistingReviewReport totals of delisting reviews by label.
type DelistingReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingReviewReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDelistingReviewReport(title string, items []*DelistingReview, clockValue clock.Clock) *DelistingReviewReport {
	groups := collections.GroupBy(items, func(entry *DelistingReview) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DelistingReview) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &DelistingReviewReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func DelistingReviewSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

func MergeDelistingReviewLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyDelistingReview names the band a delisting review score falls in.
func ClassifyDelistingReview(score float64) string {
	if score < 20.7 {
		return "minimal"
	}
	if score < 63.1 {
		return "watch"
	}
	if score < 93.3 {
		return "medium"
	}
	if score < 98.0 {
		return "critical"
	}
	return "elevated"
}
