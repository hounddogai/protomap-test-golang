package shrinkpreference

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShrinkBatchStatus where a shrink batch is in its life cycle.
type ShrinkBatchStatus string

const (
	ShrinkBatchStatusRequested ShrinkBatchStatus = "requested"
	ShrinkBatchStatusGranted   ShrinkBatchStatus = "granted"
	ShrinkBatchStatusRevoked   ShrinkBatchStatus = "revoked"
	ShrinkBatchStatusExpired   ShrinkBatchStatus = "expired"
)

// ShrinkBatch is the record of a shrink batch and its current status.
type ShrinkBatch struct {
	Code         string
	Name         string
	Approved     bool
	Ceiling      float64
	GraceDays    int
	ExpiresAt    int
	Notes        string
	ExternalRef  string
	DiscountRate float64
	Status       ShrinkBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkBatch) IsTerminal() bool {
	switch s.Status {
	case ShrinkBatchStatusExpired:
		return true
	}
	return false
}

func (s *ShrinkBatch) CanMoveTo(next ShrinkBatchStatus) bool {
	switch s.Status {
	case ShrinkBatchStatusRequested:
		return next == ShrinkBatchStatusRevoked || next == ShrinkBatchStatusExpired
	case ShrinkBatchStatusGranted:
		return next == ShrinkBatchStatusRevoked || next == ShrinkBatchStatusExpired
	case ShrinkBatchStatusRevoked:
		switch next {
		case ShrinkBatchStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *ShrinkBatch) MoveTo(next ShrinkBatchStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink batch %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *ShrinkBatch) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Name)
}

func (s *ShrinkBatch) ProjectedVolume() float64 {
	return math.Round((s.Ceiling-s.DiscountRate)*100) / 100
}

func (s *ShrinkBatch) Copy() *ShrinkBatch {
	return &ShrinkBatch{
		Code:         s.Code,
		Name:         s.Name,
		Approved:     s.Approved,
		Ceiling:      s.Ceiling,
		GraceDays:    s.GraceDays,
		ExpiresAt:    s.ExpiresAt,
		Notes:        s.Notes,
		ExternalRef:  s.ExternalRef,
		DiscountRate: s.DiscountRate,
		Status:       s.Status,
	}
}

func (s *ShrinkBatch) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShrinkBatch starts a shrink batch in status requested.
func NewShrinkBatch(code string, name string) *ShrinkBatch {
	return &ShrinkBatch{
		Code:         code,
		Name:         name,
		Approved:     false,
		Ceiling:      0.0,
		GraceDays:    0,
		ExpiresAt:    0,
		Notes:        "",
		ExternalRef:  "",
		DiscountRate: 0.0,
		Status:       ShrinkBatchStatusRequested,
	}
}

// ShrinkBatchRule is a rule a shrink batch must pass. Check returns its problems, or none.
type ShrinkBatchRule interface {
	Check(item *ShrinkBatch) []string
}

type ShrinkBatchExternalRefLengthRule struct {
	MaxLength int
}

var _ ShrinkBatchRule = (*ShrinkBatchExternalRefLengthRule)(nil)

func (s *ShrinkBatchExternalRefLengthRule) Check(item *ShrinkBatch) []string {
	size := len(item.ExternalRef)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkBatchNameLengthRule struct {
	MaxLength int
}

var _ ShrinkBatchRule = (*ShrinkBatchNameLengthRule)(nil)

func (s *ShrinkBatchNameLengthRule) Check(item *ShrinkBatch) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkBatchNotesLengthRule struct {
	MaxLength int
}

var _ ShrinkBatchRule = (*ShrinkBatchNotesLengthRule)(nil)

func (s *ShrinkBatchNotesLengthRule) Check(item *ShrinkBatch) []string {
	size := len(item.Notes)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkBatchRequiredNotesRule struct {
	Message string
}

var _ ShrinkBatchRule = (*ShrinkBatchRequiredNotesRule)(nil)

func (s *ShrinkBatchRequiredNotesRule) Check(item *ShrinkBatch) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShrinkBatchRequiredNameRule struct {
	Message string
}

var _ ShrinkBatchRule = (*ShrinkBatchRequiredNameRule)(nil)

func (s *ShrinkBatchRequiredNameRule) Check(item *ShrinkBatch) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShrinkBatchValidator runs every rule of a shrink batch.
type ShrinkBatchValidator struct {
	Rules []ShrinkBatchRule
}

func (s *ShrinkBatchValidator) Validate(item *ShrinkBatch) []string {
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

func (s *ShrinkBatchValidator) RequireValid(item *ShrinkBatch) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkBatchValidator) ValidateAll(items []*ShrinkBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkBatchValidator() *ShrinkBatchValidator {
	return &ShrinkBatchValidator{
		Rules: []ShrinkBatchRule{
			&ShrinkBatchExternalRefLengthRule{MaxLength: 120},
			&ShrinkBatchNameLengthRule{MaxLength: 86400},
			&ShrinkBatchNotesLengthRule{MaxLength: 32},
			&ShrinkBatchRequiredNotesRule{Message: "shrink batch needs this field"},
			&ShrinkBatchRequiredNameRule{Message: "shrink batch needs this field"},
		},
	}
}

// ShrinkBatchStore keeps shrink batches by code.
type ShrinkBatchStore interface {
	Find(code string) (*ShrinkBatch, bool)
	Save(item *ShrinkBatch)
	Remove(code string) bool
	List() []*ShrinkBatch
}

// MemoryShrinkBatchStore keeps records in memory, in the order they were first saved.
type MemoryShrinkBatchStore struct {
	Items map[string]*ShrinkBatch
	Order []string
}

var _ ShrinkBatchStore = (*MemoryShrinkBatchStore)(nil)

func (m *MemoryShrinkBatchStore) Find(code string) (*ShrinkBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkBatchStore) Save(item *ShrinkBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkBatchStore) Remove(code string) bool {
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

func (m *MemoryShrinkBatchStore) List() []*ShrinkBatch {
	out := []*ShrinkBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkBatchStore() ShrinkBatchStore {
	return &MemoryShrinkBatchStore{Items: map[string]*ShrinkBatch{}, Order: []string{}}
}

// CachedShrinkBatchStore serves reads from a short-lived cache in front of another store.
type CachedShrinkBatchStore struct {
	Inner  ShrinkBatchStore
	Cache  *cache.TTLCache[*ShrinkBatch]
	Hits   int
	Misses int
}

var _ ShrinkBatchStore = (*CachedShrinkBatchStore)(nil)

func (c *CachedShrinkBatchStore) Find(code string) (*ShrinkBatch, bool) {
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

func (c *CachedShrinkBatchStore) Save(item *ShrinkBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkBatchStore) List() []*ShrinkBatch {
	return c.Inner.List()
}

func NewCachedShrinkBatchStore(inner ShrinkBatchStore, ttl int, clockValue clock.Clock) ShrinkBatchStore {
	return &CachedShrinkBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkBatch](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkBatchQuery selects shrink batches. Empty fields match all.
type ShrinkBatchQuery struct {
	Name            string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (s *ShrinkBatchQuery) Matches(item *ShrinkBatch) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.DiscountRate < s.MinDiscountRate {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShrinkBatchQuery) Apply(items []*ShrinkBatch) []*ShrinkBatch {
	matched := collections.Filter(items, func(candidate *ShrinkBatch) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkBatches(store ShrinkBatchStore, query *ShrinkBatchQuery) []*ShrinkBatch {
	return query.Apply(store.List())
}

// ShrinkBatchModifier is one step of the shrink batch calculation.
type ShrinkBatchModifier interface {
	Describe() string
	Adjust(item *ShrinkBatch, value float64) float64
}

type RoundingShrinkBatchAdjuster struct {
	Step float64
}

var _ ShrinkBatchModifier = (*RoundingShrinkBatchAdjuster)(nil)

func (r *RoundingShrinkBatchAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShrinkBatchAdjuster) Adjust(item *ShrinkBatch, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapShrinkBatchAdjuster struct {
	Cap float64
}

var _ ShrinkBatchModifier = (*CapShrinkBatchAdjuster)(nil)

func (c *CapShrinkBatchAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShrinkBatchAdjuster) Adjust(item *ShrinkBatch, value float64) float64 {
	return min(value, c.Cap)
}

type NameShrinkBatchAdjuster struct {
	Factors map[string]float64
}

var _ ShrinkBatchModifier = (*NameShrinkBatchAdjuster)(nil)

func (n *NameShrinkBatchAdjuster) Describe() string {
	return "by name"
}

func (n *NameShrinkBatchAdjuster) Adjust(item *ShrinkBatch, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentShrinkBatchAdjuster struct {
	Percent float64
}

var _ ShrinkBatchModifier = (*PercentShrinkBatchAdjuster)(nil)

func (p *PercentShrinkBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShrinkBatchAdjuster) Adjust(item *ShrinkBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ShrinkBatchEngine runs the shrink batch steps in order and keeps a trace of each.
type ShrinkBatchEngine struct {
	Steps   []ShrinkBatchModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShrinkBatchEngine) Evaluate(item *ShrinkBatch) float64 {
	current := item.ProjectedVolume()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *ShrinkBatchEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShrinkBatchEngine) EvaluateAll(items []*ShrinkBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultShrinkBatchEngine() *ShrinkBatchEngine {
	return &ShrinkBatchEngine{
		Steps: []ShrinkBatchModifier{
			&RoundingShrinkBatchAdjuster{Step: 0.25},
			&CapShrinkBatchAdjuster{Cap: 14009.0},
			&NameShrinkBatchAdjuster{Factors: map[string]float64{"central": 1.23}},
			&PercentShrinkBatchAdjuster{Percent: 24.1},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 44763.0,
	}
}

// ShrinkBatchView how screens and exports show a shrink batch.
type ShrinkBatchView struct {
	Code         string
	NameText     string
	ApprovedText string
	Ceiling      string
	GraceDays    string
	ExpiresAt    string
	NotesText    string
	ExternalRef  string
	DiscountRate string
	StatusLabel  string
}

func ToShrinkBatchView(item *ShrinkBatch) *ShrinkBatchView {
	return &ShrinkBatchView{
		Code:         item.Code,
		NameText:     text.Truncate(item.Name, 40),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		GraceDays:    strconv.Itoa(item.GraceDays),
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		NotesText:    item.Notes,
		ExternalRef:  text.Truncate(item.ExternalRef, 64),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToShrinkBatchViews(items []*ShrinkBatch) []*ShrinkBatchView {
	views := []*ShrinkBatchView{}
	for _, item := range items {
		views = append(views, ToShrinkBatchView(item))
	}
	return views
}

func SumShrinkBatchView(view *ShrinkBatchView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return parsedCeiling + float64(parsedGraceDays) + float64(parsedExpiresAt), nil
}

// ShrinkBatchService moves shrink batches through their life cycle and keeps a journal of what it did.
type ShrinkBatchService struct {
	Store     ShrinkBatchStore
	Validator *ShrinkBatchValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShrinkBatchEngine
}

func (s *ShrinkBatchService) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShrinkBatchService) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink batch %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShrinkBatchStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *ShrinkBatchService) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink batch %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShrinkBatchStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *ShrinkBatchService) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("shrink batch %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShrinkBatchService) Audit(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewShrinkBatchService(store ShrinkBatchStore, clockValue clock.Clock) *ShrinkBatchService {
	return &ShrinkBatchService{
		Store:     store,
		Validator: DefaultShrinkBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShrinkBatchEngine(),
	}
}

// ProbeShrinkBatch runs the default retry policy against a probe that succeeds late.
func ProbeShrinkBatch() int {
	policy := retry.DefaultPolicy("shrink-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ShrinkBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeShrinkBatchCode puts a shrink batch code in its canonical SB- form.
func NormalizeShrinkBatchCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SB-") {
		return clean
	}
	return fmt.Sprintf("SB-%v", strings.ReplaceAll(clean, " ", "-"))
}
