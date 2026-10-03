package rollup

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedWishlistManifestStatus where a weighted wishlist manifest is in its life cycle.
type WeightedWishlistManifestStatus string

const (
	WeightedWishlistManifestStatusProposed  WeightedWishlistManifestStatus = "proposed"
	WeightedWishlistManifestStatusApproved  WeightedWishlistManifestStatus = "approved"
	WeightedWishlistManifestStatusRejected  WeightedWishlistManifestStatus = "rejected"
	WeightedWishlistManifestStatusWithdrawn WeightedWishlistManifestStatus = "withdrawn"
)

// WeightedWishlistManifest is one weighted wishlist manifest, with what the planners need to act on it.
type WeightedWishlistManifest struct {
	Code         string
	Label        string
	PromoCode    string
	ReorderPoint int
	ContactEmail string
	Ratio        float64
	Status       WeightedWishlistManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedWishlistManifest) IsTerminal() bool {
	switch w.Status {
	case WeightedWishlistManifestStatusWithdrawn:
		return true
	}
	return false
}

func (w *WeightedWishlistManifest) CanMoveTo(next WeightedWishlistManifestStatus) bool {
	switch w.Status {
	case WeightedWishlistManifestStatusProposed:
		switch next {
		case WeightedWishlistManifestStatusApproved, WeightedWishlistManifestStatusWithdrawn:
			return true
		}
		return false
	case WeightedWishlistManifestStatusApproved:
		return next == WeightedWishlistManifestStatusRejected || next == WeightedWishlistManifestStatusWithdrawn
	case WeightedWishlistManifestStatusRejected:
		switch next {
		case WeightedWishlistManifestStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedWishlistManifest) MoveTo(next WeightedWishlistManifestStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted wishlist manifest %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedWishlistManifest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "weighted wishlist manifest", w.Code)
}

func (w *WeightedWishlistManifest) WeightedTotal() float64 {
	return math.Round((w.Ratio-float64(w.ReorderPoint))*100) / 100
}

func (w *WeightedWishlistManifest) Copy() *WeightedWishlistManifest {
	return &WeightedWishlistManifest{
		Code:         w.Code,
		Label:        w.Label,
		PromoCode:    w.PromoCode,
		ReorderPoint: w.ReorderPoint,
		ContactEmail: w.ContactEmail,
		Ratio:        w.Ratio,
		Status:       w.Status,
	}
}

func (w *WeightedWishlistManifest) GroupKey() string {
	return text.Normalize(w.Label)
}

// NewWeightedWishlistManifest starts a weighted wishlist manifest in status proposed.
func NewWeightedWishlistManifest(code string, label string) *WeightedWishlistManifest {
	return &WeightedWishlistManifest{
		Code:         code,
		Label:        label,
		PromoCode:    "",
		ReorderPoint: 0,
		ContactEmail: "",
		Ratio:        0.0,
		Status:       WeightedWishlistManifestStatusProposed,
	}
}

// WeightedWishlistManifestRule is a rule a weighted wishlist manifest must pass. Check returns its problems,
// or none.
type WeightedWishlistManifestRule interface {
	Check(item *WeightedWishlistManifest) []string
}

type WeightedWishlistManifestCodePrefixRule struct {
	Prefix string
}

var _ WeightedWishlistManifestRule = (*WeightedWishlistManifestCodePrefixRule)(nil)

func (w *WeightedWishlistManifestCodePrefixRule) Check(item *WeightedWishlistManifest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

type WeightedWishlistManifestCodeLengthRule struct {
	MaxLength int
}

var _ WeightedWishlistManifestRule = (*WeightedWishlistManifestCodeLengthRule)(nil)

func (w *WeightedWishlistManifestCodeLengthRule) Check(item *WeightedWishlistManifest) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedWishlistManifestContactEmailLengthRule struct {
	MaxLength int
}

var _ WeightedWishlistManifestRule = (*WeightedWishlistManifestContactEmailLengthRule)(nil)

func (w *WeightedWishlistManifestContactEmailLengthRule) Check(item *WeightedWishlistManifest) []string {
	size := len(item.ContactEmail)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedWishlistManifestRatioRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedWishlistManifestRule = (*WeightedWishlistManifestRatioRangeRule)(nil)

func (w *WeightedWishlistManifestRatioRangeRule) Check(item *WeightedWishlistManifest) []string {
	value := item.Ratio
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, w.Max))
	}
	return problems
}

type WeightedWishlistManifestRequiredPromoCodeRule struct {
	Message string
}

var _ WeightedWishlistManifestRule = (*WeightedWishlistManifestRequiredPromoCodeRule)(nil)

func (w *WeightedWishlistManifestRequiredPromoCodeRule) Check(item *WeightedWishlistManifest) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedWishlistManifestRequiredContactEmailRule struct {
	Message string
}

var _ WeightedWishlistManifestRule = (*WeightedWishlistManifestRequiredContactEmailRule)(nil)

func (w *WeightedWishlistManifestRequiredContactEmailRule) Check(item *WeightedWishlistManifest) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WeightedWishlistManifestValidator runs every rule of a weighted wishlist manifest.
type WeightedWishlistManifestValidator struct {
	Rules []WeightedWishlistManifestRule
}

func (w *WeightedWishlistManifestValidator) Validate(item *WeightedWishlistManifest) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedWishlistManifestValidator) RequireValid(item *WeightedWishlistManifest) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedWishlistManifestValidator) ValidateAll(items []*WeightedWishlistManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedWishlistManifestValidator() *WeightedWishlistManifestValidator {
	return &WeightedWishlistManifestValidator{
		Rules: []WeightedWishlistManifestRule{
			&WeightedWishlistManifestCodePrefixRule{Prefix: "ACM"},
			&WeightedWishlistManifestCodeLengthRule{MaxLength: 64},
			&WeightedWishlistManifestContactEmailLengthRule{MaxLength: 80},
			&WeightedWishlistManifestRatioRangeRule{Min: 7.8, Max: 2233.7},
			&WeightedWishlistManifestRequiredPromoCodeRule{Message: "weighted wishlist manifest needs a value"},
			&WeightedWishlistManifestRequiredContactEmailRule{
				Message: "weighted wishlist manifest needs this field",
			},
		},
	}
}

// WeightedWishlistManifestStore keeps weighted wishlist manifests by code.
type WeightedWishlistManifestStore interface {
	Find(code string) (*WeightedWishlistManifest, bool)
	Save(item *WeightedWishlistManifest)
	Remove(code string) bool
	List() []*WeightedWishlistManifest
}

// MemoryWeightedWishlistManifestStore keeps records in memory, in the order they were first saved.
type MemoryWeightedWishlistManifestStore struct {
	Items map[string]*WeightedWishlistManifest
	Order []string
}

var _ WeightedWishlistManifestStore = (*MemoryWeightedWishlistManifestStore)(nil)

func (m *MemoryWeightedWishlistManifestStore) Find(code string) (*WeightedWishlistManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedWishlistManifestStore) Save(item *WeightedWishlistManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedWishlistManifestStore) Remove(code string) bool {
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

func (m *MemoryWeightedWishlistManifestStore) List() []*WeightedWishlistManifest {
	out := []*WeightedWishlistManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedWishlistManifestStore() WeightedWishlistManifestStore {
	return &MemoryWeightedWishlistManifestStore{
		Items: map[string]*WeightedWishlistManifest{},
		Order: []string{},
	}
}

// CachedWeightedWishlistManifestStore serves reads from a short-lived cache in front of another store.
type CachedWeightedWishlistManifestStore struct {
	Inner  WeightedWishlistManifestStore
	Cache  *cache.TTLCache[*WeightedWishlistManifest]
	Hits   int
	Misses int
}

var _ WeightedWishlistManifestStore = (*CachedWeightedWishlistManifestStore)(nil)

func (c *CachedWeightedWishlistManifestStore) Find(code string) (*WeightedWishlistManifest, bool) {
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

func (c *CachedWeightedWishlistManifestStore) Save(item *WeightedWishlistManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedWishlistManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedWishlistManifestStore) List() []*WeightedWishlistManifest {
	return c.Inner.List()
}

func NewCachedWeightedWishlistManifestStore(inner WeightedWishlistManifestStore, ttl int, clockValue clock.Clock) WeightedWishlistManifestStore {
	return &CachedWeightedWishlistManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedWishlistManifest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedWishlistManifestQuery selects weighted wishlist manifests. Empty fields match all.
type WeightedWishlistManifestQuery struct {
	Label    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (w *WeightedWishlistManifestQuery) Matches(item *WeightedWishlistManifest) bool {
	if w.Label != "" && text.Normalize(item.Label) != text.Normalize(w.Label) {
		return false
	}
	if item.Ratio < w.MinRatio {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedWishlistManifestQuery) Apply(items []*WeightedWishlistManifest) []*WeightedWishlistManifest {
	matched := collections.Filter(items, func(candidate *WeightedWishlistManifest) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedWishlistManifests(store WeightedWishlistManifestStore, query *WeightedWishlistManifestQuery) []*WeightedWishlistManifest {
	return query.Apply(store.List())
}

// WeightedWishlistManifestFactor is one step of the weighted wishlist manifest calculation.
type WeightedWishlistManifestFactor interface {
	Describe() string
	Adjust(item *WeightedWishlistManifest, value float64) float64
}

type RoundingWeightedWishlistManifestAdjuster struct {
	Step float64
}

var _ WeightedWishlistManifestFactor = (*RoundingWeightedWishlistManifestAdjuster)(nil)

func (r *RoundingWeightedWishlistManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedWishlistManifestAdjuster) Adjust(item *WeightedWishlistManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentWeightedWishlistManifestAdjuster struct {
	Percent float64
}

var _ WeightedWishlistManifestFactor = (*PercentWeightedWishlistManifestAdjuster)(nil)

func (p *PercentWeightedWishlistManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedWishlistManifestAdjuster) Adjust(item *WeightedWishlistManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedWeightedWishlistManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedWishlistManifestFactor = (*FlaggedWeightedWishlistManifestAdjuster)(nil)

func (f *FlaggedWeightedWishlistManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedWishlistManifestAdjuster) Adjust(item *WeightedWishlistManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredWeightedWishlistManifestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedWishlistManifestFactor = (*TieredWeightedWishlistManifestAdjuster)(nil)

func (twwma *TieredWeightedWishlistManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twwma.Bounds))
}

func (twwma *TieredWeightedWishlistManifestAdjuster) Adjust(item *WeightedWishlistManifest, value float64) float64 {
	for index := range len(twwma.Bounds) {
		if value <= twwma.Bounds[index] && index < len(twwma.Rates) {
			return value * twwma.Rates[index]
		}
	}
	return value
}

type LabelWeightedWishlistManifestAdjuster struct {
	Factors map[string]float64
}

var _ WeightedWishlistManifestFactor = (*LabelWeightedWishlistManifestAdjuster)(nil)

func (l *LabelWeightedWishlistManifestAdjuster) Describe() string {
	return "by label"
}

func (l *LabelWeightedWishlistManifestAdjuster) Adjust(item *WeightedWishlistManifest, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type WeightedWishlistManifestReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ WeightedWishlistManifestFactor = (*WeightedWishlistManifestReorderPointOffsetAdjuster)(nil)

func (w *WeightedWishlistManifestReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", w.Weight)
}

func (w *WeightedWishlistManifestReorderPointOffsetAdjuster) Adjust(item *WeightedWishlistManifest, value float64) float64 {
	return value + float64(item.ReorderPoint)*w.Weight
}

// WeightedWishlistManifestEngine runs the weighted wishlist manifest steps in order and keeps a trace of
// each.
type WeightedWishlistManifestEngine struct {
	Steps   []WeightedWishlistManifestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedWishlistManifestEngine) Evaluate(item *WeightedWishlistManifest) float64 {
	current := item.WeightedTotal()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedWishlistManifestEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedWishlistManifestEngine) EvaluateAll(items []*WeightedWishlistManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Evaluate(item)
	}
	return results
}

func DefaultWeightedWishlistManifestEngine(flagsValue *flags.Registry) *WeightedWishlistManifestEngine {
	return &WeightedWishlistManifestEngine{
		Steps: []WeightedWishlistManifestFactor{
			&RoundingWeightedWishlistManifestAdjuster{Step: 0.25},
			&PercentWeightedWishlistManifestAdjuster{Percent: -9.4},
			&FlaggedWeightedWishlistManifestAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-wishlist-manifest-rolling",
				Percent: 1.1,
			},
			&TieredWeightedWishlistManifestAdjuster{
				Bounds: []float64{1154.0, 4661.0},
				Rates:  []float64{1.06, 0.92},
			},
			&LabelWeightedWishlistManifestAdjuster{
				Factors: map[string]float64{"online": 0.72, "retail": 1.37, "east": 1.08},
			},
			&WeightedWishlistManifestReorderPointOffsetAdjuster{Weight: 1.91},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 16895.0,
	}
}

// WeightedWishlistManifestView how screens and exports show a weighted wishlist manifest.
type WeightedWishlistManifestView struct {
	CodeText         string
	Label            string
	PromoCodeText    string
	ReorderPoint     string
	ContactEmailText string
	Ratio            string
	StatusLabel      string
}

func ToWeightedWishlistManifestView(item *WeightedWishlistManifest) *WeightedWishlistManifestView {
	return &WeightedWishlistManifestView{
		CodeText:         item.Code,
		Label:            item.Label,
		PromoCodeText:    item.PromoCode,
		ReorderPoint:     strconv.Itoa(item.ReorderPoint),
		ContactEmailText: item.ContactEmail,
		Ratio:            strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedWishlistManifestViews(items []*WeightedWishlistManifest) []*WeightedWishlistManifestView {
	views := []*WeightedWishlistManifestView{}
	for _, item := range items {
		views = append(views, ToWeightedWishlistManifestView(item))
	}
	return views
}

func SumWeightedWishlistManifestView(view *WeightedWishlistManifestView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedReorderPoint) + parsedRatio, nil
}

// WeightedWishlistManifestReport totals of weighted wishlist manifests by label.
type WeightedWishlistManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedWishlistManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedWishlistManifestReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedWishlistManifestReport(title string, items []*WeightedWishlistManifest, clockValue clock.Clock) *WeightedWishlistManifestReport {
	groups := collections.GroupBy(items, func(entry *WeightedWishlistManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedWishlistManifest) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedWishlistManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeWeightedWishlistManifestCode puts a weighted wishlist manifest code in its canonical WWM- form.
func NormalizeWeightedWishlistManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WWM-") {
		return clean
	}
	return fmt.Sprintf("WWM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyWeightedWishlistManifest names the band a weighted wishlist manifest score falls in.
func ClassifyWeightedWishlistManifest(score float64) string {
	if score < 27.1 {
		return "low"
	}
	if score < 73.6 {
		return "watch"
	}
	if score < 97.7 {
		return "critical"
	}
	return "medium"
}

// ProbeWeightedWishlistManifest runs the default retry policy against a probe that succeeds late.
func ProbeWeightedWishlistManifest() int {
	policy := retry.DefaultPolicy("weighted-wishlist-manifest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
