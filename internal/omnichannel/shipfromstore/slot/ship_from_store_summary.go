package slot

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

// ShipFromStoreSummaryStatus where a ship from store summary is in its life cycle.
type ShipFromStoreSummaryStatus string

const (
	ShipFromStoreSummaryStatusIdle     ShipFromStoreSummaryStatus = "idle"
	ShipFromStoreSummaryStatusWarming  ShipFromStoreSummaryStatus = "warming"
	ShipFromStoreSummaryStatusReady    ShipFromStoreSummaryStatus = "ready"
	ShipFromStoreSummaryStatusDraining ShipFromStoreSummaryStatus = "draining"
	ShipFromStoreSummaryStatusStopped  ShipFromStoreSummaryStatus = "stopped"
)

// ShipFromStoreSummary is the record of a ship from store summary and its current status.
type ShipFromStoreSummary struct {
	Code     string
	Label    string
	Currency string
	Channel  string
	Margin   float64
	Priority int
	Minimum  float64
	Status   ShipFromStoreSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStoreSummary) IsTerminal() bool {
	switch s.Status {
	case ShipFromStoreSummaryStatusStopped:
		return true
	}
	return false
}

func (s *ShipFromStoreSummary) CanMoveTo(next ShipFromStoreSummaryStatus) bool {
	switch s.Status {
	case ShipFromStoreSummaryStatusIdle:
		switch next {
		case ShipFromStoreSummaryStatusWarming, ShipFromStoreSummaryStatusDraining:
			return true
		}
		return false
	case ShipFromStoreSummaryStatusWarming:
		switch next {
		case ShipFromStoreSummaryStatusStopped:
			return true
		}
		return false
	case ShipFromStoreSummaryStatusReady:
		return next == ShipFromStoreSummaryStatusStopped
	case ShipFromStoreSummaryStatusDraining:
		switch next {
		case ShipFromStoreSummaryStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *ShipFromStoreSummary) MoveTo(next ShipFromStoreSummaryStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store summary %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShipFromStoreSummary) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *ShipFromStoreSummary) AdjustedValue() float64 {
	return math.Round(float64(s.Priority)*s.Minimum*100) / 100
}

func (s *ShipFromStoreSummary) Copy() *ShipFromStoreSummary {
	return &ShipFromStoreSummary{
		Code:     s.Code,
		Label:    s.Label,
		Currency: s.Currency,
		Channel:  s.Channel,
		Margin:   s.Margin,
		Priority: s.Priority,
		Minimum:  s.Minimum,
		Status:   s.Status,
	}
}

func (s *ShipFromStoreSummary) GroupKey() string {
	return text.Normalize(s.Channel)
}

// NewShipFromStoreSummary starts a ship from store summary in status idle.
func NewShipFromStoreSummary(code string, label string) *ShipFromStoreSummary {
	return &ShipFromStoreSummary{
		Code:     code,
		Label:    label,
		Currency: "",
		Channel:  "",
		Margin:   0.0,
		Priority: 0,
		Minimum:  0.0,
		Status:   ShipFromStoreSummaryStatusIdle,
	}
}

// ShipFromStoreSummaryRule is a rule a ship from store summary must pass. Check returns its problems, or
// none.
type ShipFromStoreSummaryRule interface {
	Check(item *ShipFromStoreSummary) []string
}

type ShipFromStoreSummaryRequiredChannelRule struct {
	Message string
}

var _ ShipFromStoreSummaryRule = (*ShipFromStoreSummaryRequiredChannelRule)(nil)

func (s *ShipFromStoreSummaryRequiredChannelRule) Check(item *ShipFromStoreSummary) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreSummaryRequiredCodeRule struct {
	Message string
}

var _ ShipFromStoreSummaryRule = (*ShipFromStoreSummaryRequiredCodeRule)(nil)

func (s *ShipFromStoreSummaryRequiredCodeRule) Check(item *ShipFromStoreSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreSummaryCodeLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreSummaryRule = (*ShipFromStoreSummaryCodeLengthRule)(nil)

func (s *ShipFromStoreSummaryCodeLengthRule) Check(item *ShipFromStoreSummary) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStoreSummaryRequiredCurrencyRule struct {
	Message string
}

var _ ShipFromStoreSummaryRule = (*ShipFromStoreSummaryRequiredCurrencyRule)(nil)

func (s *ShipFromStoreSummaryRequiredCurrencyRule) Check(item *ShipFromStoreSummary) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShipFromStoreSummaryAllowedChannelRule struct {
	Allowed []string
}

var _ ShipFromStoreSummaryRule = (*ShipFromStoreSummaryAllowedChannelRule)(nil)

func (s *ShipFromStoreSummaryAllowedChannelRule) Check(item *ShipFromStoreSummary) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Channel)) {
		return []string{fmt.Sprintf("channel %v is unknown", item.Channel)}
	}
	return []string{}
}

type ShipFromStoreSummaryLabelLengthRule struct {
	MaxLength int
}

var _ ShipFromStoreSummaryRule = (*ShipFromStoreSummaryLabelLengthRule)(nil)

func (s *ShipFromStoreSummaryLabelLengthRule) Check(item *ShipFromStoreSummary) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ShipFromStoreSummaryValidator runs every rule of a ship from store summary.
type ShipFromStoreSummaryValidator struct {
	Rules []ShipFromStoreSummaryRule
}

func (s *ShipFromStoreSummaryValidator) Validate(item *ShipFromStoreSummary) []string {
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

func (s *ShipFromStoreSummaryValidator) RequireValid(item *ShipFromStoreSummary) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStoreSummaryValidator) ValidateAll(items []*ShipFromStoreSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStoreSummaryValidator() *ShipFromStoreSummaryValidator {
	return &ShipFromStoreSummaryValidator{
		Rules: []ShipFromStoreSummaryRule{
			&ShipFromStoreSummaryRequiredChannelRule{Message: "ship from store summary needs a value"},
			&ShipFromStoreSummaryRequiredCodeRule{Message: "ship from store summary needs this field"},
			&ShipFromStoreSummaryCodeLengthRule{MaxLength: 255},
			&ShipFromStoreSummaryRequiredCurrencyRule{Message: "ship from store summary needs a value"},
			&ShipFromStoreSummaryAllowedChannelRule{Allowed: []string{"adaptive", "default", "fallback"}},
			&ShipFromStoreSummaryLabelLengthRule{MaxLength: 3600},
		},
	}
}

// ShipFromStoreSummaryStore keeps ship from store summaries by code.
type ShipFromStoreSummaryStore interface {
	Find(code string) (*ShipFromStoreSummary, bool)
	Save(item *ShipFromStoreSummary)
	Remove(code string) bool
	List() []*ShipFromStoreSummary
}

// MemoryShipFromStoreSummaryStore keeps records in memory, in the order they were first saved.
type MemoryShipFromStoreSummaryStore struct {
	Items map[string]*ShipFromStoreSummary
	Order []string
}

var _ ShipFromStoreSummaryStore = (*MemoryShipFromStoreSummaryStore)(nil)

func (m *MemoryShipFromStoreSummaryStore) Find(code string) (*ShipFromStoreSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShipFromStoreSummaryStore) Save(item *ShipFromStoreSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShipFromStoreSummaryStore) Remove(code string) bool {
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

func (m *MemoryShipFromStoreSummaryStore) List() []*ShipFromStoreSummary {
	out := []*ShipFromStoreSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShipFromStoreSummaryStore() ShipFromStoreSummaryStore {
	return &MemoryShipFromStoreSummaryStore{Items: map[string]*ShipFromStoreSummary{}, Order: []string{}}
}

// CachedShipFromStoreSummaryStore serves reads from a short-lived cache in front of another store.
type CachedShipFromStoreSummaryStore struct {
	Inner  ShipFromStoreSummaryStore
	Cache  *cache.TTLCache[*ShipFromStoreSummary]
	Hits   int
	Misses int
}

var _ ShipFromStoreSummaryStore = (*CachedShipFromStoreSummaryStore)(nil)

func (c *CachedShipFromStoreSummaryStore) Find(code string) (*ShipFromStoreSummary, bool) {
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

func (c *CachedShipFromStoreSummaryStore) Save(item *ShipFromStoreSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShipFromStoreSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShipFromStoreSummaryStore) List() []*ShipFromStoreSummary {
	return c.Inner.List()
}

func NewCachedShipFromStoreSummaryStore(inner ShipFromStoreSummaryStore, ttl int, clockValue clock.Clock) ShipFromStoreSummaryStore {
	return &CachedShipFromStoreSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShipFromStoreSummary](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShipFromStoreSummaryQuery selects ship from store summaries. Empty fields match all.
type ShipFromStoreSummaryQuery struct {
	Channel     string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (s *ShipFromStoreSummaryQuery) Matches(item *ShipFromStoreSummary) bool {
	if s.Channel != "" && text.Normalize(item.Channel) != text.Normalize(s.Channel) {
		return false
	}
	if item.Priority < s.MinPriority {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShipFromStoreSummaryQuery) Apply(items []*ShipFromStoreSummary) []*ShipFromStoreSummary {
	matched := collections.Filter(items, func(candidate *ShipFromStoreSummary) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShipFromStoreSummaries(store ShipFromStoreSummaryStore, query *ShipFromStoreSummaryQuery) []*ShipFromStoreSummary {
	return query.Apply(store.List())
}

// ShipFromStoreSummaryView how screens and exports show a ship from store summary.
type ShipFromStoreSummaryView struct {
	Code        string
	LabelText   string
	Currency    string
	ChannelText string
	Margin      string
	Priority    string
	Minimum     string
	StatusLabel string
}

func ToShipFromStoreSummaryView(item *ShipFromStoreSummary) *ShipFromStoreSummaryView {
	return &ShipFromStoreSummaryView{
		Code:        text.Truncate(item.Code, 40),
		LabelText:   text.Truncate(item.Label, 80),
		Currency:    text.Truncate(item.Currency, 120),
		ChannelText: item.Channel,
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Priority:    strconv.Itoa(item.Priority),
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToShipFromStoreSummaryViews(items []*ShipFromStoreSummary) []*ShipFromStoreSummaryView {
	views := []*ShipFromStoreSummaryView{}
	for _, item := range items {
		views = append(views, ToShipFromStoreSummaryView(item))
	}
	return views
}

func SumShipFromStoreSummaryView(view *ShipFromStoreSummaryView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return parsedMargin + float64(parsedPriority) + parsedMinimum, nil
}

// ShipFromStoreSummaryReport totals of ship from store summaries by channel.
type ShipFromStoreSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShipFromStoreSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShipFromStoreSummaryReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"channel", "count", "total", "share"})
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

func BuildShipFromStoreSummaryReport(title string, items []*ShipFromStoreSummary, clockValue clock.Clock) *ShipFromStoreSummaryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &ShipFromStoreSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ShipFromStoreSummaryService moves ship from store summaries through their life cycle and keeps a journal of
// what it did.
type ShipFromStoreSummaryService struct {
	Store     ShipFromStoreSummaryStore
	Validator *ShipFromStoreSummaryValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *ShipFromStoreSummaryService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShipFromStoreSummaryService) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store summary %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShipFromStoreSummaryStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *ShipFromStoreSummaryService) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store summary %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShipFromStoreSummaryStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *ShipFromStoreSummaryService) Scan(cutoff int) int {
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

func NewShipFromStoreSummaryService(store ShipFromStoreSummaryStore, clockValue clock.Clock) *ShipFromStoreSummaryService {
	return &ShipFromStoreSummaryService{
		Store:     store,
		Validator: DefaultShipFromStoreSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyShipFromStoreSummary names the band a ship from store summary score falls in.
func ClassifyShipFromStoreSummary(score float64) string {
	if score < 2.7 {
		return "low"
	}
	if score < 7.6 {
		return "critical"
	}
	if score < 48.0 {
		return "watch"
	}
	if score < 74.0 {
		return "ok"
	}
	return "minimal"
}

func ShipFromStoreSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.33
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeShipFromStoreSummaryCode puts a ship from store summary code in its canonical SFSS- form.
func NormalizeShipFromStoreSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SFSS-") {
		return clean
	}
	return fmt.Sprintf("SFSS-%v", strings.ReplaceAll(clean, " ", "-"))
}
