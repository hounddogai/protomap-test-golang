package metric

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CurbsideAllocationStatus where a curbside allocation is in its life cycle.
type CurbsideAllocationStatus string

const (
	CurbsideAllocationStatusIdle     CurbsideAllocationStatus = "idle"
	CurbsideAllocationStatusWarming  CurbsideAllocationStatus = "warming"
	CurbsideAllocationStatusReady    CurbsideAllocationStatus = "ready"
	CurbsideAllocationStatusDraining CurbsideAllocationStatus = "draining"
	CurbsideAllocationStatusStopped  CurbsideAllocationStatus = "stopped"
)

// CurbsideAllocation is a curbside allocation. Its code is unique within a tenant.
type CurbsideAllocation struct {
	Code       string
	Label      string
	Discount   float64
	Version    int
	BatchSize  int
	Attributes map[string]string
	Title      string
	ListPrice  float64
	Maximum    float64
	Status     CurbsideAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideAllocation) IsTerminal() bool {
	switch c.Status {
	case CurbsideAllocationStatusStopped:
		return true
	}
	return false
}

func (c *CurbsideAllocation) CanMoveTo(next CurbsideAllocationStatus) bool {
	switch c.Status {
	case CurbsideAllocationStatusIdle:
		return next == CurbsideAllocationStatusDraining || next == CurbsideAllocationStatusStopped
	case CurbsideAllocationStatusWarming:
		switch next {
		case CurbsideAllocationStatusDraining, CurbsideAllocationStatusStopped:
			return true
		}
		return false
	case CurbsideAllocationStatusReady:
		return next == CurbsideAllocationStatusStopped
	case CurbsideAllocationStatusDraining:
		return next == CurbsideAllocationStatusStopped
	}
	return false
}

func (c *CurbsideAllocation) MoveTo(next CurbsideAllocationStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside allocation %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Version += 1
	return nil
}

func (c *CurbsideAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CurbsideAllocation) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *CurbsideAllocation) EffectiveExposure() float64 {
	return math.Round((float64(c.BatchSize)+c.ListPrice)*100) / 100
}

func (c *CurbsideAllocation) Copy() *CurbsideAllocation {
	return &CurbsideAllocation{
		Code:       c.Code,
		Label:      c.Label,
		Discount:   c.Discount,
		Version:    c.Version,
		BatchSize:  c.BatchSize,
		Attributes: c.Attributes,
		Title:      c.Title,
		ListPrice:  c.ListPrice,
		Maximum:    c.Maximum,
		Status:     c.Status,
	}
}

func (c *CurbsideAllocation) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCurbsideAllocation starts a curbside allocation in status idle.
func NewCurbsideAllocation(code string, label string) *CurbsideAllocation {
	return &CurbsideAllocation{
		Code:       code,
		Label:      label,
		Discount:   0.0,
		Version:    0,
		BatchSize:  0,
		Attributes: map[string]string{},
		Title:      "",
		ListPrice:  0.0,
		Maximum:    0.0,
		Status:     CurbsideAllocationStatusIdle,
	}
}

// CurbsideAllocationRule is a rule a curbside allocation must pass. Check returns its problems, or none.
type CurbsideAllocationRule interface {
	Check(item *CurbsideAllocation) []string
}

type CurbsideAllocationBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ CurbsideAllocationRule = (*CurbsideAllocationBatchSizeRangeRule)(nil)

func (c *CurbsideAllocationBatchSizeRangeRule) Check(item *CurbsideAllocation) []string {
	value := item.BatchSize
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, c.Max))
	}
	return problems
}

type CurbsideAllocationVersionRangeRule struct {
	Min int
	Max int
}

var _ CurbsideAllocationRule = (*CurbsideAllocationVersionRangeRule)(nil)

func (c *CurbsideAllocationVersionRangeRule) Check(item *CurbsideAllocation) []string {
	value := item.Version
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CurbsideAllocationAllowedCodeRule struct {
	Allowed []string
}

var _ CurbsideAllocationRule = (*CurbsideAllocationAllowedCodeRule)(nil)

func (c *CurbsideAllocationAllowedCodeRule) Check(item *CurbsideAllocation) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

type CurbsideAllocationTitleLengthRule struct {
	MaxLength int
}

var _ CurbsideAllocationRule = (*CurbsideAllocationTitleLengthRule)(nil)

func (c *CurbsideAllocationTitleLengthRule) Check(item *CurbsideAllocation) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CurbsideAllocationCodeLengthRule struct {
	MaxLength int
}

var _ CurbsideAllocationRule = (*CurbsideAllocationCodeLengthRule)(nil)

func (c *CurbsideAllocationCodeLengthRule) Check(item *CurbsideAllocation) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CurbsideAllocationValidator runs every rule of a curbside allocation.
type CurbsideAllocationValidator struct {
	Rules []CurbsideAllocationRule
}

func (c *CurbsideAllocationValidator) Validate(item *CurbsideAllocation) []string {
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

func (c *CurbsideAllocationValidator) RequireValid(item *CurbsideAllocation) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CurbsideAllocationValidator) ValidateAll(items []*CurbsideAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCurbsideAllocationValidator() *CurbsideAllocationValidator {
	return &CurbsideAllocationValidator{
		Rules: []CurbsideAllocationRule{
			&CurbsideAllocationBatchSizeRangeRule{Min: 16, Max: 120},
			&CurbsideAllocationVersionRangeRule{Min: 3600, Max: 86400},
			&CurbsideAllocationAllowedCodeRule{Allowed: []string{"capped", "default", "capped"}},
			&CurbsideAllocationTitleLengthRule{MaxLength: 120},
			&CurbsideAllocationCodeLengthRule{MaxLength: 120},
		},
	}
}

// CurbsideAllocationFactor is one step of the curbside allocation calculation.
type CurbsideAllocationFactor interface {
	Describe() string
	Adjust(item *CurbsideAllocation, value float64) float64
}

type RoundingCurbsideAllocationAdjuster struct {
	Step float64
}

var _ CurbsideAllocationFactor = (*RoundingCurbsideAllocationAdjuster)(nil)

func (r *RoundingCurbsideAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCurbsideAllocationAdjuster) Adjust(item *CurbsideAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CurbsideAllocationBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ CurbsideAllocationFactor = (*CurbsideAllocationBatchSizeOffsetAdjuster)(nil)

func (c *CurbsideAllocationBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", c.Weight)
}

func (c *CurbsideAllocationBatchSizeOffsetAdjuster) Adjust(item *CurbsideAllocation, value float64) float64 {
	return value + float64(item.BatchSize)*c.Weight
}

type CapCurbsideAllocationAdjuster struct {
	Cap float64
}

var _ CurbsideAllocationFactor = (*CapCurbsideAllocationAdjuster)(nil)

func (c *CapCurbsideAllocationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCurbsideAllocationAdjuster) Adjust(item *CurbsideAllocation, value float64) float64 {
	return min(value, c.Cap)
}

type PercentCurbsideAllocationAdjuster struct {
	Percent float64
}

var _ CurbsideAllocationFactor = (*PercentCurbsideAllocationAdjuster)(nil)

func (p *PercentCurbsideAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCurbsideAllocationAdjuster) Adjust(item *CurbsideAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// CurbsideAllocationEngine runs the curbside allocation steps in order and keeps a trace of each.
type CurbsideAllocationEngine struct {
	Steps   []CurbsideAllocationFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CurbsideAllocationEngine) Evaluate(item *CurbsideAllocation) float64 {
	current := item.EffectiveExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CurbsideAllocationEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CurbsideAllocationEngine) EvaluateAll(items []*CurbsideAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCurbsideAllocationEngine() *CurbsideAllocationEngine {
	return &CurbsideAllocationEngine{
		Steps: []CurbsideAllocationFactor{
			&RoundingCurbsideAllocationAdjuster{Step: 0.5},
			&CurbsideAllocationBatchSizeOffsetAdjuster{Weight: 1.61},
			&CapCurbsideAllocationAdjuster{Cap: 12225.0},
			&PercentCurbsideAllocationAdjuster{Percent: 2.8},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 88090.1,
	}
}

// CurbsideAllocationView how screens and exports show a curbside allocation.
type CurbsideAllocationView struct {
	Code          string
	LabelText     string
	Discount      string
	VersionText   string
	BatchSizeText string
	TitleText     string
	ListPrice     string
	Maximum       string
	StatusLabel   string
}

func ToCurbsideAllocationView(item *CurbsideAllocation) *CurbsideAllocationView {
	return &CurbsideAllocationView{
		Code:          item.Code,
		LabelText:     item.Label,
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		VersionText:   strconv.Itoa(item.Version),
		BatchSizeText: strconv.Itoa(item.BatchSize),
		TitleText:     item.Title,
		ListPrice:     strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Maximum:       strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideAllocationViews(items []*CurbsideAllocation) []*CurbsideAllocationView {
	views := []*CurbsideAllocationView{}
	for _, item := range items {
		views = append(views, ToCurbsideAllocationView(item))
	}
	return views
}

func SumCurbsideAllocationView(view *CurbsideAllocationView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return parsedDiscount + float64(parsedVersion) + float64(parsedBatchSize), nil
}

// CurbsideAllocationReport totals of curbside allocations by label.
type CurbsideAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CurbsideAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CurbsideAllocationReport) Render() string {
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

func BuildCurbsideAllocationReport(title string, items []*CurbsideAllocation, clockValue clock.Clock) *CurbsideAllocationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &CurbsideAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CurbsideAllocationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// NormalizeCurbsideAllocationCode puts a curbside allocation code in its canonical CA- form.
func NormalizeCurbsideAllocationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CA-") {
		return clean
	}
	return fmt.Sprintf("CA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeCurbsideAllocationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// CurbsideAllocationBudgetFit counts how many amounts fit in a budget of 48887.0, in order.
func CurbsideAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 48887.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
