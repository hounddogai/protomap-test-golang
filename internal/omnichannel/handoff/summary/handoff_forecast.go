package summary

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// HandoffForecastStatus where a handoff forecast is in its life cycle.
type HandoffForecastStatus string

const (
	HandoffForecastStatusCreated   HandoffForecastStatus = "created"
	HandoffForecastStatusValidated HandoffForecastStatus = "validated"
	HandoffForecastStatusPublished HandoffForecastStatus = "published"
	HandoffForecastStatusRetired   HandoffForecastStatus = "retired"
)

// HandoffForecast is the record of a handoff forecast and its current status.
type HandoffForecast struct {
	Code        string
	Name        string
	PackSize    int
	Limit       int
	Description string
	Budget      float64
	TaxCode     string
	Tags        []string
	UnitPrice   float64
	StoreID     string
	Status      HandoffForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffForecast) IsTerminal() bool {
	switch h.Status {
	case HandoffForecastStatusRetired:
		return true
	}
	return false
}

func (h *HandoffForecast) CanMoveTo(next HandoffForecastStatus) bool {
	switch h.Status {
	case HandoffForecastStatusCreated:
		return next == HandoffForecastStatusValidated || next == HandoffForecastStatusPublished
	case HandoffForecastStatusValidated:
		return next == HandoffForecastStatusPublished || next == HandoffForecastStatusRetired
	case HandoffForecastStatusPublished:
		return next == HandoffForecastStatusRetired
	}
	return false
}

func (h *HandoffForecast) MoveTo(next HandoffForecastStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff forecast %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoffForecast) Label() string {
	return fmt.Sprintf("%v / %v", h.Code, h.Name)
}

func (h *HandoffForecast) HasTag(tag string) bool {
	for _, candidate := range h.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (h *HandoffForecast) ProjectedTotal() float64 {
	return math.Round(float64(h.PackSize)*h.Budget*100) / 100
}

func (h *HandoffForecast) Copy() *HandoffForecast {
	return &HandoffForecast{
		Code:        h.Code,
		Name:        h.Name,
		PackSize:    h.PackSize,
		Limit:       h.Limit,
		Description: h.Description,
		Budget:      h.Budget,
		TaxCode:     h.TaxCode,
		Tags:        h.Tags,
		UnitPrice:   h.UnitPrice,
		StoreID:     h.StoreID,
		Status:      h.Status,
	}
}

func (h *HandoffForecast) GroupKey() string {
	return text.Normalize(h.Name)
}

// NewHandoffForecast starts a handoff forecast in status created.
func NewHandoffForecast(code string, name string) *HandoffForecast {
	return &HandoffForecast{
		Code:        code,
		Name:        name,
		PackSize:    0,
		Limit:       0,
		Description: "",
		Budget:      0.0,
		TaxCode:     "",
		Tags:        []string{},
		UnitPrice:   0.0,
		StoreID:     "",
		Status:      HandoffForecastStatusCreated,
	}
}

// HandoffForecastRule is a rule a handoff forecast must pass. Check returns its problems, or none.
type HandoffForecastRule interface {
	Check(item *HandoffForecast) []string
}

type HandoffForecastRequiredCodeRule struct {
	Message string
}

var _ HandoffForecastRule = (*HandoffForecastRequiredCodeRule)(nil)

func (h *HandoffForecastRequiredCodeRule) Check(item *HandoffForecast) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffForecastLimitRangeRule struct {
	Min int
	Max int
}

var _ HandoffForecastRule = (*HandoffForecastLimitRangeRule)(nil)

func (h *HandoffForecastLimitRangeRule) Check(item *HandoffForecast) []string {
	value := item.Limit
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

type HandoffForecastCodePrefixRule struct {
	Prefix string
}

var _ HandoffForecastRule = (*HandoffForecastCodePrefixRule)(nil)

func (h *HandoffForecastCodePrefixRule) Check(item *HandoffForecast) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

type HandoffForecastNameLengthRule struct {
	MaxLength int
}

var _ HandoffForecastRule = (*HandoffForecastNameLengthRule)(nil)

func (h *HandoffForecastNameLengthRule) Check(item *HandoffForecast) []string {
	size := len(item.Name)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffForecastDescriptionLengthRule struct {
	MaxLength int
}

var _ HandoffForecastRule = (*HandoffForecastDescriptionLengthRule)(nil)

func (h *HandoffForecastDescriptionLengthRule) Check(item *HandoffForecast) []string {
	size := len(item.Description)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffForecastTaxCodeLengthRule struct {
	MaxLength int
}

var _ HandoffForecastRule = (*HandoffForecastTaxCodeLengthRule)(nil)

func (h *HandoffForecastTaxCodeLengthRule) Check(item *HandoffForecast) []string {
	size := len(item.TaxCode)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

// HandoffForecastValidator runs every rule of a handoff forecast.
type HandoffForecastValidator struct {
	Rules []HandoffForecastRule
}

func (h *HandoffForecastValidator) Validate(item *HandoffForecast) []string {
	problems := []string{}
	for _, rule := range h.Rules {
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

func (h *HandoffForecastValidator) RequireValid(item *HandoffForecast) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffForecastValidator) ValidateAll(items []*HandoffForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffForecastValidator() *HandoffForecastValidator {
	return &HandoffForecastValidator{
		Rules: []HandoffForecastRule{
			&HandoffForecastRequiredCodeRule{Message: "handoff forecast needs this field"},
			&HandoffForecastLimitRangeRule{Min: 32, Max: 120},
			&HandoffForecastCodePrefixRule{Prefix: "OPS"},
			&HandoffForecastNameLengthRule{MaxLength: 80},
			&HandoffForecastDescriptionLengthRule{MaxLength: 16},
			&HandoffForecastTaxCodeLengthRule{MaxLength: 255},
		},
	}
}

// HandoffForecastStore keeps handoff forecasts by code.
type HandoffForecastStore interface {
	Find(code string) (*HandoffForecast, bool)
	Save(item *HandoffForecast)
	Remove(code string) bool
	List() []*HandoffForecast
}

// MemoryHandoffForecastStore keeps records in memory, in the order they were first saved.
type MemoryHandoffForecastStore struct {
	Items map[string]*HandoffForecast
	Order []string
}

var _ HandoffForecastStore = (*MemoryHandoffForecastStore)(nil)

func (m *MemoryHandoffForecastStore) Find(code string) (*HandoffForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoffForecastStore) Save(item *HandoffForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoffForecastStore) Remove(code string) bool {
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

func (m *MemoryHandoffForecastStore) List() []*HandoffForecast {
	out := []*HandoffForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoffForecastStore() HandoffForecastStore {
	return &MemoryHandoffForecastStore{Items: map[string]*HandoffForecast{}, Order: []string{}}
}

// CachedHandoffForecastStore serves reads from a short-lived cache in front of another store.
type CachedHandoffForecastStore struct {
	Inner  HandoffForecastStore
	Cache  *cache.TTLCache[*HandoffForecast]
	Hits   int
	Misses int
}

var _ HandoffForecastStore = (*CachedHandoffForecastStore)(nil)

func (c *CachedHandoffForecastStore) Find(code string) (*HandoffForecast, bool) {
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

func (c *CachedHandoffForecastStore) Save(item *HandoffForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoffForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoffForecastStore) List() []*HandoffForecast {
	return c.Inner.List()
}

func NewCachedHandoffForecastStore(inner HandoffForecastStore, ttl int, clockValue clock.Clock) HandoffForecastStore {
	return &CachedHandoffForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoffForecast](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoffForecastQuery selects handoff forecasts. Empty fields match all.
type HandoffForecastQuery struct {
	Name     string
	MinLimit int
	Statuses []string
	Limit    int
}

func (h *HandoffForecastQuery) Matches(item *HandoffForecast) bool {
	if h.Name != "" && text.Normalize(item.Name) != text.Normalize(h.Name) {
		return false
	}
	if item.Limit < h.MinLimit {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoffForecastQuery) Apply(items []*HandoffForecast) []*HandoffForecast {
	matched := collections.Filter(items, func(candidate *HandoffForecast) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoffForecasts(store HandoffForecastStore, query *HandoffForecastQuery) []*HandoffForecast {
	return query.Apply(store.List())
}

// HandoffForecastView how screens and exports show a handoff forecast.
type HandoffForecastView struct {
	Code          string
	Name          string
	PackSize      string
	Limit         string
	Description   string
	BudgetText    string
	TaxCodeText   string
	UnitPriceText string
	StoreID       string
	StatusLabel   string
}

func ToHandoffForecastView(item *HandoffForecast) *HandoffForecastView {
	return &HandoffForecastView{
		Code:          text.Truncate(item.Code, 80),
		Name:          item.Name,
		PackSize:      strconv.Itoa(item.PackSize),
		Limit:         strconv.Itoa(item.Limit),
		Description:   item.Description,
		BudgetText:    strconv.FormatFloat(item.Budget, 'f', 2, 64),
		TaxCodeText:   item.TaxCode,
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StoreID:       item.StoreID,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToHandoffForecastViews(items []*HandoffForecast) []*HandoffForecastView {
	views := []*HandoffForecastView{}
	for _, item := range items {
		views = append(views, ToHandoffForecastView(item))
	}
	return views
}

func SumHandoffForecastView(view *HandoffForecastView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedLimit) + parsedBudget, nil
}

// HandoffForecastService moves handoff forecasts through their life cycle and keeps a journal of what it did.
type HandoffForecastService struct {
	Store     HandoffForecastStore
	Validator *HandoffForecastValidator
	Clock     clock.Clock
	Journal   []string
}

func (h *HandoffForecastService) note(message string) {
	h.Journal = append(h.Journal, fmt.Sprintf("%v %v", h.Clock.Now(), message))
}

func (h *HandoffForecastService) Advance(code string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff forecast %v not found", code)
	}
	if err := h.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(HandoffForecastStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (h *HandoffForecastService) Retire(code string, reason string) error {
	item, ok := h.Store.Find(code)
	if !ok {
		return fmt.Errorf("handoff forecast %v not found", code)
	}
	if item.IsTerminal() {
		h.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(HandoffForecastStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	h.Store.Save(item)
	h.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (h *HandoffForecastService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range h.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := h.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		h.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewHandoffForecastService(store HandoffForecastStore, clockValue clock.Clock) *HandoffForecastService {
	return &HandoffForecastService{
		Store:     store,
		Validator: DefaultHandoffForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeHandoffForecastCode puts a handoff forecast code in its canonical HF- form.
func NormalizeHandoffForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "HF-") {
		return clean
	}
	return fmt.Sprintf("HF-%v", strings.ReplaceAll(clean, " ", "-"))
}

func HandoffForecastWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.22
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
