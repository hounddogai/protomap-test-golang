package transfersnapshot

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferSlotStatus where a transfer slot is in its life cycle.
type TransferSlotStatus string

const (
	TransferSlotStatusNew     TransferSlotStatus = "new"
	TransferSlotStatusQueued  TransferSlotStatus = "queued"
	TransferSlotStatusRunning TransferSlotStatus = "running"
	TransferSlotStatusDone    TransferSlotStatus = "done"
	TransferSlotStatusFailed  TransferSlotStatus = "failed"
)

// TransferSlot is one transfer slot, with what the planners need to act on it.
type TransferSlot struct {
	Code         string
	Label        string
	Ceiling      float64
	UpdatedAt    int
	Minimum      float64
	FloorValue   float64
	SKU          string
	Visible      bool
	Discount     float64
	ContactEmail string
	UnitPrice    float64
	Status       TransferSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (ts *TransferSlot) IsTerminal() bool {
	switch ts.Status {
	case TransferSlotStatusFailed:
		return true
	}
	return false
}

func (ts *TransferSlot) CanMoveTo(next TransferSlotStatus) bool {
	switch ts.Status {
	case TransferSlotStatusNew:
		switch next {
		case TransferSlotStatusRunning, TransferSlotStatusDone:
			return true
		}
		return false
	case TransferSlotStatusQueued:
		return next == TransferSlotStatusDone
	case TransferSlotStatusRunning:
		switch next {
		case TransferSlotStatusDone, TransferSlotStatusFailed:
			return true
		}
		return false
	case TransferSlotStatusDone:
		return next == TransferSlotStatusFailed
	}
	return false
}

func (ts *TransferSlot) MoveTo(next TransferSlotStatus) error {
	if !ts.CanMoveTo(next) {
		return fmt.Errorf("transfer slot %v cannot move from %v to %v", ts.Code, ts.Status, next)
	}
	ts.Status = next
	ts.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (ts *TransferSlot) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", ts.Code, ts.Label)
}

func (ts *TransferSlot) WeightedLoad() float64 {
	return math.Round((ts.UnitPrice-ts.Discount)*100) / 100
}

func (ts *TransferSlot) Copy() *TransferSlot {
	return &TransferSlot{
		Code:         ts.Code,
		Label:        ts.Label,
		Ceiling:      ts.Ceiling,
		UpdatedAt:    ts.UpdatedAt,
		Minimum:      ts.Minimum,
		FloorValue:   ts.FloorValue,
		SKU:          ts.SKU,
		Visible:      ts.Visible,
		Discount:     ts.Discount,
		ContactEmail: ts.ContactEmail,
		UnitPrice:    ts.UnitPrice,
		Status:       ts.Status,
	}
}

func (ts *TransferSlot) GroupKey() string {
	return text.Normalize(ts.Label)
}

// NewTransferSlot starts a transfer slot in status new.
func NewTransferSlot(code string, label string) *TransferSlot {
	return &TransferSlot{
		Code:         code,
		Label:        label,
		Ceiling:      0.0,
		UpdatedAt:    0,
		Minimum:      0.0,
		FloorValue:   0.0,
		SKU:          "",
		Visible:      false,
		Discount:     0.0,
		ContactEmail: "",
		UnitPrice:    0.0,
		Status:       TransferSlotStatusNew,
	}
}

// TransferSlotRule is a rule a transfer slot must pass. Check returns its problems, or none.
type TransferSlotRule interface {
	Check(item *TransferSlot) []string
}

type TransferSlotUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ TransferSlotRule = (*TransferSlotUpdatedAtRangeRule)(nil)

func (tsuarr *TransferSlotUpdatedAtRangeRule) Check(item *TransferSlot) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < tsuarr.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, tsuarr.Min))
	}
	if value > tsuarr.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, tsuarr.Max))
	}
	return problems
}

type TransferSlotAllowedCodeRule struct {
	Allowed []string
}

var _ TransferSlotRule = (*TransferSlotAllowedCodeRule)(nil)

func (tsacr *TransferSlotAllowedCodeRule) Check(item *TransferSlot) []string {
	if len(tsacr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tsacr.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

type TransferSlotRequiredCodeRule struct {
	Message string
}

var _ TransferSlotRule = (*TransferSlotRequiredCodeRule)(nil)

func (tsrcr *TransferSlotRequiredCodeRule) Check(item *TransferSlot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tsrcr.Message}
	}
	return []string{}
}

type TransferSlotCodeLengthRule struct {
	MaxLength int
}

var _ TransferSlotRule = (*TransferSlotCodeLengthRule)(nil)

func (tsclr *TransferSlotCodeLengthRule) Check(item *TransferSlot) []string {
	size := len(item.Code)
	if size > tsclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tsclr.MaxLength)}
	}
	return []string{}
}

// TransferSlotValidator runs every rule of a transfer slot.
type TransferSlotValidator struct {
	Rules []TransferSlotRule
}

func (tsv *TransferSlotValidator) Validate(item *TransferSlot) []string {
	problems := []string{}
	for _, rule := range tsv.Rules {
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

func (tsv *TransferSlotValidator) RequireValid(item *TransferSlot) error {
	problems := tsv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tsv *TransferSlotValidator) ValidateAll(items []*TransferSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tsv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferSlotValidator() *TransferSlotValidator {
	return &TransferSlotValidator{
		Rules: []TransferSlotRule{
			&TransferSlotUpdatedAtRangeRule{Min: 32, Max: 1000},
			&TransferSlotAllowedCodeRule{Allowed: []string{}},
			&TransferSlotRequiredCodeRule{Message: "transfer slot needs an entry"},
			&TransferSlotCodeLengthRule{MaxLength: 64},
		},
	}
}

// TransferSlotStore keeps transfer slots by code.
type TransferSlotStore interface {
	Find(code string) (*TransferSlot, bool)
	Save(item *TransferSlot)
	Remove(code string) bool
	List() []*TransferSlot
}

// MemoryTransferSlotStore keeps records in memory, in the order they were first saved.
type MemoryTransferSlotStore struct {
	Items map[string]*TransferSlot
	Order []string
}

var _ TransferSlotStore = (*MemoryTransferSlotStore)(nil)

func (m *MemoryTransferSlotStore) Find(code string) (*TransferSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferSlotStore) Save(item *TransferSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferSlotStore) Remove(code string) bool {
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

func (m *MemoryTransferSlotStore) List() []*TransferSlot {
	out := []*TransferSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferSlotStore() TransferSlotStore {
	return &MemoryTransferSlotStore{Items: map[string]*TransferSlot{}, Order: []string{}}
}

// CachedTransferSlotStore serves reads from a short-lived cache in front of another store.
type CachedTransferSlotStore struct {
	Inner  TransferSlotStore
	Cache  *cache.TTLCache[*TransferSlot]
	Hits   int
	Misses int
}

var _ TransferSlotStore = (*CachedTransferSlotStore)(nil)

func (c *CachedTransferSlotStore) Find(code string) (*TransferSlot, bool) {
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

func (c *CachedTransferSlotStore) Save(item *TransferSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferSlotStore) List() []*TransferSlot {
	return c.Inner.List()
}

func NewCachedTransferSlotStore(inner TransferSlotStore, ttl int, clockValue clock.Clock) TransferSlotStore {
	return &CachedTransferSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferSlot](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferSlotQuery selects transfer slots. Empty fields match all.
type TransferSlotQuery struct {
	Label      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (tsq *TransferSlotQuery) Matches(item *TransferSlot) bool {
	if tsq.Label != "" && text.Normalize(item.Label) != text.Normalize(tsq.Label) {
		return false
	}
	if item.Ceiling < tsq.MinCeiling {
		return false
	}
	if len(tsq.Statuses) > 0 && !slices.Contains(tsq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tsq *TransferSlotQuery) Apply(items []*TransferSlot) []*TransferSlot {
	matched := collections.Filter(items, func(candidate *TransferSlot) bool { return tsq.Matches(candidate) })
	if tsq.Limit > 0 && len(matched) > tsq.Limit {
		return collections.Take(matched, tsq.Limit)
	}
	return matched
}

func FindTransferSlots(store TransferSlotStore, query *TransferSlotQuery) []*TransferSlot {
	return query.Apply(store.List())
}

// TransferSlotAdjuster is one step of the transfer slot calculation.
type TransferSlotAdjuster interface {
	Describe() string
	Adjust(item *TransferSlot, value float64) float64
}

type CapTransferSlotAdjuster struct {
	Cap float64
}

var _ TransferSlotAdjuster = (*CapTransferSlotAdjuster)(nil)

func (c *CapTransferSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTransferSlotAdjuster) Adjust(item *TransferSlot, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedTransferSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TransferSlotAdjuster = (*FlaggedTransferSlotAdjuster)(nil)

func (f *FlaggedTransferSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTransferSlotAdjuster) Adjust(item *TransferSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelTransferSlotAdjuster struct {
	Factors map[string]float64
}

var _ TransferSlotAdjuster = (*LabelTransferSlotAdjuster)(nil)

func (l *LabelTransferSlotAdjuster) Describe() string {
	return "by label"
}

func (l *LabelTransferSlotAdjuster) Adjust(item *TransferSlot, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredTransferSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TransferSlotAdjuster = (*TieredTransferSlotAdjuster)(nil)

func (ttsa *TieredTransferSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttsa.Bounds))
}

func (ttsa *TieredTransferSlotAdjuster) Adjust(item *TransferSlot, value float64) float64 {
	for index := range len(ttsa.Bounds) {
		if value <= ttsa.Bounds[index] && index < len(ttsa.Rates) {
			return value * ttsa.Rates[index]
		}
	}
	return value
}

// TransferSlotEngine runs the transfer slot steps in order and keeps a trace of each.
type TransferSlotEngine struct {
	Steps   []TransferSlotAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tse *TransferSlotEngine) Price(item *TransferSlot) float64 {
	current := item.WeightedLoad()
	tse.Trace = []string{}
	for index := range len(tse.Steps) {
		step := tse.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tse.Trace = append(tse.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tse.Floor {
		return tse.Floor
	}
	if current > tse.Ceiling {
		return tse.Ceiling
	}
	return current
}

func (tse *TransferSlotEngine) Explain() string {
	return strings.Join(tse.Trace, "\n")
}

func (tse *TransferSlotEngine) EvaluateAll(items []*TransferSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tse.Price(item)
	}
	return results
}

func DefaultTransferSlotEngine(flagsValue *flags.Registry) *TransferSlotEngine {
	return &TransferSlotEngine{
		Steps: []TransferSlotAdjuster{
			&CapTransferSlotAdjuster{Cap: 31098.0},
			&FlaggedTransferSlotAdjuster{Flags: flagsValue, Flag: "transfer-slot-seasonal", Percent: 1.4},
			&LabelTransferSlotAdjuster{Factors: map[string]float64{"retail": 1.03}},
			&TieredTransferSlotAdjuster{
				Bounds: []float64{4610.0, 7108.0, 9798.0},
				Rates:  []float64{1.12, 1.02, 0.85},
			},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 55015.3,
	}
}

// TransferSlotView how screens and exports show a transfer slot.
type TransferSlotView struct {
	Code             string
	Label            string
	Ceiling          string
	UpdatedAt        string
	Minimum          string
	FloorValue       string
	SKUText          string
	Visible          string
	DiscountText     string
	ContactEmailText string
	UnitPrice        string
	StatusLabel      string
}

func ToTransferSlotView(item *TransferSlot) *TransferSlotView {
	return &TransferSlotView{
		Code:             item.Code,
		Label:            item.Label,
		Ceiling:          strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		UpdatedAt:        strconv.Itoa(item.UpdatedAt),
		Minimum:          strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		FloorValue:       strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		SKUText:          item.SKU,
		Visible:          fmt.Sprintf("%v", item.Visible),
		DiscountText:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		ContactEmailText: text.Truncate(item.ContactEmail, 64),
		UnitPrice:        strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToTransferSlotViews(items []*TransferSlot) []*TransferSlotView {
	views := []*TransferSlotView{}
	for _, item := range items {
		views = append(views, ToTransferSlotView(item))
	}
	return views
}

func SumTransferSlotView(view *TransferSlotView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return parsedCeiling + float64(parsedUpdatedAt) + parsedMinimum, nil
}

// TransferSlotDesk moves transfer slots through their life cycle and keeps a journal of what it did.
type TransferSlotDesk struct {
	Store     TransferSlotStore
	Validator *TransferSlotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TransferSlotEngine
}

func (tsd *TransferSlotDesk) note(message string) {
	tsd.Journal = append(tsd.Journal, fmt.Sprintf("%v %v", tsd.Clock.Now(), message))
}

func (tsd *TransferSlotDesk) Start(code string) error {
	item, ok := tsd.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer slot %v not found", code)
	}
	if err := tsd.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TransferSlotStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tsd.Store.Save(item)
	tsd.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (tsd *TransferSlotDesk) Finish(code string, reason string) error {
	item, ok := tsd.Store.Find(code)
	if !ok {
		return fmt.Errorf("transfer slot %v not found", code)
	}
	if item.IsTerminal() {
		tsd.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TransferSlotStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tsd.Store.Save(item)
	tsd.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (tsd *TransferSlotDesk) Estimate(code string) (float64, error) {
	item, ok := tsd.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("transfer slot %v not found", code)
	}
	result := tsd.Engine.Price(item)
	tsd.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tsd *TransferSlotDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range tsd.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := tsd.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tsd.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTransferSlotDesk(store TransferSlotStore, clockValue clock.Clock, flagsValue *flags.Registry) *TransferSlotDesk {
	return &TransferSlotDesk{
		Store:     store,
		Validator: DefaultTransferSlotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTransferSlotEngine(flagsValue),
	}
}

// ClassifyTransferSlot names the band a transfer slot score falls in.
func ClassifyTransferSlot(score float64) string {
	if score < 8.8 {
		return "low"
	}
	if score < 78.3 {
		return "elevated"
	}
	return "critical"
}

func MergeTransferSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeTransferSlotCode puts a transfer slot code in its canonical TS- form.
func NormalizeTransferSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TS-") {
		return clean
	}
	return fmt.Sprintf("TS-%v", strings.ReplaceAll(clean, " ", "-"))
}
