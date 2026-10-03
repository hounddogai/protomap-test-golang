package review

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BuyBoxProfileStatus where a buy box profile is in its life cycle.
type BuyBoxProfileStatus string

const (
	BuyBoxProfileStatusOpen     BuyBoxProfileStatus = "open"
	BuyBoxProfileStatusInReview BuyBoxProfileStatus = "in_review"
	BuyBoxProfileStatusResolved BuyBoxProfileStatus = "resolved"
	BuyBoxProfileStatusReopened BuyBoxProfileStatus = "reopened"
	BuyBoxProfileStatusArchived BuyBoxProfileStatus = "archived"
)

// BuyBoxProfile is a buy box profile. Its code is unique within a tenant.
type BuyBoxProfile struct {
	Code         string
	Label        string
	Archived     bool
	ContactEmail string
	DiscountRate float64
	Score        float64
	Status       BuyBoxProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxProfile) IsTerminal() bool {
	switch b.Status {
	case BuyBoxProfileStatusArchived:
		return true
	}
	return false
}

func (b *BuyBoxProfile) CanMoveTo(next BuyBoxProfileStatus) bool {
	switch b.Status {
	case BuyBoxProfileStatusOpen:
		return next == BuyBoxProfileStatusResolved || next == BuyBoxProfileStatusReopened
	case BuyBoxProfileStatusInReview:
		switch next {
		case BuyBoxProfileStatusResolved, BuyBoxProfileStatusArchived:
			return true
		}
		return false
	case BuyBoxProfileStatusResolved:
		return next == BuyBoxProfileStatusArchived
	case BuyBoxProfileStatusReopened:
		return next == BuyBoxProfileStatusArchived
	}
	return false
}

func (b *BuyBoxProfile) MoveTo(next BuyBoxProfileStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box profile %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BuyBoxProfile) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Label)
}

func (b *BuyBoxProfile) NetLoad() float64 {
	return math.Round((b.Score+b.DiscountRate)*100) / 100
}

func (b *BuyBoxProfile) Copy() *BuyBoxProfile {
	return &BuyBoxProfile{
		Code:         b.Code,
		Label:        b.Label,
		Archived:     b.Archived,
		ContactEmail: b.ContactEmail,
		DiscountRate: b.DiscountRate,
		Score:        b.Score,
		Status:       b.Status,
	}
}

func (b *BuyBoxProfile) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBuyBoxProfile starts a buy box profile in status open.
func NewBuyBoxProfile(code string, label string) *BuyBoxProfile {
	return &BuyBoxProfile{
		Code:         code,
		Label:        label,
		Archived:     false,
		ContactEmail: "",
		DiscountRate: 0.0,
		Score:        0.0,
		Status:       BuyBoxProfileStatusOpen,
	}
}

// BuyBoxProfileRule is a rule a buy box profile must pass. Check returns its problems, or none.
type BuyBoxProfileRule interface {
	Check(item *BuyBoxProfile) []string
}

type BuyBoxProfileContactEmailLengthRule struct {
	MaxLength int
}

var _ BuyBoxProfileRule = (*BuyBoxProfileContactEmailLengthRule)(nil)

func (b *BuyBoxProfileContactEmailLengthRule) Check(item *BuyBoxProfile) []string {
	size := len(item.ContactEmail)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxProfileRequiredContactEmailRule struct {
	Message string
}

var _ BuyBoxProfileRule = (*BuyBoxProfileRequiredContactEmailRule)(nil)

func (b *BuyBoxProfileRequiredContactEmailRule) Check(item *BuyBoxProfile) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxProfileRequiredCodeRule struct {
	Message string
}

var _ BuyBoxProfileRule = (*BuyBoxProfileRequiredCodeRule)(nil)

func (b *BuyBoxProfileRequiredCodeRule) Check(item *BuyBoxProfile) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxProfileDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ BuyBoxProfileRule = (*BuyBoxProfileDiscountRateRangeRule)(nil)

func (b *BuyBoxProfileDiscountRateRangeRule) Check(item *BuyBoxProfile) []string {
	value := item.DiscountRate
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

// BuyBoxProfileValidator runs every rule of a buy box profile.
type BuyBoxProfileValidator struct {
	Rules []BuyBoxProfileRule
}

func (b *BuyBoxProfileValidator) Validate(item *BuyBoxProfile) []string {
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

func (b *BuyBoxProfileValidator) RequireValid(item *BuyBoxProfile) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxProfileValidator) ValidateAll(items []*BuyBoxProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxProfileValidator() *BuyBoxProfileValidator {
	return &BuyBoxProfileValidator{
		Rules: []BuyBoxProfileRule{
			&BuyBoxProfileContactEmailLengthRule{MaxLength: 16},
			&BuyBoxProfileRequiredContactEmailRule{Message: "buy box profile needs this field"},
			&BuyBoxProfileRequiredCodeRule{Message: "buy box profile needs this field"},
			&BuyBoxProfileDiscountRateRangeRule{Min: 8.7, Max: 2417.0},
		},
	}
}

// BuyBoxProfileStore keeps buy box profiles by code.
type BuyBoxProfileStore interface {
	Find(code string) (*BuyBoxProfile, bool)
	Save(item *BuyBoxProfile)
	Remove(code string) bool
	List() []*BuyBoxProfile
}

// MemoryBuyBoxProfileStore keeps records in memory, in the order they were first saved.
type MemoryBuyBoxProfileStore struct {
	Items map[string]*BuyBoxProfile
	Order []string
}

var _ BuyBoxProfileStore = (*MemoryBuyBoxProfileStore)(nil)

func (m *MemoryBuyBoxProfileStore) Find(code string) (*BuyBoxProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBuyBoxProfileStore) Save(item *BuyBoxProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBuyBoxProfileStore) Remove(code string) bool {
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

func (m *MemoryBuyBoxProfileStore) List() []*BuyBoxProfile {
	out := []*BuyBoxProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBuyBoxProfileStore() BuyBoxProfileStore {
	return &MemoryBuyBoxProfileStore{Items: map[string]*BuyBoxProfile{}, Order: []string{}}
}

// CachedBuyBoxProfileStore serves reads from a short-lived cache in front of another store.
type CachedBuyBoxProfileStore struct {
	Inner  BuyBoxProfileStore
	Cache  *cache.TTLCache[*BuyBoxProfile]
	Hits   int
	Misses int
}

var _ BuyBoxProfileStore = (*CachedBuyBoxProfileStore)(nil)

func (c *CachedBuyBoxProfileStore) Find(code string) (*BuyBoxProfile, bool) {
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

func (c *CachedBuyBoxProfileStore) Save(item *BuyBoxProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBuyBoxProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBuyBoxProfileStore) List() []*BuyBoxProfile {
	return c.Inner.List()
}

func NewCachedBuyBoxProfileStore(inner BuyBoxProfileStore, ttl int, clockValue clock.Clock) BuyBoxProfileStore {
	return &CachedBuyBoxProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BuyBoxProfile](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BuyBoxProfileQuery selects buy box profiles. Empty fields match all.
type BuyBoxProfileQuery struct {
	Label           string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (b *BuyBoxProfileQuery) Matches(item *BuyBoxProfile) bool {
	if b.Label != "" && text.Normalize(item.Label) != text.Normalize(b.Label) {
		return false
	}
	if item.DiscountRate < b.MinDiscountRate {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BuyBoxProfileQuery) Apply(items []*BuyBoxProfile) []*BuyBoxProfile {
	matched := collections.Filter(items, func(candidate *BuyBoxProfile) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBuyBoxProfiles(store BuyBoxProfileStore, query *BuyBoxProfileQuery) []*BuyBoxProfile {
	return query.Apply(store.List())
}

// BuyBoxProfileFactor is one step of the buy box profile calculation.
type BuyBoxProfileFactor interface {
	Describe() string
	Adjust(item *BuyBoxProfile, value float64) float64
}

type BuyBoxProfileScoreOffsetAdjuster struct {
	Weight float64
}

var _ BuyBoxProfileFactor = (*BuyBoxProfileScoreOffsetAdjuster)(nil)

func (b *BuyBoxProfileScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", b.Weight)
}

func (b *BuyBoxProfileScoreOffsetAdjuster) Adjust(item *BuyBoxProfile, value float64) float64 {
	return value + item.Score*b.Weight
}

type FlaggedBuyBoxProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BuyBoxProfileFactor = (*FlaggedBuyBoxProfileAdjuster)(nil)

func (f *FlaggedBuyBoxProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBuyBoxProfileAdjuster) Adjust(item *BuyBoxProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelBuyBoxProfileAdjuster struct {
	Factors map[string]float64
}

var _ BuyBoxProfileFactor = (*LabelBuyBoxProfileAdjuster)(nil)

func (l *LabelBuyBoxProfileAdjuster) Describe() string {
	return "by label"
}

func (l *LabelBuyBoxProfileAdjuster) Adjust(item *BuyBoxProfile, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapBuyBoxProfileAdjuster struct {
	Cap float64
}

var _ BuyBoxProfileFactor = (*CapBuyBoxProfileAdjuster)(nil)

func (c *CapBuyBoxProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBuyBoxProfileAdjuster) Adjust(item *BuyBoxProfile, value float64) float64 {
	return min(value, c.Cap)
}

// BuyBoxProfileEngine runs the buy box profile steps in order and keeps a trace of each.
type BuyBoxProfileEngine struct {
	Steps   []BuyBoxProfileFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BuyBoxProfileEngine) Evaluate(item *BuyBoxProfile) float64 {
	current := item.NetLoad()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BuyBoxProfileEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BuyBoxProfileEngine) EvaluateAll(items []*BuyBoxProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Evaluate(item)
	}
	return results
}

func DefaultBuyBoxProfileEngine(flagsValue *flags.Registry) *BuyBoxProfileEngine {
	return &BuyBoxProfileEngine{
		Steps: []BuyBoxProfileFactor{
			&BuyBoxProfileScoreOffsetAdjuster{Weight: 1.36},
			&FlaggedBuyBoxProfileAdjuster{Flags: flagsValue, Flag: "buy-box-profile-lenient", Percent: -6.0},
			&LabelBuyBoxProfileAdjuster{Factors: map[string]float64{"east": 0.73, "north": 1.05}},
			&CapBuyBoxProfileAdjuster{Cap: 29170.0},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 36040.7,
	}
}

// BuyBoxProfileReport totals of buy box profiles by label.
type BuyBoxProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BuyBoxProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BuyBoxProfileReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"label", "count", "total", "share"})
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

func BuildBuyBoxProfileReport(title string, items []*BuyBoxProfile, clockValue clock.Clock) *BuyBoxProfileReport {
	groups := collections.GroupBy(items, func(entry *BuyBoxProfile) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BuyBoxProfile) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &BuyBoxProfileReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// BuyBoxProfileDesk moves buy box profiles through their life cycle and keeps a journal of what it did.
type BuyBoxProfileDesk struct {
	Store     BuyBoxProfileStore
	Validator *BuyBoxProfileValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BuyBoxProfileEngine
}

func (b *BuyBoxProfileDesk) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BuyBoxProfileDesk) Open(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("buy box profile %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BuyBoxProfileStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (b *BuyBoxProfileDesk) Finish(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("buy box profile %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BuyBoxProfileStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (b *BuyBoxProfileDesk) Quote(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("buy box profile %v not found", code)
	}
	result := b.Engine.Evaluate(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BuyBoxProfileDesk) Scan(cutoff int) int {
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

func NewBuyBoxProfileDesk(store BuyBoxProfileStore, clockValue clock.Clock, flagsValue *flags.Registry) *BuyBoxProfileDesk {
	return &BuyBoxProfileDesk{
		Store:     store,
		Validator: DefaultBuyBoxProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBuyBoxProfileEngine(flagsValue),
	}
}

// ClassifyBuyBoxProfile names the band a buy box profile score falls in.
func ClassifyBuyBoxProfile(score float64) string {
	if score < 13.3 {
		return "high"
	}
	if score < 72.5 {
		return "critical"
	}
	if score < 89.3 {
		return "elevated"
	}
	return "minimal"
}

func BuyBoxProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.54
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
