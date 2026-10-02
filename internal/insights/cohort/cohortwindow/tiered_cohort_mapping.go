package cohortwindow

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredCohortMappingStatus where a tiered cohort mapping is in its life cycle.
type TieredCohortMappingStatus string

const (
	TieredCohortMappingStatusIdle     TieredCohortMappingStatus = "idle"
	TieredCohortMappingStatusWarming  TieredCohortMappingStatus = "warming"
	TieredCohortMappingStatusReady    TieredCohortMappingStatus = "ready"
	TieredCohortMappingStatusDraining TieredCohortMappingStatus = "draining"
	TieredCohortMappingStatusStopped  TieredCohortMappingStatus = "stopped"
)

// TieredCohortMapping is the record of a tiered cohort mapping and its current status.
type TieredCohortMapping struct {
	Code     string
	Label    string
	Attempts int
	Margin   float64
	OwnerID  string
	Status   TieredCohortMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tcm *TieredCohortMapping) IsTerminal() bool {
	switch tcm.Status {
	case TieredCohortMappingStatusStopped:
		return true
	}
	return false
}

func (tcm *TieredCohortMapping) CanMoveTo(next TieredCohortMappingStatus) bool {
	switch tcm.Status {
	case TieredCohortMappingStatusIdle:
		switch next {
		case TieredCohortMappingStatusDraining, TieredCohortMappingStatusStopped:
			return true
		}
		return false
	case TieredCohortMappingStatusWarming:
		switch next {
		case TieredCohortMappingStatusDraining, TieredCohortMappingStatusStopped:
			return true
		}
		return false
	case TieredCohortMappingStatusReady:
		switch next {
		case TieredCohortMappingStatusDraining, TieredCohortMappingStatusStopped:
			return true
		}
		return false
	case TieredCohortMappingStatusDraining:
		return next == TieredCohortMappingStatusStopped
	}
	return false
}

func (tcm *TieredCohortMapping) MoveTo(next TieredCohortMappingStatus) error {
	if !tcm.CanMoveTo(next) {
		return fmt.Errorf("tiered cohort mapping %v cannot move from %v to %v", tcm.Code, tcm.Status, next)
	}
	tcm.Status = next
	return nil
}

func (tcm *TieredCohortMapping) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", tcm.Code, tcm.Label)
}

func (tcm *TieredCohortMapping) WeightedVolume() float64 {
	return math.Round((float64(tcm.Attempts)-tcm.Margin)*100) / 100
}

func (tcm *TieredCohortMapping) Copy() *TieredCohortMapping {
	return &TieredCohortMapping{
		Code:     tcm.Code,
		Label:    tcm.Label,
		Attempts: tcm.Attempts,
		Margin:   tcm.Margin,
		OwnerID:  tcm.OwnerID,
		Status:   tcm.Status,
	}
}

func (tcm *TieredCohortMapping) GroupKey() string {
	return text.Normalize(tcm.Label)
}

// NewTieredCohortMapping starts a tiered cohort mapping in status idle.
func NewTieredCohortMapping(code string, label string) *TieredCohortMapping {
	return &TieredCohortMapping{
		Code:     code,
		Label:    label,
		Attempts: 0,
		Margin:   0.0,
		OwnerID:  "",
		Status:   TieredCohortMappingStatusIdle,
	}
}

// TieredCohortMappingRule is a rule a tiered cohort mapping must pass. Check returns its problems, or none.
type TieredCohortMappingRule interface {
	Check(item *TieredCohortMapping) []string
}

type TieredCohortMappingOwnerIDLengthRule struct {
	MaxLength int
}

var _ TieredCohortMappingRule = (*TieredCohortMappingOwnerIDLengthRule)(nil)

func (tcmoilr *TieredCohortMappingOwnerIDLengthRule) Check(item *TieredCohortMapping) []string {
	size := len(item.OwnerID)
	if size > tcmoilr.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, tcmoilr.MaxLength)}
	}
	return []string{}
}

type TieredCohortMappingLabelLengthRule struct {
	MaxLength int
}

var _ TieredCohortMappingRule = (*TieredCohortMappingLabelLengthRule)(nil)

func (tcmllr *TieredCohortMappingLabelLengthRule) Check(item *TieredCohortMapping) []string {
	size := len(item.Label)
	if size > tcmllr.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, tcmllr.MaxLength)}
	}
	return []string{}
}

type TieredCohortMappingRequiredLabelRule struct {
	Message string
}

var _ TieredCohortMappingRule = (*TieredCohortMappingRequiredLabelRule)(nil)

func (tcmrlr *TieredCohortMappingRequiredLabelRule) Check(item *TieredCohortMapping) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{tcmrlr.Message}
	}
	return []string{}
}

type TieredCohortMappingAttemptsRangeRule struct {
	Min int
	Max int
}

var _ TieredCohortMappingRule = (*TieredCohortMappingAttemptsRangeRule)(nil)

func (tcmarr *TieredCohortMappingAttemptsRangeRule) Check(item *TieredCohortMapping) []string {
	value := item.Attempts
	if value < tcmarr.Min || value > tcmarr.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, tcmarr.Min, tcmarr.Max)}
	}
	return []string{}
}

type TieredCohortMappingCodeLengthRule struct {
	MaxLength int
}

var _ TieredCohortMappingRule = (*TieredCohortMappingCodeLengthRule)(nil)

func (tcmclr *TieredCohortMappingCodeLengthRule) Check(item *TieredCohortMapping) []string {
	size := len(item.Code)
	if size > tcmclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tcmclr.MaxLength)}
	}
	return []string{}
}

// TieredCohortMappingValidator runs every rule of a tiered cohort mapping.
type TieredCohortMappingValidator struct {
	Rules []TieredCohortMappingRule
}

func (tcmv *TieredCohortMappingValidator) Validate(item *TieredCohortMapping) []string {
	problems := []string{}
	for _, rule := range tcmv.Rules {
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

func (tcmv *TieredCohortMappingValidator) RequireValid(item *TieredCohortMapping) error {
	problems := tcmv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tcmv *TieredCohortMappingValidator) ValidateAll(items []*TieredCohortMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tcmv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredCohortMappingValidator() *TieredCohortMappingValidator {
	return &TieredCohortMappingValidator{
		Rules: []TieredCohortMappingRule{
			&TieredCohortMappingOwnerIDLengthRule{MaxLength: 255},
			&TieredCohortMappingLabelLengthRule{MaxLength: 80},
			&TieredCohortMappingRequiredLabelRule{Message: "tiered cohort mapping needs this field"},
			&TieredCohortMappingAttemptsRangeRule{Min: 1000, Max: 86400},
			&TieredCohortMappingCodeLengthRule{MaxLength: 16},
		},
	}
}

// TieredCohortMappingStore keeps tiered cohort mappings by code.
type TieredCohortMappingStore interface {
	Find(code string) (*TieredCohortMapping, bool)
	Save(item *TieredCohortMapping)
	Remove(code string) bool
	List() []*TieredCohortMapping
}

// MemoryTieredCohortMappingStore keeps records in memory, in the order they were first saved.
type MemoryTieredCohortMappingStore struct {
	Items map[string]*TieredCohortMapping
	Order []string
}

var _ TieredCohortMappingStore = (*MemoryTieredCohortMappingStore)(nil)

func (m *MemoryTieredCohortMappingStore) Find(code string) (*TieredCohortMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredCohortMappingStore) Save(item *TieredCohortMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredCohortMappingStore) Remove(code string) bool {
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

func (m *MemoryTieredCohortMappingStore) List() []*TieredCohortMapping {
	out := []*TieredCohortMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredCohortMappingStore() TieredCohortMappingStore {
	return &MemoryTieredCohortMappingStore{Items: map[string]*TieredCohortMapping{}, Order: []string{}}
}

// CachedTieredCohortMappingStore serves reads from a short-lived cache in front of another store.
type CachedTieredCohortMappingStore struct {
	Inner  TieredCohortMappingStore
	Cache  *cache.TTLCache[*TieredCohortMapping]
	Hits   int
	Misses int
}

var _ TieredCohortMappingStore = (*CachedTieredCohortMappingStore)(nil)

func (c *CachedTieredCohortMappingStore) Find(code string) (*TieredCohortMapping, bool) {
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

func (c *CachedTieredCohortMappingStore) Save(item *TieredCohortMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredCohortMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredCohortMappingStore) List() []*TieredCohortMapping {
	return c.Inner.List()
}

func NewCachedTieredCohortMappingStore(inner TieredCohortMappingStore, ttl int, clockValue clock.Clock) TieredCohortMappingStore {
	return &CachedTieredCohortMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredCohortMapping](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredCohortMappingQuery selects tiered cohort mappings. Empty fields match all.
type TieredCohortMappingQuery struct {
	Label     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (tcmq *TieredCohortMappingQuery) Matches(item *TieredCohortMapping) bool {
	if tcmq.Label != "" && text.Normalize(item.Label) != text.Normalize(tcmq.Label) {
		return false
	}
	if item.Margin < tcmq.MinMargin {
		return false
	}
	if len(tcmq.Statuses) > 0 && !slices.Contains(tcmq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tcmq *TieredCohortMappingQuery) Apply(items []*TieredCohortMapping) []*TieredCohortMapping {
	matched := collections.Filter(items, func(candidate *TieredCohortMapping) bool { return tcmq.Matches(candidate) })
	if tcmq.Limit > 0 && len(matched) > tcmq.Limit {
		return collections.Take(matched, tcmq.Limit)
	}
	return matched
}

func FindTieredCohortMappings(store TieredCohortMappingStore, query *TieredCohortMappingQuery) []*TieredCohortMapping {
	return query.Apply(store.List())
}

// TieredCohortMappingReport totals of tiered cohort mappings by label.
type TieredCohortMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tcmr *TieredCohortMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tcmr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tcmr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tcmr *TieredCohortMappingReport) Render() string {
	tableValue := table.NewTable(tcmr.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tcmr.Totals)) {
		total := tcmr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tcmr.Totals)) {
		total := tcmr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tcmr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredCohortMappingReport(title string, items []*TieredCohortMapping, clockValue clock.Clock) *TieredCohortMappingReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedVolume()
		counts[key] += 1
	}
	return &TieredCohortMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// TieredCohortMappingService moves tiered cohort mappings through their life cycle and keeps a journal of
// what it did.
type TieredCohortMappingService struct {
	Store     TieredCohortMappingStore
	Validator *TieredCohortMappingValidator
	Clock     clock.Clock
	Journal   []string
}

func (tcms *TieredCohortMappingService) note(message string) {
	tcms.Journal = append(tcms.Journal, fmt.Sprintf("%v %v", tcms.Clock.Now(), message))
}

func (tcms *TieredCohortMappingService) Open(code string) error {
	item, ok := tcms.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered cohort mapping %v not found", code)
	}
	if err := tcms.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredCohortMappingStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tcms.Store.Save(item)
	tcms.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (tcms *TieredCohortMappingService) Complete(code string, reason string) error {
	item, ok := tcms.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered cohort mapping %v not found", code)
	}
	if item.IsTerminal() {
		tcms.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredCohortMappingStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tcms.Store.Save(item)
	tcms.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (tcms *TieredCohortMappingService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range tcms.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tcms.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tcms.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredCohortMappingService(store TieredCohortMappingStore, clockValue clock.Clock) *TieredCohortMappingService {
	return &TieredCohortMappingService{
		Store:     store,
		Validator: DefaultTieredCohortMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func TieredCohortMappingWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.36
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeTieredCohortMapping runs the default retry policy against a probe that succeeds late.
func ProbeTieredCohortMapping() int {
	policy := retry.DefaultPolicy("tiered-cohort-mapping")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func TieredCohortMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
