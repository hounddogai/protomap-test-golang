package quota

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

// TieredLocalizationPlanStatus where a tiered localization plan is in its life cycle.
type TieredLocalizationPlanStatus string

const (
	TieredLocalizationPlanStatusNew     TieredLocalizationPlanStatus = "new"
	TieredLocalizationPlanStatusQueued  TieredLocalizationPlanStatus = "queued"
	TieredLocalizationPlanStatusRunning TieredLocalizationPlanStatus = "running"
	TieredLocalizationPlanStatusDone    TieredLocalizationPlanStatus = "done"
	TieredLocalizationPlanStatusFailed  TieredLocalizationPlanStatus = "failed"
)

// TieredLocalizationPlan is a tiered localization plan as the localization team keeps it.
type TieredLocalizationPlan struct {
	Code         string
	Label        string
	ContactEmail string
	Active       bool
	Attempts     int
	Timezone     string
	OwnerID      string
	Reviewer     string
	Amount       float64
	Version      int
	Status       TieredLocalizationPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tlp *TieredLocalizationPlan) IsTerminal() bool {
	switch tlp.Status {
	case TieredLocalizationPlanStatusFailed:
		return true
	}
	return false
}

func (tlp *TieredLocalizationPlan) CanMoveTo(next TieredLocalizationPlanStatus) bool {
	switch tlp.Status {
	case TieredLocalizationPlanStatusNew:
		return next == TieredLocalizationPlanStatusRunning || next == TieredLocalizationPlanStatusFailed
	case TieredLocalizationPlanStatusQueued:
		switch next {
		case TieredLocalizationPlanStatusDone, TieredLocalizationPlanStatusFailed:
			return true
		}
		return false
	case TieredLocalizationPlanStatusRunning:
		return next == TieredLocalizationPlanStatusDone
	case TieredLocalizationPlanStatusDone:
		return next == TieredLocalizationPlanStatusFailed
	}
	return false
}

func (tlp *TieredLocalizationPlan) MoveTo(next TieredLocalizationPlanStatus) error {
	if !tlp.CanMoveTo(next) {
		return fmt.Errorf("tiered localization plan %v cannot move from %v to %v", tlp.Code, tlp.Status, next)
	}
	tlp.Status = next
	tlp.Version += 1
	return nil
}

func (tlp *TieredLocalizationPlan) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", tlp.Code, tlp.Label)
}

func (tlp *TieredLocalizationPlan) EffectiveExposure() float64 {
	return math.Round((float64(tlp.Version)-tlp.Amount)*100) / 100
}

func (tlp *TieredLocalizationPlan) Copy() *TieredLocalizationPlan {
	return &TieredLocalizationPlan{
		Code:         tlp.Code,
		Label:        tlp.Label,
		ContactEmail: tlp.ContactEmail,
		Active:       tlp.Active,
		Attempts:     tlp.Attempts,
		Timezone:     tlp.Timezone,
		OwnerID:      tlp.OwnerID,
		Reviewer:     tlp.Reviewer,
		Amount:       tlp.Amount,
		Version:      tlp.Version,
		Status:       tlp.Status,
	}
}

func (tlp *TieredLocalizationPlan) GroupKey() string {
	return text.Normalize(tlp.Label)
}

// NewTieredLocalizationPlan starts a tiered localization plan in status new.
func NewTieredLocalizationPlan(code string, label string) *TieredLocalizationPlan {
	return &TieredLocalizationPlan{
		Code:         code,
		Label:        label,
		ContactEmail: "",
		Active:       false,
		Attempts:     0,
		Timezone:     "",
		OwnerID:      "",
		Reviewer:     "",
		Amount:       0.0,
		Version:      0,
		Status:       TieredLocalizationPlanStatusNew,
	}
}

// TieredLocalizationPlanRule is a rule a tiered localization plan must pass. Check returns its problems, or
// none.
type TieredLocalizationPlanRule interface {
	Check(item *TieredLocalizationPlan) []string
}

type TieredLocalizationPlanRequiredContactEmailRule struct {
	Message string
}

var _ TieredLocalizationPlanRule = (*TieredLocalizationPlanRequiredContactEmailRule)(nil)

func (tlprcer *TieredLocalizationPlanRequiredContactEmailRule) Check(item *TieredLocalizationPlan) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{tlprcer.Message}
	}
	return []string{}
}

type TieredLocalizationPlanAmountRangeRule struct {
	Min float64
	Max float64
}

var _ TieredLocalizationPlanRule = (*TieredLocalizationPlanAmountRangeRule)(nil)

func (tlparr *TieredLocalizationPlanAmountRangeRule) Check(item *TieredLocalizationPlan) []string {
	value := item.Amount
	if value < tlparr.Min || value > tlparr.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, tlparr.Min, tlparr.Max)}
	}
	return []string{}
}

type TieredLocalizationPlanCodePrefixRule struct {
	Prefix string
}

var _ TieredLocalizationPlanRule = (*TieredLocalizationPlanCodePrefixRule)(nil)

func (tlpcpr *TieredLocalizationPlanCodePrefixRule) Check(item *TieredLocalizationPlan) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tlpcpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tlpcpr.Prefix)}
	}
	return []string{}
}

type TieredLocalizationPlanRequiredLabelRule struct {
	Message string
}

var _ TieredLocalizationPlanRule = (*TieredLocalizationPlanRequiredLabelRule)(nil)

func (tlprlr *TieredLocalizationPlanRequiredLabelRule) Check(item *TieredLocalizationPlan) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{tlprlr.Message}
	}
	return []string{}
}

// TieredLocalizationPlanValidator runs every rule of a tiered localization plan.
type TieredLocalizationPlanValidator struct {
	Rules []TieredLocalizationPlanRule
}

func (tlpv *TieredLocalizationPlanValidator) Validate(item *TieredLocalizationPlan) []string {
	problems := []string{}
	for _, rule := range tlpv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tlpv *TieredLocalizationPlanValidator) RequireValid(item *TieredLocalizationPlan) error {
	problems := tlpv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tlpv *TieredLocalizationPlanValidator) ValidateAll(items []*TieredLocalizationPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tlpv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredLocalizationPlanValidator() *TieredLocalizationPlanValidator {
	return &TieredLocalizationPlanValidator{
		Rules: []TieredLocalizationPlanRule{
			&TieredLocalizationPlanRequiredContactEmailRule{Message: "tiered localization plan needs an entry"},
			&TieredLocalizationPlanAmountRangeRule{Min: 7.6, Max: 1166.7},
			&TieredLocalizationPlanCodePrefixRule{Prefix: "Q"},
			&TieredLocalizationPlanRequiredLabelRule{Message: "tiered localization plan needs this field"},
		},
	}
}

// TieredLocalizationPlanStore keeps tiered localization plans by code.
type TieredLocalizationPlanStore interface {
	Find(code string) (*TieredLocalizationPlan, bool)
	Save(item *TieredLocalizationPlan)
	Remove(code string) bool
	List() []*TieredLocalizationPlan
}

// MemoryTieredLocalizationPlanStore keeps records in memory, in the order they were first saved.
type MemoryTieredLocalizationPlanStore struct {
	Items map[string]*TieredLocalizationPlan
	Order []string
}

var _ TieredLocalizationPlanStore = (*MemoryTieredLocalizationPlanStore)(nil)

func (m *MemoryTieredLocalizationPlanStore) Find(code string) (*TieredLocalizationPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredLocalizationPlanStore) Save(item *TieredLocalizationPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredLocalizationPlanStore) Remove(code string) bool {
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

func (m *MemoryTieredLocalizationPlanStore) List() []*TieredLocalizationPlan {
	out := []*TieredLocalizationPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredLocalizationPlanStore() TieredLocalizationPlanStore {
	return &MemoryTieredLocalizationPlanStore{Items: map[string]*TieredLocalizationPlan{}, Order: []string{}}
}

// CachedTieredLocalizationPlanStore serves reads from a short-lived cache in front of another store.
type CachedTieredLocalizationPlanStore struct {
	Inner  TieredLocalizationPlanStore
	Cache  *cache.TTLCache[*TieredLocalizationPlan]
	Hits   int
	Misses int
}

var _ TieredLocalizationPlanStore = (*CachedTieredLocalizationPlanStore)(nil)

func (c *CachedTieredLocalizationPlanStore) Find(code string) (*TieredLocalizationPlan, bool) {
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

func (c *CachedTieredLocalizationPlanStore) Save(item *TieredLocalizationPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredLocalizationPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredLocalizationPlanStore) List() []*TieredLocalizationPlan {
	return c.Inner.List()
}

func NewCachedTieredLocalizationPlanStore(inner TieredLocalizationPlanStore, ttl int, clockValue clock.Clock) TieredLocalizationPlanStore {
	return &CachedTieredLocalizationPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredLocalizationPlan](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredLocalizationPlanQuery selects tiered localization plans. Empty fields match all.
type TieredLocalizationPlanQuery struct {
	Label     string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (tlpq *TieredLocalizationPlanQuery) Matches(item *TieredLocalizationPlan) bool {
	if tlpq.Label != "" && text.Normalize(item.Label) != text.Normalize(tlpq.Label) {
		return false
	}
	if item.Amount < tlpq.MinAmount {
		return false
	}
	if len(tlpq.Statuses) > 0 && !slices.Contains(tlpq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tlpq *TieredLocalizationPlanQuery) Apply(items []*TieredLocalizationPlan) []*TieredLocalizationPlan {
	matched := collections.Filter(items, func(candidate *TieredLocalizationPlan) bool { return tlpq.Matches(candidate) })
	if tlpq.Limit > 0 && len(matched) > tlpq.Limit {
		return collections.Take(matched, tlpq.Limit)
	}
	return matched
}

func FindTieredLocalizationPlans(store TieredLocalizationPlanStore, query *TieredLocalizationPlanQuery) []*TieredLocalizationPlan {
	return query.Apply(store.List())
}

// TieredLocalizationPlanModifier is one step of the tiered localization plan calculation.
type TieredLocalizationPlanModifier interface {
	Describe() string
	Adjust(item *TieredLocalizationPlan, value float64) float64
}

type TieredLocalizationPlanVersionOffsetAdjuster struct {
	Weight float64
}

var _ TieredLocalizationPlanModifier = (*TieredLocalizationPlanVersionOffsetAdjuster)(nil)

func (tlpvoa *TieredLocalizationPlanVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", tlpvoa.Weight)
}

func (tlpvoa *TieredLocalizationPlanVersionOffsetAdjuster) Adjust(item *TieredLocalizationPlan, value float64) float64 {
	return value + float64(item.Version)*tlpvoa.Weight
}

type TieredTieredLocalizationPlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TieredLocalizationPlanModifier = (*TieredTieredLocalizationPlanAdjuster)(nil)

func (ttlpa *TieredTieredLocalizationPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttlpa.Bounds))
}

func (ttlpa *TieredTieredLocalizationPlanAdjuster) Adjust(item *TieredLocalizationPlan, value float64) float64 {
	for index := range len(ttlpa.Bounds) {
		if value <= ttlpa.Bounds[index] && index < len(ttlpa.Rates) {
			return value * ttlpa.Rates[index]
		}
	}
	return value
}

type PercentTieredLocalizationPlanAdjuster struct {
	Percent float64
}

var _ TieredLocalizationPlanModifier = (*PercentTieredLocalizationPlanAdjuster)(nil)

func (p *PercentTieredLocalizationPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredLocalizationPlanAdjuster) Adjust(item *TieredLocalizationPlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapTieredLocalizationPlanAdjuster struct {
	Cap float64
}

var _ TieredLocalizationPlanModifier = (*CapTieredLocalizationPlanAdjuster)(nil)

func (c *CapTieredLocalizationPlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTieredLocalizationPlanAdjuster) Adjust(item *TieredLocalizationPlan, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumTieredLocalizationPlanAdjuster struct {
	Minimum float64
}

var _ TieredLocalizationPlanModifier = (*MinimumTieredLocalizationPlanAdjuster)(nil)

func (m *MinimumTieredLocalizationPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTieredLocalizationPlanAdjuster) Adjust(item *TieredLocalizationPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LabelTieredLocalizationPlanAdjuster struct {
	Factors map[string]float64
}

var _ TieredLocalizationPlanModifier = (*LabelTieredLocalizationPlanAdjuster)(nil)

func (l *LabelTieredLocalizationPlanAdjuster) Describe() string {
	return "by label"
}

func (l *LabelTieredLocalizationPlanAdjuster) Adjust(item *TieredLocalizationPlan, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// TieredLocalizationPlanEngine runs the tiered localization plan steps in order and keeps a trace of each.
type TieredLocalizationPlanEngine struct {
	Steps   []TieredLocalizationPlanModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tlpe *TieredLocalizationPlanEngine) Price(item *TieredLocalizationPlan) float64 {
	current := item.EffectiveExposure()
	tlpe.Trace = []string{}
	for _, step := range tlpe.Steps {
		next := step.Adjust(item, current)
		tlpe.Trace = append(tlpe.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tlpe.Floor, tlpe.Ceiling)
}

func (tlpe *TieredLocalizationPlanEngine) Explain() string {
	return strings.Join(tlpe.Trace, "\n")
}

func (tlpe *TieredLocalizationPlanEngine) EvaluateAll(items []*TieredLocalizationPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tlpe.Price(item)
	}
	return results
}

func DefaultTieredLocalizationPlanEngine() *TieredLocalizationPlanEngine {
	return &TieredLocalizationPlanEngine{
		Steps: []TieredLocalizationPlanModifier{
			&TieredLocalizationPlanVersionOffsetAdjuster{Weight: 1.5},
			&TieredTieredLocalizationPlanAdjuster{
				Bounds: []float64{2241.0, 6422.0},
				Rates:  []float64{1.19, 0.87},
			},
			&PercentTieredLocalizationPlanAdjuster{Percent: -11.2},
			&CapTieredLocalizationPlanAdjuster{Cap: 23516.0},
			&MinimumTieredLocalizationPlanAdjuster{Minimum: 34.8},
			&LabelTieredLocalizationPlanAdjuster{
				Factors: map[string]float64{"central": 1.05, "south": 1.2, "east": 1.21},
			},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 4262.8,
	}
}

// TieredLocalizationPlanView how screens and exports show a tiered localization plan.
type TieredLocalizationPlanView struct {
	CodeText     string
	LabelText    string
	ContactEmail string
	ActiveText   string
	Attempts     string
	Timezone     string
	OwnerID      string
	Reviewer     string
	Amount       string
	Version      string
	StatusLabel  string
}

func ToTieredLocalizationPlanView(item *TieredLocalizationPlan) *TieredLocalizationPlanView {
	return &TieredLocalizationPlanView{
		CodeText:     item.Code,
		LabelText:    item.Label,
		ContactEmail: text.Truncate(item.ContactEmail, 120),
		ActiveText:   fmt.Sprintf("%v", item.Active),
		Attempts:     strconv.Itoa(item.Attempts),
		Timezone:     text.Truncate(item.Timezone, 64),
		OwnerID:      item.OwnerID,
		Reviewer:     text.Truncate(item.Reviewer, 80),
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Version:      strconv.Itoa(item.Version),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTieredLocalizationPlanViews(items []*TieredLocalizationPlan) []*TieredLocalizationPlanView {
	views := []*TieredLocalizationPlanView{}
	for _, item := range items {
		views = append(views, ToTieredLocalizationPlanView(item))
	}
	return views
}

func SumTieredLocalizationPlanView(view *TieredLocalizationPlanView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return float64(parsedAttempts) + parsedAmount + float64(parsedVersion), nil
}

// TieredLocalizationPlanReport totals of tiered localization plans by label.
type TieredLocalizationPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tlpr *TieredLocalizationPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tlpr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tlpr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tlpr *TieredLocalizationPlanReport) Render() string {
	tableValue := table.NewTable(tlpr.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tlpr.Totals)) {
		total := tlpr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tlpr.Totals)) {
		total := tlpr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tlpr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredLocalizationPlanReport(title string, items []*TieredLocalizationPlan, clockValue clock.Clock) *TieredLocalizationPlanReport {
	groups := collections.GroupBy(items, func(entry *TieredLocalizationPlan) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TieredLocalizationPlan) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &TieredLocalizationPlanReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// TieredLocalizationPlanDesk moves tiered localization plans through their life cycle and keeps a journal of
// what it did.
type TieredLocalizationPlanDesk struct {
	Store     TieredLocalizationPlanStore
	Validator *TieredLocalizationPlanValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TieredLocalizationPlanEngine
}

func (tlpd *TieredLocalizationPlanDesk) note(message string) {
	tlpd.Journal = append(tlpd.Journal, fmt.Sprintf("%v %v", tlpd.Clock.Now(), message))
}

func (tlpd *TieredLocalizationPlanDesk) Submit(code string) error {
	item, ok := tlpd.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered localization plan %v not found", code)
	}
	if err := tlpd.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredLocalizationPlanStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tlpd.Store.Save(item)
	tlpd.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (tlpd *TieredLocalizationPlanDesk) Finish(code string, reason string) error {
	item, ok := tlpd.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered localization plan %v not found", code)
	}
	if item.IsTerminal() {
		tlpd.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredLocalizationPlanStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tlpd.Store.Save(item)
	tlpd.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (tlpd *TieredLocalizationPlanDesk) Quote(code string) (float64, error) {
	item, ok := tlpd.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("tiered localization plan %v not found", code)
	}
	result := tlpd.Engine.Price(item)
	tlpd.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tlpd *TieredLocalizationPlanDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range tlpd.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tlpd.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tlpd.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredLocalizationPlanDesk(store TieredLocalizationPlanStore, clockValue clock.Clock) *TieredLocalizationPlanDesk {
	return &TieredLocalizationPlanDesk{
		Store:     store,
		Validator: DefaultTieredLocalizationPlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTieredLocalizationPlanEngine(),
	}
}

// NormalizeTieredLocalizationPlanCode puts a tiered localization plan code in its canonical TLP- form.
func NormalizeTieredLocalizationPlanCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TLP-") {
		return clean
	}
	return fmt.Sprintf("TLP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeTieredLocalizationPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
