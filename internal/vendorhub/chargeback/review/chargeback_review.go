// Package review holds the chargeback review records of vendorhub's chargeback work, and the rules, stores,
// and calculations around them.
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

// ChargebackReviewStatus where a chargeback review is in its life cycle.
type ChargebackReviewStatus string

const (
	ChargebackReviewStatusDraft     ChargebackReviewStatus = "draft"
	ChargebackReviewStatusPending   ChargebackReviewStatus = "pending"
	ChargebackReviewStatusActive    ChargebackReviewStatus = "active"
	ChargebackReviewStatusSuspended ChargebackReviewStatus = "suspended"
	ChargebackReviewStatusClosed    ChargebackReviewStatus = "closed"
)

// ChargebackReview is the record of a chargeback review and its current status.
type ChargebackReview struct {
	Code         string
	Label        string
	ReorderPoint int
	Rate         float64
	Name         string
	Aisle        string
	Retries      int
	Status       ChargebackReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackReview) IsTerminal() bool {
	switch c.Status {
	case ChargebackReviewStatusClosed:
		return true
	}
	return false
}

func (c *ChargebackReview) CanMoveTo(next ChargebackReviewStatus) bool {
	switch c.Status {
	case ChargebackReviewStatusDraft:
		switch next {
		case ChargebackReviewStatusPending, ChargebackReviewStatusSuspended:
			return true
		}
		return false
	case ChargebackReviewStatusPending:
		return next == ChargebackReviewStatusActive || next == ChargebackReviewStatusSuspended
	case ChargebackReviewStatusActive:
		return next == ChargebackReviewStatusSuspended || next == ChargebackReviewStatusClosed
	case ChargebackReviewStatusSuspended:
		return next == ChargebackReviewStatusClosed
	}
	return false
}

func (c *ChargebackReview) MoveTo(next ChargebackReviewStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback review %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackReview) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "chargeback review", c.Code)
}

func (c *ChargebackReview) EffectiveValue() float64 {
	return math.Round((float64(c.Retries)+float64(c.ReorderPoint))*100) / 100
}

func (c *ChargebackReview) Copy() *ChargebackReview {
	return &ChargebackReview{
		Code:         c.Code,
		Label:        c.Label,
		ReorderPoint: c.ReorderPoint,
		Rate:         c.Rate,
		Name:         c.Name,
		Aisle:        c.Aisle,
		Retries:      c.Retries,
		Status:       c.Status,
	}
}

func (c *ChargebackReview) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewChargebackReview starts a chargeback review in status draft.
func NewChargebackReview(code string, label string) *ChargebackReview {
	return &ChargebackReview{
		Code:         code,
		Label:        label,
		ReorderPoint: 0,
		Rate:         0.0,
		Name:         "",
		Aisle:        "",
		Retries:      0,
		Status:       ChargebackReviewStatusDraft,
	}
}

// ChargebackReviewRule is a rule a chargeback review must pass. Check returns its problems, or none.
type ChargebackReviewRule interface {
	Check(item *ChargebackReview) []string
}

type ChargebackReviewRateRangeRule struct {
	Min float64
	Max float64
}

var _ ChargebackReviewRule = (*ChargebackReviewRateRangeRule)(nil)

func (c *ChargebackReviewRateRangeRule) Check(item *ChargebackReview) []string {
	value := item.Rate
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ChargebackReviewLabelLengthRule struct {
	MaxLength int
}

var _ ChargebackReviewRule = (*ChargebackReviewLabelLengthRule)(nil)

func (c *ChargebackReviewLabelLengthRule) Check(item *ChargebackReview) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackReviewRequiredLabelRule struct {
	Message string
}

var _ ChargebackReviewRule = (*ChargebackReviewRequiredLabelRule)(nil)

func (c *ChargebackReviewRequiredLabelRule) Check(item *ChargebackReview) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackReviewReorderPointRangeRule struct {
	Min int
	Max int
}

var _ ChargebackReviewRule = (*ChargebackReviewReorderPointRangeRule)(nil)

func (c *ChargebackReviewReorderPointRangeRule) Check(item *ChargebackReview) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, c.Max))
	}
	return problems
}

type ChargebackReviewAllowedLabelRule struct {
	Allowed []string
}

var _ ChargebackReviewRule = (*ChargebackReviewAllowedLabelRule)(nil)

func (c *ChargebackReviewAllowedLabelRule) Check(item *ChargebackReview) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is above maximum", item.Label)}
	}
	return []string{}
}

type ChargebackReviewAisleLengthRule struct {
	MaxLength int
}

var _ ChargebackReviewRule = (*ChargebackReviewAisleLengthRule)(nil)

func (c *ChargebackReviewAisleLengthRule) Check(item *ChargebackReview) []string {
	size := len(item.Aisle)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ChargebackReviewValidator runs every rule of a chargeback review.
type ChargebackReviewValidator struct {
	Rules []ChargebackReviewRule
}

func (c *ChargebackReviewValidator) Validate(item *ChargebackReview) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ChargebackReviewValidator) RequireValid(item *ChargebackReview) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackReviewValidator) ValidateAll(items []*ChargebackReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackReviewValidator() *ChargebackReviewValidator {
	return &ChargebackReviewValidator{
		Rules: []ChargebackReviewRule{
			&ChargebackReviewRateRangeRule{Min: 4.3, Max: 433.7},
			&ChargebackReviewLabelLengthRule{MaxLength: 1000},
			&ChargebackReviewRequiredLabelRule{Message: "chargeback review needs a value"},
			&ChargebackReviewReorderPointRangeRule{Min: 80, Max: 3600},
			&ChargebackReviewAllowedLabelRule{Allowed: []string{"legacy"}},
			&ChargebackReviewAisleLengthRule{MaxLength: 16},
		},
	}
}

// ChargebackReviewStore keeps chargeback reviews by code.
type ChargebackReviewStore interface {
	Find(code string) (*ChargebackReview, bool)
	Save(item *ChargebackReview)
	Remove(code string) bool
	List() []*ChargebackReview
}

// MemoryChargebackReviewStore keeps records in memory, in the order they were first saved.
type MemoryChargebackReviewStore struct {
	Items map[string]*ChargebackReview
	Order []string
}

var _ ChargebackReviewStore = (*MemoryChargebackReviewStore)(nil)

func (m *MemoryChargebackReviewStore) Find(code string) (*ChargebackReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackReviewStore) Save(item *ChargebackReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackReviewStore) Remove(code string) bool {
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

func (m *MemoryChargebackReviewStore) List() []*ChargebackReview {
	out := []*ChargebackReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackReviewStore() ChargebackReviewStore {
	return &MemoryChargebackReviewStore{Items: map[string]*ChargebackReview{}, Order: []string{}}
}

// CachedChargebackReviewStore serves reads from a short-lived cache in front of another store.
type CachedChargebackReviewStore struct {
	Inner  ChargebackReviewStore
	Cache  *cache.TTLCache[*ChargebackReview]
	Hits   int
	Misses int
}

var _ ChargebackReviewStore = (*CachedChargebackReviewStore)(nil)

func (c *CachedChargebackReviewStore) Find(code string) (*ChargebackReview, bool) {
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

func (c *CachedChargebackReviewStore) Save(item *ChargebackReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackReviewStore) List() []*ChargebackReview {
	return c.Inner.List()
}

func NewCachedChargebackReviewStore(inner ChargebackReviewStore, ttl int, clockValue clock.Clock) ChargebackReviewStore {
	return &CachedChargebackReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackReview](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackReviewQuery selects chargeback reviews. Empty fields match all.
type ChargebackReviewQuery struct {
	Label    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (c *ChargebackReviewQuery) Matches(item *ChargebackReview) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Rate < c.MinRate {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackReviewQuery) Apply(items []*ChargebackReview) []*ChargebackReview {
	matched := collections.Filter(items, func(candidate *ChargebackReview) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackReviews(store ChargebackReviewStore, query *ChargebackReviewQuery) []*ChargebackReview {
	return query.Apply(store.List())
}

// ChargebackReviewAdjuster is one step of the chargeback review calculation.
type ChargebackReviewAdjuster interface {
	Describe() string
	Adjust(item *ChargebackReview, value float64) float64
}

type ChargebackReviewRateOffsetAdjuster struct {
	Weight float64
}

var _ ChargebackReviewAdjuster = (*ChargebackReviewRateOffsetAdjuster)(nil)

func (c *ChargebackReviewRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", c.Weight)
}

func (c *ChargebackReviewRateOffsetAdjuster) Adjust(item *ChargebackReview, value float64) float64 {
	return value + item.Rate*c.Weight
}

type RoundingChargebackReviewAdjuster struct {
	Step float64
}

var _ ChargebackReviewAdjuster = (*RoundingChargebackReviewAdjuster)(nil)

func (r *RoundingChargebackReviewAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackReviewAdjuster) Adjust(item *ChargebackReview, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelChargebackReviewAdjuster struct {
	Factors map[string]float64
}

var _ ChargebackReviewAdjuster = (*LabelChargebackReviewAdjuster)(nil)

func (l *LabelChargebackReviewAdjuster) Describe() string {
	return "by label"
}

func (l *LabelChargebackReviewAdjuster) Adjust(item *ChargebackReview, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumChargebackReviewAdjuster struct {
	Minimum float64
}

var _ ChargebackReviewAdjuster = (*MinimumChargebackReviewAdjuster)(nil)

func (m *MinimumChargebackReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChargebackReviewAdjuster) Adjust(item *ChargebackReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedChargebackReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChargebackReviewAdjuster = (*FlaggedChargebackReviewAdjuster)(nil)

func (f *FlaggedChargebackReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChargebackReviewAdjuster) Adjust(item *ChargebackReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapChargebackReviewAdjuster struct {
	Cap float64
}

var _ ChargebackReviewAdjuster = (*CapChargebackReviewAdjuster)(nil)

func (c *CapChargebackReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChargebackReviewAdjuster) Adjust(item *ChargebackReview, value float64) float64 {
	return min(value, c.Cap)
}

// ChargebackReviewEngine runs the chargeback review steps in order and keeps a trace of each.
type ChargebackReviewEngine struct {
	Steps   []ChargebackReviewAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackReviewEngine) Price(item *ChargebackReview) float64 {
	current := item.EffectiveValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *ChargebackReviewEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackReviewEngine) EvaluateAll(items []*ChargebackReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultChargebackReviewEngine(flagsValue *flags.Registry) *ChargebackReviewEngine {
	return &ChargebackReviewEngine{
		Steps: []ChargebackReviewAdjuster{
			&ChargebackReviewRateOffsetAdjuster{Weight: 1.48},
			&RoundingChargebackReviewAdjuster{Step: 1.0},
			&LabelChargebackReviewAdjuster{Factors: map[string]float64{"north": 0.73, "online": 0.76}},
			&MinimumChargebackReviewAdjuster{Minimum: 4.9},
			&FlaggedChargebackReviewAdjuster{
				Flags:   flagsValue,
				Flag:    "chargeback-review-weighted",
				Percent: -1.5,
			},
			&CapChargebackReviewAdjuster{Cap: 19814.0},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 4662.2,
	}
}

// ChargebackReviewView how screens and exports show a chargeback review.
type ChargebackReviewView struct {
	Code             string
	Label            string
	ReorderPointText string
	Rate             string
	Name             string
	AisleText        string
	RetriesText      string
	StatusLabel      string
}

func ToChargebackReviewView(item *ChargebackReview) *ChargebackReviewView {
	return &ChargebackReviewView{
		Code:             item.Code,
		Label:            text.Truncate(item.Label, 40),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		Rate:             strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Name:             item.Name,
		AisleText:        item.Aisle,
		RetriesText:      strconv.Itoa(item.Retries),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackReviewViews(items []*ChargebackReview) []*ChargebackReviewView {
	views := []*ChargebackReviewView{}
	for _, item := range items {
		views = append(views, ToChargebackReviewView(item))
	}
	return views
}

func SumChargebackReviewView(view *ChargebackReviewView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedReorderPoint) + parsedRate + float64(parsedRetries), nil
}

// ChargebackReviewReport totals of chargeback reviews by label.
type ChargebackReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChargebackReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChargebackReviewReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildChargebackReviewReport(title string, items []*ChargebackReview, clockValue clock.Clock) *ChargebackReviewReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &ChargebackReviewReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeChargebackReviewCode puts a chargeback review code in its canonical CR- form.
func NormalizeChargebackReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CR-") {
		return clean
	}
	return fmt.Sprintf("CR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyChargebackReview names the band a chargeback review score falls in.
func ClassifyChargebackReview(score float64) string {
	if score < 15.4 {
		return "critical"
	}
	if score < 24.8 {
		return "low"
	}
	if score < 41.6 {
		return "elevated"
	}
	if score < 76.0 {
		return "medium"
	}
	return "ok"
}
