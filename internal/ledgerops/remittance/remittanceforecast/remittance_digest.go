package remittanceforecast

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RemittanceDigestStatus where a remittance digest is in its life cycle.
type RemittanceDigestStatus string

const (
	RemittanceDigestStatusCreated   RemittanceDigestStatus = "created"
	RemittanceDigestStatusValidated RemittanceDigestStatus = "validated"
	RemittanceDigestStatusPublished RemittanceDigestStatus = "published"
	RemittanceDigestStatusRetired   RemittanceDigestStatus = "retired"
)

// RemittanceDigest is a remittance digest. Its code is unique within a tenant.
type RemittanceDigest struct {
	Code      string
	Label     string
	TaxCode   string
	Active    bool
	Discount  float64
	CreatedAt int
	Currency  string
	Source    string
	PackSize  int
	Status    RemittanceDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceDigest) IsTerminal() bool {
	switch r.Status {
	case RemittanceDigestStatusRetired:
		return true
	}
	return false
}

func (r *RemittanceDigest) CanMoveTo(next RemittanceDigestStatus) bool {
	switch r.Status {
	case RemittanceDigestStatusCreated:
		return next == RemittanceDigestStatusPublished || next == RemittanceDigestStatusRetired
	case RemittanceDigestStatusValidated:
		switch next {
		case RemittanceDigestStatusPublished, RemittanceDigestStatusRetired:
			return true
		}
		return false
	case RemittanceDigestStatusPublished:
		return next == RemittanceDigestStatusRetired
	}
	return false
}

func (r *RemittanceDigest) MoveTo(next RemittanceDigestStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance digest %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.CreatedAt = int(time.Now().Unix())
	return nil
}

func (r *RemittanceDigest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "remittance digest", r.Code)
}

func (r *RemittanceDigest) AdjustedExposure() float64 {
	return math.Round((float64(r.CreatedAt)-float64(r.PackSize))*100) / 100
}

func (r *RemittanceDigest) Copy() *RemittanceDigest {
	return &RemittanceDigest{
		Code:      r.Code,
		Label:     r.Label,
		TaxCode:   r.TaxCode,
		Active:    r.Active,
		Discount:  r.Discount,
		CreatedAt: r.CreatedAt,
		Currency:  r.Currency,
		Source:    r.Source,
		PackSize:  r.PackSize,
		Status:    r.Status,
	}
}

func (r *RemittanceDigest) GroupKey() string {
	return text.Normalize(r.Source)
}

// NewRemittanceDigest starts a remittance digest in status created.
func NewRemittanceDigest(code string, label string) *RemittanceDigest {
	return &RemittanceDigest{
		Code:      code,
		Label:     label,
		TaxCode:   "",
		Active:    false,
		Discount:  0.0,
		CreatedAt: 0,
		Currency:  "",
		Source:    "",
		PackSize:  0,
		Status:    RemittanceDigestStatusCreated,
	}
}

// RemittanceDigestRule is a rule a remittance digest must pass. Check returns its problems, or none.
type RemittanceDigestRule interface {
	Check(item *RemittanceDigest) []string
}

type RemittanceDigestCodePrefixRule struct {
	Prefix string
}

var _ RemittanceDigestRule = (*RemittanceDigestCodePrefixRule)(nil)

func (r *RemittanceDigestCodePrefixRule) Check(item *RemittanceDigest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RemittanceDigestRequiredTaxCodeRule struct {
	Message string
}

var _ RemittanceDigestRule = (*RemittanceDigestRequiredTaxCodeRule)(nil)

func (r *RemittanceDigestRequiredTaxCodeRule) Check(item *RemittanceDigest) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceDigestDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ RemittanceDigestRule = (*RemittanceDigestDiscountRangeRule)(nil)

func (r *RemittanceDigestDiscountRangeRule) Check(item *RemittanceDigest) []string {
	value := item.Discount
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RemittanceDigestActiveGuardRule struct {
	Limit float64
}

var _ RemittanceDigestRule = (*RemittanceDigestActiveGuardRule)(nil)

func (r *RemittanceDigestActiveGuardRule) Check(item *RemittanceDigest) []string {
	if item.Active && item.Discount > r.Limit {
		return []string{fmt.Sprintf("discount %v exceeds %v while active", item.Discount, r.Limit)}
	}
	return []string{}
}

type RemittanceDigestTaxCodeLengthRule struct {
	MaxLength int
}

var _ RemittanceDigestRule = (*RemittanceDigestTaxCodeLengthRule)(nil)

func (r *RemittanceDigestTaxCodeLengthRule) Check(item *RemittanceDigest) []string {
	size := len(item.TaxCode)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RemittanceDigestValidator runs every rule of a remittance digest.
type RemittanceDigestValidator struct {
	Rules []RemittanceDigestRule
}

func (r *RemittanceDigestValidator) Validate(item *RemittanceDigest) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RemittanceDigestValidator) RequireValid(item *RemittanceDigest) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceDigestValidator) ValidateAll(items []*RemittanceDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceDigestValidator() *RemittanceDigestValidator {
	return &RemittanceDigestValidator{
		Rules: []RemittanceDigestRule{
			&RemittanceDigestCodePrefixRule{Prefix: "OPS"},
			&RemittanceDigestRequiredTaxCodeRule{Message: "remittance digest needs this field"},
			&RemittanceDigestDiscountRangeRule{Min: 2.5, Max: 4153.8},
			&RemittanceDigestActiveGuardRule{Limit: 8.9},
			&RemittanceDigestTaxCodeLengthRule{MaxLength: 120},
		},
	}
}

// RemittanceDigestStore keeps remittance digests by code.
type RemittanceDigestStore interface {
	Find(code string) (*RemittanceDigest, bool)
	Save(item *RemittanceDigest)
	Remove(code string) bool
	List() []*RemittanceDigest
}

// MemoryRemittanceDigestStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceDigestStore struct {
	Items map[string]*RemittanceDigest
	Order []string
}

var _ RemittanceDigestStore = (*MemoryRemittanceDigestStore)(nil)

func (m *MemoryRemittanceDigestStore) Find(code string) (*RemittanceDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceDigestStore) Save(item *RemittanceDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceDigestStore) Remove(code string) bool {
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

func (m *MemoryRemittanceDigestStore) List() []*RemittanceDigest {
	out := []*RemittanceDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceDigestStore() RemittanceDigestStore {
	return &MemoryRemittanceDigestStore{Items: map[string]*RemittanceDigest{}, Order: []string{}}
}

// CachedRemittanceDigestStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceDigestStore struct {
	Inner  RemittanceDigestStore
	Cache  *cache.TTLCache[*RemittanceDigest]
	Hits   int
	Misses int
}

var _ RemittanceDigestStore = (*CachedRemittanceDigestStore)(nil)

func (c *CachedRemittanceDigestStore) Find(code string) (*RemittanceDigest, bool) {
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

func (c *CachedRemittanceDigestStore) Save(item *RemittanceDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceDigestStore) List() []*RemittanceDigest {
	return c.Inner.List()
}

func NewCachedRemittanceDigestStore(inner RemittanceDigestStore, ttl int, clockValue clock.Clock) RemittanceDigestStore {
	return &CachedRemittanceDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceDigest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceDigestQuery selects remittance digests. Empty fields match all.
type RemittanceDigestQuery struct {
	Source      string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (r *RemittanceDigestQuery) Matches(item *RemittanceDigest) bool {
	if r.Source != "" && text.Normalize(item.Source) != text.Normalize(r.Source) {
		return false
	}
	if item.Discount < r.MinDiscount {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceDigestQuery) Apply(items []*RemittanceDigest) []*RemittanceDigest {
	matched := collections.Filter(items, func(candidate *RemittanceDigest) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceDigests(store RemittanceDigestStore, query *RemittanceDigestQuery) []*RemittanceDigest {
	return query.Apply(store.List())
}

// RemittanceDigestStep is one step of the remittance digest calculation.
type RemittanceDigestStep interface {
	Describe() string
	Adjust(item *RemittanceDigest, value float64) float64
}

type FlaggedRemittanceDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RemittanceDigestStep = (*FlaggedRemittanceDigestAdjuster)(nil)

func (f *FlaggedRemittanceDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRemittanceDigestAdjuster) Adjust(item *RemittanceDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapRemittanceDigestAdjuster struct {
	Cap float64
}

var _ RemittanceDigestStep = (*CapRemittanceDigestAdjuster)(nil)

func (c *CapRemittanceDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRemittanceDigestAdjuster) Adjust(item *RemittanceDigest, value float64) float64 {
	return min(value, c.Cap)
}

type TieredRemittanceDigestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RemittanceDigestStep = (*TieredRemittanceDigestAdjuster)(nil)

func (trda *TieredRemittanceDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trda.Bounds))
}

func (trda *TieredRemittanceDigestAdjuster) Adjust(item *RemittanceDigest, value float64) float64 {
	for index := range len(trda.Bounds) {
		if value <= trda.Bounds[index] && index < len(trda.Rates) {
			return value * trda.Rates[index]
		}
	}
	return value
}

// RemittanceDigestEngine runs the remittance digest steps in order and keeps a trace of each.
type RemittanceDigestEngine struct {
	Steps   []RemittanceDigestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RemittanceDigestEngine) Run(item *RemittanceDigest) float64 {
	current := item.AdjustedExposure()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RemittanceDigestEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RemittanceDigestEngine) EvaluateAll(items []*RemittanceDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRemittanceDigestEngine(flagsValue *flags.Registry) *RemittanceDigestEngine {
	return &RemittanceDigestEngine{
		Steps: []RemittanceDigestStep{
			&FlaggedRemittanceDigestAdjuster{Flags: flagsValue, Flag: "remittance-digest-tiered", Percent: 1.7},
			&CapRemittanceDigestAdjuster{Cap: 46031.0},
			&TieredRemittanceDigestAdjuster{
				Bounds: []float64{4116.0, 5924.0, 6118.0, 6619.0},
				Rates:  []float64{0.99, 1.1, 0.95, 0.88},
			},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 53885.6,
	}
}

// RemittanceDigestView how screens and exports show a remittance digest.
type RemittanceDigestView struct {
	CodeText      string
	Label         string
	TaxCode       string
	ActiveText    string
	Discount      string
	CreatedAtText string
	Currency      string
	Source        string
	PackSize      string
	StatusLabel   string
}

func ToRemittanceDigestView(item *RemittanceDigest) *RemittanceDigestView {
	return &RemittanceDigestView{
		CodeText:      item.Code,
		Label:         text.Truncate(item.Label, 40),
		TaxCode:       text.Truncate(item.TaxCode, 120),
		ActiveText:    fmt.Sprintf("%v", item.Active),
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		Currency:      item.Currency,
		Source:        item.Source,
		PackSize:      strconv.Itoa(item.PackSize),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRemittanceDigestViews(items []*RemittanceDigest) []*RemittanceDigestView {
	views := []*RemittanceDigestView{}
	for _, item := range items {
		views = append(views, ToRemittanceDigestView(item))
	}
	return views
}

func SumRemittanceDigestView(view *RemittanceDigestView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return parsedDiscount + float64(parsedCreatedAt) + float64(parsedPackSize), nil
}

// RemittanceDigestReport totals of remittance digests by source.
type RemittanceDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RemittanceDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RemittanceDigestReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRemittanceDigestReport(title string, items []*RemittanceDigest, clockValue clock.Clock) *RemittanceDigestReport {
	groups := collections.GroupBy(items, func(entry *RemittanceDigest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RemittanceDigest) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &RemittanceDigestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RemittanceDigestService moves remittance digests through their life cycle and keeps a journal of what it
// did.
type RemittanceDigestService struct {
	Store     RemittanceDigestStore
	Validator *RemittanceDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RemittanceDigestEngine
}

func (r *RemittanceDigestService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RemittanceDigestService) Open(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance digest %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RemittanceDigestStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *RemittanceDigestService) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance digest %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RemittanceDigestStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *RemittanceDigestService) Quote(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("remittance digest %v not found", code)
	}
	result := r.Engine.Run(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RemittanceDigestService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRemittanceDigestService(store RemittanceDigestStore, clockValue clock.Clock, flagsValue *flags.Registry) *RemittanceDigestService {
	return &RemittanceDigestService{
		Store:     store,
		Validator: DefaultRemittanceDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRemittanceDigestEngine(flagsValue),
	}
}

// ClassifyRemittanceDigest names the band a remittance digest score falls in.
func ClassifyRemittanceDigest(score float64) string {
	if score < 5.5 {
		return "medium"
	}
	if score < 88.8 {
		return "high"
	}
	if score < 88.9 {
		return "critical"
	}
	if score < 97.3 {
		return "minimal"
	}
	return "low"
}

// RemittanceDigestBudgetFit counts how many amounts fit in a budget of 60614.0, in order.
func RemittanceDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 60614.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeRemittanceDigestCode puts a remittance digest code in its canonical RD- form.
func NormalizeRemittanceDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RD-") {
		return clean
	}
	return fmt.Sprintf("RD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RemittanceDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
