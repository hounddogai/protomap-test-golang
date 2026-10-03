package policy

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffAuditStatus where a handoff audit is in its life cycle.
type HandoffAuditStatus string

const (
	HandoffAuditStatusRequested HandoffAuditStatus = "requested"
	HandoffAuditStatusGranted   HandoffAuditStatus = "granted"
	HandoffAuditStatusRevoked   HandoffAuditStatus = "revoked"
	HandoffAuditStatusExpired   HandoffAuditStatus = "expired"
)

// HandoffAudit is one handoff audit, with what the planners need to act on it.
type HandoffAudit struct {
	Code       string
	Name       string
	WindowDays int
	ShelfCode  string
	Limit      int
	StartsAt   int
	Active     bool
	Source     string
	CreatedAt  int
	Archived   bool
	Status     HandoffAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffAudit) IsTerminal() bool {
	switch h.Status {
	case HandoffAuditStatusExpired:
		return true
	}
	return false
}

func (h *HandoffAudit) CanMoveTo(next HandoffAuditStatus) bool {
	switch h.Status {
	case HandoffAuditStatusRequested:
		switch next {
		case HandoffAuditStatusRevoked:
			return true
		}
		return false
	case HandoffAuditStatusGranted:
		switch next {
		case HandoffAuditStatusRevoked, HandoffAuditStatusExpired:
			return true
		}
		return false
	case HandoffAuditStatusRevoked:
		switch next {
		case HandoffAuditStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffAudit) MoveTo(next HandoffAuditStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff audit %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.StartsAt = int(time.Now().Unix())
	return nil
}

func (h *HandoffAudit) Label() string {
	return fmt.Sprintf("%v %v", "handoff audit", h.Code)
}

func (h *HandoffAudit) ProjectedExposure() float64 {
	return math.Round((float64(h.Limit)+float64(h.WindowDays))*100) / 100
}

func (h *HandoffAudit) Copy() *HandoffAudit {
	return &HandoffAudit{
		Code:       h.Code,
		Name:       h.Name,
		WindowDays: h.WindowDays,
		ShelfCode:  h.ShelfCode,
		Limit:      h.Limit,
		StartsAt:   h.StartsAt,
		Active:     h.Active,
		Source:     h.Source,
		CreatedAt:  h.CreatedAt,
		Archived:   h.Archived,
		Status:     h.Status,
	}
}

func (h *HandoffAudit) GroupKey() string {
	return text.Normalize(h.Source)
}

// NewHandoffAudit starts a handoff audit in status requested.
func NewHandoffAudit(code string, name string) *HandoffAudit {
	return &HandoffAudit{
		Code:       code,
		Name:       name,
		WindowDays: 0,
		ShelfCode:  "",
		Limit:      0,
		StartsAt:   0,
		Active:     false,
		Source:     "",
		CreatedAt:  0,
		Archived:   false,
		Status:     HandoffAuditStatusRequested,
	}
}

// HandoffAuditRule is a rule a handoff audit must pass. Check returns its problems, or none.
type HandoffAuditRule interface {
	Check(item *HandoffAudit) []string
}

type HandoffAuditRequiredNameRule struct {
	Message string
}

var _ HandoffAuditRule = (*HandoffAuditRequiredNameRule)(nil)

func (h *HandoffAuditRequiredNameRule) Check(item *HandoffAudit) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffAuditRequiredSourceRule struct {
	Message string
}

var _ HandoffAuditRule = (*HandoffAuditRequiredSourceRule)(nil)

func (h *HandoffAuditRequiredSourceRule) Check(item *HandoffAudit) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffAuditSourceLengthRule struct {
	MaxLength int
}

var _ HandoffAuditRule = (*HandoffAuditSourceLengthRule)(nil)

func (h *HandoffAuditSourceLengthRule) Check(item *HandoffAudit) []string {
	size := len(item.Source)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffAuditShelfCodeLengthRule struct {
	MaxLength int
}

var _ HandoffAuditRule = (*HandoffAuditShelfCodeLengthRule)(nil)

func (h *HandoffAuditShelfCodeLengthRule) Check(item *HandoffAudit) []string {
	size := len(item.ShelfCode)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

// HandoffAuditValidator runs every rule of a handoff audit.
type HandoffAuditValidator struct {
	Rules []HandoffAuditRule
}

func (h *HandoffAuditValidator) Validate(item *HandoffAudit) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoffAuditValidator) RequireValid(item *HandoffAudit) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffAuditValidator) ValidateAll(items []*HandoffAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffAuditValidator() *HandoffAuditValidator {
	return &HandoffAuditValidator{
		Rules: []HandoffAuditRule{
			&HandoffAuditRequiredNameRule{Message: "handoff audit needs a value"},
			&HandoffAuditRequiredSourceRule{Message: "handoff audit needs an entry"},
			&HandoffAuditSourceLengthRule{MaxLength: 80},
			&HandoffAuditShelfCodeLengthRule{MaxLength: 120},
		},
	}
}

// HandoffAuditStore keeps handoff audits by code.
type HandoffAuditStore interface {
	Find(code string) (*HandoffAudit, bool)
	Save(item *HandoffAudit)
	Remove(code string) bool
	List() []*HandoffAudit
}

// MemoryHandoffAuditStore keeps records in memory, in the order they were first saved.
type MemoryHandoffAuditStore struct {
	Items map[string]*HandoffAudit
	Order []string
}

var _ HandoffAuditStore = (*MemoryHandoffAuditStore)(nil)

func (m *MemoryHandoffAuditStore) Find(code string) (*HandoffAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffAuditStore) Save(item *HandoffAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffAuditStore) Remove(code string) bool {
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

func (m *MemoryHandoffAuditStore) List() []*HandoffAudit {
	out := []*HandoffAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffAuditStore() HandoffAuditStore {
	return &MemoryHandoffAuditStore{Items: map[string]*HandoffAudit{}, Order: []string{}}
}

// CachedHandoffAuditStore serves reads from a short-lived cache in front of another store.
type CachedHandoffAuditStore struct {
	Inner  HandoffAuditStore
	Cache  *cache.TTLCache[*HandoffAudit]
	Hits   int
	Misses int
}

var _ HandoffAuditStore = (*CachedHandoffAuditStore)(nil)

func (c *CachedHandoffAuditStore) Find(code string) (*HandoffAudit, bool) {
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

func (c *CachedHandoffAuditStore) Save(item *HandoffAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffAuditStore) List() []*HandoffAudit {
	return c.Inner.List()
}

func NewCachedHandoffAuditStore(inner HandoffAuditStore, ttl int, clockValue clock.Clock) HandoffAuditStore {
	return &CachedHandoffAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffAudit](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffAuditQuery selects handoff audits. Empty fields match all.
type HandoffAuditQuery struct {
	Source      string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (h *HandoffAuditQuery) Matches(item *HandoffAudit) bool {
	if h.Source != "" && text.Normalize(item.Source) != text.Normalize(h.Source) {
		return false
	}
	if item.StartsAt < h.MinStartsAt {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffAuditQuery) Apply(items []*HandoffAudit) []*HandoffAudit {
	matched := collections.Filter(items, func(candidate *HandoffAudit) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffAudits(store HandoffAuditStore, query *HandoffAuditQuery) []*HandoffAudit {
	return query.Apply(store.List())
}

// HandoffAuditAdjuster is one step of the handoff audit calculation.
type HandoffAuditAdjuster interface {
	Describe() string
	Adjust(item *HandoffAudit, value float64) float64
}

type TieredHandoffAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffAuditAdjuster = (*TieredHandoffAuditAdjuster)(nil)

func (thaa *TieredHandoffAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thaa.Bounds))
}

func (thaa *TieredHandoffAuditAdjuster) Adjust(item *HandoffAudit, value float64) float64 {
	for index := range len(thaa.Bounds) {
		if value <= thaa.Bounds[index] && index < len(thaa.Rates) {
			return value * thaa.Rates[index]
		}
	}
	return value
}

type FlaggedHandoffAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ HandoffAuditAdjuster = (*FlaggedHandoffAuditAdjuster)(nil)

func (f *FlaggedHandoffAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedHandoffAuditAdjuster) Adjust(item *HandoffAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentHandoffAuditAdjuster struct {
	Percent float64
}

var _ HandoffAuditAdjuster = (*PercentHandoffAuditAdjuster)(nil)

func (p *PercentHandoffAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoffAuditAdjuster) Adjust(item *HandoffAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingHandoffAuditAdjuster struct {
	Step float64
}

var _ HandoffAuditAdjuster = (*RoundingHandoffAuditAdjuster)(nil)

func (r *RoundingHandoffAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoffAuditAdjuster) Adjust(item *HandoffAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumHandoffAuditAdjuster struct {
	Minimum float64
}

var _ HandoffAuditAdjuster = (*MinimumHandoffAuditAdjuster)(nil)

func (m *MinimumHandoffAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoffAuditAdjuster) Adjust(item *HandoffAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type HandoffAuditWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ HandoffAuditAdjuster = (*HandoffAuditWindowDaysOffsetAdjuster)(nil)

func (h *HandoffAuditWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", h.Weight)
}

func (h *HandoffAuditWindowDaysOffsetAdjuster) Adjust(item *HandoffAudit, value float64) float64 {
	return value + float64(item.WindowDays)*h.Weight
}

// HandoffAuditEngine runs the handoff audit steps in order and keeps a trace of each.
type HandoffAuditEngine struct {
	Steps   []HandoffAuditAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffAuditEngine) Price(item *HandoffAudit) float64 {
	current := item.ProjectedExposure()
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

func (h *HandoffAuditEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffAuditEngine) EvaluateAll(items []*HandoffAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Price(item)
	}
	return results
}

func DefaultHandoffAuditEngine(flagsValue *flags.Registry) *HandoffAuditEngine {
	return &HandoffAuditEngine{
		Steps: []HandoffAuditAdjuster{
			&TieredHandoffAuditAdjuster{
				Bounds: []float64{2727.0, 7987.0, 8198.0},
				Rates:  []float64{1.02, 0.94, 1.07},
			},
			&FlaggedHandoffAuditAdjuster{Flags: flagsValue, Flag: "handoff-audit-default", Percent: -1.7},
			&PercentHandoffAuditAdjuster{Percent: 11.8},
			&RoundingHandoffAuditAdjuster{Step: 0.25},
			&MinimumHandoffAuditAdjuster{Minimum: 32.1},
			&HandoffAuditWindowDaysOffsetAdjuster{Weight: 0.96},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 82675.8,
	}
}

// HandoffAuditDesk moves handoff audits through their life cycle and keeps a journal of what it did.
type HandoffAuditDesk struct {
	Store     HandoffAuditStore
	Validator *HandoffAuditValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoffAuditEngine
}

func (h *HandoffAuditDesk) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoffAuditDesk) Submit(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff audit %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoffAuditStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (h *HandoffAuditDesk) Retire(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff audit %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoffAuditStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (h *HandoffAuditDesk) Evaluate(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handoff audit %v not found", code)
	}
	result := h.Engine.Price(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoffAuditDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewHandoffAuditDesk(store HandoffAuditStore, clockValue clock.Clock, flagsValue *flags.Registry) *HandoffAuditDesk {
	return &HandoffAuditDesk{
		Store:     store,
		Validator: DefaultHandoffAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoffAuditEngine(flagsValue),
	}
}

func HandoffAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// NormalizeHandoffAuditCode puts a handoff audit code in its canonical HA- form.
func NormalizeHandoffAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HA-") {
		return clean
	}
	return fmt.Sprintf("HA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyHandoffAudit names the band a handoff audit score falls in.
func ClassifyHandoffAudit(score float64) string {
	if score < 53.0 {
		return "ok"
	}
	if score < 78.7 {
		return "high"
	}
	if score < 89.6 {
		return "watch"
	}
	return "elevated"
}

// HandoffAuditBudgetFit counts how many amounts fit in a budget of 19647.0, in order.
func HandoffAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 19647.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
