package recorditem

import (
	"fmt"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredRebateTierStatus where a tiered rebate tier is in its life cycle.
type TieredRebateTierStatus string

const (
	TieredRebateTierStatusPlanned    TieredRebateTierStatus = "planned"
	TieredRebateTierStatusScheduled  TieredRebateTierStatus = "scheduled"
	TieredRebateTierStatusInProgress TieredRebateTierStatus = "in_progress"
	TieredRebateTierStatusCompleted  TieredRebateTierStatus = "completed"
	TieredRebateTierStatusCancelled  TieredRebateTierStatus = "cancelled"
)

// TieredRebateTier is one tiered rebate tier, with what the planners need to act on it.
type TieredRebateTier struct {
	Code         string
	Title        string
	ReorderPoint int
	Summary      string
	ContactEmail string
	PackSize     int
	Status       TieredRebateTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (trt *TieredRebateTier) IsTerminal() bool {
	switch trt.Status {
	case TieredRebateTierStatusCancelled:
		return true
	}
	return false
}

func (trt *TieredRebateTier) CanMoveTo(next TieredRebateTierStatus) bool {
	switch trt.Status {
	case TieredRebateTierStatusPlanned:
		return next == TieredRebateTierStatusInProgress
	case TieredRebateTierStatusScheduled:
		switch next {
		case TieredRebateTierStatusCompleted, TieredRebateTierStatusCancelled:
			return true
		}
		return false
	case TieredRebateTierStatusInProgress:
		switch next {
		case TieredRebateTierStatusCompleted, TieredRebateTierStatusCancelled:
			return true
		}
		return false
	case TieredRebateTierStatusCompleted:
		return next == TieredRebateTierStatusCancelled
	}
	return false
}

func (trt *TieredRebateTier) MoveTo(next TieredRebateTierStatus) error {
	if !trt.CanMoveTo(next) {
		return fmt.Errorf("tiered rebate tier %v cannot move from %v to %v", trt.Code, trt.Status, next)
	}
	trt.Status = next
	return nil
}

func (trt *TieredRebateTier) Label() string {
	return fmt.Sprintf("%v (%v)", trt.Code, trt.Title)
}

func (trt *TieredRebateTier) WeightedExposure() float64 {
	return math.Round((float64(trt.ReorderPoint)+float64(trt.PackSize))*100) / 100
}

func (trt *TieredRebateTier) Copy() *TieredRebateTier {
	return &TieredRebateTier{
		Code:         trt.Code,
		Title:        trt.Title,
		ReorderPoint: trt.ReorderPoint,
		Summary:      trt.Summary,
		ContactEmail: trt.ContactEmail,
		PackSize:     trt.PackSize,
		Status:       trt.Status,
	}
}

func (trt *TieredRebateTier) GroupKey() string {
	return text.Normalize(trt.Title)
}

// NewTieredRebateTier starts a tiered rebate tier in status planned.
func NewTieredRebateTier(code string, title string) *TieredRebateTier {
	return &TieredRebateTier{
		Code:         code,
		Title:        title,
		ReorderPoint: 0,
		Summary:      "",
		ContactEmail: "",
		PackSize:     0,
		Status:       TieredRebateTierStatusPlanned,
	}
}

// TieredRebateTierRule is a rule a tiered rebate tier must pass. Check returns its problems, or none.
type TieredRebateTierRule interface {
	Check(item *TieredRebateTier) []string
}

type TieredRebateTierRequiredContactEmailRule struct {
	Message string
}

var _ TieredRebateTierRule = (*TieredRebateTierRequiredContactEmailRule)(nil)

func (trtrcer *TieredRebateTierRequiredContactEmailRule) Check(item *TieredRebateTier) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{trtrcer.Message}
	}
	return []string{}
}

type TieredRebateTierRequiredSummaryRule struct {
	Message string
}

var _ TieredRebateTierRule = (*TieredRebateTierRequiredSummaryRule)(nil)

func (trtrsr *TieredRebateTierRequiredSummaryRule) Check(item *TieredRebateTier) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{trtrsr.Message}
	}
	return []string{}
}

type TieredRebateTierRequiredTitleRule struct {
	Message string
}

var _ TieredRebateTierRule = (*TieredRebateTierRequiredTitleRule)(nil)

func (trtrtr *TieredRebateTierRequiredTitleRule) Check(item *TieredRebateTier) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{trtrtr.Message}
	}
	return []string{}
}

type TieredRebateTierRequiredCodeRule struct {
	Message string
}

var _ TieredRebateTierRule = (*TieredRebateTierRequiredCodeRule)(nil)

func (trtrcr *TieredRebateTierRequiredCodeRule) Check(item *TieredRebateTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{trtrcr.Message}
	}
	return []string{}
}

type TieredRebateTierCodeLengthRule struct {
	MaxLength int
}

var _ TieredRebateTierRule = (*TieredRebateTierCodeLengthRule)(nil)

func (trtclr *TieredRebateTierCodeLengthRule) Check(item *TieredRebateTier) []string {
	size := len(item.Code)
	if size > trtclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, trtclr.MaxLength)}
	}
	return []string{}
}

type TieredRebateTierPackSizeRangeRule struct {
	Min int
	Max int
}

var _ TieredRebateTierRule = (*TieredRebateTierPackSizeRangeRule)(nil)

func (trtpsrr *TieredRebateTierPackSizeRangeRule) Check(item *TieredRebateTier) []string {
	value := item.PackSize
	if value < trtpsrr.Min || value > trtpsrr.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, trtpsrr.Min, trtpsrr.Max)}
	}
	return []string{}
}

// TieredRebateTierValidator runs every rule of a tiered rebate tier.
type TieredRebateTierValidator struct {
	Rules []TieredRebateTierRule
}

func (trtv *TieredRebateTierValidator) Validate(item *TieredRebateTier) []string {
	problems := []string{}
	for _, rule := range trtv.Rules {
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

func (trtv *TieredRebateTierValidator) RequireValid(item *TieredRebateTier) error {
	problems := trtv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (trtv *TieredRebateTierValidator) ValidateAll(items []*TieredRebateTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := trtv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredRebateTierValidator() *TieredRebateTierValidator {
	return &TieredRebateTierValidator{
		Rules: []TieredRebateTierRule{
			&TieredRebateTierRequiredContactEmailRule{Message: "tiered rebate tier needs an entry"},
			&TieredRebateTierRequiredSummaryRule{Message: "tiered rebate tier needs this field"},
			&TieredRebateTierRequiredTitleRule{Message: "tiered rebate tier needs an entry"},
			&TieredRebateTierRequiredCodeRule{Message: "tiered rebate tier needs an entry"},
			&TieredRebateTierCodeLengthRule{MaxLength: 64},
			&TieredRebateTierPackSizeRangeRule{Min: 16, Max: 1000},
		},
	}
}

// TieredRebateTierStore keeps tiered rebate tiers by code.
type TieredRebateTierStore interface {
	Find(code string) (*TieredRebateTier, bool)
	Save(item *TieredRebateTier)
	Remove(code string) bool
	List() []*TieredRebateTier
}

// MemoryTieredRebateTierStore keeps records in memory, in the order they were first saved.
type MemoryTieredRebateTierStore struct {
	Items map[string]*TieredRebateTier
	Order []string
}

var _ TieredRebateTierStore = (*MemoryTieredRebateTierStore)(nil)

func (m *MemoryTieredRebateTierStore) Find(code string) (*TieredRebateTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredRebateTierStore) Save(item *TieredRebateTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredRebateTierStore) Remove(code string) bool {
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

func (m *MemoryTieredRebateTierStore) List() []*TieredRebateTier {
	out := []*TieredRebateTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredRebateTierStore() TieredRebateTierStore {
	return &MemoryTieredRebateTierStore{Items: map[string]*TieredRebateTier{}, Order: []string{}}
}

// CachedTieredRebateTierStore serves reads from a short-lived cache in front of another store.
type CachedTieredRebateTierStore struct {
	Inner  TieredRebateTierStore
	Cache  *cache.TTLCache[*TieredRebateTier]
	Hits   int
	Misses int
}

var _ TieredRebateTierStore = (*CachedTieredRebateTierStore)(nil)

func (c *CachedTieredRebateTierStore) Find(code string) (*TieredRebateTier, bool) {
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

func (c *CachedTieredRebateTierStore) Save(item *TieredRebateTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredRebateTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredRebateTierStore) List() []*TieredRebateTier {
	return c.Inner.List()
}

func NewCachedTieredRebateTierStore(inner TieredRebateTierStore, ttl int, clockValue clock.Clock) TieredRebateTierStore {
	return &CachedTieredRebateTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredRebateTier](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredRebateTierQuery selects tiered rebate tiers. Empty fields match all.
type TieredRebateTierQuery struct {
	Title           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (trtq *TieredRebateTierQuery) Matches(item *TieredRebateTier) bool {
	if trtq.Title != "" && text.Normalize(item.Title) != text.Normalize(trtq.Title) {
		return false
	}
	if item.ReorderPoint < trtq.MinReorderPoint {
		return false
	}
	if len(trtq.Statuses) > 0 && !slices.Contains(trtq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (trtq *TieredRebateTierQuery) Apply(items []*TieredRebateTier) []*TieredRebateTier {
	matched := collections.Filter(items, func(candidate *TieredRebateTier) bool { return trtq.Matches(candidate) })
	if trtq.Limit > 0 && len(matched) > trtq.Limit {
		return collections.Take(matched, trtq.Limit)
	}
	return matched
}

func FindTieredRebateTiers(store TieredRebateTierStore, query *TieredRebateTierQuery) []*TieredRebateTier {
	return query.Apply(store.List())
}

// TieredRebateTierAdjuster is one step of the tiered rebate tier calculation.
type TieredRebateTierAdjuster interface {
	Describe() string
	Adjust(item *TieredRebateTier, value float64) float64
}

type TitleTieredRebateTierAdjuster struct {
	Factors map[string]float64
}

var _ TieredRebateTierAdjuster = (*TitleTieredRebateTierAdjuster)(nil)

func (ttrta *TitleTieredRebateTierAdjuster) Describe() string {
	return "by title"
}

func (ttrta *TitleTieredRebateTierAdjuster) Adjust(item *TieredRebateTier, value float64) float64 {
	factor, ok := ttrta.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedTieredRebateTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TieredRebateTierAdjuster = (*FlaggedTieredRebateTierAdjuster)(nil)

func (f *FlaggedTieredRebateTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTieredRebateTierAdjuster) Adjust(item *TieredRebateTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentTieredRebateTierAdjuster struct {
	Percent float64
}

var _ TieredRebateTierAdjuster = (*PercentTieredRebateTierAdjuster)(nil)

func (p *PercentTieredRebateTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredRebateTierAdjuster) Adjust(item *TieredRebateTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredRebateTierPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ TieredRebateTierAdjuster = (*TieredRebateTierPackSizeOffsetAdjuster)(nil)

func (trtpsoa *TieredRebateTierPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", trtpsoa.Weight)
}

func (trtpsoa *TieredRebateTierPackSizeOffsetAdjuster) Adjust(item *TieredRebateTier, value float64) float64 {
	return value + float64(item.PackSize)*trtpsoa.Weight
}

// TieredRebateTierEngine runs the tiered rebate tier steps in order and keeps a trace of each.
type TieredRebateTierEngine struct {
	Steps   []TieredRebateTierAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (trte *TieredRebateTierEngine) Compute(item *TieredRebateTier) float64 {
	current := item.WeightedExposure()
	trte.Trace = []string{}
	for index := range len(trte.Steps) {
		step := trte.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			trte.Trace = append(trte.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < trte.Floor {
		return trte.Floor
	}
	if current > trte.Ceiling {
		return trte.Ceiling
	}
	return current
}

func (trte *TieredRebateTierEngine) Explain() string {
	return strings.Join(trte.Trace, "\n")
}

func (trte *TieredRebateTierEngine) EvaluateAll(items []*TieredRebateTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = trte.Compute(item)
	}
	return results
}

func DefaultTieredRebateTierEngine(flagsValue *flags.Registry) *TieredRebateTierEngine {
	return &TieredRebateTierEngine{
		Steps: []TieredRebateTierAdjuster{
			&TitleTieredRebateTierAdjuster{Factors: map[string]float64{"retail": 1.24, "east": 1.13}},
			&FlaggedTieredRebateTierAdjuster{Flags: flagsValue, Flag: "tiered-rebate-tier-capped", Percent: 8.6},
			&PercentTieredRebateTierAdjuster{Percent: 21.0},
			&TieredRebateTierPackSizeOffsetAdjuster{Weight: 1.95},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 89243.9,
	}
}

// TieredRebateTierView how screens and exports show a tiered rebate tier.
type TieredRebateTierView struct {
	Code         string
	TitleText    string
	ReorderPoint string
	Summary      string
	ContactEmail string
	PackSize     string
	StatusLabel  string
}

func ToTieredRebateTierView(item *TieredRebateTier) *TieredRebateTierView {
	return &TieredRebateTierView{
		Code:         text.Truncate(item.Code, 120),
		TitleText:    text.Truncate(item.Title, 64),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		Summary:      item.Summary,
		ContactEmail: item.ContactEmail,
		PackSize:     strconv.Itoa(item.PackSize),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTieredRebateTierViews(items []*TieredRebateTier) []*TieredRebateTierView {
	views := []*TieredRebateTierView{}
	for _, item := range items {
		views = append(views, ToTieredRebateTierView(item))
	}
	return views
}

func SumTieredRebateTierView(view *TieredRebateTierView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedReorderPoint) + float64(parsedPackSize), nil
}

// TieredRebateTierService moves tiered rebate tiers through their life cycle and keeps a journal of what it
// did.
type TieredRebateTierService struct {
	Store     TieredRebateTierStore
	Validator *TieredRebateTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TieredRebateTierEngine
}

func (trts *TieredRebateTierService) note(message string) {
	trts.Journal = append(trts.Journal, fmt.Sprintf("%v %v", trts.Clock.Now(), message))
}

func (trts *TieredRebateTierService) Advance(code string) error {
	item, ok := trts.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered rebate tier %v not found", code)
	}
	if err := trts.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredRebateTierStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	trts.Store.Save(item)
	trts.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (trts *TieredRebateTierService) Retire(code string, reason string) error {
	item, ok := trts.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered rebate tier %v not found", code)
	}
	if item.IsTerminal() {
		trts.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredRebateTierStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	trts.Store.Save(item)
	trts.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (trts *TieredRebateTierService) Evaluate(code string) (float64, error) {
	item, ok := trts.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("tiered rebate tier %v not found", code)
	}
	result := trts.Engine.Compute(item)
	trts.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (trts *TieredRebateTierService) Audit(cutoff int) int {
	changed := 0
	for _, item := range trts.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := trts.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		trts.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredRebateTierService(store TieredRebateTierStore, clockValue clock.Clock, flagsValue *flags.Registry) *TieredRebateTierService {
	return &TieredRebateTierService{
		Store:     store,
		Validator: DefaultTieredRebateTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTieredRebateTierEngine(flagsValue),
	}
}

// ProbeTieredRebateTier runs the default retry policy against a probe that succeeds late.
func ProbeTieredRebateTier() int {
	policy := retry.DefaultPolicy("tiered-rebate-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeTieredRebateTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func TieredRebateTierWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.74
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeTieredRebateTierCode puts a tiered rebate tier code in its canonical TRT- form.
func NormalizeTieredRebateTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TRT-") {
		return clean
	}
	return fmt.Sprintf("TRT-%v", strings.ReplaceAll(clean, " ", "-"))
}
