package adjustment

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

// SellerTierNoticeStatus where a seller tier notice is in its life cycle.
type SellerTierNoticeStatus string

const (
	SellerTierNoticeStatusCreated   SellerTierNoticeStatus = "created"
	SellerTierNoticeStatusValidated SellerTierNoticeStatus = "validated"
	SellerTierNoticeStatusPublished SellerTierNoticeStatus = "published"
	SellerTierNoticeStatusRetired   SellerTierNoticeStatus = "retired"
)

// SellerTierNotice is one seller tier notice, with what the planners need to act on it.
type SellerTierNotice struct {
	Code     string
	Label    string
	Ratio    float64
	Version  int
	Aisle    string
	Checksum string
	Minimum  float64
	Status   SellerTierNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierNotice) IsTerminal() bool {
	switch s.Status {
	case SellerTierNoticeStatusRetired:
		return true
	}
	return false
}

func (s *SellerTierNotice) CanMoveTo(next SellerTierNoticeStatus) bool {
	switch s.Status {
	case SellerTierNoticeStatusCreated:
		return next == SellerTierNoticeStatusRetired
	case SellerTierNoticeStatusValidated:
		switch next {
		case SellerTierNoticeStatusPublished, SellerTierNoticeStatusRetired:
			return true
		}
		return false
	case SellerTierNoticeStatusPublished:
		switch next {
		case SellerTierNoticeStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *SellerTierNotice) MoveTo(next SellerTierNoticeStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier notice %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Version += 1
	return nil
}

func (s *SellerTierNotice) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *SellerTierNotice) WeightedTotal() float64 {
	return math.Round((float64(s.Version)+s.Minimum)*100) / 100
}

func (s *SellerTierNotice) Copy() *SellerTierNotice {
	return &SellerTierNotice{
		Code:     s.Code,
		Label:    s.Label,
		Ratio:    s.Ratio,
		Version:  s.Version,
		Aisle:    s.Aisle,
		Checksum: s.Checksum,
		Minimum:  s.Minimum,
		Status:   s.Status,
	}
}

func (s *SellerTierNotice) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSellerTierNotice starts a seller tier notice in status created.
func NewSellerTierNotice(code string, label string) *SellerTierNotice {
	return &SellerTierNotice{
		Code:     code,
		Label:    label,
		Ratio:    0.0,
		Version:  0,
		Aisle:    "",
		Checksum: "",
		Minimum:  0.0,
		Status:   SellerTierNoticeStatusCreated,
	}
}

// SellerTierNoticeRule is a rule a seller tier notice must pass. Check returns its problems, or none.
type SellerTierNoticeRule interface {
	Check(item *SellerTierNotice) []string
}

type SellerTierNoticeRatioRangeRule struct {
	Min float64
	Max float64
}

var _ SellerTierNoticeRule = (*SellerTierNoticeRatioRangeRule)(nil)

func (s *SellerTierNoticeRatioRangeRule) Check(item *SellerTierNotice) []string {
	value := item.Ratio
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SellerTierNoticeAisleLengthRule struct {
	MaxLength int
}

var _ SellerTierNoticeRule = (*SellerTierNoticeAisleLengthRule)(nil)

func (s *SellerTierNoticeAisleLengthRule) Check(item *SellerTierNotice) []string {
	size := len(item.Aisle)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierNoticeRequiredChecksumRule struct {
	Message string
}

var _ SellerTierNoticeRule = (*SellerTierNoticeRequiredChecksumRule)(nil)

func (s *SellerTierNoticeRequiredChecksumRule) Check(item *SellerTierNotice) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SellerTierNoticeCodeLengthRule struct {
	MaxLength int
}

var _ SellerTierNoticeRule = (*SellerTierNoticeCodeLengthRule)(nil)

func (s *SellerTierNoticeCodeLengthRule) Check(item *SellerTierNotice) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SellerTierNoticeValidator runs every rule of a seller tier notice.
type SellerTierNoticeValidator struct {
	Rules []SellerTierNoticeRule
}

func (s *SellerTierNoticeValidator) Validate(item *SellerTierNotice) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SellerTierNoticeValidator) RequireValid(item *SellerTierNotice) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierNoticeValidator) ValidateAll(items []*SellerTierNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierNoticeValidator() *SellerTierNoticeValidator {
	return &SellerTierNoticeValidator{
		Rules: []SellerTierNoticeRule{
			&SellerTierNoticeRatioRangeRule{Min: 5.7, Max: 2801.3},
			&SellerTierNoticeAisleLengthRule{MaxLength: 86400},
			&SellerTierNoticeRequiredChecksumRule{Message: "seller tier notice needs this field"},
			&SellerTierNoticeCodeLengthRule{MaxLength: 3600},
		},
	}
}

// SellerTierNoticeStore keeps seller tier notices by code.
type SellerTierNoticeStore interface {
	Find(code string) (*SellerTierNotice, bool)
	Save(item *SellerTierNotice)
	Remove(code string) bool
	List() []*SellerTierNotice
}

// MemorySellerTierNoticeStore keeps records in memory, in the order they were first saved.
type MemorySellerTierNoticeStore struct {
	Items map[string]*SellerTierNotice
	Order []string
}

var _ SellerTierNoticeStore = (*MemorySellerTierNoticeStore)(nil)

func (m *MemorySellerTierNoticeStore) Find(code string) (*SellerTierNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierNoticeStore) Save(item *SellerTierNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierNoticeStore) Remove(code string) bool {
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

func (m *MemorySellerTierNoticeStore) List() []*SellerTierNotice {
	out := []*SellerTierNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierNoticeStore() SellerTierNoticeStore {
	return &MemorySellerTierNoticeStore{Items: map[string]*SellerTierNotice{}, Order: []string{}}
}

// CachedSellerTierNoticeStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierNoticeStore struct {
	Inner  SellerTierNoticeStore
	Cache  *cache.TTLCache[*SellerTierNotice]
	Hits   int
	Misses int
}

var _ SellerTierNoticeStore = (*CachedSellerTierNoticeStore)(nil)

func (c *CachedSellerTierNoticeStore) Find(code string) (*SellerTierNotice, bool) {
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

func (c *CachedSellerTierNoticeStore) Save(item *SellerTierNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierNoticeStore) List() []*SellerTierNotice {
	return c.Inner.List()
}

func NewCachedSellerTierNoticeStore(inner SellerTierNoticeStore, ttl int, clockValue clock.Clock) SellerTierNoticeStore {
	return &CachedSellerTierNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierNotice](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierNoticeQuery selects seller tier notices. Empty fields match all.
type SellerTierNoticeQuery struct {
	Label    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (s *SellerTierNoticeQuery) Matches(item *SellerTierNotice) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Ratio < s.MinRatio {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierNoticeQuery) Apply(items []*SellerTierNotice) []*SellerTierNotice {
	matched := collections.Filter(items, func(candidate *SellerTierNotice) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierNotices(store SellerTierNoticeStore, query *SellerTierNoticeQuery) []*SellerTierNotice {
	return query.Apply(store.List())
}

// SellerTierNoticeReport totals of seller tier notices by label.
type SellerTierNoticeReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SellerTierNoticeReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SellerTierNoticeReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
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

func BuildSellerTierNoticeReport(title string, items []*SellerTierNotice, clockValue clock.Clock) *SellerTierNoticeReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &SellerTierNoticeReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// SellerTierNoticeService moves seller tier notices through their life cycle and keeps a journal of what it
// did.
type SellerTierNoticeService struct {
	Store     SellerTierNoticeStore
	Validator *SellerTierNoticeValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *SellerTierNoticeService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SellerTierNoticeService) Open(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier notice %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SellerTierNoticeStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *SellerTierNoticeService) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier notice %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SellerTierNoticeStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *SellerTierNoticeService) Audit(cutoff int) int {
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

func NewSellerTierNoticeService(store SellerTierNoticeStore, clockValue clock.Clock) *SellerTierNoticeService {
	return &SellerTierNoticeService{
		Store:     store,
		Validator: DefaultSellerTierNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeSellerTierNoticeLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// SellerTierNoticeBudgetFit counts how many amounts fit in a budget of 54704.0, in order.
func SellerTierNoticeBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 54704.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifySellerTierNotice names the band a seller tier notice score falls in.
func ClassifySellerTierNotice(score float64) string {
	if score < 43.7 {
		return "critical"
	}
	if score < 88.2 {
		return "watch"
	}
	if score < 94.5 {
		return "minimal"
	}
	return "elevated"
}
