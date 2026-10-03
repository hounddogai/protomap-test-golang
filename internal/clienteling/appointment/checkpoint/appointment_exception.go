package checkpoint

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

// AppointmentExceptionStatus where a appointment exception is in its life cycle.
type AppointmentExceptionStatus string

const (
	AppointmentExceptionStatusRequested AppointmentExceptionStatus = "requested"
	AppointmentExceptionStatusGranted   AppointmentExceptionStatus = "granted"
	AppointmentExceptionStatusRevoked   AppointmentExceptionStatus = "revoked"
	AppointmentExceptionStatusExpired   AppointmentExceptionStatus = "expired"
)

// AppointmentException is a appointment exception as the appointment team keeps it.
type AppointmentException struct {
	Code       string
	Name       string
	Unit       string
	EndsAt     int
	Discount   float64
	StartsAt   int
	Label      string
	FloorValue float64
	Status     AppointmentExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentException) IsTerminal() bool {
	switch a.Status {
	case AppointmentExceptionStatusExpired:
		return true
	}
	return false
}

func (a *AppointmentException) CanMoveTo(next AppointmentExceptionStatus) bool {
	switch a.Status {
	case AppointmentExceptionStatusRequested:
		switch next {
		case AppointmentExceptionStatusExpired:
			return true
		}
		return false
	case AppointmentExceptionStatusGranted:
		switch next {
		case AppointmentExceptionStatusRevoked, AppointmentExceptionStatusExpired:
			return true
		}
		return false
	case AppointmentExceptionStatusRevoked:
		switch next {
		case AppointmentExceptionStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (a *AppointmentException) MoveTo(next AppointmentExceptionStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment exception %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.EndsAt = int(time.Now().Unix())
	return nil
}

func (a *AppointmentException) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Name)
}

func (a *AppointmentException) EffectiveExposure() float64 {
	return math.Round(float64(a.StartsAt)*float64(a.EndsAt)*100) / 100
}

func (a *AppointmentException) Copy() *AppointmentException {
	return &AppointmentException{
		Code:       a.Code,
		Name:       a.Name,
		Unit:       a.Unit,
		EndsAt:     a.EndsAt,
		Discount:   a.Discount,
		StartsAt:   a.StartsAt,
		Label:      a.Label,
		FloorValue: a.FloorValue,
		Status:     a.Status,
	}
}

func (a *AppointmentException) GroupKey() string {
	return text.Normalize(a.Unit)
}

// NewAppointmentException starts a appointment exception in status requested.
func NewAppointmentException(code string, name string) *AppointmentException {
	return &AppointmentException{
		Code:       code,
		Name:       name,
		Unit:       "",
		EndsAt:     0,
		Discount:   0.0,
		StartsAt:   0,
		Label:      "",
		FloorValue: 0.0,
		Status:     AppointmentExceptionStatusRequested,
	}
}

// AppointmentExceptionRule is a rule a appointment exception must pass. Check returns its problems, or none.
type AppointmentExceptionRule interface {
	Check(item *AppointmentException) []string
}

type AppointmentExceptionRequiredLabelRule struct {
	Message string
}

var _ AppointmentExceptionRule = (*AppointmentExceptionRequiredLabelRule)(nil)

func (a *AppointmentExceptionRequiredLabelRule) Check(item *AppointmentException) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentExceptionEndsAtRangeRule struct {
	Min int
	Max int
}

var _ AppointmentExceptionRule = (*AppointmentExceptionEndsAtRangeRule)(nil)

func (a *AppointmentExceptionEndsAtRangeRule) Check(item *AppointmentException) []string {
	value := item.EndsAt
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, a.Max))
	}
	return problems
}

type AppointmentExceptionNameLengthRule struct {
	MaxLength int
}

var _ AppointmentExceptionRule = (*AppointmentExceptionNameLengthRule)(nil)

func (a *AppointmentExceptionNameLengthRule) Check(item *AppointmentException) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentExceptionLabelLengthRule struct {
	MaxLength int
}

var _ AppointmentExceptionRule = (*AppointmentExceptionLabelLengthRule)(nil)

func (a *AppointmentExceptionLabelLengthRule) Check(item *AppointmentException) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AppointmentExceptionValidator runs every rule of a appointment exception.
type AppointmentExceptionValidator struct {
	Rules []AppointmentExceptionRule
}

func (a *AppointmentExceptionValidator) Validate(item *AppointmentException) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AppointmentExceptionValidator) RequireValid(item *AppointmentException) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentExceptionValidator) ValidateAll(items []*AppointmentException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentExceptionValidator() *AppointmentExceptionValidator {
	return &AppointmentExceptionValidator{
		Rules: []AppointmentExceptionRule{
			&AppointmentExceptionRequiredLabelRule{Message: "appointment exception needs an entry"},
			&AppointmentExceptionEndsAtRangeRule{Min: 1000, Max: 1000},
			&AppointmentExceptionNameLengthRule{MaxLength: 86400},
			&AppointmentExceptionLabelLengthRule{MaxLength: 120},
		},
	}
}

// AppointmentExceptionStore keeps appointment exceptions by code.
type AppointmentExceptionStore interface {
	Find(code string) (*AppointmentException, bool)
	Save(item *AppointmentException)
	Remove(code string) bool
	List() []*AppointmentException
}

// MemoryAppointmentExceptionStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentExceptionStore struct {
	Items map[string]*AppointmentException
	Order []string
}

var _ AppointmentExceptionStore = (*MemoryAppointmentExceptionStore)(nil)

func (m *MemoryAppointmentExceptionStore) Find(code string) (*AppointmentException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentExceptionStore) Save(item *AppointmentException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentExceptionStore) Remove(code string) bool {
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

func (m *MemoryAppointmentExceptionStore) List() []*AppointmentException {
	out := []*AppointmentException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentExceptionStore() AppointmentExceptionStore {
	return &MemoryAppointmentExceptionStore{Items: map[string]*AppointmentException{}, Order: []string{}}
}

// CachedAppointmentExceptionStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentExceptionStore struct {
	Inner  AppointmentExceptionStore
	Cache  *cache.TTLCache[*AppointmentException]
	Hits   int
	Misses int
}

var _ AppointmentExceptionStore = (*CachedAppointmentExceptionStore)(nil)

func (c *CachedAppointmentExceptionStore) Find(code string) (*AppointmentException, bool) {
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

func (c *CachedAppointmentExceptionStore) Save(item *AppointmentException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentExceptionStore) List() []*AppointmentException {
	return c.Inner.List()
}

func NewCachedAppointmentExceptionStore(inner AppointmentExceptionStore, ttl int, clockValue clock.Clock) AppointmentExceptionStore {
	return &CachedAppointmentExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentException](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentExceptionQuery selects appointment exceptions. Empty fields match all.
type AppointmentExceptionQuery struct {
	Unit        string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (a *AppointmentExceptionQuery) Matches(item *AppointmentException) bool {
	if a.Unit != "" && text.Normalize(item.Unit) != text.Normalize(a.Unit) {
		return false
	}
	if item.Discount < a.MinDiscount {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentExceptionQuery) Apply(items []*AppointmentException) []*AppointmentException {
	matched := collections.Filter(items, func(candidate *AppointmentException) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentExceptions(store AppointmentExceptionStore, query *AppointmentExceptionQuery) []*AppointmentException {
	return query.Apply(store.List())
}

// AppointmentExceptionModifier is one step of the appointment exception calculation.
type AppointmentExceptionModifier interface {
	Describe() string
	Adjust(item *AppointmentException, value float64) float64
}

type UnitAppointmentExceptionAdjuster struct {
	Factors map[string]float64
}

var _ AppointmentExceptionModifier = (*UnitAppointmentExceptionAdjuster)(nil)

func (u *UnitAppointmentExceptionAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitAppointmentExceptionAdjuster) Adjust(item *AppointmentException, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type AppointmentExceptionFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ AppointmentExceptionModifier = (*AppointmentExceptionFloorValueOffsetAdjuster)(nil)

func (a *AppointmentExceptionFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", a.Weight)
}

func (a *AppointmentExceptionFloorValueOffsetAdjuster) Adjust(item *AppointmentException, value float64) float64 {
	return value + item.FloorValue*a.Weight
}

type RoundingAppointmentExceptionAdjuster struct {
	Step float64
}

var _ AppointmentExceptionModifier = (*RoundingAppointmentExceptionAdjuster)(nil)

func (r *RoundingAppointmentExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAppointmentExceptionAdjuster) Adjust(item *AppointmentException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// AppointmentExceptionEngine runs the appointment exception steps in order and keeps a trace of each.
type AppointmentExceptionEngine struct {
	Steps   []AppointmentExceptionModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentExceptionEngine) Evaluate(item *AppointmentException) float64 {
	current := item.EffectiveExposure()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AppointmentExceptionEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentExceptionEngine) EvaluateAll(items []*AppointmentException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAppointmentExceptionEngine() *AppointmentExceptionEngine {
	return &AppointmentExceptionEngine{
		Steps: []AppointmentExceptionModifier{
			&UnitAppointmentExceptionAdjuster{
				Factors: map[string]float64{"west": 0.88, "central": 1.33, "north": 1.2},
			},
			&AppointmentExceptionFloorValueOffsetAdjuster{Weight: 1.49},
			&RoundingAppointmentExceptionAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 34602.7,
	}
}

// AppointmentExceptionView how screens and exports show a appointment exception.
type AppointmentExceptionView struct {
	CodeText    string
	NameText    string
	Unit        string
	EndsAt      string
	Discount    string
	StartsAt    string
	LabelText   string
	FloorValue  string
	StatusLabel string
}

func ToAppointmentExceptionView(item *AppointmentException) *AppointmentExceptionView {
	return &AppointmentExceptionView{
		CodeText:    item.Code,
		NameText:    item.Name,
		Unit:        item.Unit,
		EndsAt:      strconv.Itoa(item.EndsAt),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StartsAt:    strconv.Itoa(item.StartsAt),
		LabelText:   text.Truncate(item.Label, 40),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAppointmentExceptionViews(items []*AppointmentException) []*AppointmentExceptionView {
	views := []*AppointmentExceptionView{}
	for _, item := range items {
		views = append(views, ToAppointmentExceptionView(item))
	}
	return views
}

func SumAppointmentExceptionView(view *AppointmentExceptionView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedEndsAt) + parsedDiscount + float64(parsedStartsAt), nil
}

// AppointmentExceptionReport totals of appointment exceptions by unit.
type AppointmentExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentExceptionReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAppointmentExceptionReport(title string, items []*AppointmentException, clockValue clock.Clock) *AppointmentExceptionReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &AppointmentExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// AppointmentExceptionDesk moves appointment exceptions through their life cycle and keeps a journal of what
// it did.
type AppointmentExceptionDesk struct {
	Store     AppointmentExceptionStore
	Validator *AppointmentExceptionValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AppointmentExceptionEngine
}

func (a *AppointmentExceptionDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AppointmentExceptionDesk) Advance(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment exception %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AppointmentExceptionStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (a *AppointmentExceptionDesk) Settle(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment exception %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AppointmentExceptionStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (a *AppointmentExceptionDesk) Estimate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("appointment exception %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AppointmentExceptionDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAppointmentExceptionDesk(store AppointmentExceptionStore, clockValue clock.Clock) *AppointmentExceptionDesk {
	return &AppointmentExceptionDesk{
		Store:     store,
		Validator: DefaultAppointmentExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAppointmentExceptionEngine(),
	}
}

// ClassifyAppointmentException names the band a appointment exception score falls in.
func ClassifyAppointmentException(score float64) string {
	if score < 38.4 {
		return "ok"
	}
	if score < 72.9 {
		return "high"
	}
	if score < 84.4 {
		return "medium"
	}
	return "watch"
}

// NormalizeAppointmentExceptionCode puts a appointment exception code in its canonical AE- form.
func NormalizeAppointmentExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AE-") {
		return clean
	}
	return fmt.Sprintf("AE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func AppointmentExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
