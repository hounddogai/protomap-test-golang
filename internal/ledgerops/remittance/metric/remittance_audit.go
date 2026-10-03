package metric

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RemittanceAuditStatus where a remittance audit is in its life cycle.
type RemittanceAuditStatus string

const (
	RemittanceAuditStatusCreated   RemittanceAuditStatus = "created"
	RemittanceAuditStatusValidated RemittanceAuditStatus = "validated"
	RemittanceAuditStatusPublished RemittanceAuditStatus = "published"
	RemittanceAuditStatusRetired   RemittanceAuditStatus = "retired"
)

// RemittanceAudit is a remittance audit. Its code is unique within a tenant.
type RemittanceAudit struct {
	Code      string
	Name      string
	Title     string
	Maximum   float64
	Summary   string
	Revision  int
	ShelfCode string
	Priority  int
	Phone     string
	Country   string
	Status    RemittanceAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceAudit) IsTerminal() bool {
	switch r.Status {
	case RemittanceAuditStatusRetired:
		return true
	}
	return false
}

func (r *RemittanceAudit) CanMoveTo(next RemittanceAuditStatus) bool {
	switch r.Status {
	case RemittanceAuditStatusCreated:
		switch next {
		case RemittanceAuditStatusValidated, RemittanceAuditStatusRetired:
			return true
		}
		return false
	case RemittanceAuditStatusValidated:
		switch next {
		case RemittanceAuditStatusPublished, RemittanceAuditStatusRetired:
			return true
		}
		return false
	case RemittanceAuditStatusPublished:
		return next == RemittanceAuditStatusRetired
	}
	return false
}

func (r *RemittanceAudit) MoveTo(next RemittanceAuditStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance audit %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Revision += 1
	return nil
}

func (r *RemittanceAudit) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *RemittanceAudit) WeightedExposure() float64 {
	return math.Round((float64(r.Priority)+r.Maximum)*100) / 100
}

func (r *RemittanceAudit) Copy() *RemittanceAudit {
	return &RemittanceAudit{
		Code:      r.Code,
		Name:      r.Name,
		Title:     r.Title,
		Maximum:   r.Maximum,
		Summary:   r.Summary,
		Revision:  r.Revision,
		ShelfCode: r.ShelfCode,
		Priority:  r.Priority,
		Phone:     r.Phone,
		Country:   r.Country,
		Status:    r.Status,
	}
}

func (r *RemittanceAudit) GroupKey() string {
	return text.Normalize(r.Country)
}

// NewRemittanceAudit starts a remittance audit in status created.
func NewRemittanceAudit(code string, name string) *RemittanceAudit {
	return &RemittanceAudit{
		Code:      code,
		Name:      name,
		Title:     "",
		Maximum:   0.0,
		Summary:   "",
		Revision:  0,
		ShelfCode: "",
		Priority:  0,
		Phone:     "",
		Country:   "",
		Status:    RemittanceAuditStatusCreated,
	}
}

// RemittanceAuditRule is a rule a remittance audit must pass. Check returns its problems, or none.
type RemittanceAuditRule interface {
	Check(item *RemittanceAudit) []string
}

type RemittanceAuditRequiredTitleRule struct {
	Message string
}

var _ RemittanceAuditRule = (*RemittanceAuditRequiredTitleRule)(nil)

func (r *RemittanceAuditRequiredTitleRule) Check(item *RemittanceAudit) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceAuditRequiredCodeRule struct {
	Message string
}

var _ RemittanceAuditRule = (*RemittanceAuditRequiredCodeRule)(nil)

func (r *RemittanceAuditRequiredCodeRule) Check(item *RemittanceAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceAuditRevisionRangeRule struct {
	Min int
	Max int
}

var _ RemittanceAuditRule = (*RemittanceAuditRevisionRangeRule)(nil)

func (r *RemittanceAuditRevisionRangeRule) Check(item *RemittanceAudit) []string {
	value := item.Revision
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RemittanceAuditRequiredSummaryRule struct {
	Message string
}

var _ RemittanceAuditRule = (*RemittanceAuditRequiredSummaryRule)(nil)

func (r *RemittanceAuditRequiredSummaryRule) Check(item *RemittanceAudit) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RemittanceAuditValidator runs every rule of a remittance audit.
type RemittanceAuditValidator struct {
	Rules []RemittanceAuditRule
}

func (r *RemittanceAuditValidator) Validate(item *RemittanceAudit) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RemittanceAuditValidator) RequireValid(item *RemittanceAudit) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceAuditValidator) ValidateAll(items []*RemittanceAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceAuditValidator() *RemittanceAuditValidator {
	return &RemittanceAuditValidator{
		Rules: []RemittanceAuditRule{
			&RemittanceAuditRequiredTitleRule{Message: "remittance audit needs an entry"},
			&RemittanceAuditRequiredCodeRule{Message: "remittance audit needs a value"},
			&RemittanceAuditRevisionRangeRule{Min: 16, Max: 64},
			&RemittanceAuditRequiredSummaryRule{Message: "remittance audit needs a value"},
		},
	}
}

// RemittanceAuditStore keeps remittance audits by code.
type RemittanceAuditStore interface {
	Find(code string) (*RemittanceAudit, bool)
	Save(item *RemittanceAudit)
	Remove(code string) bool
	List() []*RemittanceAudit
}

// MemoryRemittanceAuditStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceAuditStore struct {
	Items map[string]*RemittanceAudit
	Order []string
}

var _ RemittanceAuditStore = (*MemoryRemittanceAuditStore)(nil)

func (m *MemoryRemittanceAuditStore) Find(code string) (*RemittanceAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceAuditStore) Save(item *RemittanceAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceAuditStore) Remove(code string) bool {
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

func (m *MemoryRemittanceAuditStore) List() []*RemittanceAudit {
	out := []*RemittanceAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceAuditStore() RemittanceAuditStore {
	return &MemoryRemittanceAuditStore{Items: map[string]*RemittanceAudit{}, Order: []string{}}
}

// CachedRemittanceAuditStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceAuditStore struct {
	Inner  RemittanceAuditStore
	Cache  *cache.TTLCache[*RemittanceAudit]
	Hits   int
	Misses int
}

var _ RemittanceAuditStore = (*CachedRemittanceAuditStore)(nil)

func (c *CachedRemittanceAuditStore) Find(code string) (*RemittanceAudit, bool) {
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

func (c *CachedRemittanceAuditStore) Save(item *RemittanceAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceAuditStore) List() []*RemittanceAudit {
	return c.Inner.List()
}

func NewCachedRemittanceAuditStore(inner RemittanceAuditStore, ttl int, clockValue clock.Clock) RemittanceAuditStore {
	return &CachedRemittanceAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceAudit](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceAuditQuery selects remittance audits. Empty fields match all.
type RemittanceAuditQuery struct {
	Country     string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (r *RemittanceAuditQuery) Matches(item *RemittanceAudit) bool {
	if r.Country != "" && text.Normalize(item.Country) != text.Normalize(r.Country) {
		return false
	}
	if item.Priority < r.MinPriority {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceAuditQuery) Apply(items []*RemittanceAudit) []*RemittanceAudit {
	matched := collections.Filter(items, func(candidate *RemittanceAudit) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceAudits(store RemittanceAuditStore, query *RemittanceAuditQuery) []*RemittanceAudit {
	return query.Apply(store.List())
}

// RemittanceAuditStep is one step of the remittance audit calculation.
type RemittanceAuditStep interface {
	Describe() string
	Adjust(item *RemittanceAudit, value float64) float64
}

type PercentRemittanceAuditAdjuster struct {
	Percent float64
}

var _ RemittanceAuditStep = (*PercentRemittanceAuditAdjuster)(nil)

func (p *PercentRemittanceAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRemittanceAuditAdjuster) Adjust(item *RemittanceAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CountryRemittanceAuditAdjuster struct {
	Factors map[string]float64
}

var _ RemittanceAuditStep = (*CountryRemittanceAuditAdjuster)(nil)

func (c *CountryRemittanceAuditAdjuster) Describe() string {
	return "by country"
}

func (c *CountryRemittanceAuditAdjuster) Adjust(item *RemittanceAudit, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapRemittanceAuditAdjuster struct {
	Cap float64
}

var _ RemittanceAuditStep = (*CapRemittanceAuditAdjuster)(nil)

func (c *CapRemittanceAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRemittanceAuditAdjuster) Adjust(item *RemittanceAudit, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedRemittanceAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RemittanceAuditStep = (*FlaggedRemittanceAuditAdjuster)(nil)

func (f *FlaggedRemittanceAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRemittanceAuditAdjuster) Adjust(item *RemittanceAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RemittanceAuditPriorityOffsetAdjuster struct {
	Weight float64
}

var _ RemittanceAuditStep = (*RemittanceAuditPriorityOffsetAdjuster)(nil)

func (r *RemittanceAuditPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", r.Weight)
}

func (r *RemittanceAuditPriorityOffsetAdjuster) Adjust(item *RemittanceAudit, value float64) float64 {
	return value + float64(item.Priority)*r.Weight
}

type MinimumRemittanceAuditAdjuster struct {
	Minimum float64
}

var _ RemittanceAuditStep = (*MinimumRemittanceAuditAdjuster)(nil)

func (m *MinimumRemittanceAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRemittanceAuditAdjuster) Adjust(item *RemittanceAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// RemittanceAuditEngine runs the remittance audit steps in order and keeps a trace of each.
type RemittanceAuditEngine struct {
	Steps   []RemittanceAuditStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RemittanceAuditEngine) Price(item *RemittanceAudit) float64 {
	current := item.WeightedExposure()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RemittanceAuditEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RemittanceAuditEngine) EvaluateAll(items []*RemittanceAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRemittanceAuditEngine(flagsValue *flags.Registry) *RemittanceAuditEngine {
	return &RemittanceAuditEngine{
		Steps: []RemittanceAuditStep{
			&PercentRemittanceAuditAdjuster{Percent: -1.2},
			&CountryRemittanceAuditAdjuster{Factors: map[string]float64{"east": 1.2}},
			&CapRemittanceAuditAdjuster{Cap: 49324.0},
			&FlaggedRemittanceAuditAdjuster{Flags: flagsValue, Flag: "remittance-audit-seasonal", Percent: -4.3},
			&RemittanceAuditPriorityOffsetAdjuster{Weight: 0.37},
			&MinimumRemittanceAuditAdjuster{Minimum: 44.2},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 4581.3,
	}
}

// RemittanceAuditView how screens and exports show a remittance audit.
type RemittanceAuditView struct {
	CodeText    string
	NameText    string
	TitleText   string
	Maximum     string
	Summary     string
	Revision    string
	ShelfCode   string
	Priority    string
	PhoneText   string
	Country     string
	StatusLabel string
}

func ToRemittanceAuditView(item *RemittanceAudit) *RemittanceAuditView {
	return &RemittanceAuditView{
		CodeText:    item.Code,
		NameText:    text.Truncate(item.Name, 80),
		TitleText:   text.Truncate(item.Title, 80),
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Summary:     item.Summary,
		Revision:    strconv.Itoa(item.Revision),
		ShelfCode:   item.ShelfCode,
		Priority:    strconv.Itoa(item.Priority),
		PhoneText:   text.Truncate(item.Phone, 64),
		Country:     item.Country,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRemittanceAuditViews(items []*RemittanceAudit) []*RemittanceAuditView {
	views := []*RemittanceAuditView{}
	for _, item := range items {
		views = append(views, ToRemittanceAuditView(item))
	}
	return views
}

func SumRemittanceAuditView(view *RemittanceAuditView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return parsedMaximum + float64(parsedRevision) + float64(parsedPriority), nil
}

// RemittanceAuditWorkflow moves remittance audits through their life cycle and keeps a journal of what it
// did.
type RemittanceAuditWorkflow struct {
	Store     RemittanceAuditStore
	Validator *RemittanceAuditValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RemittanceAuditEngine
}

func (r *RemittanceAuditWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RemittanceAuditWorkflow) Open(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance audit %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RemittanceAuditStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *RemittanceAuditWorkflow) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance audit %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RemittanceAuditStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *RemittanceAuditWorkflow) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("remittance audit %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RemittanceAuditWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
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

func NewRemittanceAuditWorkflow(store RemittanceAuditStore, clockValue clock.Clock, flagsValue *flags.Registry) *RemittanceAuditWorkflow {
	return &RemittanceAuditWorkflow{
		Store:     store,
		Validator: DefaultRemittanceAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRemittanceAuditEngine(flagsValue),
	}
}

// RemittanceAuditBudgetFit counts how many amounts fit in a budget of 66149.0, in order.
func RemittanceAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 66149.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RemittanceAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
