package cohortbaseline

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CohortQuotaStatus where a cohort quota is in its life cycle.
type CohortQuotaStatus string

const (
	CohortQuotaStatusProposed  CohortQuotaStatus = "proposed"
	CohortQuotaStatusApproved  CohortQuotaStatus = "approved"
	CohortQuotaStatusRejected  CohortQuotaStatus = "rejected"
	CohortQuotaStatusWithdrawn CohortQuotaStatus = "withdrawn"
)

// CohortQuota is a cohort quota as the cohort team keeps it.
type CohortQuota struct {
	Code        string
	Label       string
	Margin      float64
	Summary     string
	ExternalRef string
	Rate        float64
	Quantity    int
	BatchSize   int
	Active      bool
	Threshold   float64
	Visible     bool
	Status      CohortQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortQuota) IsTerminal() bool {
	switch c.Status {
	case CohortQuotaStatusWithdrawn:
		return true
	}
	return false
}

func (c *CohortQuota) CanMoveTo(next CohortQuotaStatus) bool {
	switch c.Status {
	case CohortQuotaStatusProposed:
		switch next {
		case CohortQuotaStatusRejected:
			return true
		}
		return false
	case CohortQuotaStatusApproved:
		return next == CohortQuotaStatusRejected
	case CohortQuotaStatusRejected:
		return next == CohortQuotaStatusWithdrawn
	}
	return false
}

func (c *CohortQuota) MoveTo(next CohortQuotaStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort quota %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CohortQuota) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "cohort quota", c.Code)
}

func (c *CohortQuota) EffectiveTotal() float64 {
	return math.Round(c.Margin*c.Threshold*100) / 100
}

func (c *CohortQuota) Copy() *CohortQuota {
	return &CohortQuota{
		Code:        c.Code,
		Label:       c.Label,
		Margin:      c.Margin,
		Summary:     c.Summary,
		ExternalRef: c.ExternalRef,
		Rate:        c.Rate,
		Quantity:    c.Quantity,
		BatchSize:   c.BatchSize,
		Active:      c.Active,
		Threshold:   c.Threshold,
		Visible:     c.Visible,
		Status:      c.Status,
	}
}

func (c *CohortQuota) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCohortQuota starts a cohort quota in status proposed.
func NewCohortQuota(code string, label string) *CohortQuota {
	return &CohortQuota{
		Code:        code,
		Label:       label,
		Margin:      0.0,
		Summary:     "",
		ExternalRef: "",
		Rate:        0.0,
		Quantity:    0,
		BatchSize:   0,
		Active:      false,
		Threshold:   0.0,
		Visible:     false,
		Status:      CohortQuotaStatusProposed,
	}
}

// CohortQuotaRule is a rule a cohort quota must pass. Check returns its problems, or none.
type CohortQuotaRule interface {
	Check(item *CohortQuota) []string
}

type CohortQuotaExternalRefLengthRule struct {
	MaxLength int
}

var _ CohortQuotaRule = (*CohortQuotaExternalRefLengthRule)(nil)

func (c *CohortQuotaExternalRefLengthRule) Check(item *CohortQuota) []string {
	size := len(item.ExternalRef)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortQuotaRequiredCodeRule struct {
	Message string
}

var _ CohortQuotaRule = (*CohortQuotaRequiredCodeRule)(nil)

func (c *CohortQuotaRequiredCodeRule) Check(item *CohortQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortQuotaRateRangeRule struct {
	Min float64
	Max float64
}

var _ CohortQuotaRule = (*CohortQuotaRateRangeRule)(nil)

func (c *CohortQuotaRateRangeRule) Check(item *CohortQuota) []string {
	value := item.Rate
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, c.Max))
	}
	return problems
}

type CohortQuotaRequiredSummaryRule struct {
	Message string
}

var _ CohortQuotaRule = (*CohortQuotaRequiredSummaryRule)(nil)

func (c *CohortQuotaRequiredSummaryRule) Check(item *CohortQuota) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortQuotaLabelLengthRule struct {
	MaxLength int
}

var _ CohortQuotaRule = (*CohortQuotaLabelLengthRule)(nil)

func (c *CohortQuotaLabelLengthRule) Check(item *CohortQuota) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortQuotaCodePrefixRule struct {
	Prefix string
}

var _ CohortQuotaRule = (*CohortQuotaCodePrefixRule)(nil)

func (c *CohortQuotaCodePrefixRule) Check(item *CohortQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// CohortQuotaValidator runs every rule of a cohort quota.
type CohortQuotaValidator struct {
	Rules []CohortQuotaRule
}

func (c *CohortQuotaValidator) Validate(item *CohortQuota) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CohortQuotaValidator) RequireValid(item *CohortQuota) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortQuotaValidator) ValidateAll(items []*CohortQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortQuotaValidator() *CohortQuotaValidator {
	return &CohortQuotaValidator{
		Rules: []CohortQuotaRule{
			&CohortQuotaExternalRefLengthRule{MaxLength: 16},
			&CohortQuotaRequiredCodeRule{Message: "cohort quota needs this field"},
			&CohortQuotaRateRangeRule{Min: 3.1, Max: 2169.9},
			&CohortQuotaRequiredSummaryRule{Message: "cohort quota needs a value"},
			&CohortQuotaLabelLengthRule{MaxLength: 255},
			&CohortQuotaCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// CohortQuotaStore keeps cohort quotas by code.
type CohortQuotaStore interface {
	Find(code string) (*CohortQuota, bool)
	Save(item *CohortQuota)
	Remove(code string) bool
	List() []*CohortQuota
}

// MemoryCohortQuotaStore keeps records in memory, in the order they were first saved.
type MemoryCohortQuotaStore struct {
	Items map[string]*CohortQuota
	Order []string
}

var _ CohortQuotaStore = (*MemoryCohortQuotaStore)(nil)

func (m *MemoryCohortQuotaStore) Find(code string) (*CohortQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortQuotaStore) Save(item *CohortQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortQuotaStore) Remove(code string) bool {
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

func (m *MemoryCohortQuotaStore) List() []*CohortQuota {
	out := []*CohortQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortQuotaStore() CohortQuotaStore {
	return &MemoryCohortQuotaStore{Items: map[string]*CohortQuota{}, Order: []string{}}
}

// CachedCohortQuotaStore serves reads from a short-lived cache in front of another store.
type CachedCohortQuotaStore struct {
	Inner  CohortQuotaStore
	Cache  *cache.TTLCache[*CohortQuota]
	Hits   int
	Misses int
}

var _ CohortQuotaStore = (*CachedCohortQuotaStore)(nil)

func (c *CachedCohortQuotaStore) Find(code string) (*CohortQuota, bool) {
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

func (c *CachedCohortQuotaStore) Save(item *CohortQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortQuotaStore) List() []*CohortQuota {
	return c.Inner.List()
}

func NewCachedCohortQuotaStore(inner CohortQuotaStore, ttl int, clockValue clock.Clock) CohortQuotaStore {
	return &CachedCohortQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortQuota](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortQuotaQuery selects cohort quotas. Empty fields match all.
type CohortQuotaQuery struct {
	Label     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (c *CohortQuotaQuery) Matches(item *CohortQuota) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Margin < c.MinMargin {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortQuotaQuery) Apply(items []*CohortQuota) []*CohortQuota {
	matched := collections.Filter(items, func(candidate *CohortQuota) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortQuotas(store CohortQuotaStore, query *CohortQuotaQuery) []*CohortQuota {
	return query.Apply(store.List())
}

// CohortQuotaModifier is one step of the cohort quota calculation.
type CohortQuotaModifier interface {
	Describe() string
	Adjust(item *CohortQuota, value float64) float64
}

type CapCohortQuotaAdjuster struct {
	Cap float64
}

var _ CohortQuotaModifier = (*CapCohortQuotaAdjuster)(nil)

func (c *CapCohortQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCohortQuotaAdjuster) Adjust(item *CohortQuota, value float64) float64 {
	return min(value, c.Cap)
}

type CohortQuotaRateOffsetAdjuster struct {
	Weight float64
}

var _ CohortQuotaModifier = (*CohortQuotaRateOffsetAdjuster)(nil)

func (c *CohortQuotaRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", c.Weight)
}

func (c *CohortQuotaRateOffsetAdjuster) Adjust(item *CohortQuota, value float64) float64 {
	return value + item.Rate*c.Weight
}

type FlaggedCohortQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CohortQuotaModifier = (*FlaggedCohortQuotaAdjuster)(nil)

func (f *FlaggedCohortQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCohortQuotaAdjuster) Adjust(item *CohortQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingCohortQuotaAdjuster struct {
	Step float64
}

var _ CohortQuotaModifier = (*RoundingCohortQuotaAdjuster)(nil)

func (r *RoundingCohortQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCohortQuotaAdjuster) Adjust(item *CohortQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// CohortQuotaEngine runs the cohort quota steps in order and keeps a trace of each.
type CohortQuotaEngine struct {
	Steps   []CohortQuotaModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CohortQuotaEngine) Compute(item *CohortQuota) float64 {
	current := item.EffectiveTotal()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CohortQuotaEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CohortQuotaEngine) EvaluateAll(items []*CohortQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCohortQuotaEngine(flagsValue *flags.Registry) *CohortQuotaEngine {
	return &CohortQuotaEngine{
		Steps: []CohortQuotaModifier{
			&CapCohortQuotaAdjuster{Cap: 3412.0},
			&CohortQuotaRateOffsetAdjuster{Weight: 1.36},
			&FlaggedCohortQuotaAdjuster{Flags: flagsValue, Flag: "cohort-quota-manual", Percent: 7.9},
			&RoundingCohortQuotaAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 79878.7,
	}
}

// CohortQuotaView how screens and exports show a cohort quota.
type CohortQuotaView struct {
	CodeText     string
	Label        string
	MarginText   string
	Summary      string
	ExternalRef  string
	Rate         string
	QuantityText string
	BatchSize    string
	Active       string
	Threshold    string
	VisibleText  string
	StatusLabel  string
}

func ToCohortQuotaView(item *CohortQuota) *CohortQuotaView {
	return &CohortQuotaView{
		CodeText:     item.Code,
		Label:        item.Label,
		MarginText:   strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Summary:      text.Truncate(item.Summary, 64),
		ExternalRef:  item.ExternalRef,
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		QuantityText: strconv.Itoa(item.Quantity),
		BatchSize:    strconv.Itoa(item.BatchSize),
		Active:       fmt.Sprintf("%v", item.Active),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		VisibleText:  fmt.Sprintf("%v", item.Visible),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCohortQuotaViews(items []*CohortQuota) []*CohortQuotaView {
	views := []*CohortQuotaView{}
	for _, item := range items {
		views = append(views, ToCohortQuotaView(item))
	}
	return views
}

func SumCohortQuotaView(view *CohortQuotaView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return parsedMargin + parsedRate + float64(parsedQuantity), nil
}

// CohortQuotaReport totals of cohort quotas by label.
type CohortQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CohortQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CohortQuotaReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCohortQuotaReport(title string, items []*CohortQuota, clockValue clock.Clock) *CohortQuotaReport {
	groups := collections.GroupBy(items, func(entry *CohortQuota) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CohortQuota) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &CohortQuotaReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// CohortQuotaService moves cohort quotas through their life cycle and keeps a journal of what it did.
type CohortQuotaService struct {
	Store     CohortQuotaStore
	Validator *CohortQuotaValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CohortQuotaEngine
}

func (c *CohortQuotaService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CohortQuotaService) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort quota %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CohortQuotaStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *CohortQuotaService) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort quota %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CohortQuotaStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *CohortQuotaService) Estimate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("cohort quota %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CohortQuotaService) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCohortQuotaService(store CohortQuotaStore, clockValue clock.Clock, flagsValue *flags.Registry) *CohortQuotaService {
	return &CohortQuotaService{
		Store:     store,
		Validator: DefaultCohortQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCohortQuotaEngine(flagsValue),
	}
}

func CohortQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func CohortQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeCohortQuotaCode puts a cohort quota code in its canonical CQ- form.
func NormalizeCohortQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CQ-") {
		return clean
	}
	return fmt.Sprintf("CQ-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyCohortQuota names the band a cohort quota score falls in.
func ClassifyCohortQuota(score float64) string {
	if score < 21.5 {
		return "ok"
	}
	if score < 23.8 {
		return "watch"
	}
	if score < 26.2 {
		return "medium"
	}
	if score < 46.4 {
		return "minimal"
	}
	return "elevated"
}
