// Package adjustment holds the default cash drawer adjustment records of storeops's cash drawer work, and the
// rules, stores, and calculations around them.
package adjustment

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

// DefaultCashDrawerAdjustmentStatus where a default cash drawer adjustment is in its life cycle.
type DefaultCashDrawerAdjustmentStatus string

const (
	DefaultCashDrawerAdjustmentStatusRequested DefaultCashDrawerAdjustmentStatus = "requested"
	DefaultCashDrawerAdjustmentStatusGranted   DefaultCashDrawerAdjustmentStatus = "granted"
	DefaultCashDrawerAdjustmentStatusRevoked   DefaultCashDrawerAdjustmentStatus = "revoked"
	DefaultCashDrawerAdjustmentStatusExpired   DefaultCashDrawerAdjustmentStatus = "expired"
)

// DefaultCashDrawerAdjustment is a default cash drawer adjustment. Its code is unique within a tenant.
type DefaultCashDrawerAdjustment struct {
	Code         string
	Title        string
	ShelfCode    string
	Region       string
	Tags         []string
	DiscountRate float64
	ReorderPoint int
	Status       DefaultCashDrawerAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultCashDrawerAdjustment) IsTerminal() bool {
	switch d.Status {
	case DefaultCashDrawerAdjustmentStatusExpired:
		return true
	}
	return false
}

func (d *DefaultCashDrawerAdjustment) CanMoveTo(next DefaultCashDrawerAdjustmentStatus) bool {
	switch d.Status {
	case DefaultCashDrawerAdjustmentStatusRequested:
		switch next {
		case DefaultCashDrawerAdjustmentStatusGranted, DefaultCashDrawerAdjustmentStatusExpired:
			return true
		}
		return false
	case DefaultCashDrawerAdjustmentStatusGranted:
		switch next {
		case DefaultCashDrawerAdjustmentStatusRevoked, DefaultCashDrawerAdjustmentStatusExpired:
			return true
		}
		return false
	case DefaultCashDrawerAdjustmentStatusRevoked:
		switch next {
		case DefaultCashDrawerAdjustmentStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultCashDrawerAdjustment) MoveTo(next DefaultCashDrawerAdjustmentStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default cash drawer adjustment %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultCashDrawerAdjustment) Label() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Title)
}

func (d *DefaultCashDrawerAdjustment) HasTag(tag string) bool {
	for _, candidate := range d.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (d *DefaultCashDrawerAdjustment) WeightedTotal() float64 {
	return math.Round(float64(d.ReorderPoint)*d.DiscountRate*100) / 100
}

func (d *DefaultCashDrawerAdjustment) Copy() *DefaultCashDrawerAdjustment {
	return &DefaultCashDrawerAdjustment{
		Code:         d.Code,
		Title:        d.Title,
		ShelfCode:    d.ShelfCode,
		Region:       d.Region,
		Tags:         d.Tags,
		DiscountRate: d.DiscountRate,
		ReorderPoint: d.ReorderPoint,
		Status:       d.Status,
	}
}

func (d *DefaultCashDrawerAdjustment) GroupKey() string {
	return text.Normalize(d.Region)
}

// NewDefaultCashDrawerAdjustment starts a default cash drawer adjustment in status requested.
func NewDefaultCashDrawerAdjustment(code string, title string) *DefaultCashDrawerAdjustment {
	return &DefaultCashDrawerAdjustment{
		Code:         code,
		Title:        title,
		ShelfCode:    "",
		Region:       "",
		Tags:         []string{},
		DiscountRate: 0.0,
		ReorderPoint: 0,
		Status:       DefaultCashDrawerAdjustmentStatusRequested,
	}
}

// DefaultCashDrawerAdjustmentRule is a rule a default cash drawer adjustment must pass. Check returns its
// problems, or none.
type DefaultCashDrawerAdjustmentRule interface {
	Check(item *DefaultCashDrawerAdjustment) []string
}

type DefaultCashDrawerAdjustmentDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultCashDrawerAdjustmentRule = (*DefaultCashDrawerAdjustmentDiscountRateRangeRule)(nil)

func (d *DefaultCashDrawerAdjustmentDiscountRateRangeRule) Check(item *DefaultCashDrawerAdjustment) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultCashDrawerAdjustmentReorderPointRangeRule struct {
	Min int
	Max int
}

var _ DefaultCashDrawerAdjustmentRule = (*DefaultCashDrawerAdjustmentReorderPointRangeRule)(nil)

func (d *DefaultCashDrawerAdjustmentReorderPointRangeRule) Check(item *DefaultCashDrawerAdjustment) []string {
	value := item.ReorderPoint
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultCashDrawerAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ DefaultCashDrawerAdjustmentRule = (*DefaultCashDrawerAdjustmentCodePrefixRule)(nil)

func (d *DefaultCashDrawerAdjustmentCodePrefixRule) Check(item *DefaultCashDrawerAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultCashDrawerAdjustmentTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ DefaultCashDrawerAdjustmentRule = (*DefaultCashDrawerAdjustmentTagsLimitRule)(nil)

func (d *DefaultCashDrawerAdjustmentTagsLimitRule) Check(item *DefaultCashDrawerAdjustment) []string {
	problems := []string{}
	if len(item.Tags) > d.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), d.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(d.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

// DefaultCashDrawerAdjustmentValidator runs every rule of a default cash drawer adjustment.
type DefaultCashDrawerAdjustmentValidator struct {
	Rules []DefaultCashDrawerAdjustmentRule
}

func (d *DefaultCashDrawerAdjustmentValidator) Validate(item *DefaultCashDrawerAdjustment) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultCashDrawerAdjustmentValidator) RequireValid(item *DefaultCashDrawerAdjustment) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultCashDrawerAdjustmentValidator) ValidateAll(items []*DefaultCashDrawerAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultCashDrawerAdjustmentValidator() *DefaultCashDrawerAdjustmentValidator {
	return &DefaultCashDrawerAdjustmentValidator{
		Rules: []DefaultCashDrawerAdjustmentRule{
			&DefaultCashDrawerAdjustmentDiscountRateRangeRule{Min: 7.5, Max: 1069.9},
			&DefaultCashDrawerAdjustmentReorderPointRangeRule{Min: 80, Max: 86400},
			&DefaultCashDrawerAdjustmentCodePrefixRule{Prefix: "Q"},
			&DefaultCashDrawerAdjustmentTagsLimitRule{MaxCount: 80, Banned: []string{"capped", "strict"}},
		},
	}
}

// DefaultCashDrawerAdjustmentStore keeps default cash drawer adjustments by code.
type DefaultCashDrawerAdjustmentStore interface {
	Find(code string) (*DefaultCashDrawerAdjustment, bool)
	Save(item *DefaultCashDrawerAdjustment)
	Remove(code string) bool
	List() []*DefaultCashDrawerAdjustment
}

// MemoryDefaultCashDrawerAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryDefaultCashDrawerAdjustmentStore struct {
	Items map[string]*DefaultCashDrawerAdjustment
	Order []string
}

var _ DefaultCashDrawerAdjustmentStore = (*MemoryDefaultCashDrawerAdjustmentStore)(nil)

func (m *MemoryDefaultCashDrawerAdjustmentStore) Find(code string) (*DefaultCashDrawerAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultCashDrawerAdjustmentStore) Save(item *DefaultCashDrawerAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultCashDrawerAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryDefaultCashDrawerAdjustmentStore) List() []*DefaultCashDrawerAdjustment {
	out := []*DefaultCashDrawerAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultCashDrawerAdjustmentStore() DefaultCashDrawerAdjustmentStore {
	return &MemoryDefaultCashDrawerAdjustmentStore{
		Items: map[string]*DefaultCashDrawerAdjustment{},
		Order: []string{},
	}
}

// CachedDefaultCashDrawerAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedDefaultCashDrawerAdjustmentStore struct {
	Inner  DefaultCashDrawerAdjustmentStore
	Cache  *cache.TTLCache[*DefaultCashDrawerAdjustment]
	Hits   int
	Misses int
}

var _ DefaultCashDrawerAdjustmentStore = (*CachedDefaultCashDrawerAdjustmentStore)(nil)

func (c *CachedDefaultCashDrawerAdjustmentStore) Find(code string) (*DefaultCashDrawerAdjustment, bool) {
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

func (c *CachedDefaultCashDrawerAdjustmentStore) Save(item *DefaultCashDrawerAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultCashDrawerAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultCashDrawerAdjustmentStore) List() []*DefaultCashDrawerAdjustment {
	return c.Inner.List()
}

func NewCachedDefaultCashDrawerAdjustmentStore(inner DefaultCashDrawerAdjustmentStore, ttl int, clockValue clock.Clock) DefaultCashDrawerAdjustmentStore {
	return &CachedDefaultCashDrawerAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultCashDrawerAdjustment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultCashDrawerAdjustmentQuery selects default cash drawer adjustments. Empty fields match all.
type DefaultCashDrawerAdjustmentQuery struct {
	Region          string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (d *DefaultCashDrawerAdjustmentQuery) Matches(item *DefaultCashDrawerAdjustment) bool {
	if d.Region != "" && text.Normalize(item.Region) != text.Normalize(d.Region) {
		return false
	}
	if item.DiscountRate < d.MinDiscountRate {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultCashDrawerAdjustmentQuery) Apply(items []*DefaultCashDrawerAdjustment) []*DefaultCashDrawerAdjustment {
	matched := collections.Filter(items, func(candidate *DefaultCashDrawerAdjustment) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultCashDrawerAdjustments(store DefaultCashDrawerAdjustmentStore, query *DefaultCashDrawerAdjustmentQuery) []*DefaultCashDrawerAdjustment {
	return query.Apply(store.List())
}

// DefaultCashDrawerAdjustmentAdjuster is one step of the default cash drawer adjustment calculation.
type DefaultCashDrawerAdjustmentAdjuster interface {
	Describe() string
	Adjust(item *DefaultCashDrawerAdjustment, value float64) float64
}

type FlaggedDefaultCashDrawerAdjustmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultCashDrawerAdjustmentAdjuster = (*FlaggedDefaultCashDrawerAdjustmentAdjuster)(nil)

func (f *FlaggedDefaultCashDrawerAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultCashDrawerAdjustmentAdjuster) Adjust(item *DefaultCashDrawerAdjustment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapDefaultCashDrawerAdjustmentAdjuster struct {
	Cap float64
}

var _ DefaultCashDrawerAdjustmentAdjuster = (*CapDefaultCashDrawerAdjustmentAdjuster)(nil)

func (c *CapDefaultCashDrawerAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultCashDrawerAdjustmentAdjuster) Adjust(item *DefaultCashDrawerAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumDefaultCashDrawerAdjustmentAdjuster struct {
	Minimum float64
}

var _ DefaultCashDrawerAdjustmentAdjuster = (*MinimumDefaultCashDrawerAdjustmentAdjuster)(nil)

func (m *MinimumDefaultCashDrawerAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultCashDrawerAdjustmentAdjuster) Adjust(item *DefaultCashDrawerAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// DefaultCashDrawerAdjustmentEngine runs the default cash drawer adjustment steps in order and keeps a trace
// of each.
type DefaultCashDrawerAdjustmentEngine struct {
	Steps   []DefaultCashDrawerAdjustmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultCashDrawerAdjustmentEngine) Run(item *DefaultCashDrawerAdjustment) float64 {
	current := item.WeightedTotal()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultCashDrawerAdjustmentEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultCashDrawerAdjustmentEngine) EvaluateAll(items []*DefaultCashDrawerAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Run(item)
	}
	return results
}

func DefaultDefaultCashDrawerAdjustmentEngine(flagsValue *flags.Registry) *DefaultCashDrawerAdjustmentEngine {
	return &DefaultCashDrawerAdjustmentEngine{
		Steps: []DefaultCashDrawerAdjustmentAdjuster{
			&FlaggedDefaultCashDrawerAdjustmentAdjuster{
				Flags:   flagsValue,
				Flag:    "default-cash-drawer-adjustment-scheduled",
				Percent: -9.7,
			},
			&CapDefaultCashDrawerAdjustmentAdjuster{Cap: 26424.0},
			&MinimumDefaultCashDrawerAdjustmentAdjuster{Minimum: 45.5},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 83404.8,
	}
}

// DefaultCashDrawerAdjustmentReport totals of default cash drawer adjustments by region.
type DefaultCashDrawerAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultCashDrawerAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultCashDrawerAdjustmentReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"region", "count", "total", "share"})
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

func BuildDefaultCashDrawerAdjustmentReport(title string, items []*DefaultCashDrawerAdjustment, clockValue clock.Clock) *DefaultCashDrawerAdjustmentReport {
	groups := collections.GroupBy(items, func(entry *DefaultCashDrawerAdjustment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DefaultCashDrawerAdjustment) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultCashDrawerAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultCashDrawerAdjustmentDesk moves default cash drawer adjustments through their life cycle and keeps a
// journal of what it did.
type DefaultCashDrawerAdjustmentDesk struct {
	Store     DefaultCashDrawerAdjustmentStore
	Validator *DefaultCashDrawerAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DefaultCashDrawerAdjustmentEngine
}

func (d *DefaultCashDrawerAdjustmentDesk) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultCashDrawerAdjustmentDesk) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default cash drawer adjustment %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultCashDrawerAdjustmentStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (d *DefaultCashDrawerAdjustmentDesk) Finish(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default cash drawer adjustment %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultCashDrawerAdjustmentStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (d *DefaultCashDrawerAdjustmentDesk) Evaluate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("default cash drawer adjustment %v not found", code)
	}
	result := d.Engine.Run(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DefaultCashDrawerAdjustmentDesk) Scan(cutoff int) int {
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

func NewDefaultCashDrawerAdjustmentDesk(store DefaultCashDrawerAdjustmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *DefaultCashDrawerAdjustmentDesk {
	return &DefaultCashDrawerAdjustmentDesk{
		Store:     store,
		Validator: DefaultDefaultCashDrawerAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDefaultCashDrawerAdjustmentEngine(flagsValue),
	}
}

// ClassifyDefaultCashDrawerAdjustment names the band a default cash drawer adjustment score falls in.
func ClassifyDefaultCashDrawerAdjustment(score float64) string {
	if score < 55.6 {
		return "high"
	}
	if score < 70.5 {
		return "critical"
	}
	if score < 97.6 {
		return "medium"
	}
	return "minimal"
}

func DefaultCashDrawerAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// NormalizeDefaultCashDrawerAdjustmentCode puts a default cash drawer adjustment code in its canonical DCDA-
// form.
func NormalizeDefaultCashDrawerAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DCDA-") {
		return clean
	}
	return fmt.Sprintf("DCDA-%v", strings.ReplaceAll(clean, " ", "-"))
}
