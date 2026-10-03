package quota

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// UpliftAgreementStatus where a uplift agreement is in its life cycle.
type UpliftAgreementStatus string

const (
	UpliftAgreementStatusCreated   UpliftAgreementStatus = "created"
	UpliftAgreementStatusValidated UpliftAgreementStatus = "validated"
	UpliftAgreementStatusPublished UpliftAgreementStatus = "published"
	UpliftAgreementStatusRetired   UpliftAgreementStatus = "retired"
)

// UpliftAgreement is a uplift agreement as the uplift team keeps it.
type UpliftAgreement struct {
	Code     string
	Label    string
	SKU      string
	Pinned   bool
	StartsAt int
	Status   UpliftAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftAgreement) IsTerminal() bool {
	switch u.Status {
	case UpliftAgreementStatusRetired:
		return true
	}
	return false
}

func (u *UpliftAgreement) CanMoveTo(next UpliftAgreementStatus) bool {
	switch u.Status {
	case UpliftAgreementStatusCreated:
		return next == UpliftAgreementStatusRetired
	case UpliftAgreementStatusValidated:
		switch next {
		case UpliftAgreementStatusPublished:
			return true
		}
		return false
	case UpliftAgreementStatusPublished:
		switch next {
		case UpliftAgreementStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (u *UpliftAgreement) MoveTo(next UpliftAgreementStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift agreement %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	u.StartsAt = int(time.Now().Unix())
	return nil
}

func (u *UpliftAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", u.Code, u.Label)
}

func (u *UpliftAgreement) MeasuredValue() float64 {
	return float64(u.StartsAt)
}

func (u *UpliftAgreement) Copy() *UpliftAgreement {
	return &UpliftAgreement{
		Code:     u.Code,
		Label:    u.Label,
		SKU:      u.SKU,
		Pinned:   u.Pinned,
		StartsAt: u.StartsAt,
		Status:   u.Status,
	}
}

func (u *UpliftAgreement) GroupKey() string {
	return text.Normalize(u.Label)
}

// NewUpliftAgreement starts a uplift agreement in status created.
func NewUpliftAgreement(code string, label string) *UpliftAgreement {
	return &UpliftAgreement{
		Code:     code,
		Label:    label,
		SKU:      "",
		Pinned:   false,
		StartsAt: 0,
		Status:   UpliftAgreementStatusCreated,
	}
}

// UpliftAgreementRule is a rule a uplift agreement must pass. Check returns its problems, or none.
type UpliftAgreementRule interface {
	Check(item *UpliftAgreement) []string
}

type UpliftAgreementRequiredLabelRule struct {
	Message string
}

var _ UpliftAgreementRule = (*UpliftAgreementRequiredLabelRule)(nil)

func (u *UpliftAgreementRequiredLabelRule) Check(item *UpliftAgreement) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftAgreementRequiredSKURule struct {
	Message string
}

var _ UpliftAgreementRule = (*UpliftAgreementRequiredSKURule)(nil)

func (u *UpliftAgreementRequiredSKURule) Check(item *UpliftAgreement) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftAgreementSKULengthRule struct {
	MaxLength int
}

var _ UpliftAgreementRule = (*UpliftAgreementSKULengthRule)(nil)

func (u *UpliftAgreementSKULengthRule) Check(item *UpliftAgreement) []string {
	size := len(item.SKU)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftAgreementStartsAtRangeRule struct {
	Min int
	Max int
}

var _ UpliftAgreementRule = (*UpliftAgreementStartsAtRangeRule)(nil)

func (u *UpliftAgreementStartsAtRangeRule) Check(item *UpliftAgreement) []string {
	value := item.StartsAt
	if value < u.Min || value > u.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, u.Min, u.Max)}
	}
	return []string{}
}

// UpliftAgreementValidator runs every rule of a uplift agreement.
type UpliftAgreementValidator struct {
	Rules []UpliftAgreementRule
}

func (u *UpliftAgreementValidator) Validate(item *UpliftAgreement) []string {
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

func (u *UpliftAgreementValidator) RequireValid(item *UpliftAgreement) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftAgreementValidator) ValidateAll(items []*UpliftAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftAgreementValidator() *UpliftAgreementValidator {
	return &UpliftAgreementValidator{
		Rules: []UpliftAgreementRule{
			&UpliftAgreementRequiredLabelRule{Message: "uplift agreement needs a value"},
			&UpliftAgreementRequiredSKURule{Message: "uplift agreement needs an entry"},
			&UpliftAgreementSKULengthRule{MaxLength: 16},
			&UpliftAgreementStartsAtRangeRule{Min: 80, Max: 86400},
		},
	}
}

// UpliftAgreementStore keeps uplift agreements by code.
type UpliftAgreementStore interface {
	Find(code string) (*UpliftAgreement, bool)
	Save(item *UpliftAgreement)
	Remove(code string) bool
	List() []*UpliftAgreement
}

// MemoryUpliftAgreementStore keeps records in memory, in the order they were first saved.
type MemoryUpliftAgreementStore struct {
	Items map[string]*UpliftAgreement
	Order []string
}

var _ UpliftAgreementStore = (*MemoryUpliftAgreementStore)(nil)

func (m *MemoryUpliftAgreementStore) Find(code string) (*UpliftAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftAgreementStore) Save(item *UpliftAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftAgreementStore) Remove(code string) bool {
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

func (m *MemoryUpliftAgreementStore) List() []*UpliftAgreement {
	out := []*UpliftAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftAgreementStore() UpliftAgreementStore {
	return &MemoryUpliftAgreementStore{Items: map[string]*UpliftAgreement{}, Order: []string{}}
}

// CachedUpliftAgreementStore serves reads from a short-lived cache in front of another store.
type CachedUpliftAgreementStore struct {
	Inner  UpliftAgreementStore
	Cache  *cache.TTLCache[*UpliftAgreement]
	Hits   int
	Misses int
}

var _ UpliftAgreementStore = (*CachedUpliftAgreementStore)(nil)

func (c *CachedUpliftAgreementStore) Find(code string) (*UpliftAgreement, bool) {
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

func (c *CachedUpliftAgreementStore) Save(item *UpliftAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftAgreementStore) List() []*UpliftAgreement {
	return c.Inner.List()
}

func NewCachedUpliftAgreementStore(inner UpliftAgreementStore, ttl int, clockValue clock.Clock) UpliftAgreementStore {
	return &CachedUpliftAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftAgreement](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftAgreementQuery selects uplift agreements. Empty fields match all.
type UpliftAgreementQuery struct {
	Label       string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (u *UpliftAgreementQuery) Matches(item *UpliftAgreement) bool {
	if u.Label != "" && text.Normalize(item.Label) != text.Normalize(u.Label) {
		return false
	}
	if item.StartsAt < u.MinStartsAt {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftAgreementQuery) Apply(items []*UpliftAgreement) []*UpliftAgreement {
	matched := collections.Filter(items, func(candidate *UpliftAgreement) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftAgreements(store UpliftAgreementStore, query *UpliftAgreementQuery) []*UpliftAgreement {
	return query.Apply(store.List())
}

// UpliftAgreementModifier is one step of the uplift agreement calculation.
type UpliftAgreementModifier interface {
	Describe() string
	Adjust(item *UpliftAgreement, value float64) float64
}

type RoundingUpliftAgreementAdjuster struct {
	Step float64
}

var _ UpliftAgreementModifier = (*RoundingUpliftAgreementAdjuster)(nil)

func (r *RoundingUpliftAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingUpliftAgreementAdjuster) Adjust(item *UpliftAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelUpliftAgreementAdjuster struct {
	Factors map[string]float64
}

var _ UpliftAgreementModifier = (*LabelUpliftAgreementAdjuster)(nil)

func (l *LabelUpliftAgreementAdjuster) Describe() string {
	return "by label"
}

func (l *LabelUpliftAgreementAdjuster) Adjust(item *UpliftAgreement, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumUpliftAgreementAdjuster struct {
	Minimum float64
}

var _ UpliftAgreementModifier = (*MinimumUpliftAgreementAdjuster)(nil)

func (m *MinimumUpliftAgreementAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumUpliftAgreementAdjuster) Adjust(item *UpliftAgreement, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapUpliftAgreementAdjuster struct {
	Cap float64
}

var _ UpliftAgreementModifier = (*CapUpliftAgreementAdjuster)(nil)

func (c *CapUpliftAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapUpliftAgreementAdjuster) Adjust(item *UpliftAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type TieredUpliftAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ UpliftAgreementModifier = (*TieredUpliftAgreementAdjuster)(nil)

func (tuaa *TieredUpliftAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tuaa.Bounds))
}

func (tuaa *TieredUpliftAgreementAdjuster) Adjust(item *UpliftAgreement, value float64) float64 {
	for index := range len(tuaa.Bounds) {
		if value <= tuaa.Bounds[index] && index < len(tuaa.Rates) {
			return value * tuaa.Rates[index]
		}
	}
	return value
}

// UpliftAgreementEngine runs the uplift agreement steps in order and keeps a trace of each.
type UpliftAgreementEngine struct {
	Steps   []UpliftAgreementModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftAgreementEngine) Evaluate(item *UpliftAgreement) float64 {
	current := item.MeasuredValue()
	u.Trace = []string{}
	for _, step := range u.Steps {
		next := step.Adjust(item, current)
		u.Trace = append(u.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, u.Floor, u.Ceiling)
}

func (u *UpliftAgreementEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftAgreementEngine) EvaluateAll(items []*UpliftAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Evaluate(item)
	}
	return results
}

func DefaultUpliftAgreementEngine() *UpliftAgreementEngine {
	return &UpliftAgreementEngine{
		Steps: []UpliftAgreementModifier{
			&RoundingUpliftAgreementAdjuster{Step: 0.5},
			&LabelUpliftAgreementAdjuster{Factors: map[string]float64{"online": 1.37, "east": 1.39}},
			&MinimumUpliftAgreementAdjuster{Minimum: 1.2},
			&CapUpliftAgreementAdjuster{Cap: 26916.0},
			&TieredUpliftAgreementAdjuster{
				Bounds: []float64{1200.0, 1397.0, 3326.0, 6210.0},
				Rates:  []float64{1.08, 1.12, 0.94, 1.02},
			},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 14061.9,
	}
}

// UpliftAgreementReport totals of uplift agreements by label.
type UpliftAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (u *UpliftAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(u.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return u.Totals[key] })
	return collections.Take(ranked, count)
}

func (u *UpliftAgreementReport) Render() string {
	tableValue := table.NewTable(u.Title, []string{"label", "count", "total", "share"})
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

func BuildUpliftAgreementReport(title string, items []*UpliftAgreement, clockValue clock.Clock) *UpliftAgreementReport {
	groups := collections.GroupBy(items, func(entry *UpliftAgreement) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *UpliftAgreement) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &UpliftAgreementReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// UpliftAgreementDesk moves uplift agreements through their life cycle and keeps a journal of what it did.
type UpliftAgreementDesk struct {
	Store     UpliftAgreementStore
	Validator *UpliftAgreementValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *UpliftAgreementEngine
}

func (u *UpliftAgreementDesk) note(message string) {
	u.Journal = append(u.Journal, fmt.Sprintf("%v %v", u.Clock.Now(), message))
}

func (u *UpliftAgreementDesk) Submit(code string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift agreement %v not found", code)
	}
	if err := u.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(UpliftAgreementStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (u *UpliftAgreementDesk) Finish(code string, reason string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift agreement %v not found", code)
	}
	if item.IsTerminal() {
		u.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(UpliftAgreementStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (u *UpliftAgreementDesk) Evaluate(code string) (float64, error) {
	item, ok := u.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("uplift agreement %v not found", code)
	}
	result := u.Engine.Evaluate(item)
	u.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (u *UpliftAgreementDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range u.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewUpliftAgreementDesk(store UpliftAgreementStore, clockValue clock.Clock) *UpliftAgreementDesk {
	return &UpliftAgreementDesk{
		Store:     store,
		Validator: DefaultUpliftAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultUpliftAgreementEngine(),
	}
}

func MergeUpliftAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func UpliftAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
