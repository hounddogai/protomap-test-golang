// Package reviewmanifest holds the rolling range review manifest records of assortment's range review work,
// and the rules, stores, and calculations around them.
package reviewmanifest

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

// RollingRangeReviewManifestStatus where a rolling range review manifest is in its life cycle.
type RollingRangeReviewManifestStatus string

const (
	RollingRangeReviewManifestStatusNew     RollingRangeReviewManifestStatus = "new"
	RollingRangeReviewManifestStatusQueued  RollingRangeReviewManifestStatus = "queued"
	RollingRangeReviewManifestStatusRunning RollingRangeReviewManifestStatus = "running"
	RollingRangeReviewManifestStatusDone    RollingRangeReviewManifestStatus = "done"
	RollingRangeReviewManifestStatusFailed  RollingRangeReviewManifestStatus = "failed"
)

// RollingRangeReviewManifest is a rolling range review manifest. Its code is unique within a tenant.
type RollingRangeReviewManifest struct {
	Code     string
	Title    string
	Channel  string
	Checksum string
	Rate     float64
	Ratio    float64
	Status   RollingRangeReviewManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingRangeReviewManifest) IsTerminal() bool {
	switch r.Status {
	case RollingRangeReviewManifestStatusFailed:
		return true
	}
	return false
}

func (r *RollingRangeReviewManifest) CanMoveTo(next RollingRangeReviewManifestStatus) bool {
	switch r.Status {
	case RollingRangeReviewManifestStatusNew:
		return next == RollingRangeReviewManifestStatusDone
	case RollingRangeReviewManifestStatusQueued:
		switch next {
		case RollingRangeReviewManifestStatusRunning, RollingRangeReviewManifestStatusFailed:
			return true
		}
		return false
	case RollingRangeReviewManifestStatusRunning:
		switch next {
		case RollingRangeReviewManifestStatusDone, RollingRangeReviewManifestStatusFailed:
			return true
		}
		return false
	case RollingRangeReviewManifestStatusDone:
		switch next {
		case RollingRangeReviewManifestStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *RollingRangeReviewManifest) MoveTo(next RollingRangeReviewManifestStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling range review manifest %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingRangeReviewManifest) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *RollingRangeReviewManifest) NetVolume() float64 {
	return math.Round(r.Rate*r.Ratio*100) / 100
}

func (r *RollingRangeReviewManifest) Copy() *RollingRangeReviewManifest {
	return &RollingRangeReviewManifest{
		Code:     r.Code,
		Title:    r.Title,
		Channel:  r.Channel,
		Checksum: r.Checksum,
		Rate:     r.Rate,
		Ratio:    r.Ratio,
		Status:   r.Status,
	}
}

func (r *RollingRangeReviewManifest) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewRollingRangeReviewManifest starts a rolling range review manifest in status new.
func NewRollingRangeReviewManifest(code string, title string) *RollingRangeReviewManifest {
	return &RollingRangeReviewManifest{
		Code:     code,
		Title:    title,
		Channel:  "",
		Checksum: "",
		Rate:     0.0,
		Ratio:    0.0,
		Status:   RollingRangeReviewManifestStatusNew,
	}
}

// RollingRangeReviewManifestRule is a rule a rolling range review manifest must pass. Check returns its
// problems, or none.
type RollingRangeReviewManifestRule interface {
	Check(item *RollingRangeReviewManifest) []string
}

type RollingRangeReviewManifestRequiredCodeRule struct {
	Message string
}

var _ RollingRangeReviewManifestRule = (*RollingRangeReviewManifestRequiredCodeRule)(nil)

func (r *RollingRangeReviewManifestRequiredCodeRule) Check(item *RollingRangeReviewManifest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingRangeReviewManifestTitleLengthRule struct {
	MaxLength int
}

var _ RollingRangeReviewManifestRule = (*RollingRangeReviewManifestTitleLengthRule)(nil)

func (r *RollingRangeReviewManifestTitleLengthRule) Check(item *RollingRangeReviewManifest) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingRangeReviewManifestCodeLengthRule struct {
	MaxLength int
}

var _ RollingRangeReviewManifestRule = (*RollingRangeReviewManifestCodeLengthRule)(nil)

func (r *RollingRangeReviewManifestCodeLengthRule) Check(item *RollingRangeReviewManifest) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingRangeReviewManifestRequiredTitleRule struct {
	Message string
}

var _ RollingRangeReviewManifestRule = (*RollingRangeReviewManifestRequiredTitleRule)(nil)

func (r *RollingRangeReviewManifestRequiredTitleRule) Check(item *RollingRangeReviewManifest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RollingRangeReviewManifestValidator runs every rule of a rolling range review manifest.
type RollingRangeReviewManifestValidator struct {
	Rules []RollingRangeReviewManifestRule
}

func (r *RollingRangeReviewManifestValidator) Validate(item *RollingRangeReviewManifest) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingRangeReviewManifestValidator) RequireValid(item *RollingRangeReviewManifest) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingRangeReviewManifestValidator) ValidateAll(items []*RollingRangeReviewManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingRangeReviewManifestValidator() *RollingRangeReviewManifestValidator {
	return &RollingRangeReviewManifestValidator{
		Rules: []RollingRangeReviewManifestRule{
			&RollingRangeReviewManifestRequiredCodeRule{
				Message: "rolling range review manifest needs this field",
			},
			&RollingRangeReviewManifestTitleLengthRule{MaxLength: 16},
			&RollingRangeReviewManifestCodeLengthRule{MaxLength: 1000},
			&RollingRangeReviewManifestRequiredTitleRule{
				Message: "rolling range review manifest needs an entry",
			},
		},
	}
}

// RollingRangeReviewManifestStore keeps rolling range review manifests by code.
type RollingRangeReviewManifestStore interface {
	Find(code string) (*RollingRangeReviewManifest, bool)
	Save(item *RollingRangeReviewManifest)
	Remove(code string) bool
	List() []*RollingRangeReviewManifest
}

// MemoryRollingRangeReviewManifestStore keeps records in memory, in the order they were first saved.
type MemoryRollingRangeReviewManifestStore struct {
	Items map[string]*RollingRangeReviewManifest
	Order []string
}

var _ RollingRangeReviewManifestStore = (*MemoryRollingRangeReviewManifestStore)(nil)

func (m *MemoryRollingRangeReviewManifestStore) Find(code string) (*RollingRangeReviewManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingRangeReviewManifestStore) Save(item *RollingRangeReviewManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingRangeReviewManifestStore) Remove(code string) bool {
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

func (m *MemoryRollingRangeReviewManifestStore) List() []*RollingRangeReviewManifest {
	out := []*RollingRangeReviewManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingRangeReviewManifestStore() RollingRangeReviewManifestStore {
	return &MemoryRollingRangeReviewManifestStore{
		Items: map[string]*RollingRangeReviewManifest{},
		Order: []string{},
	}
}

// CachedRollingRangeReviewManifestStore serves reads from a short-lived cache in front of another store.
type CachedRollingRangeReviewManifestStore struct {
	Inner  RollingRangeReviewManifestStore
	Cache  *cache.TTLCache[*RollingRangeReviewManifest]
	Hits   int
	Misses int
}

var _ RollingRangeReviewManifestStore = (*CachedRollingRangeReviewManifestStore)(nil)

func (c *CachedRollingRangeReviewManifestStore) Find(code string) (*RollingRangeReviewManifest, bool) {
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

func (c *CachedRollingRangeReviewManifestStore) Save(item *RollingRangeReviewManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingRangeReviewManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingRangeReviewManifestStore) List() []*RollingRangeReviewManifest {
	return c.Inner.List()
}

func NewCachedRollingRangeReviewManifestStore(inner RollingRangeReviewManifestStore, ttl int, clockValue clock.Clock) RollingRangeReviewManifestStore {
	return &CachedRollingRangeReviewManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingRangeReviewManifest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingRangeReviewManifestQuery selects rolling range review manifests. Empty fields match all.
type RollingRangeReviewManifestQuery struct {
	Channel  string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (r *RollingRangeReviewManifestQuery) Matches(item *RollingRangeReviewManifest) bool {
	if r.Channel != "" && text.Normalize(item.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if item.Rate < r.MinRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingRangeReviewManifestQuery) Apply(items []*RollingRangeReviewManifest) []*RollingRangeReviewManifest {
	matched := collections.Filter(items, func(candidate *RollingRangeReviewManifest) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingRangeReviewManifests(store RollingRangeReviewManifestStore, query *RollingRangeReviewManifestQuery) []*RollingRangeReviewManifest {
	return query.Apply(store.List())
}

// RollingRangeReviewManifestAdjuster is one step of the rolling range review manifest calculation.
type RollingRangeReviewManifestAdjuster interface {
	Describe() string
	Adjust(item *RollingRangeReviewManifest, value float64) float64
}

type ChannelRollingRangeReviewManifestAdjuster struct {
	Factors map[string]float64
}

var _ RollingRangeReviewManifestAdjuster = (*ChannelRollingRangeReviewManifestAdjuster)(nil)

func (c *ChannelRollingRangeReviewManifestAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelRollingRangeReviewManifestAdjuster) Adjust(item *RollingRangeReviewManifest, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedRollingRangeReviewManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RollingRangeReviewManifestAdjuster = (*FlaggedRollingRangeReviewManifestAdjuster)(nil)

func (f *FlaggedRollingRangeReviewManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRollingRangeReviewManifestAdjuster) Adjust(item *RollingRangeReviewManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentRollingRangeReviewManifestAdjuster struct {
	Percent float64
}

var _ RollingRangeReviewManifestAdjuster = (*PercentRollingRangeReviewManifestAdjuster)(nil)

func (p *PercentRollingRangeReviewManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRollingRangeReviewManifestAdjuster) Adjust(item *RollingRangeReviewManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredRollingRangeReviewManifestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingRangeReviewManifestAdjuster = (*TieredRollingRangeReviewManifestAdjuster)(nil)

func (trrrma *TieredRollingRangeReviewManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trrrma.Bounds))
}

func (trrrma *TieredRollingRangeReviewManifestAdjuster) Adjust(item *RollingRangeReviewManifest, value float64) float64 {
	for index := range len(trrrma.Bounds) {
		if value <= trrrma.Bounds[index] && index < len(trrrma.Rates) {
			return value * trrrma.Rates[index]
		}
	}
	return value
}

type MinimumRollingRangeReviewManifestAdjuster struct {
	Minimum float64
}

var _ RollingRangeReviewManifestAdjuster = (*MinimumRollingRangeReviewManifestAdjuster)(nil)

func (m *MinimumRollingRangeReviewManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRollingRangeReviewManifestAdjuster) Adjust(item *RollingRangeReviewManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// RollingRangeReviewManifestEngine runs the rolling range review manifest steps in order and keeps a trace of
// each.
type RollingRangeReviewManifestEngine struct {
	Steps   []RollingRangeReviewManifestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingRangeReviewManifestEngine) Compute(item *RollingRangeReviewManifest) float64 {
	current := item.NetVolume()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RollingRangeReviewManifestEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingRangeReviewManifestEngine) EvaluateAll(items []*RollingRangeReviewManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRollingRangeReviewManifestEngine(flagsValue *flags.Registry) *RollingRangeReviewManifestEngine {
	return &RollingRangeReviewManifestEngine{
		Steps: []RollingRangeReviewManifestAdjuster{
			&ChannelRollingRangeReviewManifestAdjuster{
				Factors: map[string]float64{"south": 0.98, "retail": 0.85},
			},
			&FlaggedRollingRangeReviewManifestAdjuster{
				Flags:   flagsValue,
				Flag:    "rolling-range-review-manifest-fallback",
				Percent: -3.4,
			},
			&PercentRollingRangeReviewManifestAdjuster{Percent: -0.4},
			&TieredRollingRangeReviewManifestAdjuster{
				Bounds: []float64{6445.0, 8589.0},
				Rates:  []float64{0.91, 0.97},
			},
			&MinimumRollingRangeReviewManifestAdjuster{Minimum: 17.8},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 24435.0,
	}
}

// RollingRangeReviewManifestReport totals of rolling range review manifests by channel.
type RollingRangeReviewManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingRangeReviewManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingRangeReviewManifestReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRollingRangeReviewManifestReport(title string, items []*RollingRangeReviewManifest, clockValue clock.Clock) *RollingRangeReviewManifestReport {
	groups := collections.GroupBy(items, func(entry *RollingRangeReviewManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RollingRangeReviewManifest) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &RollingRangeReviewManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RollingRangeReviewManifestService moves rolling range review manifests through their life cycle and keeps a
// journal of what it did.
type RollingRangeReviewManifestService struct {
	Store     RollingRangeReviewManifestStore
	Validator *RollingRangeReviewManifestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RollingRangeReviewManifestEngine
}

func (r *RollingRangeReviewManifestService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingRangeReviewManifestService) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling range review manifest %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingRangeReviewManifestStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (r *RollingRangeReviewManifestService) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling range review manifest %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingRangeReviewManifestStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (r *RollingRangeReviewManifestService) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rolling range review manifest %v not found", code)
	}
	result := r.Engine.Compute(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RollingRangeReviewManifestService) Scan(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRollingRangeReviewManifestService(store RollingRangeReviewManifestStore, clockValue clock.Clock, flagsValue *flags.Registry) *RollingRangeReviewManifestService {
	return &RollingRangeReviewManifestService{
		Store:     store,
		Validator: DefaultRollingRangeReviewManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRollingRangeReviewManifestEngine(flagsValue),
	}
}

func MergeRollingRangeReviewManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeRollingRangeReviewManifestCode puts a rolling range review manifest code in its canonical RRRM-
// form.
func NormalizeRollingRangeReviewManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RRRM-") {
		return clean
	}
	return fmt.Sprintf("RRRM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyRollingRangeReviewManifest names the band a rolling range review manifest score falls in.
func ClassifyRollingRangeReviewManifest(score float64) string {
	if score < 22.0 {
		return "critical"
	}
	if score < 36.5 {
		return "minimal"
	}
	return "low"
}

func RollingRangeReviewManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
