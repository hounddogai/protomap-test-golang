package milestone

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

// UpliftOverrideStatus where a uplift override is in its life cycle.
type UpliftOverrideStatus string

const (
	UpliftOverrideStatusProposed  UpliftOverrideStatus = "proposed"
	UpliftOverrideStatusApproved  UpliftOverrideStatus = "approved"
	UpliftOverrideStatusRejected  UpliftOverrideStatus = "rejected"
	UpliftOverrideStatusWithdrawn UpliftOverrideStatus = "withdrawn"
)

// UpliftOverride is one uplift override, with what the planners need to act on it.
type UpliftOverride struct {
	Code       string
	Title      string
	Attributes map[string]string
	Pinned     bool
	Rate       float64
	Reviewer   string
	BatchSize  int
	Status     UpliftOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftOverride) IsTerminal() bool {
	switch u.Status {
	case UpliftOverrideStatusWithdrawn:
		return true
	}
	return false
}

func (u *UpliftOverride) CanMoveTo(next UpliftOverrideStatus) bool {
	switch u.Status {
	case UpliftOverrideStatusProposed:
		return next == UpliftOverrideStatusApproved || next == UpliftOverrideStatusRejected
	case UpliftOverrideStatusApproved:
		switch next {
		case UpliftOverrideStatusRejected, UpliftOverrideStatusWithdrawn:
			return true
		}
		return false
	case UpliftOverrideStatusRejected:
		switch next {
		case UpliftOverrideStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (u *UpliftOverride) MoveTo(next UpliftOverrideStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift override %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftOverride) Label() string {
	return fmt.Sprintf("%v / %v", u.Code, u.Title)
}

func (u *UpliftOverride) Attribute(key string, fallback string) string {
	found, ok := u.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (u *UpliftOverride) ProjectedLoad() float64 {
	return math.Round((u.Rate+float64(u.BatchSize))*100) / 100
}

func (u *UpliftOverride) Copy() *UpliftOverride {
	return &UpliftOverride{
		Code:       u.Code,
		Title:      u.Title,
		Attributes: u.Attributes,
		Pinned:     u.Pinned,
		Rate:       u.Rate,
		Reviewer:   u.Reviewer,
		BatchSize:  u.BatchSize,
		Status:     u.Status,
	}
}

func (u *UpliftOverride) GroupKey() string {
	return text.Normalize(u.Title)
}

// NewUpliftOverride starts a uplift override in status proposed.
func NewUpliftOverride(code string, title string) *UpliftOverride {
	return &UpliftOverride{
		Code:       code,
		Title:      title,
		Attributes: map[string]string{},
		Pinned:     false,
		Rate:       0.0,
		Reviewer:   "",
		BatchSize:  0,
		Status:     UpliftOverrideStatusProposed,
	}
}

// UpliftOverrideRule is a rule a uplift override must pass. Check returns its problems, or none.
type UpliftOverrideRule interface {
	Check(item *UpliftOverride) []string
}

type UpliftOverrideRequiredTitleRule struct {
	Message string
}

var _ UpliftOverrideRule = (*UpliftOverrideRequiredTitleRule)(nil)

func (u *UpliftOverrideRequiredTitleRule) Check(item *UpliftOverride) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftOverrideRateRangeRule struct {
	Min float64
	Max float64
}

var _ UpliftOverrideRule = (*UpliftOverrideRateRangeRule)(nil)

func (u *UpliftOverrideRateRangeRule) Check(item *UpliftOverride) []string {
	value := item.Rate
	if value < u.Min || value > u.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, u.Min, u.Max)}
	}
	return []string{}
}

type UpliftOverrideRequiredCodeRule struct {
	Message string
}

var _ UpliftOverrideRule = (*UpliftOverrideRequiredCodeRule)(nil)

func (u *UpliftOverrideRequiredCodeRule) Check(item *UpliftOverride) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftOverrideCodeLengthRule struct {
	MaxLength int
}

var _ UpliftOverrideRule = (*UpliftOverrideCodeLengthRule)(nil)

func (u *UpliftOverrideCodeLengthRule) Check(item *UpliftOverride) []string {
	size := len(item.Code)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftOverrideRequiredReviewerRule struct {
	Message string
}

var _ UpliftOverrideRule = (*UpliftOverrideRequiredReviewerRule)(nil)

func (u *UpliftOverrideRequiredReviewerRule) Check(item *UpliftOverride) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftOverrideReviewerLengthRule struct {
	MaxLength int
}

var _ UpliftOverrideRule = (*UpliftOverrideReviewerLengthRule)(nil)

func (u *UpliftOverrideReviewerLengthRule) Check(item *UpliftOverride) []string {
	size := len(item.Reviewer)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

// UpliftOverrideValidator runs every rule of a uplift override.
type UpliftOverrideValidator struct {
	Rules []UpliftOverrideRule
}

func (u *UpliftOverrideValidator) Validate(item *UpliftOverride) []string {
	problems := []string{}
	for _, rule := range u.Rules {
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

func (u *UpliftOverrideValidator) RequireValid(item *UpliftOverride) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftOverrideValidator) ValidateAll(items []*UpliftOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftOverrideValidator() *UpliftOverrideValidator {
	return &UpliftOverrideValidator{
		Rules: []UpliftOverrideRule{
			&UpliftOverrideRequiredTitleRule{Message: "uplift override needs this field"},
			&UpliftOverrideRateRangeRule{Min: 4.2, Max: 410.8},
			&UpliftOverrideRequiredCodeRule{Message: "uplift override needs this field"},
			&UpliftOverrideCodeLengthRule{MaxLength: 86400},
			&UpliftOverrideRequiredReviewerRule{Message: "uplift override needs a value"},
			&UpliftOverrideReviewerLengthRule{MaxLength: 32},
		},
	}
}

// UpliftOverrideStore keeps uplift overrides by code.
type UpliftOverrideStore interface {
	Find(code string) (*UpliftOverride, bool)
	Save(item *UpliftOverride)
	Remove(code string) bool
	List() []*UpliftOverride
}

// MemoryUpliftOverrideStore keeps records in memory, in the order they were first saved.
type MemoryUpliftOverrideStore struct {
	Items map[string]*UpliftOverride
	Order []string
}

var _ UpliftOverrideStore = (*MemoryUpliftOverrideStore)(nil)

func (m *MemoryUpliftOverrideStore) Find(code string) (*UpliftOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftOverrideStore) Save(item *UpliftOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftOverrideStore) Remove(code string) bool {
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

func (m *MemoryUpliftOverrideStore) List() []*UpliftOverride {
	out := []*UpliftOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftOverrideStore() UpliftOverrideStore {
	return &MemoryUpliftOverrideStore{Items: map[string]*UpliftOverride{}, Order: []string{}}
}

// CachedUpliftOverrideStore serves reads from a short-lived cache in front of another store.
type CachedUpliftOverrideStore struct {
	Inner  UpliftOverrideStore
	Cache  *cache.TTLCache[*UpliftOverride]
	Hits   int
	Misses int
}

var _ UpliftOverrideStore = (*CachedUpliftOverrideStore)(nil)

func (c *CachedUpliftOverrideStore) Find(code string) (*UpliftOverride, bool) {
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

func (c *CachedUpliftOverrideStore) Save(item *UpliftOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftOverrideStore) List() []*UpliftOverride {
	return c.Inner.List()
}

func NewCachedUpliftOverrideStore(inner UpliftOverrideStore, ttl int, clockValue clock.Clock) UpliftOverrideStore {
	return &CachedUpliftOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftOverride](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftOverrideQuery selects uplift overrides. Empty fields match all.
type UpliftOverrideQuery struct {
	Title        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (u *UpliftOverrideQuery) Matches(item *UpliftOverride) bool {
	if u.Title != "" && text.Normalize(item.Title) != text.Normalize(u.Title) {
		return false
	}
	if item.BatchSize < u.MinBatchSize {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftOverrideQuery) Apply(items []*UpliftOverride) []*UpliftOverride {
	matched := collections.Filter(items, func(candidate *UpliftOverride) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftOverrides(store UpliftOverrideStore, query *UpliftOverrideQuery) []*UpliftOverride {
	return query.Apply(store.List())
}

// UpliftOverrideModifier is one step of the uplift override calculation.
type UpliftOverrideModifier interface {
	Describe() string
	Adjust(item *UpliftOverride, value float64) float64
}

type FlaggedUpliftOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ UpliftOverrideModifier = (*FlaggedUpliftOverrideAdjuster)(nil)

func (f *FlaggedUpliftOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedUpliftOverrideAdjuster) Adjust(item *UpliftOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapUpliftOverrideAdjuster struct {
	Cap float64
}

var _ UpliftOverrideModifier = (*CapUpliftOverrideAdjuster)(nil)

func (c *CapUpliftOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapUpliftOverrideAdjuster) Adjust(item *UpliftOverride, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumUpliftOverrideAdjuster struct {
	Minimum float64
}

var _ UpliftOverrideModifier = (*MinimumUpliftOverrideAdjuster)(nil)

func (m *MinimumUpliftOverrideAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumUpliftOverrideAdjuster) Adjust(item *UpliftOverride, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// UpliftOverrideEngine runs the uplift override steps in order and keeps a trace of each.
type UpliftOverrideEngine struct {
	Steps   []UpliftOverrideModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftOverrideEngine) Compute(item *UpliftOverride) float64 {
	current := item.ProjectedLoad()
	u.Trace = []string{}
	for _, step := range u.Steps {
		next := step.Adjust(item, current)
		u.Trace = append(u.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, u.Floor, u.Ceiling)
}

func (u *UpliftOverrideEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftOverrideEngine) EvaluateAll(items []*UpliftOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Compute(item)
	}
	return results
}

func DefaultUpliftOverrideEngine(flagsValue *flags.Registry) *UpliftOverrideEngine {
	return &UpliftOverrideEngine{
		Steps: []UpliftOverrideModifier{
			&FlaggedUpliftOverrideAdjuster{Flags: flagsValue, Flag: "uplift-override-fallback", Percent: 8.9},
			&CapUpliftOverrideAdjuster{Cap: 49751.0},
			&MinimumUpliftOverrideAdjuster{Minimum: 49.2},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 5894.2,
	}
}

// UpliftOverrideReport totals of uplift overrides by title.
type UpliftOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (u *UpliftOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(u.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return u.Totals[key] })
	return collections.Take(ranked, count)
}

func (u *UpliftOverrideReport) Render() string {
	tableValue := table.NewTable(u.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(u.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildUpliftOverrideReport(title string, items []*UpliftOverride, clockValue clock.Clock) *UpliftOverrideReport {
	groups := collections.GroupBy(items, func(entry *UpliftOverride) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *UpliftOverride) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &UpliftOverrideReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// UpliftOverrideDesk moves uplift overrides through their life cycle and keeps a journal of what it did.
type UpliftOverrideDesk struct {
	Store     UpliftOverrideStore
	Validator *UpliftOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *UpliftOverrideEngine
}

func (u *UpliftOverrideDesk) note(message string) {
	u.Journal = append(u.Journal, fmt.Sprintf("%v %v", u.Clock.Now(), message))
}

func (u *UpliftOverrideDesk) Start(code string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift override %v not found", code)
	}
	if err := u.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(UpliftOverrideStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (u *UpliftOverrideDesk) Close(code string, reason string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift override %v not found", code)
	}
	if item.IsTerminal() {
		u.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(UpliftOverrideStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (u *UpliftOverrideDesk) Evaluate(code string) (float64, error) {
	item, ok := u.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("uplift override %v not found", code)
	}
	result := u.Engine.Compute(item)
	u.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (u *UpliftOverrideDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range u.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := u.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		u.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewUpliftOverrideDesk(store UpliftOverrideStore, clockValue clock.Clock, flagsValue *flags.Registry) *UpliftOverrideDesk {
	return &UpliftOverrideDesk{
		Store:     store,
		Validator: DefaultUpliftOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultUpliftOverrideEngine(flagsValue),
	}
}

// ProbeUpliftOverride runs the default retry policy against a probe that succeeds late.
func ProbeUpliftOverride() int {
	policy := retry.DefaultPolicy("uplift-override")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeUpliftOverrideCode puts a uplift override code in its canonical UO- form.
func NormalizeUpliftOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "UO-") {
		return clean
	}
	return fmt.Sprintf("UO-%v", strings.ReplaceAll(clean, " ", "-"))
}
