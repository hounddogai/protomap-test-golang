package template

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

// TieredChargebackPlanStatus where a tiered chargeback plan is in its life cycle.
type TieredChargebackPlanStatus string

const (
	TieredChargebackPlanStatusRequested TieredChargebackPlanStatus = "requested"
	TieredChargebackPlanStatusGranted   TieredChargebackPlanStatus = "granted"
	TieredChargebackPlanStatusRevoked   TieredChargebackPlanStatus = "revoked"
	TieredChargebackPlanStatusExpired   TieredChargebackPlanStatus = "expired"
)

// TieredChargebackPlan is a tiered chargeback plan as the chargeback team keeps it.
type TieredChargebackPlan struct {
	Code       string
	Name       string
	Threshold  float64
	ListPrice  float64
	Archived   bool
	FloorValue float64
	Status     TieredChargebackPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tcp *TieredChargebackPlan) IsTerminal() bool {
	switch tcp.Status {
	case TieredChargebackPlanStatusExpired:
		return true
	}
	return false
}

func (tcp *TieredChargebackPlan) CanMoveTo(next TieredChargebackPlanStatus) bool {
	switch tcp.Status {
	case TieredChargebackPlanStatusRequested:
		switch next {
		case TieredChargebackPlanStatusExpired:
			return true
		}
		return false
	case TieredChargebackPlanStatusGranted:
		return next == TieredChargebackPlanStatusExpired
	case TieredChargebackPlanStatusRevoked:
		switch next {
		case TieredChargebackPlanStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (tcp *TieredChargebackPlan) MoveTo(next TieredChargebackPlanStatus) error {
	if !tcp.CanMoveTo(next) {
		return fmt.Errorf("tiered chargeback plan %v cannot move from %v to %v", tcp.Code, tcp.Status, next)
	}
	tcp.Status = next
	return nil
}

func (tcp *TieredChargebackPlan) Label() string {
	return fmt.Sprintf("%v %v", "tiered chargeback plan", tcp.Code)
}

func (tcp *TieredChargebackPlan) EffectiveLoad() float64 {
	return math.Round((tcp.FloorValue+tcp.ListPrice)*100) / 100
}

func (tcp *TieredChargebackPlan) Copy() *TieredChargebackPlan {
	return &TieredChargebackPlan{
		Code:       tcp.Code,
		Name:       tcp.Name,
		Threshold:  tcp.Threshold,
		ListPrice:  tcp.ListPrice,
		Archived:   tcp.Archived,
		FloorValue: tcp.FloorValue,
		Status:     tcp.Status,
	}
}

func (tcp *TieredChargebackPlan) GroupKey() string {
	return text.Normalize(tcp.Name)
}

// NewTieredChargebackPlan starts a tiered chargeback plan in status requested.
func NewTieredChargebackPlan(code string, name string) *TieredChargebackPlan {
	return &TieredChargebackPlan{
		Code:       code,
		Name:       name,
		Threshold:  0.0,
		ListPrice:  0.0,
		Archived:   false,
		FloorValue: 0.0,
		Status:     TieredChargebackPlanStatusRequested,
	}
}

// TieredChargebackPlanRule is a rule a tiered chargeback plan must pass. Check returns its problems, or none.
type TieredChargebackPlanRule interface {
	Check(item *TieredChargebackPlan) []string
}

type TieredChargebackPlanRequiredCodeRule struct {
	Message string
}

var _ TieredChargebackPlanRule = (*TieredChargebackPlanRequiredCodeRule)(nil)

func (tcprcr *TieredChargebackPlanRequiredCodeRule) Check(item *TieredChargebackPlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tcprcr.Message}
	}
	return []string{}
}

type TieredChargebackPlanFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ TieredChargebackPlanRule = (*TieredChargebackPlanFloorValueRangeRule)(nil)

func (tcpfvrr *TieredChargebackPlanFloorValueRangeRule) Check(item *TieredChargebackPlan) []string {
	value := item.FloorValue
	problems := []string{}
	if value < tcpfvrr.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, tcpfvrr.Min))
	}
	if value > tcpfvrr.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, tcpfvrr.Max))
	}
	return problems
}

type TieredChargebackPlanNameLengthRule struct {
	MaxLength int
}

var _ TieredChargebackPlanRule = (*TieredChargebackPlanNameLengthRule)(nil)

func (tcpnlr *TieredChargebackPlanNameLengthRule) Check(item *TieredChargebackPlan) []string {
	size := len(item.Name)
	if size > tcpnlr.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, tcpnlr.MaxLength)}
	}
	return []string{}
}

// TieredChargebackPlanValidator runs every rule of a tiered chargeback plan.
type TieredChargebackPlanValidator struct {
	Rules []TieredChargebackPlanRule
}

func (tcpv *TieredChargebackPlanValidator) Validate(item *TieredChargebackPlan) []string {
	problems := []string{}
	for _, rule := range tcpv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tcpv *TieredChargebackPlanValidator) RequireValid(item *TieredChargebackPlan) error {
	problems := tcpv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tcpv *TieredChargebackPlanValidator) ValidateAll(items []*TieredChargebackPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tcpv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredChargebackPlanValidator() *TieredChargebackPlanValidator {
	return &TieredChargebackPlanValidator{
		Rules: []TieredChargebackPlanRule{
			&TieredChargebackPlanRequiredCodeRule{Message: "tiered chargeback plan needs this field"},
			&TieredChargebackPlanFloorValueRangeRule{Min: 9.3, Max: 2703.0},
			&TieredChargebackPlanNameLengthRule{MaxLength: 80},
		},
	}
}

// TieredChargebackPlanStore keeps tiered chargeback plans by code.
type TieredChargebackPlanStore interface {
	Find(code string) (*TieredChargebackPlan, bool)
	Save(item *TieredChargebackPlan)
	Remove(code string) bool
	List() []*TieredChargebackPlan
}

// MemoryTieredChargebackPlanStore keeps records in memory, in the order they were first saved.
type MemoryTieredChargebackPlanStore struct {
	Items map[string]*TieredChargebackPlan
	Order []string
}

var _ TieredChargebackPlanStore = (*MemoryTieredChargebackPlanStore)(nil)

func (m *MemoryTieredChargebackPlanStore) Find(code string) (*TieredChargebackPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredChargebackPlanStore) Save(item *TieredChargebackPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredChargebackPlanStore) Remove(code string) bool {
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

func (m *MemoryTieredChargebackPlanStore) List() []*TieredChargebackPlan {
	out := []*TieredChargebackPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredChargebackPlanStore() TieredChargebackPlanStore {
	return &MemoryTieredChargebackPlanStore{Items: map[string]*TieredChargebackPlan{}, Order: []string{}}
}

// CachedTieredChargebackPlanStore serves reads from a short-lived cache in front of another store.
type CachedTieredChargebackPlanStore struct {
	Inner  TieredChargebackPlanStore
	Cache  *cache.TTLCache[*TieredChargebackPlan]
	Hits   int
	Misses int
}

var _ TieredChargebackPlanStore = (*CachedTieredChargebackPlanStore)(nil)

func (c *CachedTieredChargebackPlanStore) Find(code string) (*TieredChargebackPlan, bool) {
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

func (c *CachedTieredChargebackPlanStore) Save(item *TieredChargebackPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredChargebackPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredChargebackPlanStore) List() []*TieredChargebackPlan {
	return c.Inner.List()
}

func NewCachedTieredChargebackPlanStore(inner TieredChargebackPlanStore, ttl int, clockValue clock.Clock) TieredChargebackPlanStore {
	return &CachedTieredChargebackPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredChargebackPlan](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredChargebackPlanQuery selects tiered chargeback plans. Empty fields match all.
type TieredChargebackPlanQuery struct {
	Name         string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (tcpq *TieredChargebackPlanQuery) Matches(item *TieredChargebackPlan) bool {
	if tcpq.Name != "" && text.Normalize(item.Name) != text.Normalize(tcpq.Name) {
		return false
	}
	if item.Threshold < tcpq.MinThreshold {
		return false
	}
	if len(tcpq.Statuses) > 0 && !slices.Contains(tcpq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tcpq *TieredChargebackPlanQuery) Apply(items []*TieredChargebackPlan) []*TieredChargebackPlan {
	matched := collections.Filter(items, func(candidate *TieredChargebackPlan) bool { return tcpq.Matches(candidate) })
	if tcpq.Limit > 0 && len(matched) > tcpq.Limit {
		return collections.Take(matched, tcpq.Limit)
	}
	return matched
}

func FindTieredChargebackPlans(store TieredChargebackPlanStore, query *TieredChargebackPlanQuery) []*TieredChargebackPlan {
	return query.Apply(store.List())
}

// TieredChargebackPlanAdjuster is one step of the tiered chargeback plan calculation.
type TieredChargebackPlanAdjuster interface {
	Describe() string
	Adjust(item *TieredChargebackPlan, value float64) float64
}

type TieredTieredChargebackPlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TieredChargebackPlanAdjuster = (*TieredTieredChargebackPlanAdjuster)(nil)

func (ttcpa *TieredTieredChargebackPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttcpa.Bounds))
}

func (ttcpa *TieredTieredChargebackPlanAdjuster) Adjust(item *TieredChargebackPlan, value float64) float64 {
	for index := range len(ttcpa.Bounds) {
		if value <= ttcpa.Bounds[index] && index < len(ttcpa.Rates) {
			return value * ttcpa.Rates[index]
		}
	}
	return value
}

type PercentTieredChargebackPlanAdjuster struct {
	Percent float64
}

var _ TieredChargebackPlanAdjuster = (*PercentTieredChargebackPlanAdjuster)(nil)

func (p *PercentTieredChargebackPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredChargebackPlanAdjuster) Adjust(item *TieredChargebackPlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredChargebackPlanFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ TieredChargebackPlanAdjuster = (*TieredChargebackPlanFloorValueOffsetAdjuster)(nil)

func (tcpfvoa *TieredChargebackPlanFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", tcpfvoa.Weight)
}

func (tcpfvoa *TieredChargebackPlanFloorValueOffsetAdjuster) Adjust(item *TieredChargebackPlan, value float64) float64 {
	return value + item.FloorValue*tcpfvoa.Weight
}

// TieredChargebackPlanEngine runs the tiered chargeback plan steps in order and keeps a trace of each.
type TieredChargebackPlanEngine struct {
	Steps   []TieredChargebackPlanAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tcpe *TieredChargebackPlanEngine) Compute(item *TieredChargebackPlan) float64 {
	current := item.EffectiveLoad()
	tcpe.Trace = []string{}
	for _, step := range tcpe.Steps {
		next := step.Adjust(item, current)
		tcpe.Trace = append(tcpe.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tcpe.Floor, tcpe.Ceiling)
}

func (tcpe *TieredChargebackPlanEngine) Explain() string {
	return strings.Join(tcpe.Trace, "\n")
}

func (tcpe *TieredChargebackPlanEngine) EvaluateAll(items []*TieredChargebackPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tcpe.Compute(item)
	}
	return results
}

func DefaultTieredChargebackPlanEngine() *TieredChargebackPlanEngine {
	return &TieredChargebackPlanEngine{
		Steps: []TieredChargebackPlanAdjuster{
			&TieredTieredChargebackPlanAdjuster{
				Bounds: []float64{1702.0, 2373.0, 9400.0},
				Rates:  []float64{1.19, 0.92, 1.09},
			},
			&PercentTieredChargebackPlanAdjuster{Percent: 14.0},
			&TieredChargebackPlanFloorValueOffsetAdjuster{Weight: 0.08},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 34324.8,
	}
}

// TieredChargebackPlanView how screens and exports show a tiered chargeback plan.
type TieredChargebackPlanView struct {
	CodeText     string
	Name         string
	Threshold    string
	ListPrice    string
	ArchivedText string
	FloorValue   string
	StatusLabel  string
}

func ToTieredChargebackPlanView(item *TieredChargebackPlan) *TieredChargebackPlanView {
	return &TieredChargebackPlanView{
		CodeText:     item.Code,
		Name:         item.Name,
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTieredChargebackPlanViews(items []*TieredChargebackPlan) []*TieredChargebackPlanView {
	views := []*TieredChargebackPlanView{}
	for _, item := range items {
		views = append(views, ToTieredChargebackPlanView(item))
	}
	return views
}

func SumTieredChargebackPlanView(view *TieredChargebackPlanView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedThreshold + parsedListPrice + parsedFloorValue, nil
}

// TieredChargebackPlanReport totals of tiered chargeback plans by name.
type TieredChargebackPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tcpr *TieredChargebackPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tcpr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tcpr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tcpr *TieredChargebackPlanReport) Render() string {
	tableValue := table.NewTable(tcpr.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tcpr.Totals)) {
		total := tcpr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tcpr.Totals)) {
		total := tcpr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tcpr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredChargebackPlanReport(title string, items []*TieredChargebackPlan, clockValue clock.Clock) *TieredChargebackPlanReport {
	groups := collections.GroupBy(items, func(entry *TieredChargebackPlan) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TieredChargebackPlan) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &TieredChargebackPlanReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// TieredChargebackPlanDesk moves tiered chargeback plans through their life cycle and keeps a journal of what
// it did.
type TieredChargebackPlanDesk struct {
	Store     TieredChargebackPlanStore
	Validator *TieredChargebackPlanValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TieredChargebackPlanEngine
}

func (tcpd *TieredChargebackPlanDesk) note(message string) {
	tcpd.Journal = append(tcpd.Journal, fmt.Sprintf("%v %v", tcpd.Clock.Now(), message))
}

func (tcpd *TieredChargebackPlanDesk) Open(code string) error {
	item, ok := tcpd.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered chargeback plan %v not found", code)
	}
	if err := tcpd.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredChargebackPlanStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tcpd.Store.Save(item)
	tcpd.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (tcpd *TieredChargebackPlanDesk) Finish(code string, reason string) error {
	item, ok := tcpd.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered chargeback plan %v not found", code)
	}
	if item.IsTerminal() {
		tcpd.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredChargebackPlanStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tcpd.Store.Save(item)
	tcpd.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (tcpd *TieredChargebackPlanDesk) Score(code string) (float64, error) {
	item, ok := tcpd.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("tiered chargeback plan %v not found", code)
	}
	result := tcpd.Engine.Compute(item)
	tcpd.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tcpd *TieredChargebackPlanDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range tcpd.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tcpd.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tcpd.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredChargebackPlanDesk(store TieredChargebackPlanStore, clockValue clock.Clock) *TieredChargebackPlanDesk {
	return &TieredChargebackPlanDesk{
		Store:     store,
		Validator: DefaultTieredChargebackPlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTieredChargebackPlanEngine(),
	}
}

// NormalizeTieredChargebackPlanCode puts a tiered chargeback plan code in its canonical TCP- form.
func NormalizeTieredChargebackPlanCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TCP-") {
		return clean
	}
	return fmt.Sprintf("TCP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeTieredChargebackPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
