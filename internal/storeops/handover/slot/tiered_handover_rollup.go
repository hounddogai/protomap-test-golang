package slot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredHandoverRollupStatus where a tiered handover rollup is in its life cycle.
type TieredHandoverRollupStatus string

const (
	TieredHandoverRollupStatusPlanned    TieredHandoverRollupStatus = "planned"
	TieredHandoverRollupStatusScheduled  TieredHandoverRollupStatus = "scheduled"
	TieredHandoverRollupStatusInProgress TieredHandoverRollupStatus = "in_progress"
	TieredHandoverRollupStatusCompleted  TieredHandoverRollupStatus = "completed"
	TieredHandoverRollupStatusCancelled  TieredHandoverRollupStatus = "cancelled"
)

// TieredHandoverRollup is one tiered handover rollup, with what the planners need to act on it.
type TieredHandoverRollup struct {
	Code       string
	Title      string
	OwnerID    string
	StartsAt   int
	WindowDays int
	Cost       float64
	Name       string
	Phone      string
	BatchSize  int
	Version    int
	ListPrice  float64
	Status     TieredHandoverRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (thr *TieredHandoverRollup) IsTerminal() bool {
	switch thr.Status {
	case TieredHandoverRollupStatusCancelled:
		return true
	}
	return false
}

func (thr *TieredHandoverRollup) CanMoveTo(next TieredHandoverRollupStatus) bool {
	switch thr.Status {
	case TieredHandoverRollupStatusPlanned:
		return next == TieredHandoverRollupStatusInProgress || next == TieredHandoverRollupStatusCompleted
	case TieredHandoverRollupStatusScheduled:
		return next == TieredHandoverRollupStatusCancelled
	case TieredHandoverRollupStatusInProgress:
		switch next {
		case TieredHandoverRollupStatusCompleted, TieredHandoverRollupStatusCancelled:
			return true
		}
		return false
	case TieredHandoverRollupStatusCompleted:
		switch next {
		case TieredHandoverRollupStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (thr *TieredHandoverRollup) MoveTo(next TieredHandoverRollupStatus) error {
	if !thr.CanMoveTo(next) {
		return fmt.Errorf("tiered handover rollup %v cannot move from %v to %v", thr.Code, thr.Status, next)
	}
	thr.Status = next
	thr.StartsAt = int(time.Now().Unix())
	thr.Version += 1
	return nil
}

func (thr *TieredHandoverRollup) Label() string {
	return fmt.Sprintf("%v %v", "tiered handover rollup", thr.Code)
}

func (thr *TieredHandoverRollup) ProjectedExposure() float64 {
	return math.Round((float64(thr.StartsAt)-float64(thr.WindowDays))*100) / 100
}

func (thr *TieredHandoverRollup) Copy() *TieredHandoverRollup {
	return &TieredHandoverRollup{
		Code:       thr.Code,
		Title:      thr.Title,
		OwnerID:    thr.OwnerID,
		StartsAt:   thr.StartsAt,
		WindowDays: thr.WindowDays,
		Cost:       thr.Cost,
		Name:       thr.Name,
		Phone:      thr.Phone,
		BatchSize:  thr.BatchSize,
		Version:    thr.Version,
		ListPrice:  thr.ListPrice,
		Status:     thr.Status,
	}
}

func (thr *TieredHandoverRollup) GroupKey() string {
	return text.Normalize(thr.Title)
}

// NewTieredHandoverRollup starts a tiered handover rollup in status planned.
func NewTieredHandoverRollup(code string, title string) *TieredHandoverRollup {
	return &TieredHandoverRollup{
		Code:       code,
		Title:      title,
		OwnerID:    "",
		StartsAt:   0,
		WindowDays: 0,
		Cost:       0.0,
		Name:       "",
		Phone:      "",
		BatchSize:  0,
		Version:    0,
		ListPrice:  0.0,
		Status:     TieredHandoverRollupStatusPlanned,
	}
}

// TieredHandoverRollupRule is a rule a tiered handover rollup must pass. Check returns its problems, or none.
type TieredHandoverRollupRule interface {
	Check(item *TieredHandoverRollup) []string
}

type TieredHandoverRollupCodeLengthRule struct {
	MaxLength int
}

var _ TieredHandoverRollupRule = (*TieredHandoverRollupCodeLengthRule)(nil)

func (thrclr *TieredHandoverRollupCodeLengthRule) Check(item *TieredHandoverRollup) []string {
	size := len(item.Code)
	if size > thrclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, thrclr.MaxLength)}
	}
	return []string{}
}

type TieredHandoverRollupRequiredNameRule struct {
	Message string
}

var _ TieredHandoverRollupRule = (*TieredHandoverRollupRequiredNameRule)(nil)

func (thrrnr *TieredHandoverRollupRequiredNameRule) Check(item *TieredHandoverRollup) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{thrrnr.Message}
	}
	return []string{}
}

type TieredHandoverRollupOwnerIDLengthRule struct {
	MaxLength int
}

var _ TieredHandoverRollupRule = (*TieredHandoverRollupOwnerIDLengthRule)(nil)

func (throilr *TieredHandoverRollupOwnerIDLengthRule) Check(item *TieredHandoverRollup) []string {
	size := len(item.OwnerID)
	if size > throilr.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, throilr.MaxLength)}
	}
	return []string{}
}

type TieredHandoverRollupRequiredTitleRule struct {
	Message string
}

var _ TieredHandoverRollupRule = (*TieredHandoverRollupRequiredTitleRule)(nil)

func (thrrtr *TieredHandoverRollupRequiredTitleRule) Check(item *TieredHandoverRollup) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{thrrtr.Message}
	}
	return []string{}
}

type TieredHandoverRollupAllowedCodeRule struct {
	Allowed []string
}

var _ TieredHandoverRollupRule = (*TieredHandoverRollupAllowedCodeRule)(nil)

func (thracr *TieredHandoverRollupAllowedCodeRule) Check(item *TieredHandoverRollup) []string {
	if len(thracr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(thracr.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

// TieredHandoverRollupValidator runs every rule of a tiered handover rollup.
type TieredHandoverRollupValidator struct {
	Rules []TieredHandoverRollupRule
}

func (thrv *TieredHandoverRollupValidator) Validate(item *TieredHandoverRollup) []string {
	problems := []string{}
	for _, rule := range thrv.Rules {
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

func (thrv *TieredHandoverRollupValidator) RequireValid(item *TieredHandoverRollup) error {
	problems := thrv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (thrv *TieredHandoverRollupValidator) ValidateAll(items []*TieredHandoverRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := thrv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredHandoverRollupValidator() *TieredHandoverRollupValidator {
	return &TieredHandoverRollupValidator{
		Rules: []TieredHandoverRollupRule{
			&TieredHandoverRollupCodeLengthRule{MaxLength: 32},
			&TieredHandoverRollupRequiredNameRule{Message: "tiered handover rollup needs a value"},
			&TieredHandoverRollupOwnerIDLengthRule{MaxLength: 255},
			&TieredHandoverRollupRequiredTitleRule{Message: "tiered handover rollup needs a value"},
			&TieredHandoverRollupAllowedCodeRule{Allowed: []string{"default", "default", "adaptive"}},
		},
	}
}

// TieredHandoverRollupStore keeps tiered handover rollups by code.
type TieredHandoverRollupStore interface {
	Find(code string) (*TieredHandoverRollup, bool)
	Save(item *TieredHandoverRollup)
	Remove(code string) bool
	List() []*TieredHandoverRollup
}

// MemoryTieredHandoverRollupStore keeps records in memory, in the order they were first saved.
type MemoryTieredHandoverRollupStore struct {
	Items map[string]*TieredHandoverRollup
	Order []string
}

var _ TieredHandoverRollupStore = (*MemoryTieredHandoverRollupStore)(nil)

func (m *MemoryTieredHandoverRollupStore) Find(code string) (*TieredHandoverRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredHandoverRollupStore) Save(item *TieredHandoverRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredHandoverRollupStore) Remove(code string) bool {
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

func (m *MemoryTieredHandoverRollupStore) List() []*TieredHandoverRollup {
	out := []*TieredHandoverRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredHandoverRollupStore() TieredHandoverRollupStore {
	return &MemoryTieredHandoverRollupStore{Items: map[string]*TieredHandoverRollup{}, Order: []string{}}
}

// CachedTieredHandoverRollupStore serves reads from a short-lived cache in front of another store.
type CachedTieredHandoverRollupStore struct {
	Inner  TieredHandoverRollupStore
	Cache  *cache.TTLCache[*TieredHandoverRollup]
	Hits   int
	Misses int
}

var _ TieredHandoverRollupStore = (*CachedTieredHandoverRollupStore)(nil)

func (c *CachedTieredHandoverRollupStore) Find(code string) (*TieredHandoverRollup, bool) {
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

func (c *CachedTieredHandoverRollupStore) Save(item *TieredHandoverRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredHandoverRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredHandoverRollupStore) List() []*TieredHandoverRollup {
	return c.Inner.List()
}

func NewCachedTieredHandoverRollupStore(inner TieredHandoverRollupStore, ttl int, clockValue clock.Clock) TieredHandoverRollupStore {
	return &CachedTieredHandoverRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredHandoverRollup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredHandoverRollupQuery selects tiered handover rollups. Empty fields match all.
type TieredHandoverRollupQuery struct {
	Title        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (thrq *TieredHandoverRollupQuery) Matches(item *TieredHandoverRollup) bool {
	if thrq.Title != "" && text.Normalize(item.Title) != text.Normalize(thrq.Title) {
		return false
	}
	if item.ListPrice < thrq.MinListPrice {
		return false
	}
	if len(thrq.Statuses) > 0 && !slices.Contains(thrq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (thrq *TieredHandoverRollupQuery) Apply(items []*TieredHandoverRollup) []*TieredHandoverRollup {
	matched := collections.Filter(items, func(candidate *TieredHandoverRollup) bool { return thrq.Matches(candidate) })
	if thrq.Limit > 0 && len(matched) > thrq.Limit {
		return collections.Take(matched, thrq.Limit)
	}
	return matched
}

func FindTieredHandoverRollups(store TieredHandoverRollupStore, query *TieredHandoverRollupQuery) []*TieredHandoverRollup {
	return query.Apply(store.List())
}

// TieredHandoverRollupStep is one step of the tiered handover rollup calculation.
type TieredHandoverRollupStep interface {
	Describe() string
	Adjust(item *TieredHandoverRollup, value float64) float64
}

type MinimumTieredHandoverRollupAdjuster struct {
	Minimum float64
}

var _ TieredHandoverRollupStep = (*MinimumTieredHandoverRollupAdjuster)(nil)

func (m *MinimumTieredHandoverRollupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTieredHandoverRollupAdjuster) Adjust(item *TieredHandoverRollup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredHandoverRollupListPriceOffsetAdjuster struct {
	Weight float64
}

var _ TieredHandoverRollupStep = (*TieredHandoverRollupListPriceOffsetAdjuster)(nil)

func (thrlpoa *TieredHandoverRollupListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", thrlpoa.Weight)
}

func (thrlpoa *TieredHandoverRollupListPriceOffsetAdjuster) Adjust(item *TieredHandoverRollup, value float64) float64 {
	return value + item.ListPrice*thrlpoa.Weight
}

type PercentTieredHandoverRollupAdjuster struct {
	Percent float64
}

var _ TieredHandoverRollupStep = (*PercentTieredHandoverRollupAdjuster)(nil)

func (p *PercentTieredHandoverRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredHandoverRollupAdjuster) Adjust(item *TieredHandoverRollup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// TieredHandoverRollupEngine runs the tiered handover rollup steps in order and keeps a trace of each.
type TieredHandoverRollupEngine struct {
	Steps   []TieredHandoverRollupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (thre *TieredHandoverRollupEngine) Compute(item *TieredHandoverRollup) float64 {
	current := item.ProjectedExposure()
	thre.Trace = []string{}
	for _, step := range thre.Steps {
		next := step.Adjust(item, current)
		thre.Trace = append(thre.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, thre.Floor, thre.Ceiling)
}

func (thre *TieredHandoverRollupEngine) Explain() string {
	return strings.Join(thre.Trace, "\n")
}

func (thre *TieredHandoverRollupEngine) EvaluateAll(items []*TieredHandoverRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = thre.Compute(item)
	}
	return results
}

func DefaultTieredHandoverRollupEngine() *TieredHandoverRollupEngine {
	return &TieredHandoverRollupEngine{
		Steps: []TieredHandoverRollupStep{
			&MinimumTieredHandoverRollupAdjuster{Minimum: 45.9},
			&TieredHandoverRollupListPriceOffsetAdjuster{Weight: 0.4},
			&PercentTieredHandoverRollupAdjuster{Percent: -20.6},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 72823.5,
	}
}

// TieredHandoverRollupView how screens and exports show a tiered handover rollup.
type TieredHandoverRollupView struct {
	Code          string
	Title         string
	OwnerID       string
	StartsAtText  string
	WindowDays    string
	Cost          string
	Name          string
	Phone         string
	BatchSizeText string
	VersionText   string
	ListPriceText string
	StatusLabel   string
}

func ToTieredHandoverRollupView(item *TieredHandoverRollup) *TieredHandoverRollupView {
	return &TieredHandoverRollupView{
		Code:          item.Code,
		Title:         text.Truncate(item.Title, 120),
		OwnerID:       item.OwnerID,
		StartsAtText:  strconv.Itoa(item.StartsAt),
		WindowDays:    strconv.Itoa(item.WindowDays),
		Cost:          strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Name:          item.Name,
		Phone:         item.Phone,
		BatchSizeText: strconv.Itoa(item.BatchSize),
		VersionText:   strconv.Itoa(item.Version),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToTieredHandoverRollupViews(items []*TieredHandoverRollup) []*TieredHandoverRollupView {
	views := []*TieredHandoverRollupView{}
	for _, item := range items {
		views = append(views, ToTieredHandoverRollupView(item))
	}
	return views
}

func SumTieredHandoverRollupView(view *TieredHandoverRollupView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedStartsAt) + float64(parsedWindowDays) + parsedCost, nil
}

// TieredHandoverRollupWorkflow moves tiered handover rollups through their life cycle and keeps a journal of
// what it did.
type TieredHandoverRollupWorkflow struct {
	Store     TieredHandoverRollupStore
	Validator *TieredHandoverRollupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TieredHandoverRollupEngine
}

func (thrw *TieredHandoverRollupWorkflow) note(message string) {
	thrw.Journal = append(thrw.Journal, fmt.Sprintf("%v %v", thrw.Clock.Now(), message))
}

func (thrw *TieredHandoverRollupWorkflow) Start(code string) error {
	item, ok := thrw.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered handover rollup %v not found", code)
	}
	if err := thrw.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredHandoverRollupStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	thrw.Store.Save(item)
	thrw.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (thrw *TieredHandoverRollupWorkflow) Retire(code string, reason string) error {
	item, ok := thrw.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered handover rollup %v not found", code)
	}
	if item.IsTerminal() {
		thrw.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredHandoverRollupStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	thrw.Store.Save(item)
	thrw.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (thrw *TieredHandoverRollupWorkflow) Quote(code string) (float64, error) {
	item, ok := thrw.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("tiered handover rollup %v not found", code)
	}
	result := thrw.Engine.Compute(item)
	thrw.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (thrw *TieredHandoverRollupWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range thrw.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := thrw.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		thrw.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredHandoverRollupWorkflow(store TieredHandoverRollupStore, clockValue clock.Clock) *TieredHandoverRollupWorkflow {
	return &TieredHandoverRollupWorkflow{
		Store:     store,
		Validator: DefaultTieredHandoverRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTieredHandoverRollupEngine(),
	}
}

// ClassifyTieredHandoverRollup names the band a tiered handover rollup score falls in.
func ClassifyTieredHandoverRollup(score float64) string {
	if score < 53.5 {
		return "elevated"
	}
	if score < 75.6 {
		return "watch"
	}
	if score < 89.6 {
		return "high"
	}
	return "minimal"
}

func TieredHandoverRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// TieredHandoverRollupBudgetFit counts how many amounts fit in a budget of 99069.0, in order.
func TieredHandoverRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 99069.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeTieredHandoverRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
