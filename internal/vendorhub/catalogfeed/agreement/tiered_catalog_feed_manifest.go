package agreement

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredCatalogFeedManifestStatus where a tiered catalog feed manifest is in its life cycle.
type TieredCatalogFeedManifestStatus string

const (
	TieredCatalogFeedManifestStatusProposed  TieredCatalogFeedManifestStatus = "proposed"
	TieredCatalogFeedManifestStatusApproved  TieredCatalogFeedManifestStatus = "approved"
	TieredCatalogFeedManifestStatusRejected  TieredCatalogFeedManifestStatus = "rejected"
	TieredCatalogFeedManifestStatusWithdrawn TieredCatalogFeedManifestStatus = "withdrawn"
)

// TieredCatalogFeedManifest is the record of a tiered catalog feed manifest and its current status.
type TieredCatalogFeedManifest struct {
	Code            string
	Name            string
	ReorderPoint    int
	DurationMinutes int
	Brand           string
	ListPrice       float64
	Status          TieredCatalogFeedManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tcfm *TieredCatalogFeedManifest) IsTerminal() bool {
	switch tcfm.Status {
	case TieredCatalogFeedManifestStatusWithdrawn:
		return true
	}
	return false
}

func (tcfm *TieredCatalogFeedManifest) CanMoveTo(next TieredCatalogFeedManifestStatus) bool {
	switch tcfm.Status {
	case TieredCatalogFeedManifestStatusProposed:
		switch next {
		case TieredCatalogFeedManifestStatusApproved, TieredCatalogFeedManifestStatusRejected:
			return true
		}
		return false
	case TieredCatalogFeedManifestStatusApproved:
		return next == TieredCatalogFeedManifestStatusRejected || next == TieredCatalogFeedManifestStatusWithdrawn
	case TieredCatalogFeedManifestStatusRejected:
		switch next {
		case TieredCatalogFeedManifestStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (tcfm *TieredCatalogFeedManifest) MoveTo(next TieredCatalogFeedManifestStatus) error {
	if !tcfm.CanMoveTo(next) {
		return fmt.Errorf("tiered catalog feed manifest %v cannot move from %v to %v", tcfm.Code, tcfm.Status, next)
	}
	tcfm.Status = next
	return nil
}

func (tcfm *TieredCatalogFeedManifest) Label() string {
	return fmt.Sprintf("%v %v", "tiered catalog feed manifest", tcfm.Code)
}

func (tcfm *TieredCatalogFeedManifest) NetValue() float64 {
	return math.Round((float64(tcfm.ReorderPoint)-float64(tcfm.DurationMinutes))*100) / 100
}

func (tcfm *TieredCatalogFeedManifest) Copy() *TieredCatalogFeedManifest {
	return &TieredCatalogFeedManifest{
		Code:            tcfm.Code,
		Name:            tcfm.Name,
		ReorderPoint:    tcfm.ReorderPoint,
		DurationMinutes: tcfm.DurationMinutes,
		Brand:           tcfm.Brand,
		ListPrice:       tcfm.ListPrice,
		Status:          tcfm.Status,
	}
}

func (tcfm *TieredCatalogFeedManifest) GroupKey() string {
	return text.Normalize(tcfm.Name)
}

// NewTieredCatalogFeedManifest starts a tiered catalog feed manifest in status proposed.
func NewTieredCatalogFeedManifest(code string, name string) *TieredCatalogFeedManifest {
	return &TieredCatalogFeedManifest{
		Code:            code,
		Name:            name,
		ReorderPoint:    0,
		DurationMinutes: 0,
		Brand:           "",
		ListPrice:       0.0,
		Status:          TieredCatalogFeedManifestStatusProposed,
	}
}

// TieredCatalogFeedManifestRule is a rule a tiered catalog feed manifest must pass. Check returns its
// problems, or none.
type TieredCatalogFeedManifestRule interface {
	Check(item *TieredCatalogFeedManifest) []string
}

type TieredCatalogFeedManifestListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ TieredCatalogFeedManifestRule = (*TieredCatalogFeedManifestListPriceRangeRule)(nil)

func (tcfmlprr *TieredCatalogFeedManifestListPriceRangeRule) Check(item *TieredCatalogFeedManifest) []string {
	value := item.ListPrice
	problems := []string{}
	if value < tcfmlprr.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, tcfmlprr.Min))
	}
	if value > tcfmlprr.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, tcfmlprr.Max))
	}
	return problems
}

type TieredCatalogFeedManifestDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ TieredCatalogFeedManifestRule = (*TieredCatalogFeedManifestDurationMinutesRangeRule)(nil)

func (tcfmdmrr *TieredCatalogFeedManifestDurationMinutesRangeRule) Check(item *TieredCatalogFeedManifest) []string {
	value := item.DurationMinutes
	if value < tcfmdmrr.Min || value > tcfmdmrr.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, tcfmdmrr.Min, tcfmdmrr.Max)}
	}
	return []string{}
}

type TieredCatalogFeedManifestReorderPointRangeRule struct {
	Min int
	Max int
}

var _ TieredCatalogFeedManifestRule = (*TieredCatalogFeedManifestReorderPointRangeRule)(nil)

func (tcfmrprr *TieredCatalogFeedManifestReorderPointRangeRule) Check(item *TieredCatalogFeedManifest) []string {
	value := item.ReorderPoint
	if value < tcfmrprr.Min || value > tcfmrprr.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, tcfmrprr.Min, tcfmrprr.Max)}
	}
	return []string{}
}

type TieredCatalogFeedManifestCodePrefixRule struct {
	Prefix string
}

var _ TieredCatalogFeedManifestRule = (*TieredCatalogFeedManifestCodePrefixRule)(nil)

func (tcfmcpr *TieredCatalogFeedManifestCodePrefixRule) Check(item *TieredCatalogFeedManifest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tcfmcpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tcfmcpr.Prefix)}
	}
	return []string{}
}

type TieredCatalogFeedManifestNameLengthRule struct {
	MaxLength int
}

var _ TieredCatalogFeedManifestRule = (*TieredCatalogFeedManifestNameLengthRule)(nil)

func (tcfmnlr *TieredCatalogFeedManifestNameLengthRule) Check(item *TieredCatalogFeedManifest) []string {
	size := len(item.Name)
	if size > tcfmnlr.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, tcfmnlr.MaxLength)}
	}
	return []string{}
}

type TieredCatalogFeedManifestAllowedCodeRule struct {
	Allowed []string
}

var _ TieredCatalogFeedManifestRule = (*TieredCatalogFeedManifestAllowedCodeRule)(nil)

func (tcfmacr *TieredCatalogFeedManifestAllowedCodeRule) Check(item *TieredCatalogFeedManifest) []string {
	if len(tcfmacr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tcfmacr.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is below minimum", item.Code)}
	}
	return []string{}
}

// TieredCatalogFeedManifestValidator runs every rule of a tiered catalog feed manifest.
type TieredCatalogFeedManifestValidator struct {
	Rules []TieredCatalogFeedManifestRule
}

func (tcfmv *TieredCatalogFeedManifestValidator) Validate(item *TieredCatalogFeedManifest) []string {
	problems := []string{}
	for _, rule := range tcfmv.Rules {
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

func (tcfmv *TieredCatalogFeedManifestValidator) RequireValid(item *TieredCatalogFeedManifest) error {
	problems := tcfmv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tcfmv *TieredCatalogFeedManifestValidator) ValidateAll(items []*TieredCatalogFeedManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tcfmv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredCatalogFeedManifestValidator() *TieredCatalogFeedManifestValidator {
	return &TieredCatalogFeedManifestValidator{
		Rules: []TieredCatalogFeedManifestRule{
			&TieredCatalogFeedManifestListPriceRangeRule{Min: 0.4, Max: 1056.8},
			&TieredCatalogFeedManifestDurationMinutesRangeRule{Min: 80, Max: 3600},
			&TieredCatalogFeedManifestReorderPointRangeRule{Min: 16, Max: 1000},
			&TieredCatalogFeedManifestCodePrefixRule{Prefix: "ACM"},
			&TieredCatalogFeedManifestNameLengthRule{MaxLength: 16},
			&TieredCatalogFeedManifestAllowedCodeRule{Allowed: []string{"weighted"}},
		},
	}
}

// TieredCatalogFeedManifestFactor is one step of the tiered catalog feed manifest calculation.
type TieredCatalogFeedManifestFactor interface {
	Describe() string
	Adjust(item *TieredCatalogFeedManifest, value float64) float64
}

type FlaggedTieredCatalogFeedManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TieredCatalogFeedManifestFactor = (*FlaggedTieredCatalogFeedManifestAdjuster)(nil)

func (f *FlaggedTieredCatalogFeedManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTieredCatalogFeedManifestAdjuster) Adjust(item *TieredCatalogFeedManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingTieredCatalogFeedManifestAdjuster struct {
	Step float64
}

var _ TieredCatalogFeedManifestFactor = (*RoundingTieredCatalogFeedManifestAdjuster)(nil)

func (r *RoundingTieredCatalogFeedManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTieredCatalogFeedManifestAdjuster) Adjust(item *TieredCatalogFeedManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapTieredCatalogFeedManifestAdjuster struct {
	Cap float64
}

var _ TieredCatalogFeedManifestFactor = (*CapTieredCatalogFeedManifestAdjuster)(nil)

func (c *CapTieredCatalogFeedManifestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTieredCatalogFeedManifestAdjuster) Adjust(item *TieredCatalogFeedManifest, value float64) float64 {
	return min(value, c.Cap)
}

type TieredCatalogFeedManifestListPriceOffsetAdjuster struct {
	Weight float64
}

var _ TieredCatalogFeedManifestFactor = (*TieredCatalogFeedManifestListPriceOffsetAdjuster)(nil)

func (tcfmlpoa *TieredCatalogFeedManifestListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", tcfmlpoa.Weight)
}

func (tcfmlpoa *TieredCatalogFeedManifestListPriceOffsetAdjuster) Adjust(item *TieredCatalogFeedManifest, value float64) float64 {
	return value + item.ListPrice*tcfmlpoa.Weight
}

type TieredTieredCatalogFeedManifestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TieredCatalogFeedManifestFactor = (*TieredTieredCatalogFeedManifestAdjuster)(nil)

func (ttcfma *TieredTieredCatalogFeedManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttcfma.Bounds))
}

func (ttcfma *TieredTieredCatalogFeedManifestAdjuster) Adjust(item *TieredCatalogFeedManifest, value float64) float64 {
	for index := range len(ttcfma.Bounds) {
		if value <= ttcfma.Bounds[index] && index < len(ttcfma.Rates) {
			return value * ttcfma.Rates[index]
		}
	}
	return value
}

type NameTieredCatalogFeedManifestAdjuster struct {
	Factors map[string]float64
}

var _ TieredCatalogFeedManifestFactor = (*NameTieredCatalogFeedManifestAdjuster)(nil)

func (n *NameTieredCatalogFeedManifestAdjuster) Describe() string {
	return "by name"
}

func (n *NameTieredCatalogFeedManifestAdjuster) Adjust(item *TieredCatalogFeedManifest, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// TieredCatalogFeedManifestEngine runs the tiered catalog feed manifest steps in order and keeps a trace of
// each.
type TieredCatalogFeedManifestEngine struct {
	Steps   []TieredCatalogFeedManifestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tcfme *TieredCatalogFeedManifestEngine) Compute(item *TieredCatalogFeedManifest) float64 {
	current := item.NetValue()
	tcfme.Trace = []string{}
	for index := range len(tcfme.Steps) {
		step := tcfme.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tcfme.Trace = append(tcfme.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tcfme.Floor {
		return tcfme.Floor
	}
	if current > tcfme.Ceiling {
		return tcfme.Ceiling
	}
	return current
}

func (tcfme *TieredCatalogFeedManifestEngine) Explain() string {
	return strings.Join(tcfme.Trace, "\n")
}

func (tcfme *TieredCatalogFeedManifestEngine) EvaluateAll(items []*TieredCatalogFeedManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tcfme.Compute(item)
	}
	return results
}

func DefaultTieredCatalogFeedManifestEngine(flagsValue *flags.Registry) *TieredCatalogFeedManifestEngine {
	return &TieredCatalogFeedManifestEngine{
		Steps: []TieredCatalogFeedManifestFactor{
			&FlaggedTieredCatalogFeedManifestAdjuster{
				Flags:   flagsValue,
				Flag:    "tiered-catalog-feed-manifest-rolling",
				Percent: -7.1,
			},
			&RoundingTieredCatalogFeedManifestAdjuster{Step: 0.1},
			&CapTieredCatalogFeedManifestAdjuster{Cap: 15462.0},
			&TieredCatalogFeedManifestListPriceOffsetAdjuster{Weight: 1.68},
			&TieredTieredCatalogFeedManifestAdjuster{
				Bounds: []float64{3138.0, 7192.0},
				Rates:  []float64{1.0, 0.91},
			},
			&NameTieredCatalogFeedManifestAdjuster{Factors: map[string]float64{"east": 1.09, "central": 0.75}},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 91761.6,
	}
}

// TieredCatalogFeedManifestView how screens and exports show a tiered catalog feed manifest.
type TieredCatalogFeedManifestView struct {
	Code            string
	NameText        string
	ReorderPoint    string
	DurationMinutes string
	BrandText       string
	ListPrice       string
	StatusLabel     string
}

func ToTieredCatalogFeedManifestView(item *TieredCatalogFeedManifest) *TieredCatalogFeedManifestView {
	return &TieredCatalogFeedManifestView{
		Code:            text.Truncate(item.Code, 40),
		NameText:        item.Name,
		ReorderPoint:    strconv.Itoa(item.ReorderPoint),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		BrandText:       item.Brand,
		ListPrice:       strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToTieredCatalogFeedManifestViews(items []*TieredCatalogFeedManifest) []*TieredCatalogFeedManifestView {
	views := []*TieredCatalogFeedManifestView{}
	for _, item := range items {
		views = append(views, ToTieredCatalogFeedManifestView(item))
	}
	return views
}

func SumTieredCatalogFeedManifestView(view *TieredCatalogFeedManifestView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return float64(parsedReorderPoint) + float64(parsedDurationMinutes) + parsedListPrice, nil
}

// TieredCatalogFeedManifestReport totals of tiered catalog feed manifests by name.
type TieredCatalogFeedManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tcfmr *TieredCatalogFeedManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tcfmr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tcfmr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tcfmr *TieredCatalogFeedManifestReport) Render() string {
	tableValue := table.NewTable(tcfmr.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tcfmr.Totals)) {
		total := tcfmr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tcfmr.Totals)) {
		total := tcfmr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tcfmr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredCatalogFeedManifestReport(title string, items []*TieredCatalogFeedManifest, clockValue clock.Clock) *TieredCatalogFeedManifestReport {
	groups := collections.GroupBy(items, func(entry *TieredCatalogFeedManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TieredCatalogFeedManifest) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &TieredCatalogFeedManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeTieredCatalogFeedManifestCode puts a tiered catalog feed manifest code in its canonical TCFM-
// form.
func NormalizeTieredCatalogFeedManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TCFM-") {
		return clean
	}
	return fmt.Sprintf("TCFM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func TieredCatalogFeedManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.4
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeTieredCatalogFeedManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
