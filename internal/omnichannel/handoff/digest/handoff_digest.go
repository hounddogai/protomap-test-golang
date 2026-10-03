// Package digest holds the handoff digest records of omnichannel's handoff work, and the rules, stores, and
// calculations around them.
package digest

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

// HandoffDigestStatus where a handoff digest is in its life cycle.
type HandoffDigestStatus string

const (
	HandoffDigestStatusOpen     HandoffDigestStatus = "open"
	HandoffDigestStatusInReview HandoffDigestStatus = "in_review"
	HandoffDigestStatusResolved HandoffDigestStatus = "resolved"
	HandoffDigestStatusReopened HandoffDigestStatus = "reopened"
	HandoffDigestStatusArchived HandoffDigestStatus = "archived"
)

// HandoffDigest is a handoff digest as the handoff team keeps it.
type HandoffDigest struct {
	Code      string
	Name      string
	Attempts  int
	Tags      []string
	Source    string
	Pinned    bool
	Threshold float64
	Budget    float64
	TaxCode   string
	ExpiresAt int
	SKU       string
	Status    HandoffDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffDigest) IsTerminal() bool {
	switch h.Status {
	case HandoffDigestStatusArchived:
		return true
	}
	return false
}

func (h *HandoffDigest) CanMoveTo(next HandoffDigestStatus) bool {
	switch h.Status {
	case HandoffDigestStatusOpen:
		return next == HandoffDigestStatusResolved || next == HandoffDigestStatusReopened
	case HandoffDigestStatusInReview:
		switch next {
		case HandoffDigestStatusReopened:
			return true
		}
		return false
	case HandoffDigestStatusResolved:
		return next == HandoffDigestStatusReopened || next == HandoffDigestStatusArchived
	case HandoffDigestStatusReopened:
		switch next {
		case HandoffDigestStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffDigest) MoveTo(next HandoffDigestStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff digest %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	h.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (h *HandoffDigest) Label() string {
	return fmt.Sprintf("%v (%v)", h.Code, h.Name)
}

func (h *HandoffDigest) HasTag(tag string) bool {
	for _, candidate := range h.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (h *HandoffDigest) ProjectedVolume() float64 {
	return math.Round((h.Threshold+float64(h.ExpiresAt))*100) / 100
}

func (h *HandoffDigest) Copy() *HandoffDigest {
	return &HandoffDigest{
		Code:      h.Code,
		Name:      h.Name,
		Attempts:  h.Attempts,
		Tags:      h.Tags,
		Source:    h.Source,
		Pinned:    h.Pinned,
		Threshold: h.Threshold,
		Budget:    h.Budget,
		TaxCode:   h.TaxCode,
		ExpiresAt: h.ExpiresAt,
		SKU:       h.SKU,
		Status:    h.Status,
	}
}

func (h *HandoffDigest) GroupKey() string {
	return text.Normalize(h.Source)
}

// NewHandoffDigest starts a handoff digest in status open.
func NewHandoffDigest(code string, name string) *HandoffDigest {
	return &HandoffDigest{
		Code:      code,
		Name:      name,
		Attempts:  0,
		Tags:      []string{},
		Source:    "",
		Pinned:    false,
		Threshold: 0.0,
		Budget:    0.0,
		TaxCode:   "",
		ExpiresAt: 0,
		SKU:       "",
		Status:    HandoffDigestStatusOpen,
	}
}

// HandoffDigestRule is a rule a handoff digest must pass. Check returns its problems, or none.
type HandoffDigestRule interface {
	Check(item *HandoffDigest) []string
}

type HandoffDigestNameLengthRule struct {
	MaxLength int
}

var _ HandoffDigestRule = (*HandoffDigestNameLengthRule)(nil)

func (h *HandoffDigestNameLengthRule) Check(item *HandoffDigest) []string {
	size := len(item.Name)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffDigestRequiredTaxCodeRule struct {
	Message string
}

var _ HandoffDigestRule = (*HandoffDigestRequiredTaxCodeRule)(nil)

func (h *HandoffDigestRequiredTaxCodeRule) Check(item *HandoffDigest) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffDigestAllowedSKURule struct {
	Allowed []string
}

var _ HandoffDigestRule = (*HandoffDigestAllowedSKURule)(nil)

func (h *HandoffDigestAllowedSKURule) Check(item *HandoffDigest) []string {
	if len(h.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(h.Allowed, text.Normalize(item.SKU)) {
		return []string{fmt.Sprintf("sku %v is unknown", item.SKU)}
	}
	return []string{}
}

// HandoffDigestValidator runs every rule of a handoff digest.
type HandoffDigestValidator struct {
	Rules []HandoffDigestRule
}

func (h *HandoffDigestValidator) Validate(item *HandoffDigest) []string {
	problems := []string{}
	for _, rule := range h.Rules {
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

func (h *HandoffDigestValidator) RequireValid(item *HandoffDigest) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffDigestValidator) ValidateAll(items []*HandoffDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffDigestValidator() *HandoffDigestValidator {
	return &HandoffDigestValidator{
		Rules: []HandoffDigestRule{
			&HandoffDigestNameLengthRule{MaxLength: 86400},
			&HandoffDigestRequiredTaxCodeRule{Message: "handoff digest needs an entry"},
			&HandoffDigestAllowedSKURule{Allowed: []string{}},
		},
	}
}

// HandoffDigestStore keeps handoff digests by code.
type HandoffDigestStore interface {
	Find(code string) (*HandoffDigest, bool)
	Save(item *HandoffDigest)
	Remove(code string) bool
	List() []*HandoffDigest
}

// MemoryHandoffDigestStore keeps records in memory, in the order they were first saved.
type MemoryHandoffDigestStore struct {
	Items map[string]*HandoffDigest
	Order []string
}

var _ HandoffDigestStore = (*MemoryHandoffDigestStore)(nil)

func (m *MemoryHandoffDigestStore) Find(code string) (*HandoffDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffDigestStore) Save(item *HandoffDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffDigestStore) Remove(code string) bool {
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

func (m *MemoryHandoffDigestStore) List() []*HandoffDigest {
	out := []*HandoffDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffDigestStore() HandoffDigestStore {
	return &MemoryHandoffDigestStore{Items: map[string]*HandoffDigest{}, Order: []string{}}
}

// CachedHandoffDigestStore serves reads from a short-lived cache in front of another store.
type CachedHandoffDigestStore struct {
	Inner  HandoffDigestStore
	Cache  *cache.TTLCache[*HandoffDigest]
	Hits   int
	Misses int
}

var _ HandoffDigestStore = (*CachedHandoffDigestStore)(nil)

func (c *CachedHandoffDigestStore) Find(code string) (*HandoffDigest, bool) {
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

func (c *CachedHandoffDigestStore) Save(item *HandoffDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffDigestStore) List() []*HandoffDigest {
	return c.Inner.List()
}

func NewCachedHandoffDigestStore(inner HandoffDigestStore, ttl int, clockValue clock.Clock) HandoffDigestStore {
	return &CachedHandoffDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffDigest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffDigestQuery selects handoff digests. Empty fields match all.
type HandoffDigestQuery struct {
	Source       string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (h *HandoffDigestQuery) Matches(item *HandoffDigest) bool {
	if h.Source != "" && text.Normalize(item.Source) != text.Normalize(h.Source) {
		return false
	}
	if item.ExpiresAt < h.MinExpiresAt {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffDigestQuery) Apply(items []*HandoffDigest) []*HandoffDigest {
	matched := collections.Filter(items, func(candidate *HandoffDigest) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffDigests(store HandoffDigestStore, query *HandoffDigestQuery) []*HandoffDigest {
	return query.Apply(store.List())
}

// HandoffDigestAdjuster is one step of the handoff digest calculation.
type HandoffDigestAdjuster interface {
	Describe() string
	Adjust(item *HandoffDigest, value float64) float64
}

type RoundingHandoffDigestAdjuster struct {
	Step float64
}

var _ HandoffDigestAdjuster = (*RoundingHandoffDigestAdjuster)(nil)

func (r *RoundingHandoffDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoffDigestAdjuster) Adjust(item *HandoffDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type HandoffDigestAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ HandoffDigestAdjuster = (*HandoffDigestAttemptsOffsetAdjuster)(nil)

func (h *HandoffDigestAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", h.Weight)
}

func (h *HandoffDigestAttemptsOffsetAdjuster) Adjust(item *HandoffDigest, value float64) float64 {
	return value + float64(item.Attempts)*h.Weight
}

type MinimumHandoffDigestAdjuster struct {
	Minimum float64
}

var _ HandoffDigestAdjuster = (*MinimumHandoffDigestAdjuster)(nil)

func (m *MinimumHandoffDigestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoffDigestAdjuster) Adjust(item *HandoffDigest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// HandoffDigestEngine runs the handoff digest steps in order and keeps a trace of each.
type HandoffDigestEngine struct {
	Steps   []HandoffDigestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffDigestEngine) Compute(item *HandoffDigest) float64 {
	current := item.ProjectedVolume()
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

func (h *HandoffDigestEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffDigestEngine) EvaluateAll(items []*HandoffDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Compute(item)
	}
	return results
}

func DefaultHandoffDigestEngine() *HandoffDigestEngine {
	return &HandoffDigestEngine{
		Steps: []HandoffDigestAdjuster{
			&RoundingHandoffDigestAdjuster{Step: 0.1},
			&HandoffDigestAttemptsOffsetAdjuster{Weight: 0.54},
			&MinimumHandoffDigestAdjuster{Minimum: 8.8},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 48101.2,
	}
}

// HandoffDigestReport totals of handoff digests by source.
type HandoffDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoffDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoffDigestReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"source", "count", "total", "share"})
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

func BuildHandoffDigestReport(title string, items []*HandoffDigest, clockValue clock.Clock) *HandoffDigestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &HandoffDigestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// HandoffDigestCoordinator moves handoff digests through their life cycle and keeps a journal of what it did.
type HandoffDigestCoordinator struct {
	Store     HandoffDigestStore
	Validator *HandoffDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *HandoffDigestEngine
}

func (h *HandoffDigestCoordinator) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoffDigestCoordinator) Submit(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff digest %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoffDigestStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (h *HandoffDigestCoordinator) Complete(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff digest %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoffDigestStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (h *HandoffDigestCoordinator) Score(code string) (float64, error) {
	item, ok := h.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("handoff digest %v not found", code)
	}
	result := h.Engine.Compute(item)
	h.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (h *HandoffDigestCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewHandoffDigestCoordinator(store HandoffDigestStore, clockValue clock.Clock) *HandoffDigestCoordinator {
	return &HandoffDigestCoordinator{
		Store:     store,
		Validator: DefaultHandoffDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultHandoffDigestEngine(),
	}
}

func HandoffDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.91
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeHandoffDigestCode puts a handoff digest code in its canonical HD- form.
func NormalizeHandoffDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HD-") {
		return clean
	}
	return fmt.Sprintf("HD-%v", strings.ReplaceAll(clean, " ", "-"))
}
