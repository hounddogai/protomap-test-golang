package bundle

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingSnapshotStatus where a onboarding snapshot is in its life cycle.
type OnboardingSnapshotStatus string

const (
	OnboardingSnapshotStatusDraft     OnboardingSnapshotStatus = "draft"
	OnboardingSnapshotStatusPending   OnboardingSnapshotStatus = "pending"
	OnboardingSnapshotStatusActive    OnboardingSnapshotStatus = "active"
	OnboardingSnapshotStatusSuspended OnboardingSnapshotStatus = "suspended"
	OnboardingSnapshotStatusClosed    OnboardingSnapshotStatus = "closed"
)

// OnboardingSnapshot is a onboarding snapshot. Its code is unique within a tenant.
type OnboardingSnapshot struct {
	Code       string
	Label      string
	Country    string
	Region     string
	Segment    string
	CreatedAt  int
	Version    int
	PackSize   int
	Minimum    float64
	MarginRate float64
	Status     OnboardingSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingSnapshot) IsTerminal() bool {
	switch o.Status {
	case OnboardingSnapshotStatusClosed:
		return true
	}
	return false
}

func (o *OnboardingSnapshot) CanMoveTo(next OnboardingSnapshotStatus) bool {
	switch o.Status {
	case OnboardingSnapshotStatusDraft:
		return next == OnboardingSnapshotStatusClosed
	case OnboardingSnapshotStatusPending:
		switch next {
		case OnboardingSnapshotStatusActive, OnboardingSnapshotStatusSuspended:
			return true
		}
		return false
	case OnboardingSnapshotStatusActive:
		return next == OnboardingSnapshotStatusSuspended || next == OnboardingSnapshotStatusClosed
	case OnboardingSnapshotStatusSuspended:
		switch next {
		case OnboardingSnapshotStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingSnapshot) MoveTo(next OnboardingSnapshotStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding snapshot %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.CreatedAt = int(time.Now().Unix())
	o.Version += 1
	return nil
}

func (o *OnboardingSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Label)
}

func (o *OnboardingSnapshot) AdjustedLoad() float64 {
	return math.Round(float64(o.PackSize)*o.MarginRate*100) / 100
}

func (o *OnboardingSnapshot) Copy() *OnboardingSnapshot {
	return &OnboardingSnapshot{
		Code:       o.Code,
		Label:      o.Label,
		Country:    o.Country,
		Region:     o.Region,
		Segment:    o.Segment,
		CreatedAt:  o.CreatedAt,
		Version:    o.Version,
		PackSize:   o.PackSize,
		Minimum:    o.Minimum,
		MarginRate: o.MarginRate,
		Status:     o.Status,
	}
}

func (o *OnboardingSnapshot) GroupKey() string {
	return text.Normalize(o.Country)
}

// NewOnboardingSnapshot starts a onboarding snapshot in status draft.
func NewOnboardingSnapshot(code string, label string) *OnboardingSnapshot {
	return &OnboardingSnapshot{
		Code:       code,
		Label:      label,
		Country:    "",
		Region:     "",
		Segment:    "",
		CreatedAt:  0,
		Version:    0,
		PackSize:   0,
		Minimum:    0.0,
		MarginRate: 0.0,
		Status:     OnboardingSnapshotStatusDraft,
	}
}

// OnboardingSnapshotRule is a rule a onboarding snapshot must pass. Check returns its problems, or none.
type OnboardingSnapshotRule interface {
	Check(item *OnboardingSnapshot) []string
}

type OnboardingSnapshotPackSizeRangeRule struct {
	Min int
	Max int
}

var _ OnboardingSnapshotRule = (*OnboardingSnapshotPackSizeRangeRule)(nil)

func (o *OnboardingSnapshotPackSizeRangeRule) Check(item *OnboardingSnapshot) []string {
	value := item.PackSize
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OnboardingSnapshotCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ OnboardingSnapshotRule = (*OnboardingSnapshotCreatedAtRangeRule)(nil)

func (o *OnboardingSnapshotCreatedAtRangeRule) Check(item *OnboardingSnapshot) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, o.Max))
	}
	return problems
}

type OnboardingSnapshotVersionRangeRule struct {
	Min int
	Max int
}

var _ OnboardingSnapshotRule = (*OnboardingSnapshotVersionRangeRule)(nil)

func (o *OnboardingSnapshotVersionRangeRule) Check(item *OnboardingSnapshot) []string {
	value := item.Version
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

// OnboardingSnapshotValidator runs every rule of a onboarding snapshot.
type OnboardingSnapshotValidator struct {
	Rules []OnboardingSnapshotRule
}

func (o *OnboardingSnapshotValidator) Validate(item *OnboardingSnapshot) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OnboardingSnapshotValidator) RequireValid(item *OnboardingSnapshot) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingSnapshotValidator) ValidateAll(items []*OnboardingSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingSnapshotValidator() *OnboardingSnapshotValidator {
	return &OnboardingSnapshotValidator{
		Rules: []OnboardingSnapshotRule{
			&OnboardingSnapshotPackSizeRangeRule{Min: 64, Max: 3600},
			&OnboardingSnapshotCreatedAtRangeRule{Min: 64, Max: 1000},
			&OnboardingSnapshotVersionRangeRule{Min: 64, Max: 86400},
		},
	}
}

// OnboardingSnapshotStore keeps onboarding snapshots by code.
type OnboardingSnapshotStore interface {
	Find(code string) (*OnboardingSnapshot, bool)
	Save(item *OnboardingSnapshot)
	Remove(code string) bool
	List() []*OnboardingSnapshot
}

// MemoryOnboardingSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingSnapshotStore struct {
	Items map[string]*OnboardingSnapshot
	Order []string
}

var _ OnboardingSnapshotStore = (*MemoryOnboardingSnapshotStore)(nil)

func (m *MemoryOnboardingSnapshotStore) Find(code string) (*OnboardingSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingSnapshotStore) Save(item *OnboardingSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingSnapshotStore) Remove(code string) bool {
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

func (m *MemoryOnboardingSnapshotStore) List() []*OnboardingSnapshot {
	out := []*OnboardingSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingSnapshotStore() OnboardingSnapshotStore {
	return &MemoryOnboardingSnapshotStore{Items: map[string]*OnboardingSnapshot{}, Order: []string{}}
}

// CachedOnboardingSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingSnapshotStore struct {
	Inner  OnboardingSnapshotStore
	Cache  *cache.TTLCache[*OnboardingSnapshot]
	Hits   int
	Misses int
}

var _ OnboardingSnapshotStore = (*CachedOnboardingSnapshotStore)(nil)

func (c *CachedOnboardingSnapshotStore) Find(code string) (*OnboardingSnapshot, bool) {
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

func (c *CachedOnboardingSnapshotStore) Save(item *OnboardingSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingSnapshotStore) List() []*OnboardingSnapshot {
	return c.Inner.List()
}

func NewCachedOnboardingSnapshotStore(inner OnboardingSnapshotStore, ttl int, clockValue clock.Clock) OnboardingSnapshotStore {
	return &CachedOnboardingSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingSnapshot](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingSnapshotQuery selects onboarding snapshots. Empty fields match all.
type OnboardingSnapshotQuery struct {
	Country    string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (o *OnboardingSnapshotQuery) Matches(item *OnboardingSnapshot) bool {
	if o.Country != "" && text.Normalize(item.Country) != text.Normalize(o.Country) {
		return false
	}
	if item.Minimum < o.MinMinimum {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingSnapshotQuery) Apply(items []*OnboardingSnapshot) []*OnboardingSnapshot {
	matched := collections.Filter(items, func(candidate *OnboardingSnapshot) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingSnapshots(store OnboardingSnapshotStore, query *OnboardingSnapshotQuery) []*OnboardingSnapshot {
	return query.Apply(store.List())
}

// OnboardingSnapshotAdjuster is one step of the onboarding snapshot calculation.
type OnboardingSnapshotAdjuster interface {
	Describe() string
	Adjust(item *OnboardingSnapshot, value float64) float64
}

type MinimumOnboardingSnapshotAdjuster struct {
	Minimum float64
}

var _ OnboardingSnapshotAdjuster = (*MinimumOnboardingSnapshotAdjuster)(nil)

func (m *MinimumOnboardingSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOnboardingSnapshotAdjuster) Adjust(item *OnboardingSnapshot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredOnboardingSnapshotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OnboardingSnapshotAdjuster = (*TieredOnboardingSnapshotAdjuster)(nil)

func (tosa *TieredOnboardingSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tosa.Bounds))
}

func (tosa *TieredOnboardingSnapshotAdjuster) Adjust(item *OnboardingSnapshot, value float64) float64 {
	for index := range len(tosa.Bounds) {
		if value <= tosa.Bounds[index] && index < len(tosa.Rates) {
			return value * tosa.Rates[index]
		}
	}
	return value
}

type CapOnboardingSnapshotAdjuster struct {
	Cap float64
}

var _ OnboardingSnapshotAdjuster = (*CapOnboardingSnapshotAdjuster)(nil)

func (c *CapOnboardingSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOnboardingSnapshotAdjuster) Adjust(item *OnboardingSnapshot, value float64) float64 {
	return min(value, c.Cap)
}

type OnboardingSnapshotMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ OnboardingSnapshotAdjuster = (*OnboardingSnapshotMarginRateOffsetAdjuster)(nil)

func (o *OnboardingSnapshotMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", o.Weight)
}

func (o *OnboardingSnapshotMarginRateOffsetAdjuster) Adjust(item *OnboardingSnapshot, value float64) float64 {
	return value + item.MarginRate*o.Weight
}

// OnboardingSnapshotEngine runs the onboarding snapshot steps in order and keeps a trace of each.
type OnboardingSnapshotEngine struct {
	Steps   []OnboardingSnapshotAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingSnapshotEngine) Evaluate(item *OnboardingSnapshot) float64 {
	current := item.AdjustedLoad()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OnboardingSnapshotEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingSnapshotEngine) EvaluateAll(items []*OnboardingSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOnboardingSnapshotEngine() *OnboardingSnapshotEngine {
	return &OnboardingSnapshotEngine{
		Steps: []OnboardingSnapshotAdjuster{
			&MinimumOnboardingSnapshotAdjuster{Minimum: 31.9},
			&TieredOnboardingSnapshotAdjuster{
				Bounds: []float64{1015.0, 1384.0, 5474.0},
				Rates:  []float64{1.12, 0.88, 0.99},
			},
			&CapOnboardingSnapshotAdjuster{Cap: 3791.0},
			&OnboardingSnapshotMarginRateOffsetAdjuster{Weight: 1.5},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 64537.6,
	}
}

// OnboardingSnapshotView how screens and exports show a onboarding snapshot.
type OnboardingSnapshotView struct {
	Code        string
	Label       string
	Country     string
	Region      string
	Segment     string
	CreatedAt   string
	Version     string
	PackSize    string
	MinimumText string
	MarginRate  string
	StatusLabel string
}

func ToOnboardingSnapshotView(item *OnboardingSnapshot) *OnboardingSnapshotView {
	return &OnboardingSnapshotView{
		Code:        item.Code,
		Label:       item.Label,
		Country:     item.Country,
		Region:      text.Truncate(item.Region, 40),
		Segment:     item.Segment,
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Version:     strconv.Itoa(item.Version),
		PackSize:    strconv.Itoa(item.PackSize),
		MinimumText: strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingSnapshotViews(items []*OnboardingSnapshot) []*OnboardingSnapshotView {
	views := []*OnboardingSnapshotView{}
	for _, item := range items {
		views = append(views, ToOnboardingSnapshotView(item))
	}
	return views
}

func SumOnboardingSnapshotView(view *OnboardingSnapshotView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedCreatedAt) + float64(parsedVersion) + float64(parsedPackSize), nil
}

func OnboardingSnapshotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// NormalizeOnboardingSnapshotCode puts a onboarding snapshot code in its canonical OS- form.
func NormalizeOnboardingSnapshotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OS-") {
		return clean
	}
	return fmt.Sprintf("OS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// OnboardingSnapshotBudgetFit counts how many amounts fit in a budget of 29526.0, in order.
func OnboardingSnapshotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 29526.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
