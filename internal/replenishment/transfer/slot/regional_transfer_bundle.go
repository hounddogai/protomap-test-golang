package slot

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalTransferBundleStatus where a regional transfer bundle is in its life cycle.
type RegionalTransferBundleStatus string

const (
	RegionalTransferBundleStatusCreated   RegionalTransferBundleStatus = "created"
	RegionalTransferBundleStatusValidated RegionalTransferBundleStatus = "validated"
	RegionalTransferBundleStatusPublished RegionalTransferBundleStatus = "published"
	RegionalTransferBundleStatusRetired   RegionalTransferBundleStatus = "retired"
)

// RegionalTransferBundle is a regional transfer bundle. Its code is unique within a tenant.
type RegionalTransferBundle struct {
	Code      string
	Label     string
	Score     float64
	Locale    string
	Aisle     string
	Segment   string
	UpdatedAt int
	Ratio     float64
	Status    RegionalTransferBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalTransferBundle) IsTerminal() bool {
	switch r.Status {
	case RegionalTransferBundleStatusRetired:
		return true
	}
	return false
}

func (r *RegionalTransferBundle) CanMoveTo(next RegionalTransferBundleStatus) bool {
	switch r.Status {
	case RegionalTransferBundleStatusCreated:
		return next == RegionalTransferBundleStatusRetired
	case RegionalTransferBundleStatusValidated:
		switch next {
		case RegionalTransferBundleStatusRetired:
			return true
		}
		return false
	case RegionalTransferBundleStatusPublished:
		return next == RegionalTransferBundleStatusRetired
	}
	return false
}

func (r *RegionalTransferBundle) MoveTo(next RegionalTransferBundleStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional transfer bundle %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalTransferBundle) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Label)
}

func (r *RegionalTransferBundle) AdjustedExposure() float64 {
	return math.Round((r.Ratio-r.Score)*100) / 100
}

func (r *RegionalTransferBundle) Copy() *RegionalTransferBundle {
	return &RegionalTransferBundle{
		Code:      r.Code,
		Label:     r.Label,
		Score:     r.Score,
		Locale:    r.Locale,
		Aisle:     r.Aisle,
		Segment:   r.Segment,
		UpdatedAt: r.UpdatedAt,
		Ratio:     r.Ratio,
		Status:    r.Status,
	}
}

func (r *RegionalTransferBundle) GroupKey() string {
	return text.Normalize(r.Locale)
}

// NewRegionalTransferBundle starts a regional transfer bundle in status created.
func NewRegionalTransferBundle(code string, label string) *RegionalTransferBundle {
	return &RegionalTransferBundle{
		Code:      code,
		Label:     label,
		Score:     0.0,
		Locale:    "",
		Aisle:     "",
		Segment:   "",
		UpdatedAt: 0,
		Ratio:     0.0,
		Status:    RegionalTransferBundleStatusCreated,
	}
}

// RegionalTransferBundleRule is a rule a regional transfer bundle must pass. Check returns its problems, or
// none.
type RegionalTransferBundleRule interface {
	Check(item *RegionalTransferBundle) []string
}

type RegionalTransferBundleScoreRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalTransferBundleRule = (*RegionalTransferBundleScoreRangeRule)(nil)

func (r *RegionalTransferBundleScoreRangeRule) Check(item *RegionalTransferBundle) []string {
	value := item.Score
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalTransferBundleRatioRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalTransferBundleRule = (*RegionalTransferBundleRatioRangeRule)(nil)

func (r *RegionalTransferBundleRatioRangeRule) Check(item *RegionalTransferBundle) []string {
	value := item.Ratio
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, r.Max))
	}
	return problems
}

type RegionalTransferBundleAllowedCodeRule struct {
	Allowed []string
}

var _ RegionalTransferBundleRule = (*RegionalTransferBundleAllowedCodeRule)(nil)

func (r *RegionalTransferBundleAllowedCodeRule) Check(item *RegionalTransferBundle) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

type RegionalTransferBundleRequiredCodeRule struct {
	Message string
}

var _ RegionalTransferBundleRule = (*RegionalTransferBundleRequiredCodeRule)(nil)

func (r *RegionalTransferBundleRequiredCodeRule) Check(item *RegionalTransferBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RegionalTransferBundleValidator runs every rule of a regional transfer bundle.
type RegionalTransferBundleValidator struct {
	Rules []RegionalTransferBundleRule
}

func (r *RegionalTransferBundleValidator) Validate(item *RegionalTransferBundle) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RegionalTransferBundleValidator) RequireValid(item *RegionalTransferBundle) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalTransferBundleValidator) ValidateAll(items []*RegionalTransferBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalTransferBundleValidator() *RegionalTransferBundleValidator {
	return &RegionalTransferBundleValidator{
		Rules: []RegionalTransferBundleRule{
			&RegionalTransferBundleScoreRangeRule{Min: 2.2, Max: 2889.5},
			&RegionalTransferBundleRatioRangeRule{Min: 5.9, Max: 3346.1},
			&RegionalTransferBundleAllowedCodeRule{Allowed: []string{}},
			&RegionalTransferBundleRequiredCodeRule{Message: "regional transfer bundle needs a value"},
		},
	}
}

// RegionalTransferBundleStore keeps regional transfer bundles by code.
type RegionalTransferBundleStore interface {
	Find(code string) (*RegionalTransferBundle, bool)
	Save(item *RegionalTransferBundle)
	Remove(code string) bool
	List() []*RegionalTransferBundle
}

// MemoryRegionalTransferBundleStore keeps records in memory, in the order they were first saved.
type MemoryRegionalTransferBundleStore struct {
	Items map[string]*RegionalTransferBundle
	Order []string
}

var _ RegionalTransferBundleStore = (*MemoryRegionalTransferBundleStore)(nil)

func (m *MemoryRegionalTransferBundleStore) Find(code string) (*RegionalTransferBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalTransferBundleStore) Save(item *RegionalTransferBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalTransferBundleStore) Remove(code string) bool {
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

func (m *MemoryRegionalTransferBundleStore) List() []*RegionalTransferBundle {
	out := []*RegionalTransferBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalTransferBundleStore() RegionalTransferBundleStore {
	return &MemoryRegionalTransferBundleStore{Items: map[string]*RegionalTransferBundle{}, Order: []string{}}
}

// CachedRegionalTransferBundleStore serves reads from a short-lived cache in front of another store.
type CachedRegionalTransferBundleStore struct {
	Inner  RegionalTransferBundleStore
	Cache  *cache.TTLCache[*RegionalTransferBundle]
	Hits   int
	Misses int
}

var _ RegionalTransferBundleStore = (*CachedRegionalTransferBundleStore)(nil)

func (c *CachedRegionalTransferBundleStore) Find(code string) (*RegionalTransferBundle, bool) {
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

func (c *CachedRegionalTransferBundleStore) Save(item *RegionalTransferBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalTransferBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalTransferBundleStore) List() []*RegionalTransferBundle {
	return c.Inner.List()
}

func NewCachedRegionalTransferBundleStore(inner RegionalTransferBundleStore, ttl int, clockValue clock.Clock) RegionalTransferBundleStore {
	return &CachedRegionalTransferBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalTransferBundle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalTransferBundleQuery selects regional transfer bundles. Empty fields match all.
type RegionalTransferBundleQuery struct {
	Locale       string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (r *RegionalTransferBundleQuery) Matches(item *RegionalTransferBundle) bool {
	if r.Locale != "" && text.Normalize(item.Locale) != text.Normalize(r.Locale) {
		return false
	}
	if item.UpdatedAt < r.MinUpdatedAt {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalTransferBundleQuery) Apply(items []*RegionalTransferBundle) []*RegionalTransferBundle {
	matched := collections.Filter(items, func(candidate *RegionalTransferBundle) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalTransferBundles(store RegionalTransferBundleStore, query *RegionalTransferBundleQuery) []*RegionalTransferBundle {
	return query.Apply(store.List())
}

// RegionalTransferBundleStep is one step of the regional transfer bundle calculation.
type RegionalTransferBundleStep interface {
	Describe() string
	Adjust(item *RegionalTransferBundle, value float64) float64
}

type RegionalTransferBundleUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ RegionalTransferBundleStep = (*RegionalTransferBundleUpdatedAtOffsetAdjuster)(nil)

func (r *RegionalTransferBundleUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", r.Weight)
}

func (r *RegionalTransferBundleUpdatedAtOffsetAdjuster) Adjust(item *RegionalTransferBundle, value float64) float64 {
	return value + float64(item.UpdatedAt)*r.Weight
}

type PercentRegionalTransferBundleAdjuster struct {
	Percent float64
}

var _ RegionalTransferBundleStep = (*PercentRegionalTransferBundleAdjuster)(nil)

func (p *PercentRegionalTransferBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalTransferBundleAdjuster) Adjust(item *RegionalTransferBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapRegionalTransferBundleAdjuster struct {
	Cap float64
}

var _ RegionalTransferBundleStep = (*CapRegionalTransferBundleAdjuster)(nil)

func (c *CapRegionalTransferBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalTransferBundleAdjuster) Adjust(item *RegionalTransferBundle, value float64) float64 {
	return min(value, c.Cap)
}

type LocaleRegionalTransferBundleAdjuster struct {
	Factors map[string]float64
}

var _ RegionalTransferBundleStep = (*LocaleRegionalTransferBundleAdjuster)(nil)

func (l *LocaleRegionalTransferBundleAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleRegionalTransferBundleAdjuster) Adjust(item *RegionalTransferBundle, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// RegionalTransferBundleEngine runs the regional transfer bundle steps in order and keeps a trace of each.
type RegionalTransferBundleEngine struct {
	Steps   []RegionalTransferBundleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalTransferBundleEngine) Price(item *RegionalTransferBundle) float64 {
	current := item.AdjustedExposure()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalTransferBundleEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalTransferBundleEngine) EvaluateAll(items []*RegionalTransferBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRegionalTransferBundleEngine() *RegionalTransferBundleEngine {
	return &RegionalTransferBundleEngine{
		Steps: []RegionalTransferBundleStep{
			&RegionalTransferBundleUpdatedAtOffsetAdjuster{Weight: 1.22},
			&PercentRegionalTransferBundleAdjuster{Percent: -6.2},
			&CapRegionalTransferBundleAdjuster{Cap: 13084.0},
			&LocaleRegionalTransferBundleAdjuster{Factors: map[string]float64{"west": 1.35, "north": 0.75}},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 65601.3,
	}
}

// RegionalTransferBundleDesk moves regional transfer bundles through their life cycle and keeps a journal of
// what it did.
type RegionalTransferBundleDesk struct {
	Store     RegionalTransferBundleStore
	Validator *RegionalTransferBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RegionalTransferBundleEngine
}

func (r *RegionalTransferBundleDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalTransferBundleDesk) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional transfer bundle %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalTransferBundleStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *RegionalTransferBundleDesk) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional transfer bundle %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalTransferBundleStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *RegionalTransferBundleDesk) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("regional transfer bundle %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RegionalTransferBundleDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewRegionalTransferBundleDesk(store RegionalTransferBundleStore, clockValue clock.Clock) *RegionalTransferBundleDesk {
	return &RegionalTransferBundleDesk{
		Store:     store,
		Validator: DefaultRegionalTransferBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRegionalTransferBundleEngine(),
	}
}

// ClassifyRegionalTransferBundle names the band a regional transfer bundle score falls in.
func ClassifyRegionalTransferBundle(score float64) string {
	if score < 37.9 {
		return "medium"
	}
	if score < 40.8 {
		return "high"
	}
	if score < 46.4 {
		return "ok"
	}
	return "minimal"
}

func MergeRegionalTransferBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
