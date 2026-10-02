package rule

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

// GlobalMarkdownRuleStatus where a global markdown rule is in its life cycle.
type GlobalMarkdownRuleStatus string

const (
	GlobalMarkdownRuleStatusNew     GlobalMarkdownRuleStatus = "new"
	GlobalMarkdownRuleStatusQueued  GlobalMarkdownRuleStatus = "queued"
	GlobalMarkdownRuleStatusRunning GlobalMarkdownRuleStatus = "running"
	GlobalMarkdownRuleStatusDone    GlobalMarkdownRuleStatus = "done"
	GlobalMarkdownRuleStatusFailed  GlobalMarkdownRuleStatus = "failed"
)

// GlobalMarkdownRule is one global markdown rule, with what the planners need to act on it.
type GlobalMarkdownRule struct {
	Code     string
	Title    string
	Pinned   bool
	Locale   string
	Label    string
	Quantity int
	Status   GlobalMarkdownRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalMarkdownRule) IsTerminal() bool {
	switch g.Status {
	case GlobalMarkdownRuleStatusFailed:
		return true
	}
	return false
}

func (g *GlobalMarkdownRule) CanMoveTo(next GlobalMarkdownRuleStatus) bool {
	switch g.Status {
	case GlobalMarkdownRuleStatusNew:
		switch next {
		case GlobalMarkdownRuleStatusRunning:
			return true
		}
		return false
	case GlobalMarkdownRuleStatusQueued:
		switch next {
		case GlobalMarkdownRuleStatusRunning, GlobalMarkdownRuleStatusFailed:
			return true
		}
		return false
	case GlobalMarkdownRuleStatusRunning:
		return next == GlobalMarkdownRuleStatusDone || next == GlobalMarkdownRuleStatusFailed
	case GlobalMarkdownRuleStatusDone:
		switch next {
		case GlobalMarkdownRuleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalMarkdownRule) MoveTo(next GlobalMarkdownRuleStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global markdown rule %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalMarkdownRule) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", g.Code, g.Title)
}

func (g *GlobalMarkdownRule) MeasuredValue() float64 {
	return float64(g.Quantity)
}

func (g *GlobalMarkdownRule) Copy() *GlobalMarkdownRule {
	return &GlobalMarkdownRule{
		Code:     g.Code,
		Title:    g.Title,
		Pinned:   g.Pinned,
		Locale:   g.Locale,
		Label:    g.Label,
		Quantity: g.Quantity,
		Status:   g.Status,
	}
}

func (g *GlobalMarkdownRule) GroupKey() string {
	return text.Normalize(g.Locale)
}

// NewGlobalMarkdownRule starts a global markdown rule in status new.
func NewGlobalMarkdownRule(code string, title string) *GlobalMarkdownRule {
	return &GlobalMarkdownRule{
		Code:     code,
		Title:    title,
		Pinned:   false,
		Locale:   "",
		Label:    "",
		Quantity: 0,
		Status:   GlobalMarkdownRuleStatusNew,
	}
}

// GlobalMarkdownRuleRule is a rule a global markdown rule must pass. Check returns its problems, or none.
type GlobalMarkdownRuleRule interface {
	Check(item *GlobalMarkdownRule) []string
}

type GlobalMarkdownRuleAllowedCodeRule struct {
	Allowed []string
}

var _ GlobalMarkdownRuleRule = (*GlobalMarkdownRuleAllowedCodeRule)(nil)

func (g *GlobalMarkdownRuleAllowedCodeRule) Check(item *GlobalMarkdownRule) []string {
	if len(g.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(g.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

type GlobalMarkdownRuleTitleLengthRule struct {
	MaxLength int
}

var _ GlobalMarkdownRuleRule = (*GlobalMarkdownRuleTitleLengthRule)(nil)

func (g *GlobalMarkdownRuleTitleLengthRule) Check(item *GlobalMarkdownRule) []string {
	size := len(item.Title)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalMarkdownRuleLocaleLengthRule struct {
	MaxLength int
}

var _ GlobalMarkdownRuleRule = (*GlobalMarkdownRuleLocaleLengthRule)(nil)

func (g *GlobalMarkdownRuleLocaleLengthRule) Check(item *GlobalMarkdownRule) []string {
	size := len(item.Locale)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalMarkdownRuleCodePrefixRule struct {
	Prefix string
}

var _ GlobalMarkdownRuleRule = (*GlobalMarkdownRuleCodePrefixRule)(nil)

func (g *GlobalMarkdownRuleCodePrefixRule) Check(item *GlobalMarkdownRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

type GlobalMarkdownRuleRequiredLabelRule struct {
	Message string
}

var _ GlobalMarkdownRuleRule = (*GlobalMarkdownRuleRequiredLabelRule)(nil)

func (g *GlobalMarkdownRuleRequiredLabelRule) Check(item *GlobalMarkdownRule) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalMarkdownRuleCodeLengthRule struct {
	MaxLength int
}

var _ GlobalMarkdownRuleRule = (*GlobalMarkdownRuleCodeLengthRule)(nil)

func (g *GlobalMarkdownRuleCodeLengthRule) Check(item *GlobalMarkdownRule) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

// GlobalMarkdownRuleValidator runs every rule of a global markdown rule.
type GlobalMarkdownRuleValidator struct {
	Rules []GlobalMarkdownRuleRule
}

func (g *GlobalMarkdownRuleValidator) Validate(item *GlobalMarkdownRule) []string {
	problems := []string{}
	for _, ruleValue := range g.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (g *GlobalMarkdownRuleValidator) RequireValid(item *GlobalMarkdownRule) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalMarkdownRuleValidator) ValidateAll(items []*GlobalMarkdownRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalMarkdownRuleValidator() *GlobalMarkdownRuleValidator {
	return &GlobalMarkdownRuleValidator{
		Rules: []GlobalMarkdownRuleRule{
			&GlobalMarkdownRuleAllowedCodeRule{Allowed: []string{}},
			&GlobalMarkdownRuleTitleLengthRule{MaxLength: 86400},
			&GlobalMarkdownRuleLocaleLengthRule{MaxLength: 3600},
			&GlobalMarkdownRuleCodePrefixRule{Prefix: "OPS"},
			&GlobalMarkdownRuleRequiredLabelRule{Message: "global markdown rule needs a value"},
			&GlobalMarkdownRuleCodeLengthRule{MaxLength: 80},
		},
	}
}

// GlobalMarkdownRuleReport totals of global markdown rules by locale.
type GlobalMarkdownRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalMarkdownRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalMarkdownRuleReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"locale", "count", "total", "share"})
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

func BuildGlobalMarkdownRuleReport(title string, items []*GlobalMarkdownRule, clockValue clock.Clock) *GlobalMarkdownRuleReport {
	groups := collections.GroupBy(items, func(entry *GlobalMarkdownRule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalMarkdownRule) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalMarkdownRuleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func GlobalMarkdownRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func GlobalMarkdownRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// ClassifyGlobalMarkdownRule names the band a global markdown rule score falls in.
func ClassifyGlobalMarkdownRule(score float64) string {
	if score < 45.9 {
		return "low"
	}
	if score < 58.6 {
		return "ok"
	}
	if score < 66.4 {
		return "medium"
	}
	return "watch"
}

func GlobalMarkdownRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.72
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
