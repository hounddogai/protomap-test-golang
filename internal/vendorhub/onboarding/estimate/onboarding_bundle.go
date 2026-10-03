package estimate

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingBundleStatus where a onboarding bundle is in its life cycle.
type OnboardingBundleStatus string

const (
	OnboardingBundleStatusIdle     OnboardingBundleStatus = "idle"
	OnboardingBundleStatusWarming  OnboardingBundleStatus = "warming"
	OnboardingBundleStatusReady    OnboardingBundleStatus = "ready"
	OnboardingBundleStatusDraining OnboardingBundleStatus = "draining"
	OnboardingBundleStatusStopped  OnboardingBundleStatus = "stopped"
)

// OnboardingBundle is the record of a onboarding bundle and its current status.
type OnboardingBundle struct {
	Code        string
	Title       string
	Maximum     float64
	Priority    int
	Description string
	Status      OnboardingBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingBundle) IsTerminal() bool {
	switch o.Status {
	case OnboardingBundleStatusStopped:
		return true
	}
	return false
}

func (o *OnboardingBundle) CanMoveTo(next OnboardingBundleStatus) bool {
	switch o.Status {
	case OnboardingBundleStatusIdle:
		switch next {
		case OnboardingBundleStatusWarming, OnboardingBundleStatusStopped:
			return true
		}
		return false
	case OnboardingBundleStatusWarming:
		switch next {
		case OnboardingBundleStatusDraining:
			return true
		}
		return false
	case OnboardingBundleStatusReady:
		switch next {
		case OnboardingBundleStatusStopped:
			return true
		}
		return false
	case OnboardingBundleStatusDraining:
		switch next {
		case OnboardingBundleStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingBundle) MoveTo(next OnboardingBundleStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding bundle %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OnboardingBundle) Label() string {
	return fmt.Sprintf("%v %v", "onboarding bundle", o.Code)
}

func (o *OnboardingBundle) NetExposure() float64 {
	return math.Round((o.Maximum+float64(o.Priority))*100) / 100
}

func (o *OnboardingBundle) Copy() *OnboardingBundle {
	return &OnboardingBundle{
		Code:        o.Code,
		Title:       o.Title,
		Maximum:     o.Maximum,
		Priority:    o.Priority,
		Description: o.Description,
		Status:      o.Status,
	}
}

func (o *OnboardingBundle) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOnboardingBundle starts a onboarding bundle in status idle.
func NewOnboardingBundle(code string, title string) *OnboardingBundle {
	return &OnboardingBundle{
		Code:        code,
		Title:       title,
		Maximum:     0.0,
		Priority:    0,
		Description: "",
		Status:      OnboardingBundleStatusIdle,
	}
}

// OnboardingBundleStore keeps onboarding bundles by code.
type OnboardingBundleStore interface {
	Find(code string) (*OnboardingBundle, bool)
	Save(item *OnboardingBundle)
	Remove(code string) bool
	List() []*OnboardingBundle
}

// MemoryOnboardingBundleStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingBundleStore struct {
	Items map[string]*OnboardingBundle
	Order []string
}

var _ OnboardingBundleStore = (*MemoryOnboardingBundleStore)(nil)

func (m *MemoryOnboardingBundleStore) Find(code string) (*OnboardingBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingBundleStore) Save(item *OnboardingBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingBundleStore) Remove(code string) bool {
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

func (m *MemoryOnboardingBundleStore) List() []*OnboardingBundle {
	out := []*OnboardingBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingBundleStore() OnboardingBundleStore {
	return &MemoryOnboardingBundleStore{Items: map[string]*OnboardingBundle{}, Order: []string{}}
}

// CachedOnboardingBundleStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingBundleStore struct {
	Inner  OnboardingBundleStore
	Cache  *cache.TTLCache[*OnboardingBundle]
	Hits   int
	Misses int
}

var _ OnboardingBundleStore = (*CachedOnboardingBundleStore)(nil)

func (c *CachedOnboardingBundleStore) Find(code string) (*OnboardingBundle, bool) {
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

func (c *CachedOnboardingBundleStore) Save(item *OnboardingBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingBundleStore) List() []*OnboardingBundle {
	return c.Inner.List()
}

func NewCachedOnboardingBundleStore(inner OnboardingBundleStore, ttl int, clockValue clock.Clock) OnboardingBundleStore {
	return &CachedOnboardingBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingBundle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingBundleQuery selects onboarding bundles. Empty fields match all.
type OnboardingBundleQuery struct {
	Title       string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (o *OnboardingBundleQuery) Matches(item *OnboardingBundle) bool {
	if o.Title != "" && text.Normalize(item.Title) != text.Normalize(o.Title) {
		return false
	}
	if item.Priority < o.MinPriority {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingBundleQuery) Apply(items []*OnboardingBundle) []*OnboardingBundle {
	matched := collections.Filter(items, func(candidate *OnboardingBundle) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingBundles(store OnboardingBundleStore, query *OnboardingBundleQuery) []*OnboardingBundle {
	return query.Apply(store.List())
}

// OnboardingBundleAdjuster is one step of the onboarding bundle calculation.
type OnboardingBundleAdjuster interface {
	Describe() string
	Adjust(item *OnboardingBundle, value float64) float64
}

type FlaggedOnboardingBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OnboardingBundleAdjuster = (*FlaggedOnboardingBundleAdjuster)(nil)

func (f *FlaggedOnboardingBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOnboardingBundleAdjuster) Adjust(item *OnboardingBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredOnboardingBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OnboardingBundleAdjuster = (*TieredOnboardingBundleAdjuster)(nil)

func (toba *TieredOnboardingBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(toba.Bounds))
}

func (toba *TieredOnboardingBundleAdjuster) Adjust(item *OnboardingBundle, value float64) float64 {
	for index := range len(toba.Bounds) {
		if value <= toba.Bounds[index] && index < len(toba.Rates) {
			return value * toba.Rates[index]
		}
	}
	return value
}

type PercentOnboardingBundleAdjuster struct {
	Percent float64
}

var _ OnboardingBundleAdjuster = (*PercentOnboardingBundleAdjuster)(nil)

func (p *PercentOnboardingBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOnboardingBundleAdjuster) Adjust(item *OnboardingBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// OnboardingBundleEngine runs the onboarding bundle steps in order and keeps a trace of each.
type OnboardingBundleEngine struct {
	Steps   []OnboardingBundleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingBundleEngine) Evaluate(item *OnboardingBundle) float64 {
	current := item.NetExposure()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OnboardingBundleEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingBundleEngine) EvaluateAll(items []*OnboardingBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOnboardingBundleEngine(flagsValue *flags.Registry) *OnboardingBundleEngine {
	return &OnboardingBundleEngine{
		Steps: []OnboardingBundleAdjuster{
			&FlaggedOnboardingBundleAdjuster{
				Flags:   flagsValue,
				Flag:    "onboarding-bundle-rolling",
				Percent: -2.0,
			},
			&TieredOnboardingBundleAdjuster{
				Bounds: []float64{937.0, 7934.0, 8303.0},
				Rates:  []float64{0.82, 0.95, 1.01},
			},
			&PercentOnboardingBundleAdjuster{Percent: -14.0},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 82465.9,
	}
}

// OnboardingBundleView how screens and exports show a onboarding bundle.
type OnboardingBundleView struct {
	Code        string
	Title       string
	Maximum     string
	Priority    string
	Description string
	StatusLabel string
}

func ToOnboardingBundleView(item *OnboardingBundle) *OnboardingBundleView {
	return &OnboardingBundleView{
		Code:        item.Code,
		Title:       item.Title,
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Priority:    strconv.Itoa(item.Priority),
		Description: text.Truncate(item.Description, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingBundleViews(items []*OnboardingBundle) []*OnboardingBundleView {
	views := []*OnboardingBundleView{}
	for _, item := range items {
		views = append(views, ToOnboardingBundleView(item))
	}
	return views
}

func SumOnboardingBundleView(view *OnboardingBundleView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return parsedMaximum + float64(parsedPriority), nil
}

func OnboardingBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// NormalizeOnboardingBundleCode puts a onboarding bundle code in its canonical OB- form.
func NormalizeOnboardingBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OB-") {
		return clean
	}
	return fmt.Sprintf("OB-%v", strings.ReplaceAll(clean, " ", "-"))
}
