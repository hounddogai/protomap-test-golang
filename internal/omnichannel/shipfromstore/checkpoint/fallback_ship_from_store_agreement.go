package checkpoint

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

// FallbackShipFromStoreAgreementStatus where a fallback ship from store agreement is in its life cycle.
type FallbackShipFromStoreAgreementStatus string

const (
	FallbackShipFromStoreAgreementStatusPlanned    FallbackShipFromStoreAgreementStatus = "planned"
	FallbackShipFromStoreAgreementStatusScheduled  FallbackShipFromStoreAgreementStatus = "scheduled"
	FallbackShipFromStoreAgreementStatusInProgress FallbackShipFromStoreAgreementStatus = "in_progress"
	FallbackShipFromStoreAgreementStatusCompleted  FallbackShipFromStoreAgreementStatus = "completed"
	FallbackShipFromStoreAgreementStatusCancelled  FallbackShipFromStoreAgreementStatus = "cancelled"
)

// FallbackShipFromStoreAgreement is one fallback ship from store agreement, with what the planners need to
// act on it.
type FallbackShipFromStoreAgreement struct {
	Code     string
	Title    string
	Attempts int
	Ceiling  float64
	PackSize int
	Tags     []string
	Version  int
	Score    float64
	Status   FallbackShipFromStoreAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackShipFromStoreAgreement) IsTerminal() bool {
	switch f.Status {
	case FallbackShipFromStoreAgreementStatusCancelled:
		return true
	}
	return false
}

func (f *FallbackShipFromStoreAgreement) CanMoveTo(next FallbackShipFromStoreAgreementStatus) bool {
	switch f.Status {
	case FallbackShipFromStoreAgreementStatusPlanned:
		switch next {
		case FallbackShipFromStoreAgreementStatusScheduled, FallbackShipFromStoreAgreementStatusCompleted:
			return true
		}
		return false
	case FallbackShipFromStoreAgreementStatusScheduled:
		switch next {
		case FallbackShipFromStoreAgreementStatusCompleted:
			return true
		}
		return false
	case FallbackShipFromStoreAgreementStatusInProgress:
		return next == FallbackShipFromStoreAgreementStatusCompleted
	case FallbackShipFromStoreAgreementStatusCompleted:
		return next == FallbackShipFromStoreAgreementStatusCancelled
	}
	return false
}

func (f *FallbackShipFromStoreAgreement) MoveTo(next FallbackShipFromStoreAgreementStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback ship from store agreement %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Version += 1
	return nil
}

func (f *FallbackShipFromStoreAgreement) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Title)
}

func (f *FallbackShipFromStoreAgreement) HasTag(tag string) bool {
	for _, candidate := range f.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (f *FallbackShipFromStoreAgreement) ProjectedVolume() float64 {
	return math.Round(f.Ceiling*f.Score*100) / 100
}

func (f *FallbackShipFromStoreAgreement) Copy() *FallbackShipFromStoreAgreement {
	return &FallbackShipFromStoreAgreement{
		Code:     f.Code,
		Title:    f.Title,
		Attempts: f.Attempts,
		Ceiling:  f.Ceiling,
		PackSize: f.PackSize,
		Tags:     f.Tags,
		Version:  f.Version,
		Score:    f.Score,
		Status:   f.Status,
	}
}

func (f *FallbackShipFromStoreAgreement) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFallbackShipFromStoreAgreement starts a fallback ship from store agreement in status planned.
func NewFallbackShipFromStoreAgreement(code string, title string) *FallbackShipFromStoreAgreement {
	return &FallbackShipFromStoreAgreement{
		Code:     code,
		Title:    title,
		Attempts: 0,
		Ceiling:  0.0,
		PackSize: 0,
		Tags:     []string{},
		Version:  0,
		Score:    0.0,
		Status:   FallbackShipFromStoreAgreementStatusPlanned,
	}
}

// FallbackShipFromStoreAgreementRule is a rule a fallback ship from store agreement must pass. Check returns
// its problems, or none.
type FallbackShipFromStoreAgreementRule interface {
	Check(item *FallbackShipFromStoreAgreement) []string
}

type FallbackShipFromStoreAgreementPackSizeRangeRule struct {
	Min int
	Max int
}

var _ FallbackShipFromStoreAgreementRule = (*FallbackShipFromStoreAgreementPackSizeRangeRule)(nil)

func (f *FallbackShipFromStoreAgreementPackSizeRangeRule) Check(item *FallbackShipFromStoreAgreement) []string {
	value := item.PackSize
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, f.Max))
	}
	return problems
}

type FallbackShipFromStoreAgreementCodePrefixRule struct {
	Prefix string
}

var _ FallbackShipFromStoreAgreementRule = (*FallbackShipFromStoreAgreementCodePrefixRule)(nil)

func (f *FallbackShipFromStoreAgreementCodePrefixRule) Check(item *FallbackShipFromStoreAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FallbackShipFromStoreAgreementAllowedCodeRule struct {
	Allowed []string
}

var _ FallbackShipFromStoreAgreementRule = (*FallbackShipFromStoreAgreementAllowedCodeRule)(nil)

func (f *FallbackShipFromStoreAgreementAllowedCodeRule) Check(item *FallbackShipFromStoreAgreement) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is duplicated", item.Code)}
	}
	return []string{}
}

type FallbackShipFromStoreAgreementRequiredCodeRule struct {
	Message string
}

var _ FallbackShipFromStoreAgreementRule = (*FallbackShipFromStoreAgreementRequiredCodeRule)(nil)

func (f *FallbackShipFromStoreAgreementRequiredCodeRule) Check(item *FallbackShipFromStoreAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackShipFromStoreAgreementRequiredTitleRule struct {
	Message string
}

var _ FallbackShipFromStoreAgreementRule = (*FallbackShipFromStoreAgreementRequiredTitleRule)(nil)

func (f *FallbackShipFromStoreAgreementRequiredTitleRule) Check(item *FallbackShipFromStoreAgreement) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FallbackShipFromStoreAgreementValidator runs every rule of a fallback ship from store agreement.
type FallbackShipFromStoreAgreementValidator struct {
	Rules []FallbackShipFromStoreAgreementRule
}

func (f *FallbackShipFromStoreAgreementValidator) Validate(item *FallbackShipFromStoreAgreement) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackShipFromStoreAgreementValidator) RequireValid(item *FallbackShipFromStoreAgreement) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackShipFromStoreAgreementValidator) ValidateAll(items []*FallbackShipFromStoreAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackShipFromStoreAgreementValidator() *FallbackShipFromStoreAgreementValidator {
	return &FallbackShipFromStoreAgreementValidator{
		Rules: []FallbackShipFromStoreAgreementRule{
			&FallbackShipFromStoreAgreementPackSizeRangeRule{Min: 64, Max: 255},
			&FallbackShipFromStoreAgreementCodePrefixRule{Prefix: "Q"},
			&FallbackShipFromStoreAgreementAllowedCodeRule{Allowed: []string{"primary", "lenient", "seasonal"}},
			&FallbackShipFromStoreAgreementRequiredCodeRule{
				Message: "fallback ship from store agreement needs this field",
			},
			&FallbackShipFromStoreAgreementRequiredTitleRule{
				Message: "fallback ship from store agreement needs an entry",
			},
		},
	}
}

// FallbackShipFromStoreAgreementStore keeps fallback ship from store agreements by code.
type FallbackShipFromStoreAgreementStore interface {
	Find(code string) (*FallbackShipFromStoreAgreement, bool)
	Save(item *FallbackShipFromStoreAgreement)
	Remove(code string) bool
	List() []*FallbackShipFromStoreAgreement
}

// MemoryFallbackShipFromStoreAgreementStore keeps records in memory, in the order they were first saved.
type MemoryFallbackShipFromStoreAgreementStore struct {
	Items map[string]*FallbackShipFromStoreAgreement
	Order []string
}

var _ FallbackShipFromStoreAgreementStore = (*MemoryFallbackShipFromStoreAgreementStore)(nil)

func (m *MemoryFallbackShipFromStoreAgreementStore) Find(code string) (*FallbackShipFromStoreAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackShipFromStoreAgreementStore) Save(item *FallbackShipFromStoreAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackShipFromStoreAgreementStore) Remove(code string) bool {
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

func (m *MemoryFallbackShipFromStoreAgreementStore) List() []*FallbackShipFromStoreAgreement {
	out := []*FallbackShipFromStoreAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackShipFromStoreAgreementStore() FallbackShipFromStoreAgreementStore {
	return &MemoryFallbackShipFromStoreAgreementStore{
		Items: map[string]*FallbackShipFromStoreAgreement{},
		Order: []string{},
	}
}

// CachedFallbackShipFromStoreAgreementStore serves reads from a short-lived cache in front of another store.
type CachedFallbackShipFromStoreAgreementStore struct {
	Inner  FallbackShipFromStoreAgreementStore
	Cache  *cache.TTLCache[*FallbackShipFromStoreAgreement]
	Hits   int
	Misses int
}

var _ FallbackShipFromStoreAgreementStore = (*CachedFallbackShipFromStoreAgreementStore)(nil)

func (c *CachedFallbackShipFromStoreAgreementStore) Find(code string) (*FallbackShipFromStoreAgreement, bool) {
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

func (c *CachedFallbackShipFromStoreAgreementStore) Save(item *FallbackShipFromStoreAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackShipFromStoreAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackShipFromStoreAgreementStore) List() []*FallbackShipFromStoreAgreement {
	return c.Inner.List()
}

func NewCachedFallbackShipFromStoreAgreementStore(inner FallbackShipFromStoreAgreementStore, ttl int, clockValue clock.Clock) FallbackShipFromStoreAgreementStore {
	return &CachedFallbackShipFromStoreAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackShipFromStoreAgreement](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackShipFromStoreAgreementQuery selects fallback ship from store agreements. Empty fields match all.
type FallbackShipFromStoreAgreementQuery struct {
	Title      string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (f *FallbackShipFromStoreAgreementQuery) Matches(item *FallbackShipFromStoreAgreement) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.Version < f.MinVersion {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackShipFromStoreAgreementQuery) Apply(items []*FallbackShipFromStoreAgreement) []*FallbackShipFromStoreAgreement {
	matched := collections.Filter(items, func(candidate *FallbackShipFromStoreAgreement) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackShipFromStoreAgreements(store FallbackShipFromStoreAgreementStore, query *FallbackShipFromStoreAgreementQuery) []*FallbackShipFromStoreAgreement {
	return query.Apply(store.List())
}

// FallbackShipFromStoreAgreementStep is one step of the fallback ship from store agreement calculation.
type FallbackShipFromStoreAgreementStep interface {
	Describe() string
	Adjust(item *FallbackShipFromStoreAgreement, value float64) float64
}

type CapFallbackShipFromStoreAgreementAdjuster struct {
	Cap float64
}

var _ FallbackShipFromStoreAgreementStep = (*CapFallbackShipFromStoreAgreementAdjuster)(nil)

func (c *CapFallbackShipFromStoreAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackShipFromStoreAgreementAdjuster) Adjust(item *FallbackShipFromStoreAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingFallbackShipFromStoreAgreementAdjuster struct {
	Step float64
}

var _ FallbackShipFromStoreAgreementStep = (*RoundingFallbackShipFromStoreAgreementAdjuster)(nil)

func (r *RoundingFallbackShipFromStoreAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackShipFromStoreAgreementAdjuster) Adjust(item *FallbackShipFromStoreAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedFallbackShipFromStoreAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackShipFromStoreAgreementStep = (*FlaggedFallbackShipFromStoreAgreementAdjuster)(nil)

func (f *FlaggedFallbackShipFromStoreAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackShipFromStoreAgreementAdjuster) Adjust(item *FallbackShipFromStoreAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// FallbackShipFromStoreAgreementEngine runs the fallback ship from store agreement steps in order and keeps a
// trace of each.
type FallbackShipFromStoreAgreementEngine struct {
	Steps   []FallbackShipFromStoreAgreementStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackShipFromStoreAgreementEngine) Run(item *FallbackShipFromStoreAgreement) float64 {
	current := item.ProjectedVolume()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FallbackShipFromStoreAgreementEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackShipFromStoreAgreementEngine) EvaluateAll(items []*FallbackShipFromStoreAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Run(item)
	}
	return results
}

func DefaultFallbackShipFromStoreAgreementEngine(flagsValue *flags.Registry) *FallbackShipFromStoreAgreementEngine {
	return &FallbackShipFromStoreAgreementEngine{
		Steps: []FallbackShipFromStoreAgreementStep{
			&CapFallbackShipFromStoreAgreementAdjuster{Cap: 21684.0},
			&RoundingFallbackShipFromStoreAgreementAdjuster{Step: 0.05},
			&FlaggedFallbackShipFromStoreAgreementAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-ship-from-store-agreement-default",
				Percent: 0.2,
			},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 72981.5,
	}
}

// FallbackShipFromStoreAgreementReport totals of fallback ship from store agreements by title.
type FallbackShipFromStoreAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackShipFromStoreAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackShipFromStoreAgreementReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFallbackShipFromStoreAgreementReport(title string, items []*FallbackShipFromStoreAgreement, clockValue clock.Clock) *FallbackShipFromStoreAgreementReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &FallbackShipFromStoreAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// FallbackShipFromStoreAgreementDesk moves fallback ship from store agreements through their life cycle and
// keeps a journal of what it did.
type FallbackShipFromStoreAgreementDesk struct {
	Store     FallbackShipFromStoreAgreementStore
	Validator *FallbackShipFromStoreAgreementValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackShipFromStoreAgreementEngine
}

func (f *FallbackShipFromStoreAgreementDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackShipFromStoreAgreementDesk) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback ship from store agreement %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackShipFromStoreAgreementStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (f *FallbackShipFromStoreAgreementDesk) Retire(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback ship from store agreement %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackShipFromStoreAgreementStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (f *FallbackShipFromStoreAgreementDesk) Evaluate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback ship from store agreement %v not found", code)
	}
	result := f.Engine.Run(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackShipFromStoreAgreementDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFallbackShipFromStoreAgreementDesk(store FallbackShipFromStoreAgreementStore, clockValue clock.Clock, flagsValue *flags.Registry) *FallbackShipFromStoreAgreementDesk {
	return &FallbackShipFromStoreAgreementDesk{
		Store:     store,
		Validator: DefaultFallbackShipFromStoreAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackShipFromStoreAgreementEngine(flagsValue),
	}
}

func FallbackShipFromStoreAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeFallbackShipFromStoreAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
