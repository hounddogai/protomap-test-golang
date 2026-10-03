package ledger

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoverVarianceStatus where a handover variance is in its life cycle.
type HandoverVarianceStatus string

const (
	HandoverVarianceStatusCreated   HandoverVarianceStatus = "created"
	HandoverVarianceStatusValidated HandoverVarianceStatus = "validated"
	HandoverVarianceStatusPublished HandoverVarianceStatus = "published"
	HandoverVarianceStatusRetired   HandoverVarianceStatus = "retired"
)

// HandoverVariance is a handover variance. Its code is unique within a tenant.
type HandoverVariance struct {
	Code        string
	Title       string
	UnitPrice   float64
	Description string
	Tags        []string
	Version     int
	Amount      float64
	Checksum    string
	Weight      float64
	Status      HandoverVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverVariance) IsTerminal() bool {
	switch h.Status {
	case HandoverVarianceStatusRetired:
		return true
	}
	return false
}

func (h *HandoverVariance) CanMoveTo(next HandoverVarianceStatus) bool {
	switch h.Status {
	case HandoverVarianceStatusCreated:
		switch next {
		case HandoverVarianceStatusValidated:
			return true
		}
		return false
	case HandoverVarianceStatusValidated:
		switch next {
		case HandoverVarianceStatusPublished, HandoverVarianceStatusRetired:
			return true
		}
		return false
	case HandoverVarianceStatusPublished:
		switch next {
		case HandoverVarianceStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverVariance) MoveTo(next HandoverVarianceStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover variance %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.Version += 1
	return nil
}

func (h *HandoverVariance) Label() string {
	return fmt.Sprintf("%v [%v]", h.Code, h.Title)
}

func (h *HandoverVariance) HasTag(tag string) bool {
	for _, candidate := range h.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (h *HandoverVariance) AdjustedVolume() float64 {
	return math.Round((h.Weight+h.UnitPrice)*100) / 100
}

func (h *HandoverVariance) Copy() *HandoverVariance {
	return &HandoverVariance{
		Code:        h.Code,
		Title:       h.Title,
		UnitPrice:   h.UnitPrice,
		Description: h.Description,
		Tags:        h.Tags,
		Version:     h.Version,
		Amount:      h.Amount,
		Checksum:    h.Checksum,
		Weight:      h.Weight,
		Status:      h.Status,
	}
}

func (h *HandoverVariance) GroupKey() string {
	return text.Normalize(h.Title)
}

// NewHandoverVariance starts a handover variance in status created.
func NewHandoverVariance(code string, title string) *HandoverVariance {
	return &HandoverVariance{
		Code:        code,
		Title:       title,
		UnitPrice:   0.0,
		Description: "",
		Tags:        []string{},
		Version:     0,
		Amount:      0.0,
		Checksum:    "",
		Weight:      0.0,
		Status:      HandoverVarianceStatusCreated,
	}
}

// HandoverVarianceRule is a rule a handover variance must pass. Check returns its problems, or none.
type HandoverVarianceRule interface {
	Check(item *HandoverVariance) []string
}

type HandoverVarianceVersionRangeRule struct {
	Min int
	Max int
}

var _ HandoverVarianceRule = (*HandoverVarianceVersionRangeRule)(nil)

func (h *HandoverVarianceVersionRangeRule) Check(item *HandoverVariance) []string {
	value := item.Version
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, h.Max))
	}
	return problems
}

type HandoverVarianceAllowedCodeRule struct {
	Allowed []string
}

var _ HandoverVarianceRule = (*HandoverVarianceAllowedCodeRule)(nil)

func (h *HandoverVarianceAllowedCodeRule) Check(item *HandoverVariance) []string {
	if len(h.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(h.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type HandoverVarianceTitleLengthRule struct {
	MaxLength int
}

var _ HandoverVarianceRule = (*HandoverVarianceTitleLengthRule)(nil)

func (h *HandoverVarianceTitleLengthRule) Check(item *HandoverVariance) []string {
	size := len(item.Title)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverVarianceDescriptionLengthRule struct {
	MaxLength int
}

var _ HandoverVarianceRule = (*HandoverVarianceDescriptionLengthRule)(nil)

func (h *HandoverVarianceDescriptionLengthRule) Check(item *HandoverVariance) []string {
	size := len(item.Description)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverVarianceAmountRangeRule struct {
	Min float64
	Max float64
}

var _ HandoverVarianceRule = (*HandoverVarianceAmountRangeRule)(nil)

func (h *HandoverVarianceAmountRangeRule) Check(item *HandoverVariance) []string {
	value := item.Amount
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

type HandoverVarianceRequiredDescriptionRule struct {
	Message string
}

var _ HandoverVarianceRule = (*HandoverVarianceRequiredDescriptionRule)(nil)

func (h *HandoverVarianceRequiredDescriptionRule) Check(item *HandoverVariance) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{h.Message}
	}
	return []string{}
}

// HandoverVarianceValidator runs every rule of a handover variance.
type HandoverVarianceValidator struct {
	Rules []HandoverVarianceRule
}

func (h *HandoverVarianceValidator) Validate(item *HandoverVariance) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoverVarianceValidator) RequireValid(item *HandoverVariance) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverVarianceValidator) ValidateAll(items []*HandoverVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverVarianceValidator() *HandoverVarianceValidator {
	return &HandoverVarianceValidator{
		Rules: []HandoverVarianceRule{
			&HandoverVarianceVersionRangeRule{Min: 16, Max: 64},
			&HandoverVarianceAllowedCodeRule{Allowed: []string{}},
			&HandoverVarianceTitleLengthRule{MaxLength: 32},
			&HandoverVarianceDescriptionLengthRule{MaxLength: 32},
			&HandoverVarianceAmountRangeRule{Min: 4.4, Max: 4289.8},
			&HandoverVarianceRequiredDescriptionRule{Message: "handover variance needs an entry"},
		},
	}
}

// HandoverVarianceStore keeps handover variances by code.
type HandoverVarianceStore interface {
	Find(code string) (*HandoverVariance, bool)
	Save(item *HandoverVariance)
	Remove(code string) bool
	List() []*HandoverVariance
}

// MemoryHandoverVarianceStore keeps records in memory, in the order they were first saved.
type MemoryHandoverVarianceStore struct {
	Items map[string]*HandoverVariance
	Order []string
}

var _ HandoverVarianceStore = (*MemoryHandoverVarianceStore)(nil)

func (m *MemoryHandoverVarianceStore) Find(code string) (*HandoverVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoverVarianceStore) Save(item *HandoverVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoverVarianceStore) Remove(code string) bool {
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

func (m *MemoryHandoverVarianceStore) List() []*HandoverVariance {
	out := []*HandoverVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoverVarianceStore() HandoverVarianceStore {
	return &MemoryHandoverVarianceStore{Items: map[string]*HandoverVariance{}, Order: []string{}}
}

// CachedHandoverVarianceStore serves reads from a short-lived cache in front of another store.
type CachedHandoverVarianceStore struct {
	Inner  HandoverVarianceStore
	Cache  *cache.TTLCache[*HandoverVariance]
	Hits   int
	Misses int
}

var _ HandoverVarianceStore = (*CachedHandoverVarianceStore)(nil)

func (c *CachedHandoverVarianceStore) Find(code string) (*HandoverVariance, bool) {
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

func (c *CachedHandoverVarianceStore) Save(item *HandoverVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoverVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoverVarianceStore) List() []*HandoverVariance {
	return c.Inner.List()
}

func NewCachedHandoverVarianceStore(inner HandoverVarianceStore, ttl int, clockValue clock.Clock) HandoverVarianceStore {
	return &CachedHandoverVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoverVariance](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoverVarianceQuery selects handover variances. Empty fields match all.
type HandoverVarianceQuery struct {
	Title        string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (h *HandoverVarianceQuery) Matches(item *HandoverVariance) bool {
	if h.Title != "" && text.Normalize(item.Title) != text.Normalize(h.Title) {
		return false
	}
	if item.UnitPrice < h.MinUnitPrice {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoverVarianceQuery) Apply(items []*HandoverVariance) []*HandoverVariance {
	matched := collections.Filter(items, func(candidate *HandoverVariance) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoverVariances(store HandoverVarianceStore, query *HandoverVarianceQuery) []*HandoverVariance {
	return query.Apply(store.List())
}

// HandoverVarianceFactor is one step of the handover variance calculation.
type HandoverVarianceFactor interface {
	Describe() string
	Adjust(item *HandoverVariance, value float64) float64
}

type FlaggedHandoverVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ HandoverVarianceFactor = (*FlaggedHandoverVarianceAdjuster)(nil)

func (f *FlaggedHandoverVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedHandoverVarianceAdjuster) Adjust(item *HandoverVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingHandoverVarianceAdjuster struct {
	Step float64
}

var _ HandoverVarianceFactor = (*RoundingHandoverVarianceAdjuster)(nil)

func (r *RoundingHandoverVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoverVarianceAdjuster) Adjust(item *HandoverVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumHandoverVarianceAdjuster struct {
	Minimum float64
}

var _ HandoverVarianceFactor = (*MinimumHandoverVarianceAdjuster)(nil)

func (m *MinimumHandoverVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoverVarianceAdjuster) Adjust(item *HandoverVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapHandoverVarianceAdjuster struct {
	Cap float64
}

var _ HandoverVarianceFactor = (*CapHandoverVarianceAdjuster)(nil)

func (c *CapHandoverVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoverVarianceAdjuster) Adjust(item *HandoverVariance, value float64) float64 {
	return min(value, c.Cap)
}

// HandoverVarianceEngine runs the handover variance steps in order and keeps a trace of each.
type HandoverVarianceEngine struct {
	Steps   []HandoverVarianceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoverVarianceEngine) Compute(item *HandoverVariance) float64 {
	current := item.AdjustedVolume()
	h.Trace = []string{}
	for index := range len(h.Steps) {
		step := h.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			h.Trace = append(h.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < h.Floor {
		return h.Floor
	}
	if current > h.Ceiling {
		return h.Ceiling
	}
	return current
}

func (h *HandoverVarianceEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoverVarianceEngine) EvaluateAll(items []*HandoverVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Compute(item)
	}
	return results
}

func DefaultHandoverVarianceEngine(flagsValue *flags.Registry) *HandoverVarianceEngine {
	return &HandoverVarianceEngine{
		Steps: []HandoverVarianceFactor{
			&FlaggedHandoverVarianceAdjuster{
				Flags:   flagsValue,
				Flag:    "handover-variance-regional",
				Percent: -2.0,
			},
			&RoundingHandoverVarianceAdjuster{Step: 0.5},
			&MinimumHandoverVarianceAdjuster{Minimum: 35.5},
			&CapHandoverVarianceAdjuster{Cap: 10896.0},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 86957.2,
	}
}

// HandoverVarianceView how screens and exports show a handover variance.
type HandoverVarianceView struct {
	CodeText    string
	TitleText   string
	UnitPrice   string
	Description string
	Version     string
	AmountText  string
	Checksum    string
	WeightText  string
	StatusLabel string
}

func ToHandoverVarianceView(item *HandoverVariance) *HandoverVarianceView {
	return &HandoverVarianceView{
		CodeText:    item.Code,
		TitleText:   item.Title,
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Description: item.Description,
		Version:     strconv.Itoa(item.Version),
		AmountText:  strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Checksum:    item.Checksum,
		WeightText:  strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToHandoverVarianceViews(items []*HandoverVariance) []*HandoverVarianceView {
	views := []*HandoverVarianceView{}
	for _, item := range items {
		views = append(views, ToHandoverVarianceView(item))
	}
	return views
}

func SumHandoverVarianceView(view *HandoverVarianceView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedUnitPrice + float64(parsedVersion) + parsedAmount, nil
}

// HandoverVarianceReport totals of handover variances by title.
type HandoverVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoverVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoverVarianceReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(h.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildHandoverVarianceReport(title string, items []*HandoverVariance, clockValue clock.Clock) *HandoverVarianceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &HandoverVarianceReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// HandoverVarianceCoordinator moves handover variances through their life cycle and keeps a journal of what
// it did.
type HandoverVarianceCoordinator struct {
	Store     HandoverVarianceStore
	Validator *HandoverVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoverVarianceEngine
}

func (h *HandoverVarianceCoordinator) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoverVarianceCoordinator) Start(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover variance %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoverVarianceStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (h *HandoverVarianceCoordinator) Retire(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handover variance %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoverVarianceStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (h *HandoverVarianceCoordinator) Estimate(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handover variance %v not found", code)
	}
	result := h.Engine.Compute(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoverVarianceCoordinator) Scan(cutoff int) int {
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

func NewHandoverVarianceCoordinator(store HandoverVarianceStore, clockValue clock.Clock, flagsValue *flags.Registry) *HandoverVarianceCoordinator {
	return &HandoverVarianceCoordinator{
		Store:     store,
		Validator: DefaultHandoverVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoverVarianceEngine(flagsValue),
	}
}

// HandoverVarianceBudgetFit counts how many amounts fit in a budget of 37508.0, in order.
func HandoverVarianceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 37508.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeHandoverVariance runs the default retry policy against a probe that succeeds late.
func ProbeHandoverVariance() int {
	policy := retry.DefaultPolicy("handover-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeHandoverVarianceCode puts a handover variance code in its canonical HV- form.
func NormalizeHandoverVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HV-") {
		return clean
	}
	return fmt.Sprintf("HV-%v", strings.ReplaceAll(clean, " ", "-"))
}

func HandoverVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.53
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
