// Package preferencemanifest holds the default preference manifest records of clienteling's preference work,
// and the rules, stores, and calculations around them.
package preferencemanifest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultPreferenceManifestStatus where a default preference manifest is in its life cycle.
type DefaultPreferenceManifestStatus string

const (
	DefaultPreferenceManifestStatusProposed  DefaultPreferenceManifestStatus = "proposed"
	DefaultPreferenceManifestStatusApproved  DefaultPreferenceManifestStatus = "approved"
	DefaultPreferenceManifestStatusRejected  DefaultPreferenceManifestStatus = "rejected"
	DefaultPreferenceManifestStatusWithdrawn DefaultPreferenceManifestStatus = "withdrawn"
)

// DefaultPreferenceManifest is a default preference manifest. Its code is unique within a tenant.
type DefaultPreferenceManifest struct {
	Code            string
	Title           string
	Label           string
	Ratio           float64
	PackSize        int
	Phone           string
	DurationMinutes int
	Status          DefaultPreferenceManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultPreferenceManifest) IsTerminal() bool {
	switch d.Status {
	case DefaultPreferenceManifestStatusWithdrawn:
		return true
	}
	return false
}

func (d *DefaultPreferenceManifest) CanMoveTo(next DefaultPreferenceManifestStatus) bool {
	switch d.Status {
	case DefaultPreferenceManifestStatusProposed:
		switch next {
		case DefaultPreferenceManifestStatusRejected:
			return true
		}
		return false
	case DefaultPreferenceManifestStatusApproved:
		switch next {
		case DefaultPreferenceManifestStatusRejected, DefaultPreferenceManifestStatusWithdrawn:
			return true
		}
		return false
	case DefaultPreferenceManifestStatusRejected:
		switch next {
		case DefaultPreferenceManifestStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultPreferenceManifest) MoveTo(next DefaultPreferenceManifestStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default preference manifest %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultPreferenceManifest) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Title)
}

func (d *DefaultPreferenceManifest) AdjustedValue() float64 {
	return math.Round((float64(d.PackSize)+d.Ratio)*100) / 100
}

func (d *DefaultPreferenceManifest) Copy() *DefaultPreferenceManifest {
	return &DefaultPreferenceManifest{
		Code:            d.Code,
		Title:           d.Title,
		Label:           d.Label,
		Ratio:           d.Ratio,
		PackSize:        d.PackSize,
		Phone:           d.Phone,
		DurationMinutes: d.DurationMinutes,
		Status:          d.Status,
	}
}

func (d *DefaultPreferenceManifest) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDefaultPreferenceManifest starts a default preference manifest in status proposed.
func NewDefaultPreferenceManifest(code string, title string) *DefaultPreferenceManifest {
	return &DefaultPreferenceManifest{
		Code:            code,
		Title:           title,
		Label:           "",
		Ratio:           0.0,
		PackSize:        0,
		Phone:           "",
		DurationMinutes: 0,
		Status:          DefaultPreferenceManifestStatusProposed,
	}
}

// DefaultPreferenceManifestRule is a rule a default preference manifest must pass. Check returns its
// problems, or none.
type DefaultPreferenceManifestRule interface {
	Check(item *DefaultPreferenceManifest) []string
}

type DefaultPreferenceManifestRequiredTitleRule struct {
	Message string
}

var _ DefaultPreferenceManifestRule = (*DefaultPreferenceManifestRequiredTitleRule)(nil)

func (d *DefaultPreferenceManifestRequiredTitleRule) Check(item *DefaultPreferenceManifest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultPreferenceManifestPackSizeRangeRule struct {
	Min int
	Max int
}

var _ DefaultPreferenceManifestRule = (*DefaultPreferenceManifestPackSizeRangeRule)(nil)

func (d *DefaultPreferenceManifestPackSizeRangeRule) Check(item *DefaultPreferenceManifest) []string {
	value := item.PackSize
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultPreferenceManifestPhoneLengthRule struct {
	MaxLength int
}

var _ DefaultPreferenceManifestRule = (*DefaultPreferenceManifestPhoneLengthRule)(nil)

func (d *DefaultPreferenceManifestPhoneLengthRule) Check(item *DefaultPreferenceManifest) []string {
	size := len(item.Phone)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultPreferenceManifestDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ DefaultPreferenceManifestRule = (*DefaultPreferenceManifestDurationMinutesRangeRule)(nil)

func (d *DefaultPreferenceManifestDurationMinutesRangeRule) Check(item *DefaultPreferenceManifest) []string {
	value := item.DurationMinutes
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

// DefaultPreferenceManifestValidator runs every rule of a default preference manifest.
type DefaultPreferenceManifestValidator struct {
	Rules []DefaultPreferenceManifestRule
}

func (d *DefaultPreferenceManifestValidator) Validate(item *DefaultPreferenceManifest) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultPreferenceManifestValidator) RequireValid(item *DefaultPreferenceManifest) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultPreferenceManifestValidator) ValidateAll(items []*DefaultPreferenceManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultPreferenceManifestValidator() *DefaultPreferenceManifestValidator {
	return &DefaultPreferenceManifestValidator{
		Rules: []DefaultPreferenceManifestRule{
			&DefaultPreferenceManifestRequiredTitleRule{Message: "default preference manifest needs this field"},
			&DefaultPreferenceManifestPackSizeRangeRule{Min: 64, Max: 3600},
			&DefaultPreferenceManifestPhoneLengthRule{MaxLength: 86400},
			&DefaultPreferenceManifestDurationMinutesRangeRule{Min: 16, Max: 120},
		},
	}
}

// DefaultPreferenceManifestStore keeps default preference manifests by code.
type DefaultPreferenceManifestStore interface {
	Find(code string) (*DefaultPreferenceManifest, bool)
	Save(item *DefaultPreferenceManifest)
	Remove(code string) bool
	List() []*DefaultPreferenceManifest
}

// MemoryDefaultPreferenceManifestStore keeps records in memory, in the order they were first saved.
type MemoryDefaultPreferenceManifestStore struct {
	Items map[string]*DefaultPreferenceManifest
	Order []string
}

var _ DefaultPreferenceManifestStore = (*MemoryDefaultPreferenceManifestStore)(nil)

func (m *MemoryDefaultPreferenceManifestStore) Find(code string) (*DefaultPreferenceManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultPreferenceManifestStore) Save(item *DefaultPreferenceManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultPreferenceManifestStore) Remove(code string) bool {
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

func (m *MemoryDefaultPreferenceManifestStore) List() []*DefaultPreferenceManifest {
	out := []*DefaultPreferenceManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultPreferenceManifestStore() DefaultPreferenceManifestStore {
	return &MemoryDefaultPreferenceManifestStore{
		Items: map[string]*DefaultPreferenceManifest{},
		Order: []string{},
	}
}

// CachedDefaultPreferenceManifestStore serves reads from a short-lived cache in front of another store.
type CachedDefaultPreferenceManifestStore struct {
	Inner  DefaultPreferenceManifestStore
	Cache  *cache.TTLCache[*DefaultPreferenceManifest]
	Hits   int
	Misses int
}

var _ DefaultPreferenceManifestStore = (*CachedDefaultPreferenceManifestStore)(nil)

func (c *CachedDefaultPreferenceManifestStore) Find(code string) (*DefaultPreferenceManifest, bool) {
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

func (c *CachedDefaultPreferenceManifestStore) Save(item *DefaultPreferenceManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultPreferenceManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultPreferenceManifestStore) List() []*DefaultPreferenceManifest {
	return c.Inner.List()
}

func NewCachedDefaultPreferenceManifestStore(inner DefaultPreferenceManifestStore, ttl int, clockValue clock.Clock) DefaultPreferenceManifestStore {
	return &CachedDefaultPreferenceManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultPreferenceManifest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultPreferenceManifestQuery selects default preference manifests. Empty fields match all.
type DefaultPreferenceManifestQuery struct {
	Title    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (d *DefaultPreferenceManifestQuery) Matches(item *DefaultPreferenceManifest) bool {
	if d.Title != "" && text.Normalize(item.Title) != text.Normalize(d.Title) {
		return false
	}
	if item.Ratio < d.MinRatio {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultPreferenceManifestQuery) Apply(items []*DefaultPreferenceManifest) []*DefaultPreferenceManifest {
	matched := collections.Filter(items, func(candidate *DefaultPreferenceManifest) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultPreferenceManifests(store DefaultPreferenceManifestStore, query *DefaultPreferenceManifestQuery) []*DefaultPreferenceManifest {
	return query.Apply(store.List())
}

// DefaultPreferenceManifestFactor is one step of the default preference manifest calculation.
type DefaultPreferenceManifestFactor interface {
	Describe() string
	Adjust(item *DefaultPreferenceManifest, value float64) float64
}

type TieredDefaultPreferenceManifestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultPreferenceManifestFactor = (*TieredDefaultPreferenceManifestAdjuster)(nil)

func (tdpma *TieredDefaultPreferenceManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdpma.Bounds))
}

func (tdpma *TieredDefaultPreferenceManifestAdjuster) Adjust(item *DefaultPreferenceManifest, value float64) float64 {
	for index := range len(tdpma.Bounds) {
		if value <= tdpma.Bounds[index] && index < len(tdpma.Rates) {
			return value * tdpma.Rates[index]
		}
	}
	return value
}

type TitleDefaultPreferenceManifestAdjuster struct {
	Factors map[string]float64
}

var _ DefaultPreferenceManifestFactor = (*TitleDefaultPreferenceManifestAdjuster)(nil)

func (tdpma *TitleDefaultPreferenceManifestAdjuster) Describe() string {
	return "by title"
}

func (tdpma *TitleDefaultPreferenceManifestAdjuster) Adjust(item *DefaultPreferenceManifest, value float64) float64 {
	factor, ok := tdpma.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapDefaultPreferenceManifestAdjuster struct {
	Cap float64
}

var _ DefaultPreferenceManifestFactor = (*CapDefaultPreferenceManifestAdjuster)(nil)

func (c *CapDefaultPreferenceManifestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultPreferenceManifestAdjuster) Adjust(item *DefaultPreferenceManifest, value float64) float64 {
	return min(value, c.Cap)
}

type DefaultPreferenceManifestPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ DefaultPreferenceManifestFactor = (*DefaultPreferenceManifestPackSizeOffsetAdjuster)(nil)

func (d *DefaultPreferenceManifestPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", d.Weight)
}

func (d *DefaultPreferenceManifestPackSizeOffsetAdjuster) Adjust(item *DefaultPreferenceManifest, value float64) float64 {
	return value + float64(item.PackSize)*d.Weight
}

type MinimumDefaultPreferenceManifestAdjuster struct {
	Minimum float64
}

var _ DefaultPreferenceManifestFactor = (*MinimumDefaultPreferenceManifestAdjuster)(nil)

func (m *MinimumDefaultPreferenceManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultPreferenceManifestAdjuster) Adjust(item *DefaultPreferenceManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingDefaultPreferenceManifestAdjuster struct {
	Step float64
}

var _ DefaultPreferenceManifestFactor = (*RoundingDefaultPreferenceManifestAdjuster)(nil)

func (r *RoundingDefaultPreferenceManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultPreferenceManifestAdjuster) Adjust(item *DefaultPreferenceManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// DefaultPreferenceManifestEngine runs the default preference manifest steps in order and keeps a trace of
// each.
type DefaultPreferenceManifestEngine struct {
	Steps   []DefaultPreferenceManifestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultPreferenceManifestEngine) Compute(item *DefaultPreferenceManifest) float64 {
	current := item.AdjustedValue()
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

func (d *DefaultPreferenceManifestEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultPreferenceManifestEngine) EvaluateAll(items []*DefaultPreferenceManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDefaultPreferenceManifestEngine() *DefaultPreferenceManifestEngine {
	return &DefaultPreferenceManifestEngine{
		Steps: []DefaultPreferenceManifestFactor{
			&TieredDefaultPreferenceManifestAdjuster{
				Bounds: []float64{6277.0, 9509.0, 9813.0},
				Rates:  []float64{1.07, 0.92, 0.81},
			},
			&TitleDefaultPreferenceManifestAdjuster{Factors: map[string]float64{"online": 1.14}},
			&CapDefaultPreferenceManifestAdjuster{Cap: 30228.0},
			&DefaultPreferenceManifestPackSizeOffsetAdjuster{Weight: 1.19},
			&MinimumDefaultPreferenceManifestAdjuster{Minimum: 28.1},
			&RoundingDefaultPreferenceManifestAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 52303.8,
	}
}

// DefaultPreferenceManifestView how screens and exports show a default preference manifest.
type DefaultPreferenceManifestView struct {
	CodeText        string
	Title           string
	Label           string
	Ratio           string
	PackSize        string
	Phone           string
	DurationMinutes string
	StatusLabel     string
}

func ToDefaultPreferenceManifestView(item *DefaultPreferenceManifest) *DefaultPreferenceManifestView {
	return &DefaultPreferenceManifestView{
		CodeText:        item.Code,
		Title:           item.Title,
		Label:           item.Label,
		Ratio:           strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		PackSize:        strconv.Itoa(item.PackSize),
		Phone:           item.Phone,
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultPreferenceManifestViews(items []*DefaultPreferenceManifest) []*DefaultPreferenceManifestView {
	views := []*DefaultPreferenceManifestView{}
	for _, item := range items {
		views = append(views, ToDefaultPreferenceManifestView(item))
	}
	return views
}

func SumDefaultPreferenceManifestView(view *DefaultPreferenceManifestView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedRatio + float64(parsedPackSize) + float64(parsedDurationMinutes), nil
}

// DefaultPreferenceManifestReport totals of default preference manifests by title.
type DefaultPreferenceManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultPreferenceManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultPreferenceManifestReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"title", "count", "total", "share"})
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

func BuildDefaultPreferenceManifestReport(title string, items []*DefaultPreferenceManifest, clockValue clock.Clock) *DefaultPreferenceManifestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &DefaultPreferenceManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultPreferenceManifestDesk moves default preference manifests through their life cycle and keeps a
// journal of what it did.
type DefaultPreferenceManifestDesk struct {
	Store     DefaultPreferenceManifestStore
	Validator *DefaultPreferenceManifestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DefaultPreferenceManifestEngine
}

func (d *DefaultPreferenceManifestDesk) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultPreferenceManifestDesk) Advance(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default preference manifest %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultPreferenceManifestStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (d *DefaultPreferenceManifestDesk) Retire(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default preference manifest %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultPreferenceManifestStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (d *DefaultPreferenceManifestDesk) Quote(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("default preference manifest %v not found", code)
	}
	result := d.Engine.Compute(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DefaultPreferenceManifestDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDefaultPreferenceManifestDesk(store DefaultPreferenceManifestStore, clockValue clock.Clock) *DefaultPreferenceManifestDesk {
	return &DefaultPreferenceManifestDesk{
		Store:     store,
		Validator: DefaultDefaultPreferenceManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDefaultPreferenceManifestEngine(),
	}
}

func DefaultPreferenceManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MergeDefaultPreferenceManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
