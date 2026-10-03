// Package exception holds the adaptive catalog feed exception records of vendorhub's catalog feed work, and
// the rules, stores, and calculations around them.
package exception

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveCatalogFeedExceptionStatus where a adaptive catalog feed exception is in its life cycle.
type AdaptiveCatalogFeedExceptionStatus string

const (
	AdaptiveCatalogFeedExceptionStatusDraft     AdaptiveCatalogFeedExceptionStatus = "draft"
	AdaptiveCatalogFeedExceptionStatusPending   AdaptiveCatalogFeedExceptionStatus = "pending"
	AdaptiveCatalogFeedExceptionStatusActive    AdaptiveCatalogFeedExceptionStatus = "active"
	AdaptiveCatalogFeedExceptionStatusSuspended AdaptiveCatalogFeedExceptionStatus = "suspended"
	AdaptiveCatalogFeedExceptionStatusClosed    AdaptiveCatalogFeedExceptionStatus = "closed"
)

// AdaptiveCatalogFeedException is the record of a adaptive catalog feed exception and its current status.
type AdaptiveCatalogFeedException struct {
	Code         string
	Title        string
	WindowDays   int
	GraceDays    int
	Region       string
	ReorderPoint int
	Status       AdaptiveCatalogFeedExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveCatalogFeedException) IsTerminal() bool {
	switch a.Status {
	case AdaptiveCatalogFeedExceptionStatusClosed:
		return true
	}
	return false
}

func (a *AdaptiveCatalogFeedException) CanMoveTo(next AdaptiveCatalogFeedExceptionStatus) bool {
	switch a.Status {
	case AdaptiveCatalogFeedExceptionStatusDraft:
		switch next {
		case AdaptiveCatalogFeedExceptionStatusSuspended:
			return true
		}
		return false
	case AdaptiveCatalogFeedExceptionStatusPending:
		return next == AdaptiveCatalogFeedExceptionStatusClosed
	case AdaptiveCatalogFeedExceptionStatusActive:
		switch next {
		case AdaptiveCatalogFeedExceptionStatusSuspended, AdaptiveCatalogFeedExceptionStatusClosed:
			return true
		}
		return false
	case AdaptiveCatalogFeedExceptionStatusSuspended:
		return next == AdaptiveCatalogFeedExceptionStatusClosed
	}
	return false
}

func (a *AdaptiveCatalogFeedException) MoveTo(next AdaptiveCatalogFeedExceptionStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive catalog feed exception %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveCatalogFeedException) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Title)
}

func (a *AdaptiveCatalogFeedException) EffectiveValue() float64 {
	return math.Round((float64(a.WindowDays)-float64(a.GraceDays))*100) / 100
}

func (a *AdaptiveCatalogFeedException) Copy() *AdaptiveCatalogFeedException {
	return &AdaptiveCatalogFeedException{
		Code:         a.Code,
		Title:        a.Title,
		WindowDays:   a.WindowDays,
		GraceDays:    a.GraceDays,
		Region:       a.Region,
		ReorderPoint: a.ReorderPoint,
		Status:       a.Status,
	}
}

func (a *AdaptiveCatalogFeedException) GroupKey() string {
	return text.Normalize(a.Region)
}

// NewAdaptiveCatalogFeedException starts a adaptive catalog feed exception in status draft.
func NewAdaptiveCatalogFeedException(code string, title string) *AdaptiveCatalogFeedException {
	return &AdaptiveCatalogFeedException{
		Code:         code,
		Title:        title,
		WindowDays:   0,
		GraceDays:    0,
		Region:       "",
		ReorderPoint: 0,
		Status:       AdaptiveCatalogFeedExceptionStatusDraft,
	}
}

// AdaptiveCatalogFeedExceptionRule is a rule a adaptive catalog feed exception must pass. Check returns its
// problems, or none.
type AdaptiveCatalogFeedExceptionRule interface {
	Check(item *AdaptiveCatalogFeedException) []string
}

type AdaptiveCatalogFeedExceptionRequiredTitleRule struct {
	Message string
}

var _ AdaptiveCatalogFeedExceptionRule = (*AdaptiveCatalogFeedExceptionRequiredTitleRule)(nil)

func (a *AdaptiveCatalogFeedExceptionRequiredTitleRule) Check(item *AdaptiveCatalogFeedException) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveCatalogFeedExceptionAllowedRegionRule struct {
	Allowed []string
}

var _ AdaptiveCatalogFeedExceptionRule = (*AdaptiveCatalogFeedExceptionAllowedRegionRule)(nil)

func (a *AdaptiveCatalogFeedExceptionAllowedRegionRule) Check(item *AdaptiveCatalogFeedException) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is stale", item.Region)}
	}
	return []string{}
}

type AdaptiveCatalogFeedExceptionRegionLengthRule struct {
	MaxLength int
}

var _ AdaptiveCatalogFeedExceptionRule = (*AdaptiveCatalogFeedExceptionRegionLengthRule)(nil)

func (a *AdaptiveCatalogFeedExceptionRegionLengthRule) Check(item *AdaptiveCatalogFeedException) []string {
	size := len(item.Region)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AdaptiveCatalogFeedExceptionValidator runs every rule of a adaptive catalog feed exception.
type AdaptiveCatalogFeedExceptionValidator struct {
	Rules []AdaptiveCatalogFeedExceptionRule
}

func (a *AdaptiveCatalogFeedExceptionValidator) Validate(item *AdaptiveCatalogFeedException) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AdaptiveCatalogFeedExceptionValidator) RequireValid(item *AdaptiveCatalogFeedException) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveCatalogFeedExceptionValidator) ValidateAll(items []*AdaptiveCatalogFeedException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveCatalogFeedExceptionValidator() *AdaptiveCatalogFeedExceptionValidator {
	return &AdaptiveCatalogFeedExceptionValidator{
		Rules: []AdaptiveCatalogFeedExceptionRule{
			&AdaptiveCatalogFeedExceptionRequiredTitleRule{
				Message: "adaptive catalog feed exception needs an entry",
			},
			&AdaptiveCatalogFeedExceptionAllowedRegionRule{Allowed: []string{}},
			&AdaptiveCatalogFeedExceptionRegionLengthRule{MaxLength: 64},
		},
	}
}

// AdaptiveCatalogFeedExceptionStore keeps adaptive catalog feed exceptions by code.
type AdaptiveCatalogFeedExceptionStore interface {
	Find(code string) (*AdaptiveCatalogFeedException, bool)
	Save(item *AdaptiveCatalogFeedException)
	Remove(code string) bool
	List() []*AdaptiveCatalogFeedException
}

// MemoryAdaptiveCatalogFeedExceptionStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveCatalogFeedExceptionStore struct {
	Items map[string]*AdaptiveCatalogFeedException
	Order []string
}

var _ AdaptiveCatalogFeedExceptionStore = (*MemoryAdaptiveCatalogFeedExceptionStore)(nil)

func (m *MemoryAdaptiveCatalogFeedExceptionStore) Find(code string) (*AdaptiveCatalogFeedException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveCatalogFeedExceptionStore) Save(item *AdaptiveCatalogFeedException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveCatalogFeedExceptionStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveCatalogFeedExceptionStore) List() []*AdaptiveCatalogFeedException {
	out := []*AdaptiveCatalogFeedException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveCatalogFeedExceptionStore() AdaptiveCatalogFeedExceptionStore {
	return &MemoryAdaptiveCatalogFeedExceptionStore{
		Items: map[string]*AdaptiveCatalogFeedException{},
		Order: []string{},
	}
}

// CachedAdaptiveCatalogFeedExceptionStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveCatalogFeedExceptionStore struct {
	Inner  AdaptiveCatalogFeedExceptionStore
	Cache  *cache.TTLCache[*AdaptiveCatalogFeedException]
	Hits   int
	Misses int
}

var _ AdaptiveCatalogFeedExceptionStore = (*CachedAdaptiveCatalogFeedExceptionStore)(nil)

func (c *CachedAdaptiveCatalogFeedExceptionStore) Find(code string) (*AdaptiveCatalogFeedException, bool) {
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

func (c *CachedAdaptiveCatalogFeedExceptionStore) Save(item *AdaptiveCatalogFeedException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveCatalogFeedExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveCatalogFeedExceptionStore) List() []*AdaptiveCatalogFeedException {
	return c.Inner.List()
}

func NewCachedAdaptiveCatalogFeedExceptionStore(inner AdaptiveCatalogFeedExceptionStore, ttl int, clockValue clock.Clock) AdaptiveCatalogFeedExceptionStore {
	return &CachedAdaptiveCatalogFeedExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveCatalogFeedException](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveCatalogFeedExceptionQuery selects adaptive catalog feed exceptions. Empty fields match all.
type AdaptiveCatalogFeedExceptionQuery struct {
	Region        string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (a *AdaptiveCatalogFeedExceptionQuery) Matches(item *AdaptiveCatalogFeedException) bool {
	if a.Region != "" && text.Normalize(item.Region) != text.Normalize(a.Region) {
		return false
	}
	if item.WindowDays < a.MinWindowDays {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveCatalogFeedExceptionQuery) Apply(items []*AdaptiveCatalogFeedException) []*AdaptiveCatalogFeedException {
	matched := collections.Filter(items, func(candidate *AdaptiveCatalogFeedException) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveCatalogFeedExceptions(store AdaptiveCatalogFeedExceptionStore, query *AdaptiveCatalogFeedExceptionQuery) []*AdaptiveCatalogFeedException {
	return query.Apply(store.List())
}

// AdaptiveCatalogFeedExceptionAdjuster is one step of the adaptive catalog feed exception calculation.
type AdaptiveCatalogFeedExceptionAdjuster interface {
	Describe() string
	Adjust(item *AdaptiveCatalogFeedException, value float64) float64
}

type MinimumAdaptiveCatalogFeedExceptionAdjuster struct {
	Minimum float64
}

var _ AdaptiveCatalogFeedExceptionAdjuster = (*MinimumAdaptiveCatalogFeedExceptionAdjuster)(nil)

func (m *MinimumAdaptiveCatalogFeedExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAdaptiveCatalogFeedExceptionAdjuster) Adjust(item *AdaptiveCatalogFeedException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentAdaptiveCatalogFeedExceptionAdjuster struct {
	Percent float64
}

var _ AdaptiveCatalogFeedExceptionAdjuster = (*PercentAdaptiveCatalogFeedExceptionAdjuster)(nil)

func (p *PercentAdaptiveCatalogFeedExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAdaptiveCatalogFeedExceptionAdjuster) Adjust(item *AdaptiveCatalogFeedException, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredAdaptiveCatalogFeedExceptionAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AdaptiveCatalogFeedExceptionAdjuster = (*TieredAdaptiveCatalogFeedExceptionAdjuster)(nil)

func (tacfea *TieredAdaptiveCatalogFeedExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tacfea.Bounds))
}

func (tacfea *TieredAdaptiveCatalogFeedExceptionAdjuster) Adjust(item *AdaptiveCatalogFeedException, value float64) float64 {
	for index := range len(tacfea.Bounds) {
		if value <= tacfea.Bounds[index] && index < len(tacfea.Rates) {
			return value * tacfea.Rates[index]
		}
	}
	return value
}

type AdaptiveCatalogFeedExceptionReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ AdaptiveCatalogFeedExceptionAdjuster = (*AdaptiveCatalogFeedExceptionReorderPointOffsetAdjuster)(nil)

func (a *AdaptiveCatalogFeedExceptionReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", a.Weight)
}

func (a *AdaptiveCatalogFeedExceptionReorderPointOffsetAdjuster) Adjust(item *AdaptiveCatalogFeedException, value float64) float64 {
	return value + float64(item.ReorderPoint)*a.Weight
}

type RoundingAdaptiveCatalogFeedExceptionAdjuster struct {
	Step float64
}

var _ AdaptiveCatalogFeedExceptionAdjuster = (*RoundingAdaptiveCatalogFeedExceptionAdjuster)(nil)

func (r *RoundingAdaptiveCatalogFeedExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAdaptiveCatalogFeedExceptionAdjuster) Adjust(item *AdaptiveCatalogFeedException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// AdaptiveCatalogFeedExceptionEngine runs the adaptive catalog feed exception steps in order and keeps a
// trace of each.
type AdaptiveCatalogFeedExceptionEngine struct {
	Steps   []AdaptiveCatalogFeedExceptionAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveCatalogFeedExceptionEngine) Run(item *AdaptiveCatalogFeedException) float64 {
	current := item.EffectiveValue()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptiveCatalogFeedExceptionEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveCatalogFeedExceptionEngine) EvaluateAll(items []*AdaptiveCatalogFeedException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAdaptiveCatalogFeedExceptionEngine() *AdaptiveCatalogFeedExceptionEngine {
	return &AdaptiveCatalogFeedExceptionEngine{
		Steps: []AdaptiveCatalogFeedExceptionAdjuster{
			&MinimumAdaptiveCatalogFeedExceptionAdjuster{Minimum: 10.8},
			&PercentAdaptiveCatalogFeedExceptionAdjuster{Percent: 9.0},
			&TieredAdaptiveCatalogFeedExceptionAdjuster{
				Bounds: []float64{1245.0, 2713.0, 8295.0, 8792.0},
				Rates:  []float64{1.12, 0.94, 1.08, 1.0},
			},
			&AdaptiveCatalogFeedExceptionReorderPointOffsetAdjuster{Weight: 0.57},
			&RoundingAdaptiveCatalogFeedExceptionAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 21072.3,
	}
}

// AdaptiveCatalogFeedExceptionView how screens and exports show a adaptive catalog feed exception.
type AdaptiveCatalogFeedExceptionView struct {
	Code         string
	Title        string
	WindowDays   string
	GraceDays    string
	RegionText   string
	ReorderPoint string
	StatusLabel  string
}

func ToAdaptiveCatalogFeedExceptionView(item *AdaptiveCatalogFeedException) *AdaptiveCatalogFeedExceptionView {
	return &AdaptiveCatalogFeedExceptionView{
		Code:         text.Truncate(item.Code, 64),
		Title:        item.Title,
		WindowDays:   strconv.Itoa(item.WindowDays),
		GraceDays:    strconv.Itoa(item.GraceDays),
		RegionText:   item.Region,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveCatalogFeedExceptionViews(items []*AdaptiveCatalogFeedException) []*AdaptiveCatalogFeedExceptionView {
	views := []*AdaptiveCatalogFeedExceptionView{}
	for _, item := range items {
		views = append(views, ToAdaptiveCatalogFeedExceptionView(item))
	}
	return views
}

func SumAdaptiveCatalogFeedExceptionView(view *AdaptiveCatalogFeedExceptionView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedGraceDays) + float64(parsedReorderPoint), nil
}

// ClassifyAdaptiveCatalogFeedException names the band a adaptive catalog feed exception score falls in.
func ClassifyAdaptiveCatalogFeedException(score float64) string {
	if score < 38.1 {
		return "watch"
	}
	if score < 50.1 {
		return "elevated"
	}
	return "high"
}

func MergeAdaptiveCatalogFeedExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AdaptiveCatalogFeedExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
