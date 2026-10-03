package allocation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredChurnReservationStatus where a tiered churn reservation is in its life cycle.
type TieredChurnReservationStatus string

const (
	TieredChurnReservationStatusProposed  TieredChurnReservationStatus = "proposed"
	TieredChurnReservationStatusApproved  TieredChurnReservationStatus = "approved"
	TieredChurnReservationStatusRejected  TieredChurnReservationStatus = "rejected"
	TieredChurnReservationStatusWithdrawn TieredChurnReservationStatus = "withdrawn"
)

// TieredChurnReservation is one tiered churn reservation, with what the planners need to act on it.
type TieredChurnReservation struct {
	Code       string
	Name       string
	WindowDays int
	FloorValue float64
	Ratio      float64
	Status     TieredChurnReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tcr *TieredChurnReservation) IsTerminal() bool {
	switch tcr.Status {
	case TieredChurnReservationStatusWithdrawn:
		return true
	}
	return false
}

func (tcr *TieredChurnReservation) CanMoveTo(next TieredChurnReservationStatus) bool {
	switch tcr.Status {
	case TieredChurnReservationStatusProposed:
		return next == TieredChurnReservationStatusRejected
	case TieredChurnReservationStatusApproved:
		return next == TieredChurnReservationStatusRejected || next == TieredChurnReservationStatusWithdrawn
	case TieredChurnReservationStatusRejected:
		switch next {
		case TieredChurnReservationStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (tcr *TieredChurnReservation) MoveTo(next TieredChurnReservationStatus) error {
	if !tcr.CanMoveTo(next) {
		return fmt.Errorf("tiered churn reservation %v cannot move from %v to %v", tcr.Code, tcr.Status, next)
	}
	tcr.Status = next
	return nil
}

func (tcr *TieredChurnReservation) Label() string {
	return fmt.Sprintf("%v (%v)", tcr.Code, tcr.Name)
}

func (tcr *TieredChurnReservation) NetVolume() float64 {
	return math.Round(tcr.FloorValue*float64(tcr.WindowDays)*100) / 100
}

func (tcr *TieredChurnReservation) Copy() *TieredChurnReservation {
	return &TieredChurnReservation{
		Code:       tcr.Code,
		Name:       tcr.Name,
		WindowDays: tcr.WindowDays,
		FloorValue: tcr.FloorValue,
		Ratio:      tcr.Ratio,
		Status:     tcr.Status,
	}
}

func (tcr *TieredChurnReservation) GroupKey() string {
	return text.Normalize(tcr.Name)
}

// NewTieredChurnReservation starts a tiered churn reservation in status proposed.
func NewTieredChurnReservation(code string, name string) *TieredChurnReservation {
	return &TieredChurnReservation{
		Code:       code,
		Name:       name,
		WindowDays: 0,
		FloorValue: 0.0,
		Ratio:      0.0,
		Status:     TieredChurnReservationStatusProposed,
	}
}

// TieredChurnReservationRule is a rule a tiered churn reservation must pass. Check returns its problems, or
// none.
type TieredChurnReservationRule interface {
	Check(item *TieredChurnReservation) []string
}

type TieredChurnReservationCodePrefixRule struct {
	Prefix string
}

var _ TieredChurnReservationRule = (*TieredChurnReservationCodePrefixRule)(nil)

func (tcrcpr *TieredChurnReservationCodePrefixRule) Check(item *TieredChurnReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tcrcpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tcrcpr.Prefix)}
	}
	return []string{}
}

type TieredChurnReservationFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ TieredChurnReservationRule = (*TieredChurnReservationFloorValueRangeRule)(nil)

func (tcrfvrr *TieredChurnReservationFloorValueRangeRule) Check(item *TieredChurnReservation) []string {
	value := item.FloorValue
	problems := []string{}
	if value < tcrfvrr.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, tcrfvrr.Min))
	}
	if value > tcrfvrr.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, tcrfvrr.Max))
	}
	return problems
}

type TieredChurnReservationCodeLengthRule struct {
	MaxLength int
}

var _ TieredChurnReservationRule = (*TieredChurnReservationCodeLengthRule)(nil)

func (tcrclr *TieredChurnReservationCodeLengthRule) Check(item *TieredChurnReservation) []string {
	size := len(item.Code)
	if size > tcrclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tcrclr.MaxLength)}
	}
	return []string{}
}

// TieredChurnReservationValidator runs every rule of a tiered churn reservation.
type TieredChurnReservationValidator struct {
	Rules []TieredChurnReservationRule
}

func (tcrv *TieredChurnReservationValidator) Validate(item *TieredChurnReservation) []string {
	problems := []string{}
	for _, rule := range tcrv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tcrv *TieredChurnReservationValidator) RequireValid(item *TieredChurnReservation) error {
	problems := tcrv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tcrv *TieredChurnReservationValidator) ValidateAll(items []*TieredChurnReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tcrv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredChurnReservationValidator() *TieredChurnReservationValidator {
	return &TieredChurnReservationValidator{
		Rules: []TieredChurnReservationRule{
			&TieredChurnReservationCodePrefixRule{Prefix: "Q"},
			&TieredChurnReservationFloorValueRangeRule{Min: 4.1, Max: 3316.0},
			&TieredChurnReservationCodeLengthRule{MaxLength: 80},
		},
	}
}

// TieredChurnReservationStore keeps tiered churn reservations by code.
type TieredChurnReservationStore interface {
	Find(code string) (*TieredChurnReservation, bool)
	Save(item *TieredChurnReservation)
	Remove(code string) bool
	List() []*TieredChurnReservation
}

// MemoryTieredChurnReservationStore keeps records in memory, in the order they were first saved.
type MemoryTieredChurnReservationStore struct {
	Items map[string]*TieredChurnReservation
	Order []string
}

var _ TieredChurnReservationStore = (*MemoryTieredChurnReservationStore)(nil)

func (m *MemoryTieredChurnReservationStore) Find(code string) (*TieredChurnReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredChurnReservationStore) Save(item *TieredChurnReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredChurnReservationStore) Remove(code string) bool {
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

func (m *MemoryTieredChurnReservationStore) List() []*TieredChurnReservation {
	out := []*TieredChurnReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredChurnReservationStore() TieredChurnReservationStore {
	return &MemoryTieredChurnReservationStore{Items: map[string]*TieredChurnReservation{}, Order: []string{}}
}

// CachedTieredChurnReservationStore serves reads from a short-lived cache in front of another store.
type CachedTieredChurnReservationStore struct {
	Inner  TieredChurnReservationStore
	Cache  *cache.TTLCache[*TieredChurnReservation]
	Hits   int
	Misses int
}

var _ TieredChurnReservationStore = (*CachedTieredChurnReservationStore)(nil)

func (c *CachedTieredChurnReservationStore) Find(code string) (*TieredChurnReservation, bool) {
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

func (c *CachedTieredChurnReservationStore) Save(item *TieredChurnReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredChurnReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredChurnReservationStore) List() []*TieredChurnReservation {
	return c.Inner.List()
}

func NewCachedTieredChurnReservationStore(inner TieredChurnReservationStore, ttl int, clockValue clock.Clock) TieredChurnReservationStore {
	return &CachedTieredChurnReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredChurnReservation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredChurnReservationQuery selects tiered churn reservations. Empty fields match all.
type TieredChurnReservationQuery struct {
	Name          string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (tcrq *TieredChurnReservationQuery) Matches(item *TieredChurnReservation) bool {
	if tcrq.Name != "" && text.Normalize(item.Name) != text.Normalize(tcrq.Name) {
		return false
	}
	if item.FloorValue < tcrq.MinFloorValue {
		return false
	}
	if len(tcrq.Statuses) > 0 && !slices.Contains(tcrq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tcrq *TieredChurnReservationQuery) Apply(items []*TieredChurnReservation) []*TieredChurnReservation {
	matched := collections.Filter(items, func(candidate *TieredChurnReservation) bool { return tcrq.Matches(candidate) })
	if tcrq.Limit > 0 && len(matched) > tcrq.Limit {
		return collections.Take(matched, tcrq.Limit)
	}
	return matched
}

func FindTieredChurnReservations(store TieredChurnReservationStore, query *TieredChurnReservationQuery) []*TieredChurnReservation {
	return query.Apply(store.List())
}

// TieredChurnReservationView how screens and exports show a tiered churn reservation.
type TieredChurnReservationView struct {
	Code           string
	Name           string
	WindowDays     string
	FloorValueText string
	Ratio          string
	StatusLabel    string
}

func ToTieredChurnReservationView(item *TieredChurnReservation) *TieredChurnReservationView {
	return &TieredChurnReservationView{
		Code:           text.Truncate(item.Code, 120),
		Name:           item.Name,
		WindowDays:     strconv.Itoa(item.WindowDays),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Ratio:          strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToTieredChurnReservationViews(items []*TieredChurnReservation) []*TieredChurnReservationView {
	views := []*TieredChurnReservationView{}
	for _, item := range items {
		views = append(views, ToTieredChurnReservationView(item))
	}
	return views
}

func SumTieredChurnReservationView(view *TieredChurnReservationView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedWindowDays) + parsedFloorValue + parsedRatio, nil
}

// TieredChurnReservationReport totals of tiered churn reservations by name.
type TieredChurnReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tcrr *TieredChurnReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tcrr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tcrr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tcrr *TieredChurnReservationReport) Render() string {
	tableValue := table.NewTable(tcrr.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tcrr.Totals)) {
		total := tcrr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tcrr.Totals)) {
		total := tcrr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tcrr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredChurnReservationReport(title string, items []*TieredChurnReservation, clockValue clock.Clock) *TieredChurnReservationReport {
	groups := collections.GroupBy(items, func(entry *TieredChurnReservation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TieredChurnReservation) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &TieredChurnReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// TieredChurnReservationWorkflow moves tiered churn reservations through their life cycle and keeps a journal
// of what it did.
type TieredChurnReservationWorkflow struct {
	Store     TieredChurnReservationStore
	Validator *TieredChurnReservationValidator
	Clock     clock.Clock
	Journal   []string
}

func (tcrw *TieredChurnReservationWorkflow) note(message string) {
	tcrw.Journal = append(tcrw.Journal, fmt.Sprintf("%v %v", tcrw.Clock.Now(), message))
}

func (tcrw *TieredChurnReservationWorkflow) Advance(code string) error {
	item, ok := tcrw.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered churn reservation %v not found", code)
	}
	if err := tcrw.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredChurnReservationStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tcrw.Store.Save(item)
	tcrw.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (tcrw *TieredChurnReservationWorkflow) Complete(code string, reason string) error {
	item, ok := tcrw.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered churn reservation %v not found", code)
	}
	if item.IsTerminal() {
		tcrw.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredChurnReservationStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tcrw.Store.Save(item)
	tcrw.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (tcrw *TieredChurnReservationWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range tcrw.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tcrw.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tcrw.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredChurnReservationWorkflow(store TieredChurnReservationStore, clockValue clock.Clock) *TieredChurnReservationWorkflow {
	return &TieredChurnReservationWorkflow{
		Store:     store,
		Validator: DefaultTieredChurnReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func TieredChurnReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// ProbeTieredChurnReservation runs the default retry policy against a probe that succeeds late.
func ProbeTieredChurnReservation() int {
	policy := retry.DefaultPolicy("tiered-churn-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeTieredChurnReservationCode puts a tiered churn reservation code in its canonical TCR- form.
func NormalizeTieredChurnReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TCR-") {
		return clean
	}
	return fmt.Sprintf("TCR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// TieredChurnReservationBudgetFit counts how many amounts fit in a budget of 31753.0, in order.
func TieredChurnReservationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 31753.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
