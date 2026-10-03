package overrideitem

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

// StylistPreferenceStatus where a stylist preference is in its life cycle.
type StylistPreferenceStatus string

const (
	StylistPreferenceStatusCreated   StylistPreferenceStatus = "created"
	StylistPreferenceStatusValidated StylistPreferenceStatus = "validated"
	StylistPreferenceStatusPublished StylistPreferenceStatus = "published"
	StylistPreferenceStatusRetired   StylistPreferenceStatus = "retired"
)

// StylistPreference is a stylist preference. Its code is unique within a tenant.
type StylistPreference struct {
	Code         string
	Label        string
	Revision     int
	Locale       string
	ShelfCode    string
	BatchSize    int
	VendorID     string
	Phone        string
	ReorderPoint int
	Discount     float64
	Status       StylistPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistPreference) IsTerminal() bool {
	switch s.Status {
	case StylistPreferenceStatusRetired:
		return true
	}
	return false
}

func (s *StylistPreference) CanMoveTo(next StylistPreferenceStatus) bool {
	switch s.Status {
	case StylistPreferenceStatusCreated:
		return next == StylistPreferenceStatusPublished
	case StylistPreferenceStatusValidated:
		return next == StylistPreferenceStatusPublished || next == StylistPreferenceStatusRetired
	case StylistPreferenceStatusPublished:
		return next == StylistPreferenceStatusRetired
	}
	return false
}

func (s *StylistPreference) MoveTo(next StylistPreferenceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist preference %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *StylistPreference) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *StylistPreference) WeightedLoad() float64 {
	return math.Round((float64(s.Revision)+float64(s.BatchSize))*100) / 100
}

func (s *StylistPreference) Copy() *StylistPreference {
	return &StylistPreference{
		Code:         s.Code,
		Label:        s.Label,
		Revision:     s.Revision,
		Locale:       s.Locale,
		ShelfCode:    s.ShelfCode,
		BatchSize:    s.BatchSize,
		VendorID:     s.VendorID,
		Phone:        s.Phone,
		ReorderPoint: s.ReorderPoint,
		Discount:     s.Discount,
		Status:       s.Status,
	}
}

func (s *StylistPreference) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewStylistPreference starts a stylist preference in status created.
func NewStylistPreference(code string, label string) *StylistPreference {
	return &StylistPreference{
		Code:         code,
		Label:        label,
		Revision:     0,
		Locale:       "",
		ShelfCode:    "",
		BatchSize:    0,
		VendorID:     "",
		Phone:        "",
		ReorderPoint: 0,
		Discount:     0.0,
		Status:       StylistPreferenceStatusCreated,
	}
}

// StylistPreferenceRule is a rule a stylist preference must pass. Check returns its problems, or none.
type StylistPreferenceRule interface {
	Check(item *StylistPreference) []string
}

type StylistPreferenceDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ StylistPreferenceRule = (*StylistPreferenceDiscountRangeRule)(nil)

func (s *StylistPreferenceDiscountRangeRule) Check(item *StylistPreference) []string {
	value := item.Discount
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, s.Max))
	}
	return problems
}

type StylistPreferenceRequiredLabelRule struct {
	Message string
}

var _ StylistPreferenceRule = (*StylistPreferenceRequiredLabelRule)(nil)

func (s *StylistPreferenceRequiredLabelRule) Check(item *StylistPreference) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StylistPreferenceRevisionRangeRule struct {
	Min int
	Max int
}

var _ StylistPreferenceRule = (*StylistPreferenceRevisionRangeRule)(nil)

func (s *StylistPreferenceRevisionRangeRule) Check(item *StylistPreference) []string {
	value := item.Revision
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type StylistPreferenceAllowedVendorIDRule struct {
	Allowed []string
}

var _ StylistPreferenceRule = (*StylistPreferenceAllowedVendorIDRule)(nil)

func (s *StylistPreferenceAllowedVendorIDRule) Check(item *StylistPreference) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.VendorID)) {
		return []string{fmt.Sprintf("vendor id %v is too long", item.VendorID)}
	}
	return []string{}
}

type StylistPreferenceBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ StylistPreferenceRule = (*StylistPreferenceBatchSizeRangeRule)(nil)

func (s *StylistPreferenceBatchSizeRangeRule) Check(item *StylistPreference) []string {
	value := item.BatchSize
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, s.Max))
	}
	return problems
}

// StylistPreferenceValidator runs every rule of a stylist preference.
type StylistPreferenceValidator struct {
	Rules []StylistPreferenceRule
}

func (s *StylistPreferenceValidator) Validate(item *StylistPreference) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StylistPreferenceValidator) RequireValid(item *StylistPreference) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StylistPreferenceValidator) ValidateAll(items []*StylistPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStylistPreferenceValidator() *StylistPreferenceValidator {
	return &StylistPreferenceValidator{
		Rules: []StylistPreferenceRule{
			&StylistPreferenceDiscountRangeRule{Min: 7.0, Max: 741.6},
			&StylistPreferenceRequiredLabelRule{Message: "stylist preference needs a value"},
			&StylistPreferenceRevisionRangeRule{Min: 32, Max: 120},
			&StylistPreferenceAllowedVendorIDRule{Allowed: []string{"rolling", "lenient", "primary"}},
			&StylistPreferenceBatchSizeRangeRule{Min: 120, Max: 86400},
		},
	}
}

// StylistPreferenceStore keeps stylist preferences by code.
type StylistPreferenceStore interface {
	Find(code string) (*StylistPreference, bool)
	Save(item *StylistPreference)
	Remove(code string) bool
	List() []*StylistPreference
}

// MemoryStylistPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryStylistPreferenceStore struct {
	Items map[string]*StylistPreference
	Order []string
}

var _ StylistPreferenceStore = (*MemoryStylistPreferenceStore)(nil)

func (m *MemoryStylistPreferenceStore) Find(code string) (*StylistPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistPreferenceStore) Save(item *StylistPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistPreferenceStore) Remove(code string) bool {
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

func (m *MemoryStylistPreferenceStore) List() []*StylistPreference {
	out := []*StylistPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistPreferenceStore() StylistPreferenceStore {
	return &MemoryStylistPreferenceStore{Items: map[string]*StylistPreference{}, Order: []string{}}
}

// CachedStylistPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedStylistPreferenceStore struct {
	Inner  StylistPreferenceStore
	Cache  *cache.TTLCache[*StylistPreference]
	Hits   int
	Misses int
}

var _ StylistPreferenceStore = (*CachedStylistPreferenceStore)(nil)

func (c *CachedStylistPreferenceStore) Find(code string) (*StylistPreference, bool) {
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

func (c *CachedStylistPreferenceStore) Save(item *StylistPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistPreferenceStore) List() []*StylistPreference {
	return c.Inner.List()
}

func NewCachedStylistPreferenceStore(inner StylistPreferenceStore, ttl int, clockValue clock.Clock) StylistPreferenceStore {
	return &CachedStylistPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistPreference](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistPreferenceQuery selects stylist preferences. Empty fields match all.
type StylistPreferenceQuery struct {
	Locale      string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (s *StylistPreferenceQuery) Matches(item *StylistPreference) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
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

func (s *StylistPreferenceQuery) Apply(items []*StylistPreference) []*StylistPreference {
	matched := collections.Filter(items, func(candidate *StylistPreference) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistPreferences(store StylistPreferenceStore, query *StylistPreferenceQuery) []*StylistPreference {
	return query.Apply(store.List())
}

// StylistPreferenceView how screens and exports show a stylist preference.
type StylistPreferenceView struct {
	Code             string
	LabelText        string
	Revision         string
	Locale           string
	ShelfCode        string
	BatchSize        string
	VendorID         string
	Phone            string
	ReorderPointText string
	Discount         string
	StatusLabel      string
}

func ToStylistPreferenceView(item *StylistPreference) *StylistPreferenceView {
	return &StylistPreferenceView{
		Code:             item.Code,
		LabelText:        item.Label,
		Revision:         strconv.Itoa(item.Revision),
		Locale:           item.Locale,
		ShelfCode:        item.ShelfCode,
		BatchSize:        strconv.Itoa(item.BatchSize),
		VendorID:         text.Truncate(item.VendorID, 80),
		Phone:            item.Phone,
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		Discount:         strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToStylistPreferenceViews(items []*StylistPreference) []*StylistPreferenceView {
	views := []*StylistPreferenceView{}
	for _, item := range items {
		views = append(views, ToStylistPreferenceView(item))
	}
	return views
}

func SumStylistPreferenceView(view *StylistPreferenceView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedRevision) + float64(parsedBatchSize) + float64(parsedReorderPoint), nil
}

// StylistPreferenceReport totals of stylist preferences by locale.
type StylistPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StylistPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StylistPreferenceReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"locale", "count", "total", "share"})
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

func BuildStylistPreferenceReport(title string, items []*StylistPreference, clockValue clock.Clock) *StylistPreferenceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &StylistPreferenceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// StylistPreferenceManager moves stylist preferences through their life cycle and keeps a journal of what it
// did.
type StylistPreferenceManager struct {
	Store     StylistPreferenceStore
	Validator *StylistPreferenceValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *StylistPreferenceManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StylistPreferenceManager) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist preference %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StylistPreferenceStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *StylistPreferenceManager) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("stylist preference %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StylistPreferenceStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *StylistPreferenceManager) Audit(cutoff int) int {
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

func NewStylistPreferenceManager(store StylistPreferenceStore, clockValue clock.Clock) *StylistPreferenceManager {
	return &StylistPreferenceManager{
		Store:     store,
		Validator: DefaultStylistPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func StylistPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyStylistPreference names the band a stylist preference score falls in.
func ClassifyStylistPreference(score float64) string {
	if score < 8.7 {
		return "ok"
	}
	if score < 16.5 {
		return "elevated"
	}
	if score < 22.7 {
		return "low"
	}
	if score < 68.4 {
		return "minimal"
	}
	return "critical"
}

func MergeStylistPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
