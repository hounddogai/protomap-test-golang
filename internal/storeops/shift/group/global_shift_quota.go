package group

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

// GlobalShiftQuotaStatus where a global shift quota is in its life cycle.
type GlobalShiftQuotaStatus string

const (
	GlobalShiftQuotaStatusRequested GlobalShiftQuotaStatus = "requested"
	GlobalShiftQuotaStatusGranted   GlobalShiftQuotaStatus = "granted"
	GlobalShiftQuotaStatusRevoked   GlobalShiftQuotaStatus = "revoked"
	GlobalShiftQuotaStatusExpired   GlobalShiftQuotaStatus = "expired"
)

// GlobalShiftQuota is a global shift quota. Its code is unique within a tenant.
type GlobalShiftQuota struct {
	Code     string
	Name     string
	Reviewer string
	Aisle    string
	Source   string
	Discount float64
	Channel  string
	StoreID  string
	Approved bool
	Status   GlobalShiftQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalShiftQuota) IsTerminal() bool {
	switch g.Status {
	case GlobalShiftQuotaStatusExpired:
		return true
	}
	return false
}

func (g *GlobalShiftQuota) CanMoveTo(next GlobalShiftQuotaStatus) bool {
	switch g.Status {
	case GlobalShiftQuotaStatusRequested:
		switch next {
		case GlobalShiftQuotaStatusRevoked, GlobalShiftQuotaStatusExpired:
			return true
		}
		return false
	case GlobalShiftQuotaStatusGranted:
		switch next {
		case GlobalShiftQuotaStatusRevoked, GlobalShiftQuotaStatusExpired:
			return true
		}
		return false
	case GlobalShiftQuotaStatusRevoked:
		switch next {
		case GlobalShiftQuotaStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalShiftQuota) MoveTo(next GlobalShiftQuotaStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global shift quota %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalShiftQuota) Label() string {
	return fmt.Sprintf("%v %v", "global shift quota", g.Code)
}

func (g *GlobalShiftQuota) MeasuredValue() float64 {
	return g.Discount
}

func (g *GlobalShiftQuota) Copy() *GlobalShiftQuota {
	return &GlobalShiftQuota{
		Code:     g.Code,
		Name:     g.Name,
		Reviewer: g.Reviewer,
		Aisle:    g.Aisle,
		Source:   g.Source,
		Discount: g.Discount,
		Channel:  g.Channel,
		StoreID:  g.StoreID,
		Approved: g.Approved,
		Status:   g.Status,
	}
}

func (g *GlobalShiftQuota) GroupKey() string {
	return text.Normalize(g.Source)
}

// NewGlobalShiftQuota starts a global shift quota in status requested.
func NewGlobalShiftQuota(code string, name string) *GlobalShiftQuota {
	return &GlobalShiftQuota{
		Code:     code,
		Name:     name,
		Reviewer: "",
		Aisle:    "",
		Source:   "",
		Discount: 0.0,
		Channel:  "",
		StoreID:  "",
		Approved: false,
		Status:   GlobalShiftQuotaStatusRequested,
	}
}

// GlobalShiftQuotaRule is a rule a global shift quota must pass. Check returns its problems, or none.
type GlobalShiftQuotaRule interface {
	Check(item *GlobalShiftQuota) []string
}

type GlobalShiftQuotaReviewerLengthRule struct {
	MaxLength int
}

var _ GlobalShiftQuotaRule = (*GlobalShiftQuotaReviewerLengthRule)(nil)

func (g *GlobalShiftQuotaReviewerLengthRule) Check(item *GlobalShiftQuota) []string {
	size := len(item.Reviewer)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalShiftQuotaRequiredReviewerRule struct {
	Message string
}

var _ GlobalShiftQuotaRule = (*GlobalShiftQuotaRequiredReviewerRule)(nil)

func (g *GlobalShiftQuotaRequiredReviewerRule) Check(item *GlobalShiftQuota) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalShiftQuotaApprovedGuardRule struct {
	Limit float64
}

var _ GlobalShiftQuotaRule = (*GlobalShiftQuotaApprovedGuardRule)(nil)

func (g *GlobalShiftQuotaApprovedGuardRule) Check(item *GlobalShiftQuota) []string {
	if item.Approved && item.Discount > g.Limit {
		return []string{fmt.Sprintf("discount %v exceeds %v while approved", item.Discount, g.Limit)}
	}
	return []string{}
}

type GlobalShiftQuotaRequiredNameRule struct {
	Message string
}

var _ GlobalShiftQuotaRule = (*GlobalShiftQuotaRequiredNameRule)(nil)

func (g *GlobalShiftQuotaRequiredNameRule) Check(item *GlobalShiftQuota) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalShiftQuotaRequiredCodeRule struct {
	Message string
}

var _ GlobalShiftQuotaRule = (*GlobalShiftQuotaRequiredCodeRule)(nil)

func (g *GlobalShiftQuotaRequiredCodeRule) Check(item *GlobalShiftQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalShiftQuotaNameLengthRule struct {
	MaxLength int
}

var _ GlobalShiftQuotaRule = (*GlobalShiftQuotaNameLengthRule)(nil)

func (g *GlobalShiftQuotaNameLengthRule) Check(item *GlobalShiftQuota) []string {
	size := len(item.Name)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

// GlobalShiftQuotaValidator runs every rule of a global shift quota.
type GlobalShiftQuotaValidator struct {
	Rules []GlobalShiftQuotaRule
}

func (g *GlobalShiftQuotaValidator) Validate(item *GlobalShiftQuota) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalShiftQuotaValidator) RequireValid(item *GlobalShiftQuota) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalShiftQuotaValidator) ValidateAll(items []*GlobalShiftQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalShiftQuotaValidator() *GlobalShiftQuotaValidator {
	return &GlobalShiftQuotaValidator{
		Rules: []GlobalShiftQuotaRule{
			&GlobalShiftQuotaReviewerLengthRule{MaxLength: 255},
			&GlobalShiftQuotaRequiredReviewerRule{Message: "global shift quota needs an entry"},
			&GlobalShiftQuotaApprovedGuardRule{Limit: 4.8},
			&GlobalShiftQuotaRequiredNameRule{Message: "global shift quota needs a value"},
			&GlobalShiftQuotaRequiredCodeRule{Message: "global shift quota needs an entry"},
			&GlobalShiftQuotaNameLengthRule{MaxLength: 64},
		},
	}
}

// GlobalShiftQuotaView how screens and exports show a global shift quota.
type GlobalShiftQuotaView struct {
	Code         string
	Name         string
	ReviewerText string
	AisleText    string
	Source       string
	DiscountText string
	Channel      string
	StoreIDText  string
	Approved     string
	StatusLabel  string
}

func ToGlobalShiftQuotaView(item *GlobalShiftQuota) *GlobalShiftQuotaView {
	return &GlobalShiftQuotaView{
		Code:         item.Code,
		Name:         item.Name,
		ReviewerText: text.Truncate(item.Reviewer, 40),
		AisleText:    item.Aisle,
		Source:       item.Source,
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Channel:      text.Truncate(item.Channel, 64),
		StoreIDText:  item.StoreID,
		Approved:     fmt.Sprintf("%v", item.Approved),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalShiftQuotaViews(items []*GlobalShiftQuota) []*GlobalShiftQuotaView {
	views := []*GlobalShiftQuotaView{}
	for _, item := range items {
		views = append(views, ToGlobalShiftQuotaView(item))
	}
	return views
}

func SumGlobalShiftQuotaView(view *GlobalShiftQuotaView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedDiscount, nil
}

// GlobalShiftQuotaReport totals of global shift quotas by source.
type GlobalShiftQuotaReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalShiftQuotaReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalShiftQuotaReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalShiftQuotaReport(title string, items []*GlobalShiftQuota, clockValue clock.Clock) *GlobalShiftQuotaReport {
	groups := collections.GroupBy(items, func(entry *GlobalShiftQuota) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalShiftQuota) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalShiftQuotaReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func GlobalShiftQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func GlobalShiftQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
