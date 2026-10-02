package exception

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffWindowStatus where a handoff window is in its life cycle.
type HandoffWindowStatus string

const (
	HandoffWindowStatusNew     HandoffWindowStatus = "new"
	HandoffWindowStatusQueued  HandoffWindowStatus = "queued"
	HandoffWindowStatusRunning HandoffWindowStatus = "running"
	HandoffWindowStatusDone    HandoffWindowStatus = "done"
	HandoffWindowStatusFailed  HandoffWindowStatus = "failed"
)

// HandoffWindow is one handoff window, with what the planners need to act on it.
type HandoffWindow struct {
	Code        string
	Label       string
	Pinned      bool
	Ceiling     float64
	ListPrice   float64
	VendorID    string
	Attributes  map[string]string
	ExternalRef string
	BatchSize   int
	BasketSize  int
	Status      HandoffWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffWindow) IsTerminal() bool {
	switch h.Status {
	case HandoffWindowStatusFailed:
		return true
	}
	return false
}

func (h *HandoffWindow) CanMoveTo(next HandoffWindowStatus) bool {
	switch h.Status {
	case HandoffWindowStatusNew:
		switch next {
		case HandoffWindowStatusDone, HandoffWindowStatusFailed:
			return true
		}
		return false
	case HandoffWindowStatusQueued:
		switch next {
		case HandoffWindowStatusDone, HandoffWindowStatusFailed:
			return true
		}
		return false
	case HandoffWindowStatusRunning:
		switch next {
		case HandoffWindowStatusDone, HandoffWindowStatusFailed:
			return true
		}
		return false
	case HandoffWindowStatusDone:
		return next == HandoffWindowStatusFailed
	}
	return false
}

func (h *HandoffWindow) MoveTo(next HandoffWindowStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff window %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoffWindow) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", h.Code, h.Label)
}

func (h *HandoffWindow) Attribute(key string, fallback string) string {
	found, ok := h.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (h *HandoffWindow) WeightedValue() float64 {
	return math.Round((float64(h.BatchSize)-h.ListPrice)*100) / 100
}

func (h *HandoffWindow) Copy() *HandoffWindow {
	return &HandoffWindow{
		Code:        h.Code,
		Label:       h.Label,
		Pinned:      h.Pinned,
		Ceiling:     h.Ceiling,
		ListPrice:   h.ListPrice,
		VendorID:    h.VendorID,
		Attributes:  h.Attributes,
		ExternalRef: h.ExternalRef,
		BatchSize:   h.BatchSize,
		BasketSize:  h.BasketSize,
		Status:      h.Status,
	}
}

func (h *HandoffWindow) GroupKey() string {
	return text.Normalize(h.Label)
}

// NewHandoffWindow starts a handoff window in status new.
func NewHandoffWindow(code string, label string) *HandoffWindow {
	return &HandoffWindow{
		Code:        code,
		Label:       label,
		Pinned:      false,
		Ceiling:     0.0,
		ListPrice:   0.0,
		VendorID:    "",
		Attributes:  map[string]string{},
		ExternalRef: "",
		BatchSize:   0,
		BasketSize:  0,
		Status:      HandoffWindowStatusNew,
	}
}

// HandoffWindowRule is a rule a handoff window must pass. Check returns its problems, or none.
type HandoffWindowRule interface {
	Check(item *HandoffWindow) []string
}

type HandoffWindowLabelLengthRule struct {
	MaxLength int
}

var _ HandoffWindowRule = (*HandoffWindowLabelLengthRule)(nil)

func (h *HandoffWindowLabelLengthRule) Check(item *HandoffWindow) []string {
	size := len(item.Label)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffWindowCodePrefixRule struct {
	Prefix string
}

var _ HandoffWindowRule = (*HandoffWindowCodePrefixRule)(nil)

func (h *HandoffWindowCodePrefixRule) Check(item *HandoffWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

type HandoffWindowRequiredCodeRule struct {
	Message string
}

var _ HandoffWindowRule = (*HandoffWindowRequiredCodeRule)(nil)

func (h *HandoffWindowRequiredCodeRule) Check(item *HandoffWindow) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

// HandoffWindowValidator runs every rule of a handoff window.
type HandoffWindowValidator struct {
	Rules []HandoffWindowRule
}

func (h *HandoffWindowValidator) Validate(item *HandoffWindow) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoffWindowValidator) RequireValid(item *HandoffWindow) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffWindowValidator) ValidateAll(items []*HandoffWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffWindowValidator() *HandoffWindowValidator {
	return &HandoffWindowValidator{
		Rules: []HandoffWindowRule{
			&HandoffWindowLabelLengthRule{MaxLength: 32},
			&HandoffWindowCodePrefixRule{Prefix: "ACM"},
			&HandoffWindowRequiredCodeRule{Message: "handoff window needs an entry"},
		},
	}
}

// HandoffWindowStore keeps handoff windows by code.
type HandoffWindowStore interface {
	Find(code string) (*HandoffWindow, bool)
	Save(item *HandoffWindow)
	Remove(code string) bool
	List() []*HandoffWindow
}

// MemoryHandoffWindowStore keeps records in memory, in the order they were first saved.
type MemoryHandoffWindowStore struct {
	Items map[string]*HandoffWindow
	Order []string
}

var _ HandoffWindowStore = (*MemoryHandoffWindowStore)(nil)

func (m *MemoryHandoffWindowStore) Find(code string) (*HandoffWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffWindowStore) Save(item *HandoffWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffWindowStore) Remove(code string) bool {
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

func (m *MemoryHandoffWindowStore) List() []*HandoffWindow {
	out := []*HandoffWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffWindowStore() HandoffWindowStore {
	return &MemoryHandoffWindowStore{Items: map[string]*HandoffWindow{}, Order: []string{}}
}

// CachedHandoffWindowStore serves reads from a short-lived cache in front of another store.
type CachedHandoffWindowStore struct {
	Inner  HandoffWindowStore
	Cache  *cache.TTLCache[*HandoffWindow]
	Hits   int
	Misses int
}

var _ HandoffWindowStore = (*CachedHandoffWindowStore)(nil)

func (c *CachedHandoffWindowStore) Find(code string) (*HandoffWindow, bool) {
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

func (c *CachedHandoffWindowStore) Save(item *HandoffWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffWindowStore) List() []*HandoffWindow {
	return c.Inner.List()
}

func NewCachedHandoffWindowStore(inner HandoffWindowStore, ttl int, clockValue clock.Clock) HandoffWindowStore {
	return &CachedHandoffWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffWindow](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffWindowQuery selects handoff windows. Empty fields match all.
type HandoffWindowQuery struct {
	Label        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (h *HandoffWindowQuery) Matches(item *HandoffWindow) bool {
	if h.Label != "" && text.Normalize(item.Label) != text.Normalize(h.Label) {
		return false
	}
	if item.ListPrice < h.MinListPrice {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffWindowQuery) Apply(items []*HandoffWindow) []*HandoffWindow {
	matched := collections.Filter(items, func(candidate *HandoffWindow) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffWindows(store HandoffWindowStore, query *HandoffWindowQuery) []*HandoffWindow {
	return query.Apply(store.List())
}

// HandoffWindowModifier is one step of the handoff window calculation.
type HandoffWindowModifier interface {
	Describe() string
	Adjust(item *HandoffWindow, value float64) float64
}

type TieredHandoffWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffWindowModifier = (*TieredHandoffWindowAdjuster)(nil)

func (thwa *TieredHandoffWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thwa.Bounds))
}

func (thwa *TieredHandoffWindowAdjuster) Adjust(item *HandoffWindow, value float64) float64 {
	for index := range len(thwa.Bounds) {
		if value <= thwa.Bounds[index] && index < len(thwa.Rates) {
			return value * thwa.Rates[index]
		}
	}
	return value
}

type CapHandoffWindowAdjuster struct {
	Cap float64
}

var _ HandoffWindowModifier = (*CapHandoffWindowAdjuster)(nil)

func (c *CapHandoffWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoffWindowAdjuster) Adjust(item *HandoffWindow, value float64) float64 {
	return min(value, c.Cap)
}

type LabelHandoffWindowAdjuster struct {
	Factors map[string]float64
}

var _ HandoffWindowModifier = (*LabelHandoffWindowAdjuster)(nil)

func (l *LabelHandoffWindowAdjuster) Describe() string {
	return "by label"
}

func (l *LabelHandoffWindowAdjuster) Adjust(item *HandoffWindow, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumHandoffWindowAdjuster struct {
	Minimum float64
}

var _ HandoffWindowModifier = (*MinimumHandoffWindowAdjuster)(nil)

func (m *MinimumHandoffWindowAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoffWindowAdjuster) Adjust(item *HandoffWindow, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedHandoffWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ HandoffWindowModifier = (*FlaggedHandoffWindowAdjuster)(nil)

func (f *FlaggedHandoffWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedHandoffWindowAdjuster) Adjust(item *HandoffWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type HandoffWindowBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ HandoffWindowModifier = (*HandoffWindowBasketSizeOffsetAdjuster)(nil)

func (h *HandoffWindowBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", h.Weight)
}

func (h *HandoffWindowBasketSizeOffsetAdjuster) Adjust(item *HandoffWindow, value float64) float64 {
	return value + float64(item.BasketSize)*h.Weight
}

// HandoffWindowEngine runs the handoff window steps in order and keeps a trace of each.
type HandoffWindowEngine struct {
	Steps   []HandoffWindowModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffWindowEngine) Price(item *HandoffWindow) float64 {
	current := item.WeightedValue()
	h.Trace = []string{}
	for _, step := range h.Steps {
		next := step.Adjust(item, current)
		h.Trace = append(h.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, h.Floor, h.Ceiling)
}

func (h *HandoffWindowEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffWindowEngine) EvaluateAll(items []*HandoffWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Price(item)
	}
	return results
}

func DefaultHandoffWindowEngine(flagsValue *flags.Registry) *HandoffWindowEngine {
	return &HandoffWindowEngine{
		Steps: []HandoffWindowModifier{
			&TieredHandoffWindowAdjuster{
				Bounds: []float64{7624.0, 7796.0, 8019.0, 9797.0},
				Rates:  []float64{0.87, 1.03, 0.88, 0.82},
			},
			&CapHandoffWindowAdjuster{Cap: 32776.0},
			&LabelHandoffWindowAdjuster{Factors: map[string]float64{"central": 0.82}},
			&MinimumHandoffWindowAdjuster{Minimum: 42.8},
			&FlaggedHandoffWindowAdjuster{Flags: flagsValue, Flag: "handoff-window-primary", Percent: -0.9},
			&HandoffWindowBasketSizeOffsetAdjuster{Weight: 0.44},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 2846.4,
	}
}

// HandoffWindowView how screens and exports show a handoff window.
type HandoffWindowView struct {
	Code          string
	LabelText     string
	Pinned        string
	Ceiling       string
	ListPrice     string
	VendorIDText  string
	ExternalRef   string
	BatchSizeText string
	BasketSize    string
	StatusLabel   string
}

func ToHandoffWindowView(item *HandoffWindow) *HandoffWindowView {
	return &HandoffWindowView{
		Code:          text.Truncate(item.Code, 64),
		LabelText:     item.Label,
		Pinned:        fmt.Sprintf("%v", item.Pinned),
		Ceiling:       strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		ListPrice:     strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		VendorIDText:  text.Truncate(item.VendorID, 40),
		ExternalRef:   text.Truncate(item.ExternalRef, 80),
		BatchSizeText: strconv.Itoa(item.BatchSize),
		BasketSize:    strconv.Itoa(item.BasketSize),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToHandoffWindowViews(items []*HandoffWindow) []*HandoffWindowView {
	views := []*HandoffWindowView{}
	for _, item := range items {
		views = append(views, ToHandoffWindowView(item))
	}
	return views
}

func SumHandoffWindowView(view *HandoffWindowView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return parsedCeiling + parsedListPrice + float64(parsedBatchSize), nil
}

// HandoffWindowDesk moves handoff windows through their life cycle and keeps a journal of what it did.
type HandoffWindowDesk struct {
	Store     HandoffWindowStore
	Validator *HandoffWindowValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoffWindowEngine
}

func (h *HandoffWindowDesk) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoffWindowDesk) Start(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff window %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoffWindowStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (h *HandoffWindowDesk) Settle(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff window %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoffWindowStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (h *HandoffWindowDesk) Estimate(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handoff window %v not found", code)
	}
	result := h.Engine.Price(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoffWindowDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := h.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		h.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewHandoffWindowDesk(store HandoffWindowStore, clockValue clock.Clock, flagsValue *flags.Registry) *HandoffWindowDesk {
	return &HandoffWindowDesk{
		Store:     store,
		Validator: DefaultHandoffWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoffWindowEngine(flagsValue),
	}
}

// NormalizeHandoffWindowCode puts a handoff window code in its canonical HW- form.
func NormalizeHandoffWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HW-") {
		return clean
	}
	return fmt.Sprintf("HW-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeHandoffWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// HandoffWindowBudgetFit counts how many amounts fit in a budget of 30776.0, in order.
func HandoffWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 30776.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
