package segment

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

// RegionalLocalizationTemplateStatus where a regional localization template is in its life cycle.
type RegionalLocalizationTemplateStatus string

const (
	RegionalLocalizationTemplateStatusDraft     RegionalLocalizationTemplateStatus = "draft"
	RegionalLocalizationTemplateStatusPending   RegionalLocalizationTemplateStatus = "pending"
	RegionalLocalizationTemplateStatusActive    RegionalLocalizationTemplateStatus = "active"
	RegionalLocalizationTemplateStatusSuspended RegionalLocalizationTemplateStatus = "suspended"
	RegionalLocalizationTemplateStatusClosed    RegionalLocalizationTemplateStatus = "closed"
)

// RegionalLocalizationTemplate is one regional localization template, with what the planners need to act on
// it.
type RegionalLocalizationTemplate struct {
	Code            string
	Name            string
	Margin          float64
	Aisle           string
	Pinned          bool
	Title           string
	DiscountRate    float64
	DurationMinutes int
	Weight          float64
	Status          RegionalLocalizationTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalLocalizationTemplate) IsTerminal() bool {
	switch r.Status {
	case RegionalLocalizationTemplateStatusClosed:
		return true
	}
	return false
}

func (r *RegionalLocalizationTemplate) CanMoveTo(next RegionalLocalizationTemplateStatus) bool {
	switch r.Status {
	case RegionalLocalizationTemplateStatusDraft:
		return next == RegionalLocalizationTemplateStatusActive
	case RegionalLocalizationTemplateStatusPending:
		switch next {
		case RegionalLocalizationTemplateStatusActive:
			return true
		}
		return false
	case RegionalLocalizationTemplateStatusActive:
		return next == RegionalLocalizationTemplateStatusSuspended || next == RegionalLocalizationTemplateStatusClosed
	case RegionalLocalizationTemplateStatusSuspended:
		switch next {
		case RegionalLocalizationTemplateStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalLocalizationTemplate) MoveTo(next RegionalLocalizationTemplateStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional localization template %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalLocalizationTemplate) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Name)
}

func (r *RegionalLocalizationTemplate) AdjustedVolume() float64 {
	return math.Round(r.DiscountRate*r.Margin*100) / 100
}

func (r *RegionalLocalizationTemplate) Copy() *RegionalLocalizationTemplate {
	return &RegionalLocalizationTemplate{
		Code:            r.Code,
		Name:            r.Name,
		Margin:          r.Margin,
		Aisle:           r.Aisle,
		Pinned:          r.Pinned,
		Title:           r.Title,
		DiscountRate:    r.DiscountRate,
		DurationMinutes: r.DurationMinutes,
		Weight:          r.Weight,
		Status:          r.Status,
	}
}

func (r *RegionalLocalizationTemplate) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRegionalLocalizationTemplate starts a regional localization template in status draft.
func NewRegionalLocalizationTemplate(code string, name string) *RegionalLocalizationTemplate {
	return &RegionalLocalizationTemplate{
		Code:            code,
		Name:            name,
		Margin:          0.0,
		Aisle:           "",
		Pinned:          false,
		Title:           "",
		DiscountRate:    0.0,
		DurationMinutes: 0,
		Weight:          0.0,
		Status:          RegionalLocalizationTemplateStatusDraft,
	}
}

// RegionalLocalizationTemplateStore keeps regional localization templates by code.
type RegionalLocalizationTemplateStore interface {
	Find(code string) (*RegionalLocalizationTemplate, bool)
	Save(item *RegionalLocalizationTemplate)
	Remove(code string) bool
	List() []*RegionalLocalizationTemplate
}

// MemoryRegionalLocalizationTemplateStore keeps records in memory, in the order they were first saved.
type MemoryRegionalLocalizationTemplateStore struct {
	Items map[string]*RegionalLocalizationTemplate
	Order []string
}

var _ RegionalLocalizationTemplateStore = (*MemoryRegionalLocalizationTemplateStore)(nil)

func (m *MemoryRegionalLocalizationTemplateStore) Find(code string) (*RegionalLocalizationTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalLocalizationTemplateStore) Save(item *RegionalLocalizationTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalLocalizationTemplateStore) Remove(code string) bool {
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

func (m *MemoryRegionalLocalizationTemplateStore) List() []*RegionalLocalizationTemplate {
	out := []*RegionalLocalizationTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalLocalizationTemplateStore() RegionalLocalizationTemplateStore {
	return &MemoryRegionalLocalizationTemplateStore{
		Items: map[string]*RegionalLocalizationTemplate{},
		Order: []string{},
	}
}

// CachedRegionalLocalizationTemplateStore serves reads from a short-lived cache in front of another store.
type CachedRegionalLocalizationTemplateStore struct {
	Inner  RegionalLocalizationTemplateStore
	Cache  *cache.TTLCache[*RegionalLocalizationTemplate]
	Hits   int
	Misses int
}

var _ RegionalLocalizationTemplateStore = (*CachedRegionalLocalizationTemplateStore)(nil)

func (c *CachedRegionalLocalizationTemplateStore) Find(code string) (*RegionalLocalizationTemplate, bool) {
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

func (c *CachedRegionalLocalizationTemplateStore) Save(item *RegionalLocalizationTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalLocalizationTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalLocalizationTemplateStore) List() []*RegionalLocalizationTemplate {
	return c.Inner.List()
}

func NewCachedRegionalLocalizationTemplateStore(inner RegionalLocalizationTemplateStore, ttl int, clockValue clock.Clock) RegionalLocalizationTemplateStore {
	return &CachedRegionalLocalizationTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalLocalizationTemplate](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalLocalizationTemplateQuery selects regional localization templates. Empty fields match all.
type RegionalLocalizationTemplateQuery struct {
	Name               string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (r *RegionalLocalizationTemplateQuery) Matches(item *RegionalLocalizationTemplate) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.DurationMinutes < r.MinDurationMinutes {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalLocalizationTemplateQuery) Apply(items []*RegionalLocalizationTemplate) []*RegionalLocalizationTemplate {
	matched := collections.Filter(items, func(candidate *RegionalLocalizationTemplate) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalLocalizationTemplates(store RegionalLocalizationTemplateStore, query *RegionalLocalizationTemplateQuery) []*RegionalLocalizationTemplate {
	return query.Apply(store.List())
}

// RegionalLocalizationTemplateStep is one step of the regional localization template calculation.
type RegionalLocalizationTemplateStep interface {
	Describe() string
	Adjust(item *RegionalLocalizationTemplate, value float64) float64
}

type PercentRegionalLocalizationTemplateAdjuster struct {
	Percent float64
}

var _ RegionalLocalizationTemplateStep = (*PercentRegionalLocalizationTemplateAdjuster)(nil)

func (p *PercentRegionalLocalizationTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalLocalizationTemplateAdjuster) Adjust(item *RegionalLocalizationTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingRegionalLocalizationTemplateAdjuster struct {
	Step float64
}

var _ RegionalLocalizationTemplateStep = (*RoundingRegionalLocalizationTemplateAdjuster)(nil)

func (r *RoundingRegionalLocalizationTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalLocalizationTemplateAdjuster) Adjust(item *RegionalLocalizationTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapRegionalLocalizationTemplateAdjuster struct {
	Cap float64
}

var _ RegionalLocalizationTemplateStep = (*CapRegionalLocalizationTemplateAdjuster)(nil)

func (c *CapRegionalLocalizationTemplateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalLocalizationTemplateAdjuster) Adjust(item *RegionalLocalizationTemplate, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumRegionalLocalizationTemplateAdjuster struct {
	Minimum float64
}

var _ RegionalLocalizationTemplateStep = (*MinimumRegionalLocalizationTemplateAdjuster)(nil)

func (m *MinimumRegionalLocalizationTemplateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRegionalLocalizationTemplateAdjuster) Adjust(item *RegionalLocalizationTemplate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredRegionalLocalizationTemplateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalLocalizationTemplateStep = (*TieredRegionalLocalizationTemplateAdjuster)(nil)

func (trlta *TieredRegionalLocalizationTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trlta.Bounds))
}

func (trlta *TieredRegionalLocalizationTemplateAdjuster) Adjust(item *RegionalLocalizationTemplate, value float64) float64 {
	for index := range len(trlta.Bounds) {
		if value <= trlta.Bounds[index] && index < len(trlta.Rates) {
			return value * trlta.Rates[index]
		}
	}
	return value
}

// RegionalLocalizationTemplateEngine runs the regional localization template steps in order and keeps a trace
// of each.
type RegionalLocalizationTemplateEngine struct {
	Steps   []RegionalLocalizationTemplateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalLocalizationTemplateEngine) Compute(item *RegionalLocalizationTemplate) float64 {
	current := item.AdjustedVolume()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RegionalLocalizationTemplateEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalLocalizationTemplateEngine) EvaluateAll(items []*RegionalLocalizationTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRegionalLocalizationTemplateEngine() *RegionalLocalizationTemplateEngine {
	return &RegionalLocalizationTemplateEngine{
		Steps: []RegionalLocalizationTemplateStep{
			&PercentRegionalLocalizationTemplateAdjuster{Percent: 24.6},
			&RoundingRegionalLocalizationTemplateAdjuster{Step: 1.0},
			&CapRegionalLocalizationTemplateAdjuster{Cap: 3933.0},
			&MinimumRegionalLocalizationTemplateAdjuster{Minimum: 4.9},
			&TieredRegionalLocalizationTemplateAdjuster{
				Bounds: []float64{2242.0, 2362.0, 7621.0, 9016.0},
				Rates:  []float64{0.86, 1.15, 1.04, 1.14},
			},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 31668.5,
	}
}

// RegionalLocalizationTemplateView how screens and exports show a regional localization template.
type RegionalLocalizationTemplateView struct {
	CodeText            string
	Name                string
	Margin              string
	Aisle               string
	Pinned              string
	Title               string
	DiscountRate        string
	DurationMinutesText string
	WeightText          string
	StatusLabel         string
}

func ToRegionalLocalizationTemplateView(item *RegionalLocalizationTemplate) *RegionalLocalizationTemplateView {
	return &RegionalLocalizationTemplateView{
		CodeText:            item.Code,
		Name:                item.Name,
		Margin:              strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Aisle:               item.Aisle,
		Pinned:              fmt.Sprintf("%v", item.Pinned),
		Title:               text.Truncate(item.Title, 80),
		DiscountRate:        strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		WeightText:          strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalLocalizationTemplateViews(items []*RegionalLocalizationTemplate) []*RegionalLocalizationTemplateView {
	views := []*RegionalLocalizationTemplateView{}
	for _, item := range items {
		views = append(views, ToRegionalLocalizationTemplateView(item))
	}
	return views
}

func SumRegionalLocalizationTemplateView(view *RegionalLocalizationTemplateView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedMargin + parsedDiscountRate + float64(parsedDurationMinutes), nil
}

func RegionalLocalizationTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ClassifyRegionalLocalizationTemplate names the band a regional localization template score falls in.
func ClassifyRegionalLocalizationTemplate(score float64) string {
	if score < 4.1 {
		return "ok"
	}
	if score < 77.7 {
		return "medium"
	}
	return "watch"
}
