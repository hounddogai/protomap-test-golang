package rule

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

// HandoffExceptionStatus where a handoff exception is in its life cycle.
type HandoffExceptionStatus string

const (
	HandoffExceptionStatusIdle     HandoffExceptionStatus = "idle"
	HandoffExceptionStatusWarming  HandoffExceptionStatus = "warming"
	HandoffExceptionStatusReady    HandoffExceptionStatus = "ready"
	HandoffExceptionStatusDraining HandoffExceptionStatus = "draining"
	HandoffExceptionStatusStopped  HandoffExceptionStatus = "stopped"
)

// HandoffException is a handoff exception. Its code is unique within a tenant.
type HandoffException struct {
	Code     string
	Name     string
	Retries  int
	TaxCode  string
	Weight   float64
	Tags     []string
	Notes    string
	Active   bool
	Maximum  float64
	Attempts int
	Status   HandoffExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffException) IsTerminal() bool {
	switch h.Status {
	case HandoffExceptionStatusStopped:
		return true
	}
	return false
}

func (h *HandoffException) CanMoveTo(next HandoffExceptionStatus) bool {
	switch h.Status {
	case HandoffExceptionStatusIdle:
		return next == HandoffExceptionStatusWarming
	case HandoffExceptionStatusWarming:
		return next == HandoffExceptionStatusReady
	case HandoffExceptionStatusReady:
		return next == HandoffExceptionStatusDraining
	case HandoffExceptionStatusDraining:
		switch next {
		case HandoffExceptionStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffException) MoveTo(next HandoffExceptionStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff exception %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoffException) Label() string {
	return fmt.Sprintf("%v %v", "handoff exception", h.Code)
}

func (h *HandoffException) HasTag(tag string) bool {
	for _, candidate := range h.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (h *HandoffException) WeightedLoad() float64 {
	return math.Round(float64(h.Retries)*float64(h.Attempts)*100) / 100
}

func (h *HandoffException) Copy() *HandoffException {
	return &HandoffException{
		Code:     h.Code,
		Name:     h.Name,
		Retries:  h.Retries,
		TaxCode:  h.TaxCode,
		Weight:   h.Weight,
		Tags:     h.Tags,
		Notes:    h.Notes,
		Active:   h.Active,
		Maximum:  h.Maximum,
		Attempts: h.Attempts,
		Status:   h.Status,
	}
}

func (h *HandoffException) GroupKey() string {
	return text.Normalize(h.Name)
}

// NewHandoffException starts a handoff exception in status idle.
func NewHandoffException(code string, name string) *HandoffException {
	return &HandoffException{
		Code:     code,
		Name:     name,
		Retries:  0,
		TaxCode:  "",
		Weight:   0.0,
		Tags:     []string{},
		Notes:    "",
		Active:   false,
		Maximum:  0.0,
		Attempts: 0,
		Status:   HandoffExceptionStatusIdle,
	}
}

// HandoffExceptionRule is a rule a handoff exception must pass. Check returns its problems, or none.
type HandoffExceptionRule interface {
	Check(item *HandoffException) []string
}

type HandoffExceptionWeightRangeRule struct {
	Min float64
	Max float64
}

var _ HandoffExceptionRule = (*HandoffExceptionWeightRangeRule)(nil)

func (h *HandoffExceptionWeightRangeRule) Check(item *HandoffException) []string {
	value := item.Weight
	problems := []string{}
	if value < h.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, h.Min))
	}
	if value > h.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, h.Max))
	}
	return problems
}

type HandoffExceptionRequiredNameRule struct {
	Message string
}

var _ HandoffExceptionRule = (*HandoffExceptionRequiredNameRule)(nil)

func (h *HandoffExceptionRequiredNameRule) Check(item *HandoffException) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffExceptionTaxCodeLengthRule struct {
	MaxLength int
}

var _ HandoffExceptionRule = (*HandoffExceptionTaxCodeLengthRule)(nil)

func (h *HandoffExceptionTaxCodeLengthRule) Check(item *HandoffException) []string {
	size := len(item.TaxCode)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffExceptionCodeLengthRule struct {
	MaxLength int
}

var _ HandoffExceptionRule = (*HandoffExceptionCodeLengthRule)(nil)

func (h *HandoffExceptionCodeLengthRule) Check(item *HandoffException) []string {
	size := len(item.Code)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffExceptionCodePrefixRule struct {
	Prefix string
}

var _ HandoffExceptionRule = (*HandoffExceptionCodePrefixRule)(nil)

func (h *HandoffExceptionCodePrefixRule) Check(item *HandoffException) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

// HandoffExceptionValidator runs every rule of a handoff exception.
type HandoffExceptionValidator struct {
	Rules []HandoffExceptionRule
}

func (h *HandoffExceptionValidator) Validate(item *HandoffException) []string {
	problems := []string{}
	for _, ruleValue := range h.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoffExceptionValidator) RequireValid(item *HandoffException) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffExceptionValidator) ValidateAll(items []*HandoffException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffExceptionValidator() *HandoffExceptionValidator {
	return &HandoffExceptionValidator{
		Rules: []HandoffExceptionRule{
			&HandoffExceptionWeightRangeRule{Min: 6.9, Max: 4391.1},
			&HandoffExceptionRequiredNameRule{Message: "handoff exception needs an entry"},
			&HandoffExceptionTaxCodeLengthRule{MaxLength: 255},
			&HandoffExceptionCodeLengthRule{MaxLength: 120},
			&HandoffExceptionCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// HandoffExceptionStore keeps handoff exceptions by code.
type HandoffExceptionStore interface {
	Find(code string) (*HandoffException, bool)
	Save(item *HandoffException)
	Remove(code string) bool
	List() []*HandoffException
}

// MemoryHandoffExceptionStore keeps records in memory, in the order they were first saved.
type MemoryHandoffExceptionStore struct {
	Items map[string]*HandoffException
	Order []string
}

var _ HandoffExceptionStore = (*MemoryHandoffExceptionStore)(nil)

func (m *MemoryHandoffExceptionStore) Find(code string) (*HandoffException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffExceptionStore) Save(item *HandoffException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffExceptionStore) Remove(code string) bool {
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

func (m *MemoryHandoffExceptionStore) List() []*HandoffException {
	out := []*HandoffException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffExceptionStore() HandoffExceptionStore {
	return &MemoryHandoffExceptionStore{Items: map[string]*HandoffException{}, Order: []string{}}
}

// CachedHandoffExceptionStore serves reads from a short-lived cache in front of another store.
type CachedHandoffExceptionStore struct {
	Inner  HandoffExceptionStore
	Cache  *cache.TTLCache[*HandoffException]
	Hits   int
	Misses int
}

var _ HandoffExceptionStore = (*CachedHandoffExceptionStore)(nil)

func (c *CachedHandoffExceptionStore) Find(code string) (*HandoffException, bool) {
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

func (c *CachedHandoffExceptionStore) Save(item *HandoffException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffExceptionStore) List() []*HandoffException {
	return c.Inner.List()
}

func NewCachedHandoffExceptionStore(inner HandoffExceptionStore, ttl int, clockValue clock.Clock) HandoffExceptionStore {
	return &CachedHandoffExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffException](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffExceptionQuery selects handoff exceptions. Empty fields match all.
type HandoffExceptionQuery struct {
	Name       string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (h *HandoffExceptionQuery) Matches(item *HandoffException) bool {
	if h.Name != "" && text.Normalize(item.Name) != text.Normalize(h.Name) {
		return false
	}
	if item.Retries < h.MinRetries {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffExceptionQuery) Apply(items []*HandoffException) []*HandoffException {
	matched := collections.Filter(items, func(candidate *HandoffException) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffExceptions(store HandoffExceptionStore, query *HandoffExceptionQuery) []*HandoffException {
	return query.Apply(store.List())
}

// HandoffExceptionFactor is one step of the handoff exception calculation.
type HandoffExceptionFactor interface {
	Describe() string
	Adjust(item *HandoffException, value float64) float64
}

type MinimumHandoffExceptionAdjuster struct {
	Minimum float64
}

var _ HandoffExceptionFactor = (*MinimumHandoffExceptionAdjuster)(nil)

func (m *MinimumHandoffExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoffExceptionAdjuster) Adjust(item *HandoffException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredHandoffExceptionAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffExceptionFactor = (*TieredHandoffExceptionAdjuster)(nil)

func (thea *TieredHandoffExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thea.Bounds))
}

func (thea *TieredHandoffExceptionAdjuster) Adjust(item *HandoffException, value float64) float64 {
	for index := range len(thea.Bounds) {
		if value <= thea.Bounds[index] && index < len(thea.Rates) {
			return value * thea.Rates[index]
		}
	}
	return value
}

type RoundingHandoffExceptionAdjuster struct {
	Step float64
}

var _ HandoffExceptionFactor = (*RoundingHandoffExceptionAdjuster)(nil)

func (r *RoundingHandoffExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoffExceptionAdjuster) Adjust(item *HandoffException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// HandoffExceptionEngine runs the handoff exception steps in order and keeps a trace of each.
type HandoffExceptionEngine struct {
	Steps   []HandoffExceptionFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffExceptionEngine) Compute(item *HandoffException) float64 {
	current := item.WeightedLoad()
	h.Trace = []string{}
	for _, step := range h.Steps {
		next := step.Adjust(item, current)
		h.Trace = append(h.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, h.Floor, h.Ceiling)
}

func (h *HandoffExceptionEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffExceptionEngine) EvaluateAll(items []*HandoffException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Compute(item)
	}
	return results
}

func DefaultHandoffExceptionEngine() *HandoffExceptionEngine {
	return &HandoffExceptionEngine{
		Steps: []HandoffExceptionFactor{
			&MinimumHandoffExceptionAdjuster{Minimum: 21.6},
			&TieredHandoffExceptionAdjuster{
				Bounds: []float64{2540.0, 4998.0, 8715.0},
				Rates:  []float64{1.1, 0.98, 1.16},
			},
			&RoundingHandoffExceptionAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 6185.1,
	}
}

// HandoffExceptionView how screens and exports show a handoff exception.
type HandoffExceptionView struct {
	Code         string
	Name         string
	Retries      string
	TaxCodeText  string
	Weight       string
	NotesText    string
	ActiveText   string
	Maximum      string
	AttemptsText string
	StatusLabel  string
}

func ToHandoffExceptionView(item *HandoffException) *HandoffExceptionView {
	return &HandoffExceptionView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 40),
		Retries:      strconv.Itoa(item.Retries),
		TaxCodeText:  item.TaxCode,
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		NotesText:    text.Truncate(item.Notes, 40),
		ActiveText:   fmt.Sprintf("%v", item.Active),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		AttemptsText: strconv.Itoa(item.Attempts),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToHandoffExceptionViews(items []*HandoffException) []*HandoffExceptionView {
	views := []*HandoffExceptionView{}
	for _, item := range items {
		views = append(views, ToHandoffExceptionView(item))
	}
	return views
}

func SumHandoffExceptionView(view *HandoffExceptionView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return float64(parsedRetries) + parsedWeight + parsedMaximum, nil
}

// HandoffExceptionReport totals of handoff exceptions by name.
type HandoffExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoffExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoffExceptionReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"name", "count", "total", "share"})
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

func BuildHandoffExceptionReport(title string, items []*HandoffException, clockValue clock.Clock) *HandoffExceptionReport {
	groups := collections.GroupBy(items, func(entry *HandoffException) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *HandoffException) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &HandoffExceptionReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// HandoffExceptionService moves handoff exceptions through their life cycle and keeps a journal of what it
// did.
type HandoffExceptionService struct {
	Store     HandoffExceptionStore
	Validator *HandoffExceptionValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoffExceptionEngine
}

func (h *HandoffExceptionService) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoffExceptionService) Start(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff exception %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoffExceptionStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (h *HandoffExceptionService) Close(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff exception %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoffExceptionStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (h *HandoffExceptionService) Estimate(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handoff exception %v not found", code)
	}
	result := h.Engine.Compute(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoffExceptionService) Audit(cutoff int) int {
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

func NewHandoffExceptionService(store HandoffExceptionStore, clockValue clock.Clock) *HandoffExceptionService {
	return &HandoffExceptionService{
		Store:     store,
		Validator: DefaultHandoffExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoffExceptionEngine(),
	}
}

// NormalizeHandoffExceptionCode puts a handoff exception code in its canonical HE- form.
func NormalizeHandoffExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HE-") {
		return clean
	}
	return fmt.Sprintf("HE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func HandoffExceptionWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.81
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
