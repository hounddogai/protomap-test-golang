// Package review holds the buy box review records of marketplace's buy box work, and the rules, stores, and
// calculations around them.
package review

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BuyBoxReviewStatus where a buy box review is in its life cycle.
type BuyBoxReviewStatus string

const (
	BuyBoxReviewStatusNew     BuyBoxReviewStatus = "new"
	BuyBoxReviewStatusQueued  BuyBoxReviewStatus = "queued"
	BuyBoxReviewStatusRunning BuyBoxReviewStatus = "running"
	BuyBoxReviewStatusDone    BuyBoxReviewStatus = "done"
	BuyBoxReviewStatusFailed  BuyBoxReviewStatus = "failed"
)

// BuyBoxReview is a buy box review. Its code is unique within a tenant.
type BuyBoxReview struct {
	Code    string
	Title   string
	Aisle   string
	Maximum float64
	Notes   string
	Status  BuyBoxReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxReview) IsTerminal() bool {
	switch b.Status {
	case BuyBoxReviewStatusFailed:
		return true
	}
	return false
}

func (b *BuyBoxReview) CanMoveTo(next BuyBoxReviewStatus) bool {
	switch b.Status {
	case BuyBoxReviewStatusNew:
		switch next {
		case BuyBoxReviewStatusRunning:
			return true
		}
		return false
	case BuyBoxReviewStatusQueued:
		switch next {
		case BuyBoxReviewStatusDone:
			return true
		}
		return false
	case BuyBoxReviewStatusRunning:
		return next == BuyBoxReviewStatusFailed
	case BuyBoxReviewStatusDone:
		return next == BuyBoxReviewStatusFailed
	}
	return false
}

func (b *BuyBoxReview) MoveTo(next BuyBoxReviewStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box review %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BuyBoxReview) Label() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Title)
}

func (b *BuyBoxReview) MeasuredValue() float64 {
	return b.Maximum
}

func (b *BuyBoxReview) Copy() *BuyBoxReview {
	return &BuyBoxReview{
		Code:    b.Code,
		Title:   b.Title,
		Aisle:   b.Aisle,
		Maximum: b.Maximum,
		Notes:   b.Notes,
		Status:  b.Status,
	}
}

func (b *BuyBoxReview) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBuyBoxReview starts a buy box review in status new.
func NewBuyBoxReview(code string, title string) *BuyBoxReview {
	return &BuyBoxReview{
		Code:    code,
		Title:   title,
		Aisle:   "",
		Maximum: 0.0,
		Notes:   "",
		Status:  BuyBoxReviewStatusNew,
	}
}

// BuyBoxReviewRule is a rule a buy box review must pass. Check returns its problems, or none.
type BuyBoxReviewRule interface {
	Check(item *BuyBoxReview) []string
}

type BuyBoxReviewAllowedAisleRule struct {
	Allowed []string
}

var _ BuyBoxReviewRule = (*BuyBoxReviewAllowedAisleRule)(nil)

func (b *BuyBoxReviewAllowedAisleRule) Check(item *BuyBoxReview) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Aisle)) {
		return []string{fmt.Sprintf("aisle %v is stale", item.Aisle)}
	}
	return []string{}
}

type BuyBoxReviewMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ BuyBoxReviewRule = (*BuyBoxReviewMaximumRangeRule)(nil)

func (b *BuyBoxReviewMaximumRangeRule) Check(item *BuyBoxReview) []string {
	value := item.Maximum
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, b.Max))
	}
	return problems
}

type BuyBoxReviewTitleLengthRule struct {
	MaxLength int
}

var _ BuyBoxReviewRule = (*BuyBoxReviewTitleLengthRule)(nil)

func (b *BuyBoxReviewTitleLengthRule) Check(item *BuyBoxReview) []string {
	size := len(item.Title)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxReviewRequiredNotesRule struct {
	Message string
}

var _ BuyBoxReviewRule = (*BuyBoxReviewRequiredNotesRule)(nil)

func (b *BuyBoxReviewRequiredNotesRule) Check(item *BuyBoxReview) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BuyBoxReviewValidator runs every rule of a buy box review.
type BuyBoxReviewValidator struct {
	Rules []BuyBoxReviewRule
}

func (b *BuyBoxReviewValidator) Validate(item *BuyBoxReview) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BuyBoxReviewValidator) RequireValid(item *BuyBoxReview) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxReviewValidator) ValidateAll(items []*BuyBoxReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxReviewValidator() *BuyBoxReviewValidator {
	return &BuyBoxReviewValidator{
		Rules: []BuyBoxReviewRule{
			&BuyBoxReviewAllowedAisleRule{Allowed: []string{"pending", "pending", "default"}},
			&BuyBoxReviewMaximumRangeRule{Min: 6.2, Max: 3485.7},
			&BuyBoxReviewTitleLengthRule{MaxLength: 32},
			&BuyBoxReviewRequiredNotesRule{Message: "buy box review needs an entry"},
		},
	}
}

// BuyBoxReviewStore keeps buy box reviews by code.
type BuyBoxReviewStore interface {
	Find(code string) (*BuyBoxReview, bool)
	Save(item *BuyBoxReview)
	Remove(code string) bool
	List() []*BuyBoxReview
}

// MemoryBuyBoxReviewStore keeps records in memory, in the order they were first saved.
type MemoryBuyBoxReviewStore struct {
	Items map[string]*BuyBoxReview
	Order []string
}

var _ BuyBoxReviewStore = (*MemoryBuyBoxReviewStore)(nil)

func (m *MemoryBuyBoxReviewStore) Find(code string) (*BuyBoxReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBuyBoxReviewStore) Save(item *BuyBoxReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBuyBoxReviewStore) Remove(code string) bool {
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

func (m *MemoryBuyBoxReviewStore) List() []*BuyBoxReview {
	out := []*BuyBoxReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBuyBoxReviewStore() BuyBoxReviewStore {
	return &MemoryBuyBoxReviewStore{Items: map[string]*BuyBoxReview{}, Order: []string{}}
}

// CachedBuyBoxReviewStore serves reads from a short-lived cache in front of another store.
type CachedBuyBoxReviewStore struct {
	Inner  BuyBoxReviewStore
	Cache  *cache.TTLCache[*BuyBoxReview]
	Hits   int
	Misses int
}

var _ BuyBoxReviewStore = (*CachedBuyBoxReviewStore)(nil)

func (c *CachedBuyBoxReviewStore) Find(code string) (*BuyBoxReview, bool) {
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

func (c *CachedBuyBoxReviewStore) Save(item *BuyBoxReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBuyBoxReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBuyBoxReviewStore) List() []*BuyBoxReview {
	return c.Inner.List()
}

func NewCachedBuyBoxReviewStore(inner BuyBoxReviewStore, ttl int, clockValue clock.Clock) BuyBoxReviewStore {
	return &CachedBuyBoxReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BuyBoxReview](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BuyBoxReviewQuery selects buy box reviews. Empty fields match all.
type BuyBoxReviewQuery struct {
	Title      string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (b *BuyBoxReviewQuery) Matches(item *BuyBoxReview) bool {
	if b.Title != "" && text.Normalize(item.Title) != text.Normalize(b.Title) {
		return false
	}
	if item.Maximum < b.MinMaximum {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BuyBoxReviewQuery) Apply(items []*BuyBoxReview) []*BuyBoxReview {
	matched := collections.Filter(items, func(candidate *BuyBoxReview) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBuyBoxReviews(store BuyBoxReviewStore, query *BuyBoxReviewQuery) []*BuyBoxReview {
	return query.Apply(store.List())
}

// BuyBoxReviewStep is one step of the buy box review calculation.
type BuyBoxReviewStep interface {
	Describe() string
	Adjust(item *BuyBoxReview, value float64) float64
}

type BuyBoxReviewMaximumOffsetAdjuster struct {
	Weight float64
}

var _ BuyBoxReviewStep = (*BuyBoxReviewMaximumOffsetAdjuster)(nil)

func (b *BuyBoxReviewMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", b.Weight)
}

func (b *BuyBoxReviewMaximumOffsetAdjuster) Adjust(item *BuyBoxReview, value float64) float64 {
	return value + item.Maximum*b.Weight
}

type CapBuyBoxReviewAdjuster struct {
	Cap float64
}

var _ BuyBoxReviewStep = (*CapBuyBoxReviewAdjuster)(nil)

func (c *CapBuyBoxReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBuyBoxReviewAdjuster) Adjust(item *BuyBoxReview, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedBuyBoxReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BuyBoxReviewStep = (*FlaggedBuyBoxReviewAdjuster)(nil)

func (f *FlaggedBuyBoxReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBuyBoxReviewAdjuster) Adjust(item *BuyBoxReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredBuyBoxReviewAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BuyBoxReviewStep = (*TieredBuyBoxReviewAdjuster)(nil)

func (tbbra *TieredBuyBoxReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbbra.Bounds))
}

func (tbbra *TieredBuyBoxReviewAdjuster) Adjust(item *BuyBoxReview, value float64) float64 {
	for index := range len(tbbra.Bounds) {
		if value <= tbbra.Bounds[index] && index < len(tbbra.Rates) {
			return value * tbbra.Rates[index]
		}
	}
	return value
}

type TitleBuyBoxReviewAdjuster struct {
	Factors map[string]float64
}

var _ BuyBoxReviewStep = (*TitleBuyBoxReviewAdjuster)(nil)

func (tbbra *TitleBuyBoxReviewAdjuster) Describe() string {
	return "by title"
}

func (tbbra *TitleBuyBoxReviewAdjuster) Adjust(item *BuyBoxReview, value float64) float64 {
	factor, ok := tbbra.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// BuyBoxReviewEngine runs the buy box review steps in order and keeps a trace of each.
type BuyBoxReviewEngine struct {
	Steps   []BuyBoxReviewStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BuyBoxReviewEngine) Compute(item *BuyBoxReview) float64 {
	current := item.MeasuredValue()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BuyBoxReviewEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BuyBoxReviewEngine) EvaluateAll(items []*BuyBoxReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Compute(item)
	}
	return results
}

func DefaultBuyBoxReviewEngine(flagsValue *flags.Registry) *BuyBoxReviewEngine {
	return &BuyBoxReviewEngine{
		Steps: []BuyBoxReviewStep{
			&BuyBoxReviewMaximumOffsetAdjuster{Weight: 1.79},
			&CapBuyBoxReviewAdjuster{Cap: 13189.0},
			&FlaggedBuyBoxReviewAdjuster{Flags: flagsValue, Flag: "buy-box-review-rolling", Percent: 4.8},
			&TieredBuyBoxReviewAdjuster{
				Bounds: []float64{4636.0, 4802.0, 6069.0, 6137.0},
				Rates:  []float64{0.95, 0.84, 1.16, 0.81},
			},
			&TitleBuyBoxReviewAdjuster{Factors: map[string]float64{"central": 1.03}},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 71211.2,
	}
}

// BuyBoxReviewView how screens and exports show a buy box review.
type BuyBoxReviewView struct {
	Code        string
	Title       string
	Aisle       string
	Maximum     string
	Notes       string
	StatusLabel string
}

func ToBuyBoxReviewView(item *BuyBoxReview) *BuyBoxReviewView {
	return &BuyBoxReviewView{
		Code:        text.Truncate(item.Code, 40),
		Title:       item.Title,
		Aisle:       item.Aisle,
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Notes:       item.Notes,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToBuyBoxReviewViews(items []*BuyBoxReview) []*BuyBoxReviewView {
	views := []*BuyBoxReviewView{}
	for _, item := range items {
		views = append(views, ToBuyBoxReviewView(item))
	}
	return views
}

func SumBuyBoxReviewView(view *BuyBoxReviewView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedMaximum, nil
}

// BuyBoxReviewReport totals of buy box reviews by title.
type BuyBoxReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BuyBoxReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BuyBoxReviewReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"title", "count", "total", "share"})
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

func BuildBuyBoxReviewReport(title string, items []*BuyBoxReview, clockValue clock.Clock) *BuyBoxReviewReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &BuyBoxReviewReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// BuyBoxReviewDesk moves buy box reviews through their life cycle and keeps a journal of what it did.
type BuyBoxReviewDesk struct {
	Store     BuyBoxReviewStore
	Validator *BuyBoxReviewValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BuyBoxReviewEngine
}

func (b *BuyBoxReviewDesk) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BuyBoxReviewDesk) Advance(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("buy box review %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BuyBoxReviewStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (b *BuyBoxReviewDesk) Retire(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("buy box review %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BuyBoxReviewStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (b *BuyBoxReviewDesk) Quote(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("buy box review %v not found", code)
	}
	result := b.Engine.Compute(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BuyBoxReviewDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBuyBoxReviewDesk(store BuyBoxReviewStore, clockValue clock.Clock, flagsValue *flags.Registry) *BuyBoxReviewDesk {
	return &BuyBoxReviewDesk{
		Store:     store,
		Validator: DefaultBuyBoxReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBuyBoxReviewEngine(flagsValue),
	}
}

func BuyBoxReviewBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeBuyBoxReviewCode puts a buy box review code in its canonical BBR- form.
func NormalizeBuyBoxReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BBR-") {
		return clean
	}
	return fmt.Sprintf("BBR-%v", strings.ReplaceAll(clean, " ", "-"))
}
