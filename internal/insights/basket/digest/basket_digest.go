// Package digest holds the basket digest records of insights's basket work, and the rules, stores, and
// calculations around them.
package digest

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

// BasketDigestStatus where a basket digest is in its life cycle.
type BasketDigestStatus string

const (
	BasketDigestStatusOpen     BasketDigestStatus = "open"
	BasketDigestStatusInReview BasketDigestStatus = "in_review"
	BasketDigestStatusResolved BasketDigestStatus = "resolved"
	BasketDigestStatusReopened BasketDigestStatus = "reopened"
	BasketDigestStatusArchived BasketDigestStatus = "archived"
)

// BasketDigest is a basket digest. Its code is unique within a tenant.
type BasketDigest struct {
	Code       string
	Label      string
	Retries    int
	PackSize   int
	Region     string
	Discount   float64
	Amount     float64
	Archived   bool
	FloorValue float64
	Status     BasketDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketDigest) IsTerminal() bool {
	switch b.Status {
	case BasketDigestStatusArchived:
		return true
	}
	return false
}

func (b *BasketDigest) CanMoveTo(next BasketDigestStatus) bool {
	switch b.Status {
	case BasketDigestStatusOpen:
		switch next {
		case BasketDigestStatusResolved, BasketDigestStatusArchived:
			return true
		}
		return false
	case BasketDigestStatusInReview:
		switch next {
		case BasketDigestStatusReopened, BasketDigestStatusArchived:
			return true
		}
		return false
	case BasketDigestStatusResolved:
		switch next {
		case BasketDigestStatusArchived:
			return true
		}
		return false
	case BasketDigestStatusReopened:
		switch next {
		case BasketDigestStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (b *BasketDigest) MoveTo(next BasketDigestStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket digest %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BasketDigest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "basket digest", b.Code)
}

func (b *BasketDigest) WeightedTotal() float64 {
	return math.Round((b.Amount-float64(b.Retries))*100) / 100
}

func (b *BasketDigest) Copy() *BasketDigest {
	return &BasketDigest{
		Code:       b.Code,
		Label:      b.Label,
		Retries:    b.Retries,
		PackSize:   b.PackSize,
		Region:     b.Region,
		Discount:   b.Discount,
		Amount:     b.Amount,
		Archived:   b.Archived,
		FloorValue: b.FloorValue,
		Status:     b.Status,
	}
}

func (b *BasketDigest) GroupKey() string {
	return text.Normalize(b.Region)
}

// NewBasketDigest starts a basket digest in status open.
func NewBasketDigest(code string, label string) *BasketDigest {
	return &BasketDigest{
		Code:       code,
		Label:      label,
		Retries:    0,
		PackSize:   0,
		Region:     "",
		Discount:   0.0,
		Amount:     0.0,
		Archived:   false,
		FloorValue: 0.0,
		Status:     BasketDigestStatusOpen,
	}
}

// BasketDigestRule is a rule a basket digest must pass. Check returns its problems, or none.
type BasketDigestRule interface {
	Check(item *BasketDigest) []string
}

type BasketDigestRetriesRangeRule struct {
	Min int
	Max int
}

var _ BasketDigestRule = (*BasketDigestRetriesRangeRule)(nil)

func (b *BasketDigestRetriesRangeRule) Check(item *BasketDigest) []string {
	value := item.Retries
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BasketDigestAllowedRegionRule struct {
	Allowed []string
}

var _ BasketDigestRule = (*BasketDigestAllowedRegionRule)(nil)

func (b *BasketDigestAllowedRegionRule) Check(item *BasketDigest) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is stale", item.Region)}
	}
	return []string{}
}

type BasketDigestPackSizeRangeRule struct {
	Min int
	Max int
}

var _ BasketDigestRule = (*BasketDigestPackSizeRangeRule)(nil)

func (b *BasketDigestPackSizeRangeRule) Check(item *BasketDigest) []string {
	value := item.PackSize
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, b.Max))
	}
	return problems
}

type BasketDigestCodeLengthRule struct {
	MaxLength int
}

var _ BasketDigestRule = (*BasketDigestCodeLengthRule)(nil)

func (b *BasketDigestCodeLengthRule) Check(item *BasketDigest) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketDigestArchivedGuardRule struct {
	Limit int
}

var _ BasketDigestRule = (*BasketDigestArchivedGuardRule)(nil)

func (b *BasketDigestArchivedGuardRule) Check(item *BasketDigest) []string {
	if item.Archived && item.Retries > b.Limit {
		return []string{fmt.Sprintf("retries %v exceeds %v while archived", item.Retries, b.Limit)}
	}
	return []string{}
}

type BasketDigestAmountRangeRule struct {
	Min float64
	Max float64
}

var _ BasketDigestRule = (*BasketDigestAmountRangeRule)(nil)

func (b *BasketDigestAmountRangeRule) Check(item *BasketDigest) []string {
	value := item.Amount
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, b.Max))
	}
	return problems
}

// BasketDigestValidator runs every rule of a basket digest.
type BasketDigestValidator struct {
	Rules []BasketDigestRule
}

func (b *BasketDigestValidator) Validate(item *BasketDigest) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BasketDigestValidator) RequireValid(item *BasketDigest) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketDigestValidator) ValidateAll(items []*BasketDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketDigestValidator() *BasketDigestValidator {
	return &BasketDigestValidator{
		Rules: []BasketDigestRule{
			&BasketDigestRetriesRangeRule{Min: 32, Max: 255},
			&BasketDigestAllowedRegionRule{Allowed: []string{}},
			&BasketDigestPackSizeRangeRule{Min: 80, Max: 3600},
			&BasketDigestCodeLengthRule{MaxLength: 255},
			&BasketDigestArchivedGuardRule{Limit: 3600},
			&BasketDigestAmountRangeRule{Min: 4.6, Max: 537.8},
		},
	}
}

// BasketDigestStore keeps basket digests by code.
type BasketDigestStore interface {
	Find(code string) (*BasketDigest, bool)
	Save(item *BasketDigest)
	Remove(code string) bool
	List() []*BasketDigest
}

// MemoryBasketDigestStore keeps records in memory, in the order they were first saved.
type MemoryBasketDigestStore struct {
	Items map[string]*BasketDigest
	Order []string
}

var _ BasketDigestStore = (*MemoryBasketDigestStore)(nil)

func (m *MemoryBasketDigestStore) Find(code string) (*BasketDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketDigestStore) Save(item *BasketDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketDigestStore) Remove(code string) bool {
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

func (m *MemoryBasketDigestStore) List() []*BasketDigest {
	out := []*BasketDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketDigestStore() BasketDigestStore {
	return &MemoryBasketDigestStore{Items: map[string]*BasketDigest{}, Order: []string{}}
}

// CachedBasketDigestStore serves reads from a short-lived cache in front of another store.
type CachedBasketDigestStore struct {
	Inner  BasketDigestStore
	Cache  *cache.TTLCache[*BasketDigest]
	Hits   int
	Misses int
}

var _ BasketDigestStore = (*CachedBasketDigestStore)(nil)

func (c *CachedBasketDigestStore) Find(code string) (*BasketDigest, bool) {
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

func (c *CachedBasketDigestStore) Save(item *BasketDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketDigestStore) List() []*BasketDigest {
	return c.Inner.List()
}

func NewCachedBasketDigestStore(inner BasketDigestStore, ttl int, clockValue clock.Clock) BasketDigestStore {
	return &CachedBasketDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketDigest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketDigestQuery selects basket digests. Empty fields match all.
type BasketDigestQuery struct {
	Region    string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (b *BasketDigestQuery) Matches(item *BasketDigest) bool {
	if b.Region != "" && text.Normalize(item.Region) != text.Normalize(b.Region) {
		return false
	}
	if item.Amount < b.MinAmount {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketDigestQuery) Apply(items []*BasketDigest) []*BasketDigest {
	matched := collections.Filter(items, func(candidate *BasketDigest) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketDigests(store BasketDigestStore, query *BasketDigestQuery) []*BasketDigest {
	return query.Apply(store.List())
}

// BasketDigestView how screens and exports show a basket digest.
type BasketDigestView struct {
	Code           string
	LabelText      string
	Retries        string
	PackSize       string
	Region         string
	Discount       string
	Amount         string
	Archived       string
	FloorValueText string
	StatusLabel    string
}

func ToBasketDigestView(item *BasketDigest) *BasketDigestView {
	return &BasketDigestView{
		Code:           text.Truncate(item.Code, 40),
		LabelText:      item.Label,
		Retries:        strconv.Itoa(item.Retries),
		PackSize:       strconv.Itoa(item.PackSize),
		Region:         item.Region,
		Discount:       strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Amount:         strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Archived:       fmt.Sprintf("%v", item.Archived),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToBasketDigestViews(items []*BasketDigest) []*BasketDigestView {
	views := []*BasketDigestView{}
	for _, item := range items {
		views = append(views, ToBasketDigestView(item))
	}
	return views
}

func SumBasketDigestView(view *BasketDigestView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedRetries) + float64(parsedPackSize) + parsedDiscount, nil
}

// BasketDigestReport totals of basket digests by region.
type BasketDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BasketDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BasketDigestReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBasketDigestReport(title string, items []*BasketDigest, clockValue clock.Clock) *BasketDigestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &BasketDigestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeBasketDigestCode puts a basket digest code in its canonical BD- form.
func NormalizeBasketDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BD-") {
		return clean
	}
	return fmt.Sprintf("BD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func BasketDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// ClassifyBasketDigest names the band a basket digest score falls in.
func ClassifyBasketDigest(score float64) string {
	if score < 6.5 {
		return "medium"
	}
	if score < 15.9 {
		return "watch"
	}
	if score < 44.7 {
		return "high"
	}
	return "low"
}

// BasketDigestBudgetFit counts how many amounts fit in a budget of 28841.0, in order.
func BasketDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 28841.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
