package tiertemplate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalSellerTierTemplateStatus where a regional seller tier template is in its life cycle.
type RegionalSellerTierTemplateStatus string

const (
	RegionalSellerTierTemplateStatusProposed  RegionalSellerTierTemplateStatus = "proposed"
	RegionalSellerTierTemplateStatusApproved  RegionalSellerTierTemplateStatus = "approved"
	RegionalSellerTierTemplateStatusRejected  RegionalSellerTierTemplateStatus = "rejected"
	RegionalSellerTierTemplateStatusWithdrawn RegionalSellerTierTemplateStatus = "withdrawn"
)

// RegionalSellerTierTemplate is one regional seller tier template, with what the planners need to act on it.
type RegionalSellerTierTemplate struct {
	Code     string
	Name     string
	Source   string
	EndsAt   int
	Checksum string
	Weight   float64
	Summary  string
	Status   RegionalSellerTierTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalSellerTierTemplate) IsTerminal() bool {
	switch r.Status {
	case RegionalSellerTierTemplateStatusWithdrawn:
		return true
	}
	return false
}

func (r *RegionalSellerTierTemplate) CanMoveTo(next RegionalSellerTierTemplateStatus) bool {
	switch r.Status {
	case RegionalSellerTierTemplateStatusProposed:
		return next == RegionalSellerTierTemplateStatusApproved || next == RegionalSellerTierTemplateStatusWithdrawn
	case RegionalSellerTierTemplateStatusApproved:
		switch next {
		case RegionalSellerTierTemplateStatusRejected, RegionalSellerTierTemplateStatusWithdrawn:
			return true
		}
		return false
	case RegionalSellerTierTemplateStatusRejected:
		return next == RegionalSellerTierTemplateStatusWithdrawn
	}
	return false
}

func (r *RegionalSellerTierTemplate) MoveTo(next RegionalSellerTierTemplateStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional seller tier template %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.EndsAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalSellerTierTemplate) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Name)
}

func (r *RegionalSellerTierTemplate) AdjustedExposure() float64 {
	return math.Round(r.Weight*float64(r.EndsAt)*100) / 100
}

func (r *RegionalSellerTierTemplate) Copy() *RegionalSellerTierTemplate {
	return &RegionalSellerTierTemplate{
		Code:     r.Code,
		Name:     r.Name,
		Source:   r.Source,
		EndsAt:   r.EndsAt,
		Checksum: r.Checksum,
		Weight:   r.Weight,
		Summary:  r.Summary,
		Status:   r.Status,
	}
}

func (r *RegionalSellerTierTemplate) GroupKey() string {
	return text.Normalize(r.Source)
}

// NewRegionalSellerTierTemplate starts a regional seller tier template in status proposed.
func NewRegionalSellerTierTemplate(code string, name string) *RegionalSellerTierTemplate {
	return &RegionalSellerTierTemplate{
		Code:     code,
		Name:     name,
		Source:   "",
		EndsAt:   0,
		Checksum: "",
		Weight:   0.0,
		Summary:  "",
		Status:   RegionalSellerTierTemplateStatusProposed,
	}
}

// RegionalSellerTierTemplateRule is a rule a regional seller tier template must pass. Check returns its
// problems, or none.
type RegionalSellerTierTemplateRule interface {
	Check(item *RegionalSellerTierTemplate) []string
}

type RegionalSellerTierTemplateWeightRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalSellerTierTemplateRule = (*RegionalSellerTierTemplateWeightRangeRule)(nil)

func (r *RegionalSellerTierTemplateWeightRangeRule) Check(item *RegionalSellerTierTemplate) []string {
	value := item.Weight
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, r.Max))
	}
	return problems
}

type RegionalSellerTierTemplateRequiredChecksumRule struct {
	Message string
}

var _ RegionalSellerTierTemplateRule = (*RegionalSellerTierTemplateRequiredChecksumRule)(nil)

func (r *RegionalSellerTierTemplateRequiredChecksumRule) Check(item *RegionalSellerTierTemplate) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalSellerTierTemplateCodePrefixRule struct {
	Prefix string
}

var _ RegionalSellerTierTemplateRule = (*RegionalSellerTierTemplateCodePrefixRule)(nil)

func (r *RegionalSellerTierTemplateCodePrefixRule) Check(item *RegionalSellerTierTemplate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// RegionalSellerTierTemplateValidator runs every rule of a regional seller tier template.
type RegionalSellerTierTemplateValidator struct {
	Rules []RegionalSellerTierTemplateRule
}

func (r *RegionalSellerTierTemplateValidator) Validate(item *RegionalSellerTierTemplate) []string {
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

func (r *RegionalSellerTierTemplateValidator) RequireValid(item *RegionalSellerTierTemplate) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalSellerTierTemplateValidator) ValidateAll(items []*RegionalSellerTierTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalSellerTierTemplateValidator() *RegionalSellerTierTemplateValidator {
	return &RegionalSellerTierTemplateValidator{
		Rules: []RegionalSellerTierTemplateRule{
			&RegionalSellerTierTemplateWeightRangeRule{Min: 2.3, Max: 4308.5},
			&RegionalSellerTierTemplateRequiredChecksumRule{
				Message: "regional seller tier template needs this field",
			},
			&RegionalSellerTierTemplateCodePrefixRule{Prefix: "REF"},
		},
	}
}

// RegionalSellerTierTemplateStore keeps regional seller tier templates by code.
type RegionalSellerTierTemplateStore interface {
	Find(code string) (*RegionalSellerTierTemplate, bool)
	Save(item *RegionalSellerTierTemplate)
	Remove(code string) bool
	List() []*RegionalSellerTierTemplate
}

// MemoryRegionalSellerTierTemplateStore keeps records in memory, in the order they were first saved.
type MemoryRegionalSellerTierTemplateStore struct {
	Items map[string]*RegionalSellerTierTemplate
	Order []string
}

var _ RegionalSellerTierTemplateStore = (*MemoryRegionalSellerTierTemplateStore)(nil)

func (m *MemoryRegionalSellerTierTemplateStore) Find(code string) (*RegionalSellerTierTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalSellerTierTemplateStore) Save(item *RegionalSellerTierTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalSellerTierTemplateStore) Remove(code string) bool {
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

func (m *MemoryRegionalSellerTierTemplateStore) List() []*RegionalSellerTierTemplate {
	out := []*RegionalSellerTierTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalSellerTierTemplateStore() RegionalSellerTierTemplateStore {
	return &MemoryRegionalSellerTierTemplateStore{
		Items: map[string]*RegionalSellerTierTemplate{},
		Order: []string{},
	}
}

// CachedRegionalSellerTierTemplateStore serves reads from a short-lived cache in front of another store.
type CachedRegionalSellerTierTemplateStore struct {
	Inner  RegionalSellerTierTemplateStore
	Cache  *cache.TTLCache[*RegionalSellerTierTemplate]
	Hits   int
	Misses int
}

var _ RegionalSellerTierTemplateStore = (*CachedRegionalSellerTierTemplateStore)(nil)

func (c *CachedRegionalSellerTierTemplateStore) Find(code string) (*RegionalSellerTierTemplate, bool) {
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

func (c *CachedRegionalSellerTierTemplateStore) Save(item *RegionalSellerTierTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalSellerTierTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalSellerTierTemplateStore) List() []*RegionalSellerTierTemplate {
	return c.Inner.List()
}

func NewCachedRegionalSellerTierTemplateStore(inner RegionalSellerTierTemplateStore, ttl int, clockValue clock.Clock) RegionalSellerTierTemplateStore {
	return &CachedRegionalSellerTierTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalSellerTierTemplate](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalSellerTierTemplateQuery selects regional seller tier templates. Empty fields match all.
type RegionalSellerTierTemplateQuery struct {
	Source    string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (r *RegionalSellerTierTemplateQuery) Matches(item *RegionalSellerTierTemplate) bool {
	if r.Source != "" && text.Normalize(item.Source) != text.Normalize(r.Source) {
		return false
	}
	if item.Weight < r.MinWeight {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalSellerTierTemplateQuery) Apply(items []*RegionalSellerTierTemplate) []*RegionalSellerTierTemplate {
	matched := collections.Filter(items, func(candidate *RegionalSellerTierTemplate) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalSellerTierTemplates(store RegionalSellerTierTemplateStore, query *RegionalSellerTierTemplateQuery) []*RegionalSellerTierTemplate {
	return query.Apply(store.List())
}

// RegionalSellerTierTemplateView how screens and exports show a regional seller tier template.
type RegionalSellerTierTemplateView struct {
	CodeText    string
	Name        string
	SourceText  string
	EndsAt      string
	Checksum    string
	WeightText  string
	SummaryText string
	StatusLabel string
}

func ToRegionalSellerTierTemplateView(item *RegionalSellerTierTemplate) *RegionalSellerTierTemplateView {
	return &RegionalSellerTierTemplateView{
		CodeText:    item.Code,
		Name:        item.Name,
		SourceText:  text.Truncate(item.Source, 40),
		EndsAt:      strconv.Itoa(item.EndsAt),
		Checksum:    item.Checksum,
		WeightText:  strconv.FormatFloat(item.Weight, 'f', 2, 64),
		SummaryText: item.Summary,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalSellerTierTemplateViews(items []*RegionalSellerTierTemplate) []*RegionalSellerTierTemplateView {
	views := []*RegionalSellerTierTemplateView{}
	for _, item := range items {
		views = append(views, ToRegionalSellerTierTemplateView(item))
	}
	return views
}

func SumRegionalSellerTierTemplateView(view *RegionalSellerTierTemplateView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return float64(parsedEndsAt) + parsedWeight, nil
}

// RegionalSellerTierTemplateWorkflow moves regional seller tier templates through their life cycle and keeps
// a journal of what it did.
type RegionalSellerTierTemplateWorkflow struct {
	Store     RegionalSellerTierTemplateStore
	Validator *RegionalSellerTierTemplateValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RegionalSellerTierTemplateWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalSellerTierTemplateWorkflow) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional seller tier template %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalSellerTierTemplateStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *RegionalSellerTierTemplateWorkflow) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional seller tier template %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalSellerTierTemplateStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *RegionalSellerTierTemplateWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewRegionalSellerTierTemplateWorkflow(store RegionalSellerTierTemplateStore, clockValue clock.Clock) *RegionalSellerTierTemplateWorkflow {
	return &RegionalSellerTierTemplateWorkflow{
		Store:     store,
		Validator: DefaultRegionalSellerTierTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeRegionalSellerTierTemplateCode puts a regional seller tier template code in its canonical RSTT-
// form.
func NormalizeRegionalSellerTierTemplateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RSTT-") {
		return clean
	}
	return fmt.Sprintf("RSTT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyRegionalSellerTierTemplate names the band a regional seller tier template score falls in.
func ClassifyRegionalSellerTierTemplate(score float64) string {
	if score < 17.6 {
		return "ok"
	}
	if score < 31.5 {
		return "minimal"
	}
	return "medium"
}
