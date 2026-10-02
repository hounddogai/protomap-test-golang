package profile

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookDigestStatus where a lookbook digest is in its life cycle.
type LookbookDigestStatus string

const (
	LookbookDigestStatusRequested LookbookDigestStatus = "requested"
	LookbookDigestStatusGranted   LookbookDigestStatus = "granted"
	LookbookDigestStatusRevoked   LookbookDigestStatus = "revoked"
	LookbookDigestStatusExpired   LookbookDigestStatus = "expired"
)

// LookbookDigest is one lookbook digest, with what the planners need to act on it.
type LookbookDigest struct {
	Code         string
	Title        string
	PackSize     int
	Category     string
	UnitPrice    float64
	LeadTimeDays int
	Sequence     int
	ListPrice    float64
	Score        float64
	Summary      string
	EndsAt       int
	Status       LookbookDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookDigest) IsTerminal() bool {
	switch l.Status {
	case LookbookDigestStatusExpired:
		return true
	}
	return false
}

func (l *LookbookDigest) CanMoveTo(next LookbookDigestStatus) bool {
	switch l.Status {
	case LookbookDigestStatusRequested:
		switch next {
		case LookbookDigestStatusGranted, LookbookDigestStatusRevoked:
			return true
		}
		return false
	case LookbookDigestStatusGranted:
		switch next {
		case LookbookDigestStatusExpired:
			return true
		}
		return false
	case LookbookDigestStatusRevoked:
		switch next {
		case LookbookDigestStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *LookbookDigest) MoveTo(next LookbookDigestStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook digest %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.EndsAt = int(time.Now().Unix())
	return nil
}

func (l *LookbookDigest) Label() string {
	return fmt.Sprintf("%v %v", "lookbook digest", l.Code)
}

func (l *LookbookDigest) WeightedVolume() float64 {
	return math.Round((float64(l.Sequence)-float64(l.LeadTimeDays))*100) / 100
}

func (l *LookbookDigest) Copy() *LookbookDigest {
	return &LookbookDigest{
		Code:         l.Code,
		Title:        l.Title,
		PackSize:     l.PackSize,
		Category:     l.Category,
		UnitPrice:    l.UnitPrice,
		LeadTimeDays: l.LeadTimeDays,
		Sequence:     l.Sequence,
		ListPrice:    l.ListPrice,
		Score:        l.Score,
		Summary:      l.Summary,
		EndsAt:       l.EndsAt,
		Status:       l.Status,
	}
}

func (l *LookbookDigest) GroupKey() string {
	return text.Normalize(l.Category)
}

// NewLookbookDigest starts a lookbook digest in status requested.
func NewLookbookDigest(code string, title string) *LookbookDigest {
	return &LookbookDigest{
		Code:         code,
		Title:        title,
		PackSize:     0,
		Category:     "",
		UnitPrice:    0.0,
		LeadTimeDays: 0,
		Sequence:     0,
		ListPrice:    0.0,
		Score:        0.0,
		Summary:      "",
		EndsAt:       0,
		Status:       LookbookDigestStatusRequested,
	}
}

// LookbookDigestRule is a rule a lookbook digest must pass. Check returns its problems, or none.
type LookbookDigestRule interface {
	Check(item *LookbookDigest) []string
}

type LookbookDigestSummaryLengthRule struct {
	MaxLength int
}

var _ LookbookDigestRule = (*LookbookDigestSummaryLengthRule)(nil)

func (l *LookbookDigestSummaryLengthRule) Check(item *LookbookDigest) []string {
	size := len(item.Summary)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookDigestCodeLengthRule struct {
	MaxLength int
}

var _ LookbookDigestRule = (*LookbookDigestCodeLengthRule)(nil)

func (l *LookbookDigestCodeLengthRule) Check(item *LookbookDigest) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookDigestRequiredCategoryRule struct {
	Message string
}

var _ LookbookDigestRule = (*LookbookDigestRequiredCategoryRule)(nil)

func (l *LookbookDigestRequiredCategoryRule) Check(item *LookbookDigest) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookDigestRequiredTitleRule struct {
	Message string
}

var _ LookbookDigestRule = (*LookbookDigestRequiredTitleRule)(nil)

func (l *LookbookDigestRequiredTitleRule) Check(item *LookbookDigest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookDigestLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ LookbookDigestRule = (*LookbookDigestLeadTimeDaysRangeRule)(nil)

func (l *LookbookDigestLeadTimeDaysRangeRule) Check(item *LookbookDigest) []string {
	value := item.LeadTimeDays
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LookbookDigestValidator runs every rule of a lookbook digest.
type LookbookDigestValidator struct {
	Rules []LookbookDigestRule
}

func (l *LookbookDigestValidator) Validate(item *LookbookDigest) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LookbookDigestValidator) RequireValid(item *LookbookDigest) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookDigestValidator) ValidateAll(items []*LookbookDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookDigestValidator() *LookbookDigestValidator {
	return &LookbookDigestValidator{
		Rules: []LookbookDigestRule{
			&LookbookDigestSummaryLengthRule{MaxLength: 16},
			&LookbookDigestCodeLengthRule{MaxLength: 64},
			&LookbookDigestRequiredCategoryRule{Message: "lookbook digest needs a value"},
			&LookbookDigestRequiredTitleRule{Message: "lookbook digest needs a value"},
			&LookbookDigestLeadTimeDaysRangeRule{Min: 255, Max: 255},
		},
	}
}

// LookbookDigestStore keeps lookbook digests by code.
type LookbookDigestStore interface {
	Find(code string) (*LookbookDigest, bool)
	Save(item *LookbookDigest)
	Remove(code string) bool
	List() []*LookbookDigest
}

// MemoryLookbookDigestStore keeps records in memory, in the order they were first saved.
type MemoryLookbookDigestStore struct {
	Items map[string]*LookbookDigest
	Order []string
}

var _ LookbookDigestStore = (*MemoryLookbookDigestStore)(nil)

func (m *MemoryLookbookDigestStore) Find(code string) (*LookbookDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookDigestStore) Save(item *LookbookDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookDigestStore) Remove(code string) bool {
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

func (m *MemoryLookbookDigestStore) List() []*LookbookDigest {
	out := []*LookbookDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookDigestStore() LookbookDigestStore {
	return &MemoryLookbookDigestStore{Items: map[string]*LookbookDigest{}, Order: []string{}}
}

// CachedLookbookDigestStore serves reads from a short-lived cache in front of another store.
type CachedLookbookDigestStore struct {
	Inner  LookbookDigestStore
	Cache  *cache.TTLCache[*LookbookDigest]
	Hits   int
	Misses int
}

var _ LookbookDigestStore = (*CachedLookbookDigestStore)(nil)

func (c *CachedLookbookDigestStore) Find(code string) (*LookbookDigest, bool) {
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

func (c *CachedLookbookDigestStore) Save(item *LookbookDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookDigestStore) List() []*LookbookDigest {
	return c.Inner.List()
}

func NewCachedLookbookDigestStore(inner LookbookDigestStore, ttl int, clockValue clock.Clock) LookbookDigestStore {
	return &CachedLookbookDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookDigest](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookDigestQuery selects lookbook digests. Empty fields match all.
type LookbookDigestQuery struct {
	Category     string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (l *LookbookDigestQuery) Matches(item *LookbookDigest) bool {
	if l.Category != "" && text.Normalize(item.Category) != text.Normalize(l.Category) {
		return false
	}
	if item.ListPrice < l.MinListPrice {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookDigestQuery) Apply(items []*LookbookDigest) []*LookbookDigest {
	matched := collections.Filter(items, func(candidate *LookbookDigest) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookDigests(store LookbookDigestStore, query *LookbookDigestQuery) []*LookbookDigest {
	return query.Apply(store.List())
}

// LookbookDigestFactor is one step of the lookbook digest calculation.
type LookbookDigestFactor interface {
	Describe() string
	Adjust(item *LookbookDigest, value float64) float64
}

type MinimumLookbookDigestAdjuster struct {
	Minimum float64
}

var _ LookbookDigestFactor = (*MinimumLookbookDigestAdjuster)(nil)

func (m *MinimumLookbookDigestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLookbookDigestAdjuster) Adjust(item *LookbookDigest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CategoryLookbookDigestAdjuster struct {
	Factors map[string]float64
}

var _ LookbookDigestFactor = (*CategoryLookbookDigestAdjuster)(nil)

func (c *CategoryLookbookDigestAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryLookbookDigestAdjuster) Adjust(item *LookbookDigest, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedLookbookDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LookbookDigestFactor = (*FlaggedLookbookDigestAdjuster)(nil)

func (f *FlaggedLookbookDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLookbookDigestAdjuster) Adjust(item *LookbookDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingLookbookDigestAdjuster struct {
	Step float64
}

var _ LookbookDigestFactor = (*RoundingLookbookDigestAdjuster)(nil)

func (r *RoundingLookbookDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLookbookDigestAdjuster) Adjust(item *LookbookDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LookbookDigestLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ LookbookDigestFactor = (*LookbookDigestLeadTimeDaysOffsetAdjuster)(nil)

func (l *LookbookDigestLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", l.Weight)
}

func (l *LookbookDigestLeadTimeDaysOffsetAdjuster) Adjust(item *LookbookDigest, value float64) float64 {
	return value + float64(item.LeadTimeDays)*l.Weight
}

// LookbookDigestEngine runs the lookbook digest steps in order and keeps a trace of each.
type LookbookDigestEngine struct {
	Steps   []LookbookDigestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookDigestEngine) Price(item *LookbookDigest) float64 {
	current := item.WeightedVolume()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LookbookDigestEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookDigestEngine) EvaluateAll(items []*LookbookDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLookbookDigestEngine(flagsValue *flags.Registry) *LookbookDigestEngine {
	return &LookbookDigestEngine{
		Steps: []LookbookDigestFactor{
			&MinimumLookbookDigestAdjuster{Minimum: 42.7},
			&CategoryLookbookDigestAdjuster{
				Factors: map[string]float64{"east": 1.12, "west": 0.77, "central": 0.73},
			},
			&FlaggedLookbookDigestAdjuster{Flags: flagsValue, Flag: "lookbook-digest-rolling", Percent: -3.3},
			&RoundingLookbookDigestAdjuster{Step: 0.5},
			&LookbookDigestLeadTimeDaysOffsetAdjuster{Weight: 1.55},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 59706.2,
	}
}

// LookbookDigestView how screens and exports show a lookbook digest.
type LookbookDigestView struct {
	Code             string
	Title            string
	PackSize         string
	CategoryText     string
	UnitPriceText    string
	LeadTimeDaysText string
	SequenceText     string
	ListPriceText    string
	Score            string
	SummaryText      string
	EndsAtText       string
	StatusLabel      string
}

func ToLookbookDigestView(item *LookbookDigest) *LookbookDigestView {
	return &LookbookDigestView{
		Code:             text.Truncate(item.Code, 120),
		Title:            item.Title,
		PackSize:         strconv.Itoa(item.PackSize),
		CategoryText:     item.Category,
		UnitPriceText:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		SequenceText:     strconv.Itoa(item.Sequence),
		ListPriceText:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Score:            strconv.FormatFloat(item.Score, 'f', 2, 64),
		SummaryText:      item.Summary,
		EndsAtText:       strconv.Itoa(item.EndsAt),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToLookbookDigestViews(items []*LookbookDigest) []*LookbookDigestView {
	views := []*LookbookDigestView{}
	for _, item := range items {
		views = append(views, ToLookbookDigestView(item))
	}
	return views
}

func SumLookbookDigestView(view *LookbookDigestView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedPackSize) + parsedUnitPrice + float64(parsedLeadTimeDays), nil
}

func LookbookDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// NormalizeLookbookDigestCode puts a lookbook digest code in its canonical LD- form.
func NormalizeLookbookDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LD-") {
		return clean
	}
	return fmt.Sprintf("LD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func LookbookDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func LookbookDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.79
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
