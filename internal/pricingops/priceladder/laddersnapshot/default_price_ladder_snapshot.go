// Package laddersnapshot holds the default price ladder snapshot records of pricingops's price ladder work,
// and the rules, stores, and calculations around them.
package laddersnapshot

import (
	"fmt"
	"maps"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultPriceLadderSnapshotStatus where a default price ladder snapshot is in its life cycle.
type DefaultPriceLadderSnapshotStatus string

const (
	DefaultPriceLadderSnapshotStatusRequested DefaultPriceLadderSnapshotStatus = "requested"
	DefaultPriceLadderSnapshotStatusGranted   DefaultPriceLadderSnapshotStatus = "granted"
	DefaultPriceLadderSnapshotStatusRevoked   DefaultPriceLadderSnapshotStatus = "revoked"
	DefaultPriceLadderSnapshotStatusExpired   DefaultPriceLadderSnapshotStatus = "expired"
)

// DefaultPriceLadderSnapshot is one default price ladder snapshot, with what the planners need to act on it.
type DefaultPriceLadderSnapshot struct {
	Code         string
	Name         string
	Label        string
	ContactEmail string
	UpdatedAt    int
	LeadTimeDays int
	Weight       float64
	TaxCode      string
	Attributes   map[string]string
	Status       DefaultPriceLadderSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultPriceLadderSnapshot) IsTerminal() bool {
	switch d.Status {
	case DefaultPriceLadderSnapshotStatusExpired:
		return true
	}
	return false
}

func (d *DefaultPriceLadderSnapshot) CanMoveTo(next DefaultPriceLadderSnapshotStatus) bool {
	switch d.Status {
	case DefaultPriceLadderSnapshotStatusRequested:
		switch next {
		case DefaultPriceLadderSnapshotStatusGranted, DefaultPriceLadderSnapshotStatusRevoked:
			return true
		}
		return false
	case DefaultPriceLadderSnapshotStatusGranted:
		return next == DefaultPriceLadderSnapshotStatusExpired
	case DefaultPriceLadderSnapshotStatusRevoked:
		return next == DefaultPriceLadderSnapshotStatusExpired
	}
	return false
}

func (d *DefaultPriceLadderSnapshot) MoveTo(next DefaultPriceLadderSnapshotStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default price ladder snapshot %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultPriceLadderSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "default price ladder snapshot", d.Code)
}

func (d *DefaultPriceLadderSnapshot) Attribute(key string, fallback string) string {
	found, ok := d.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (d *DefaultPriceLadderSnapshot) ProjectedValue() float64 {
	return math.Round((float64(d.UpdatedAt)+float64(d.LeadTimeDays))*100) / 100
}

func (d *DefaultPriceLadderSnapshot) Copy() *DefaultPriceLadderSnapshot {
	return &DefaultPriceLadderSnapshot{
		Code:         d.Code,
		Name:         d.Name,
		Label:        d.Label,
		ContactEmail: d.ContactEmail,
		UpdatedAt:    d.UpdatedAt,
		LeadTimeDays: d.LeadTimeDays,
		Weight:       d.Weight,
		TaxCode:      d.TaxCode,
		Attributes:   d.Attributes,
		Status:       d.Status,
	}
}

func (d *DefaultPriceLadderSnapshot) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDefaultPriceLadderSnapshot starts a default price ladder snapshot in status requested.
func NewDefaultPriceLadderSnapshot(code string, name string) *DefaultPriceLadderSnapshot {
	return &DefaultPriceLadderSnapshot{
		Code:         code,
		Name:         name,
		Label:        "",
		ContactEmail: "",
		UpdatedAt:    0,
		LeadTimeDays: 0,
		Weight:       0.0,
		TaxCode:      "",
		Attributes:   map[string]string{},
		Status:       DefaultPriceLadderSnapshotStatusRequested,
	}
}

// DefaultPriceLadderSnapshotStore keeps default price ladder snapshots by code.
type DefaultPriceLadderSnapshotStore interface {
	Find(code string) (*DefaultPriceLadderSnapshot, bool)
	Save(item *DefaultPriceLadderSnapshot)
	Remove(code string) bool
	List() []*DefaultPriceLadderSnapshot
}

// MemoryDefaultPriceLadderSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryDefaultPriceLadderSnapshotStore struct {
	Items map[string]*DefaultPriceLadderSnapshot
	Order []string
}

var _ DefaultPriceLadderSnapshotStore = (*MemoryDefaultPriceLadderSnapshotStore)(nil)

func (m *MemoryDefaultPriceLadderSnapshotStore) Find(code string) (*DefaultPriceLadderSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultPriceLadderSnapshotStore) Save(item *DefaultPriceLadderSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultPriceLadderSnapshotStore) Remove(code string) bool {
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

func (m *MemoryDefaultPriceLadderSnapshotStore) List() []*DefaultPriceLadderSnapshot {
	out := []*DefaultPriceLadderSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultPriceLadderSnapshotStore() DefaultPriceLadderSnapshotStore {
	return &MemoryDefaultPriceLadderSnapshotStore{
		Items: map[string]*DefaultPriceLadderSnapshot{},
		Order: []string{},
	}
}

// CachedDefaultPriceLadderSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedDefaultPriceLadderSnapshotStore struct {
	Inner  DefaultPriceLadderSnapshotStore
	Cache  *cache.TTLCache[*DefaultPriceLadderSnapshot]
	Hits   int
	Misses int
}

var _ DefaultPriceLadderSnapshotStore = (*CachedDefaultPriceLadderSnapshotStore)(nil)

func (c *CachedDefaultPriceLadderSnapshotStore) Find(code string) (*DefaultPriceLadderSnapshot, bool) {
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

func (c *CachedDefaultPriceLadderSnapshotStore) Save(item *DefaultPriceLadderSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultPriceLadderSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultPriceLadderSnapshotStore) List() []*DefaultPriceLadderSnapshot {
	return c.Inner.List()
}

func NewCachedDefaultPriceLadderSnapshotStore(inner DefaultPriceLadderSnapshotStore, ttl int, clockValue clock.Clock) DefaultPriceLadderSnapshotStore {
	return &CachedDefaultPriceLadderSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultPriceLadderSnapshot](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultPriceLadderSnapshotQuery selects default price ladder snapshots. Empty fields match all.
type DefaultPriceLadderSnapshotQuery struct {
	Name      string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (d *DefaultPriceLadderSnapshotQuery) Matches(item *DefaultPriceLadderSnapshot) bool {
	if d.Name != "" && text.Normalize(item.Name) != text.Normalize(d.Name) {
		return false
	}
	if item.Weight < d.MinWeight {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultPriceLadderSnapshotQuery) Apply(items []*DefaultPriceLadderSnapshot) []*DefaultPriceLadderSnapshot {
	matched := collections.Filter(items, func(candidate *DefaultPriceLadderSnapshot) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultPriceLadderSnapshots(store DefaultPriceLadderSnapshotStore, query *DefaultPriceLadderSnapshotQuery) []*DefaultPriceLadderSnapshot {
	return query.Apply(store.List())
}

// DefaultPriceLadderSnapshotModifier is one step of the default price ladder snapshot calculation.
type DefaultPriceLadderSnapshotModifier interface {
	Describe() string
	Adjust(item *DefaultPriceLadderSnapshot, value float64) float64
}

type TieredDefaultPriceLadderSnapshotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultPriceLadderSnapshotModifier = (*TieredDefaultPriceLadderSnapshotAdjuster)(nil)

func (tdplsa *TieredDefaultPriceLadderSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdplsa.Bounds))
}

func (tdplsa *TieredDefaultPriceLadderSnapshotAdjuster) Adjust(item *DefaultPriceLadderSnapshot, value float64) float64 {
	for index := range len(tdplsa.Bounds) {
		if value <= tdplsa.Bounds[index] && index < len(tdplsa.Rates) {
			return value * tdplsa.Rates[index]
		}
	}
	return value
}

type MinimumDefaultPriceLadderSnapshotAdjuster struct {
	Minimum float64
}

var _ DefaultPriceLadderSnapshotModifier = (*MinimumDefaultPriceLadderSnapshotAdjuster)(nil)

func (m *MinimumDefaultPriceLadderSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultPriceLadderSnapshotAdjuster) Adjust(item *DefaultPriceLadderSnapshot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedDefaultPriceLadderSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultPriceLadderSnapshotModifier = (*FlaggedDefaultPriceLadderSnapshotAdjuster)(nil)

func (f *FlaggedDefaultPriceLadderSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultPriceLadderSnapshotAdjuster) Adjust(item *DefaultPriceLadderSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// DefaultPriceLadderSnapshotEngine runs the default price ladder snapshot steps in order and keeps a trace of
// each.
type DefaultPriceLadderSnapshotEngine struct {
	Steps   []DefaultPriceLadderSnapshotModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultPriceLadderSnapshotEngine) Evaluate(item *DefaultPriceLadderSnapshot) float64 {
	current := item.ProjectedValue()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultPriceLadderSnapshotEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultPriceLadderSnapshotEngine) EvaluateAll(items []*DefaultPriceLadderSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDefaultPriceLadderSnapshotEngine(flagsValue *flags.Registry) *DefaultPriceLadderSnapshotEngine {
	return &DefaultPriceLadderSnapshotEngine{
		Steps: []DefaultPriceLadderSnapshotModifier{
			&TieredDefaultPriceLadderSnapshotAdjuster{
				Bounds: []float64{1798.0, 2146.0, 3814.0, 4040.0},
				Rates:  []float64{1.12, 0.86, 0.97, 0.85},
			},
			&MinimumDefaultPriceLadderSnapshotAdjuster{Minimum: 4.6},
			&FlaggedDefaultPriceLadderSnapshotAdjuster{
				Flags:   flagsValue,
				Flag:    "default-price-ladder-snapshot-capped",
				Percent: 6.8,
			},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 22331.2,
	}
}

// DefaultPriceLadderSnapshotView how screens and exports show a default price ladder snapshot.
type DefaultPriceLadderSnapshotView struct {
	Code             string
	Name             string
	LabelText        string
	ContactEmail     string
	UpdatedAt        string
	LeadTimeDaysText string
	WeightText       string
	TaxCode          string
	StatusLabel      string
}

func ToDefaultPriceLadderSnapshotView(item *DefaultPriceLadderSnapshot) *DefaultPriceLadderSnapshotView {
	return &DefaultPriceLadderSnapshotView{
		Code:             text.Truncate(item.Code, 80),
		Name:             item.Name,
		LabelText:        text.Truncate(item.Label, 40),
		ContactEmail:     item.ContactEmail,
		UpdatedAt:        strconv.Itoa(item.UpdatedAt),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		WeightText:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		TaxCode:          item.TaxCode,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultPriceLadderSnapshotViews(items []*DefaultPriceLadderSnapshot) []*DefaultPriceLadderSnapshotView {
	views := []*DefaultPriceLadderSnapshotView{}
	for _, item := range items {
		views = append(views, ToDefaultPriceLadderSnapshotView(item))
	}
	return views
}

func SumDefaultPriceLadderSnapshotView(view *DefaultPriceLadderSnapshotView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return float64(parsedUpdatedAt) + float64(parsedLeadTimeDays) + parsedWeight, nil
}

// DefaultPriceLadderSnapshotReport totals of default price ladder snapshots by name.
type DefaultPriceLadderSnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultPriceLadderSnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultPriceLadderSnapshotReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultPriceLadderSnapshotReport(title string, items []*DefaultPriceLadderSnapshot, clockValue clock.Clock) *DefaultPriceLadderSnapshotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &DefaultPriceLadderSnapshotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyDefaultPriceLadderSnapshot names the band a default price ladder snapshot score falls in.
func ClassifyDefaultPriceLadderSnapshot(score float64) string {
	if score < 25.8 {
		return "low"
	}
	if score < 30.3 {
		return "watch"
	}
	if score < 59.8 {
		return "ok"
	}
	if score < 73.0 {
		return "elevated"
	}
	return "minimal"
}

// NormalizeDefaultPriceLadderSnapshotCode puts a default price ladder snapshot code in its canonical DPLS-
// form.
func NormalizeDefaultPriceLadderSnapshotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DPLS-") {
		return clean
	}
	return fmt.Sprintf("DPLS-%v", strings.ReplaceAll(clean, " ", "-"))
}
