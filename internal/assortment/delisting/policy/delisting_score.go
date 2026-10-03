package policy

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

// DelistingScoreStatus where a delisting score is in its life cycle.
type DelistingScoreStatus string

const (
	DelistingScoreStatusOpen     DelistingScoreStatus = "open"
	DelistingScoreStatusInReview DelistingScoreStatus = "in_review"
	DelistingScoreStatusResolved DelistingScoreStatus = "resolved"
	DelistingScoreStatusReopened DelistingScoreStatus = "reopened"
	DelistingScoreStatusArchived DelistingScoreStatus = "archived"
)

// DelistingScore is a delisting score. Its code is unique within a tenant.
type DelistingScore struct {
	Code     string
	Label    string
	Discount float64
	Priority int
	Quantity int
	Locale   string
	Status   DelistingScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingScore) IsTerminal() bool {
	switch d.Status {
	case DelistingScoreStatusArchived:
		return true
	}
	return false
}

func (d *DelistingScore) CanMoveTo(next DelistingScoreStatus) bool {
	switch d.Status {
	case DelistingScoreStatusOpen:
		return next == DelistingScoreStatusArchived
	case DelistingScoreStatusInReview:
		switch next {
		case DelistingScoreStatusReopened, DelistingScoreStatusArchived:
			return true
		}
		return false
	case DelistingScoreStatusResolved:
		switch next {
		case DelistingScoreStatusArchived:
			return true
		}
		return false
	case DelistingScoreStatusReopened:
		switch next {
		case DelistingScoreStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingScore) MoveTo(next DelistingScoreStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting score %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingScore) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Label)
}

func (d *DelistingScore) WeightedVolume() float64 {
	return math.Round(float64(d.Priority)*d.Discount*100) / 100
}

func (d *DelistingScore) Copy() *DelistingScore {
	return &DelistingScore{
		Code:     d.Code,
		Label:    d.Label,
		Discount: d.Discount,
		Priority: d.Priority,
		Quantity: d.Quantity,
		Locale:   d.Locale,
		Status:   d.Status,
	}
}

func (d *DelistingScore) GroupKey() string {
	return text.Normalize(d.Locale)
}

// NewDelistingScore starts a delisting score in status open.
func NewDelistingScore(code string, label string) *DelistingScore {
	return &DelistingScore{
		Code:     code,
		Label:    label,
		Discount: 0.0,
		Priority: 0,
		Quantity: 0,
		Locale:   "",
		Status:   DelistingScoreStatusOpen,
	}
}

// DelistingScoreRule is a rule a delisting score must pass. Check returns its problems, or none.
type DelistingScoreRule interface {
	Check(item *DelistingScore) []string
}

type DelistingScoreRequiredLabelRule struct {
	Message string
}

var _ DelistingScoreRule = (*DelistingScoreRequiredLabelRule)(nil)

func (d *DelistingScoreRequiredLabelRule) Check(item *DelistingScore) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingScoreDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ DelistingScoreRule = (*DelistingScoreDiscountRangeRule)(nil)

func (d *DelistingScoreDiscountRangeRule) Check(item *DelistingScore) []string {
	value := item.Discount
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DelistingScoreLocaleLengthRule struct {
	MaxLength int
}

var _ DelistingScoreRule = (*DelistingScoreLocaleLengthRule)(nil)

func (d *DelistingScoreLocaleLengthRule) Check(item *DelistingScore) []string {
	size := len(item.Locale)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingScoreLabelLengthRule struct {
	MaxLength int
}

var _ DelistingScoreRule = (*DelistingScoreLabelLengthRule)(nil)

func (d *DelistingScoreLabelLengthRule) Check(item *DelistingScore) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingScoreRequiredCodeRule struct {
	Message string
}

var _ DelistingScoreRule = (*DelistingScoreRequiredCodeRule)(nil)

func (d *DelistingScoreRequiredCodeRule) Check(item *DelistingScore) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DelistingScoreValidator runs every rule of a delisting score.
type DelistingScoreValidator struct {
	Rules []DelistingScoreRule
}

func (d *DelistingScoreValidator) Validate(item *DelistingScore) []string {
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

func (d *DelistingScoreValidator) RequireValid(item *DelistingScore) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingScoreValidator) ValidateAll(items []*DelistingScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingScoreValidator() *DelistingScoreValidator {
	return &DelistingScoreValidator{
		Rules: []DelistingScoreRule{
			&DelistingScoreRequiredLabelRule{Message: "delisting score needs an entry"},
			&DelistingScoreDiscountRangeRule{Min: 9.4, Max: 212.6},
			&DelistingScoreLocaleLengthRule{MaxLength: 255},
			&DelistingScoreLabelLengthRule{MaxLength: 255},
			&DelistingScoreRequiredCodeRule{Message: "delisting score needs a value"},
		},
	}
}

// DelistingScoreStore keeps delisting scores by code.
type DelistingScoreStore interface {
	Find(code string) (*DelistingScore, bool)
	Save(item *DelistingScore)
	Remove(code string) bool
	List() []*DelistingScore
}

// MemoryDelistingScoreStore keeps records in memory, in the order they were first saved.
type MemoryDelistingScoreStore struct {
	Items map[string]*DelistingScore
	Order []string
}

var _ DelistingScoreStore = (*MemoryDelistingScoreStore)(nil)

func (m *MemoryDelistingScoreStore) Find(code string) (*DelistingScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingScoreStore) Save(item *DelistingScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingScoreStore) Remove(code string) bool {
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

func (m *MemoryDelistingScoreStore) List() []*DelistingScore {
	out := []*DelistingScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingScoreStore() DelistingScoreStore {
	return &MemoryDelistingScoreStore{Items: map[string]*DelistingScore{}, Order: []string{}}
}

// CachedDelistingScoreStore serves reads from a short-lived cache in front of another store.
type CachedDelistingScoreStore struct {
	Inner  DelistingScoreStore
	Cache  *cache.TTLCache[*DelistingScore]
	Hits   int
	Misses int
}

var _ DelistingScoreStore = (*CachedDelistingScoreStore)(nil)

func (c *CachedDelistingScoreStore) Find(code string) (*DelistingScore, bool) {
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

func (c *CachedDelistingScoreStore) Save(item *DelistingScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingScoreStore) List() []*DelistingScore {
	return c.Inner.List()
}

func NewCachedDelistingScoreStore(inner DelistingScoreStore, ttl int, clockValue clock.Clock) DelistingScoreStore {
	return &CachedDelistingScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingScore](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingScoreQuery selects delisting scores. Empty fields match all.
type DelistingScoreQuery struct {
	Locale      string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (d *DelistingScoreQuery) Matches(item *DelistingScore) bool {
	if d.Locale != "" && text.Normalize(item.Locale) != text.Normalize(d.Locale) {
		return false
	}
	if item.Quantity < d.MinQuantity {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingScoreQuery) Apply(items []*DelistingScore) []*DelistingScore {
	matched := collections.Filter(items, func(candidate *DelistingScore) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingScores(store DelistingScoreStore, query *DelistingScoreQuery) []*DelistingScore {
	return query.Apply(store.List())
}

// DelistingScoreReport totals of delisting scores by locale.
type DelistingScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingScoreReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"locale", "count", "total", "share"})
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

func BuildDelistingScoreReport(title string, items []*DelistingScore, clockValue clock.Clock) *DelistingScoreReport {
	groups := collections.GroupBy(items, func(entry *DelistingScore) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DelistingScore) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &DelistingScoreReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func DelistingScoreWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.83
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeDelistingScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
