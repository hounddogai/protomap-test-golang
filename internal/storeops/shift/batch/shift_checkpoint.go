package batch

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

// ShiftCheckpointStatus where a shift checkpoint is in its life cycle.
type ShiftCheckpointStatus string

const (
	ShiftCheckpointStatusIdle     ShiftCheckpointStatus = "idle"
	ShiftCheckpointStatusWarming  ShiftCheckpointStatus = "warming"
	ShiftCheckpointStatusReady    ShiftCheckpointStatus = "ready"
	ShiftCheckpointStatusDraining ShiftCheckpointStatus = "draining"
	ShiftCheckpointStatusStopped  ShiftCheckpointStatus = "stopped"
)

// ShiftCheckpoint is the record of a shift checkpoint and its current status.
type ShiftCheckpoint struct {
	Code     string
	Name     string
	Discount float64
	Ratio    float64
	Amount   float64
	Status   ShiftCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftCheckpoint) IsTerminal() bool {
	switch s.Status {
	case ShiftCheckpointStatusStopped:
		return true
	}
	return false
}

func (s *ShiftCheckpoint) CanMoveTo(next ShiftCheckpointStatus) bool {
	switch s.Status {
	case ShiftCheckpointStatusIdle:
		return next == ShiftCheckpointStatusReady
	case ShiftCheckpointStatusWarming:
		switch next {
		case ShiftCheckpointStatusDraining:
			return true
		}
		return false
	case ShiftCheckpointStatusReady:
		return next == ShiftCheckpointStatusDraining || next == ShiftCheckpointStatusStopped
	case ShiftCheckpointStatusDraining:
		return next == ShiftCheckpointStatusStopped
	}
	return false
}

func (s *ShiftCheckpoint) MoveTo(next ShiftCheckpointStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift checkpoint %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShiftCheckpoint) Label() string {
	return fmt.Sprintf("%v %v", "shift checkpoint", s.Code)
}

func (s *ShiftCheckpoint) NetValue() float64 {
	return math.Round((s.Amount+s.Discount)*100) / 100
}

func (s *ShiftCheckpoint) Copy() *ShiftCheckpoint {
	return &ShiftCheckpoint{
		Code:     s.Code,
		Name:     s.Name,
		Discount: s.Discount,
		Ratio:    s.Ratio,
		Amount:   s.Amount,
		Status:   s.Status,
	}
}

func (s *ShiftCheckpoint) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShiftCheckpoint starts a shift checkpoint in status idle.
func NewShiftCheckpoint(code string, name string) *ShiftCheckpoint {
	return &ShiftCheckpoint{
		Code:     code,
		Name:     name,
		Discount: 0.0,
		Ratio:    0.0,
		Amount:   0.0,
		Status:   ShiftCheckpointStatusIdle,
	}
}

// ShiftCheckpointRule is a rule a shift checkpoint must pass. Check returns its problems, or none.
type ShiftCheckpointRule interface {
	Check(item *ShiftCheckpoint) []string
}

type ShiftCheckpointAllowedCodeRule struct {
	Allowed []string
}

var _ ShiftCheckpointRule = (*ShiftCheckpointAllowedCodeRule)(nil)

func (s *ShiftCheckpointAllowedCodeRule) Check(item *ShiftCheckpoint) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

type ShiftCheckpointRequiredNameRule struct {
	Message string
}

var _ ShiftCheckpointRule = (*ShiftCheckpointRequiredNameRule)(nil)

func (s *ShiftCheckpointRequiredNameRule) Check(item *ShiftCheckpoint) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShiftCheckpointNameLengthRule struct {
	MaxLength int
}

var _ ShiftCheckpointRule = (*ShiftCheckpointNameLengthRule)(nil)

func (s *ShiftCheckpointNameLengthRule) Check(item *ShiftCheckpoint) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShiftCheckpointValidator runs every rule of a shift checkpoint.
type ShiftCheckpointValidator struct {
	Rules []ShiftCheckpointRule
}

func (s *ShiftCheckpointValidator) Validate(item *ShiftCheckpoint) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *ShiftCheckpointValidator) RequireValid(item *ShiftCheckpoint) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftCheckpointValidator) ValidateAll(items []*ShiftCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftCheckpointValidator() *ShiftCheckpointValidator {
	return &ShiftCheckpointValidator{
		Rules: []ShiftCheckpointRule{
			&ShiftCheckpointAllowedCodeRule{Allowed: []string{"batched", "scheduled", "manual"}},
			&ShiftCheckpointRequiredNameRule{Message: "shift checkpoint needs an entry"},
			&ShiftCheckpointNameLengthRule{MaxLength: 86400},
		},
	}
}

// ShiftCheckpointStore keeps shift checkpoints by code.
type ShiftCheckpointStore interface {
	Find(code string) (*ShiftCheckpoint, bool)
	Save(item *ShiftCheckpoint)
	Remove(code string) bool
	List() []*ShiftCheckpoint
}

// MemoryShiftCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryShiftCheckpointStore struct {
	Items map[string]*ShiftCheckpoint
	Order []string
}

var _ ShiftCheckpointStore = (*MemoryShiftCheckpointStore)(nil)

func (m *MemoryShiftCheckpointStore) Find(code string) (*ShiftCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShiftCheckpointStore) Save(item *ShiftCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShiftCheckpointStore) Remove(code string) bool {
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

func (m *MemoryShiftCheckpointStore) List() []*ShiftCheckpoint {
	out := []*ShiftCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShiftCheckpointStore() ShiftCheckpointStore {
	return &MemoryShiftCheckpointStore{Items: map[string]*ShiftCheckpoint{}, Order: []string{}}
}

// CachedShiftCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedShiftCheckpointStore struct {
	Inner  ShiftCheckpointStore
	Cache  *cache.TTLCache[*ShiftCheckpoint]
	Hits   int
	Misses int
}

var _ ShiftCheckpointStore = (*CachedShiftCheckpointStore)(nil)

func (c *CachedShiftCheckpointStore) Find(code string) (*ShiftCheckpoint, bool) {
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

func (c *CachedShiftCheckpointStore) Save(item *ShiftCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShiftCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShiftCheckpointStore) List() []*ShiftCheckpoint {
	return c.Inner.List()
}

func NewCachedShiftCheckpointStore(inner ShiftCheckpointStore, ttl int, clockValue clock.Clock) ShiftCheckpointStore {
	return &CachedShiftCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShiftCheckpoint](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShiftCheckpointQuery selects shift checkpoints. Empty fields match all.
type ShiftCheckpointQuery struct {
	Name        string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (s *ShiftCheckpointQuery) Matches(item *ShiftCheckpoint) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Discount < s.MinDiscount {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShiftCheckpointQuery) Apply(items []*ShiftCheckpoint) []*ShiftCheckpoint {
	matched := collections.Filter(items, func(candidate *ShiftCheckpoint) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShiftCheckpoints(store ShiftCheckpointStore, query *ShiftCheckpointQuery) []*ShiftCheckpoint {
	return query.Apply(store.List())
}

// ShiftCheckpointView how screens and exports show a shift checkpoint.
type ShiftCheckpointView struct {
	Code         string
	Name         string
	DiscountText string
	Ratio        string
	Amount       string
	StatusLabel  string
}

func ToShiftCheckpointView(item *ShiftCheckpoint) *ShiftCheckpointView {
	return &ShiftCheckpointView{
		Code:         text.Truncate(item.Code, 40),
		Name:         item.Name,
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToShiftCheckpointViews(items []*ShiftCheckpoint) []*ShiftCheckpointView {
	views := []*ShiftCheckpointView{}
	for _, item := range items {
		views = append(views, ToShiftCheckpointView(item))
	}
	return views
}

func SumShiftCheckpointView(view *ShiftCheckpointView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedDiscount + parsedRatio + parsedAmount, nil
}

// ShiftCheckpointReport totals of shift checkpoints by name.
type ShiftCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShiftCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShiftCheckpointReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildShiftCheckpointReport(title string, items []*ShiftCheckpoint, clockValue clock.Clock) *ShiftCheckpointReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetValue()
		counts[key] += 1
	}
	return &ShiftCheckpointReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ShiftCheckpointCoordinator moves shift checkpoints through their life cycle and keeps a journal of what it
// did.
type ShiftCheckpointCoordinator struct {
	Store     ShiftCheckpointStore
	Validator *ShiftCheckpointValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ShiftCheckpointCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShiftCheckpointCoordinator) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift checkpoint %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShiftCheckpointStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *ShiftCheckpointCoordinator) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shift checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShiftCheckpointStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *ShiftCheckpointCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewShiftCheckpointCoordinator(store ShiftCheckpointStore, clockValue clock.Clock) *ShiftCheckpointCoordinator {
	return &ShiftCheckpointCoordinator{
		Store:     store,
		Validator: DefaultShiftCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ShiftCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeShiftCheckpointCode puts a shift checkpoint code in its canonical SC- form.
func NormalizeShiftCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SC-") {
		return clean
	}
	return fmt.Sprintf("SC-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ShiftCheckpointSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func MergeShiftCheckpointLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
