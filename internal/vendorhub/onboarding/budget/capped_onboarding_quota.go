package budget

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedOnboardingQuotaStatus where a capped onboarding quota is in its life cycle.
type CappedOnboardingQuotaStatus string

const (
	CappedOnboardingQuotaStatusNew     CappedOnboardingQuotaStatus = "new"
	CappedOnboardingQuotaStatusQueued  CappedOnboardingQuotaStatus = "queued"
	CappedOnboardingQuotaStatusRunning CappedOnboardingQuotaStatus = "running"
	CappedOnboardingQuotaStatusDone    CappedOnboardingQuotaStatus = "done"
	CappedOnboardingQuotaStatusFailed  CappedOnboardingQuotaStatus = "failed"
)

// CappedOnboardingQuota is a capped onboarding quota as the onboarding team keeps it.
type CappedOnboardingQuota struct {
	Code     string
	Name     string
	StartsAt int
	Brand    string
	Pinned   bool
	Approved bool
	StoreID  string
	Tags     []string
	Status   CappedOnboardingQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedOnboardingQuota) IsTerminal() bool {
	switch c.Status {
	case CappedOnboardingQuotaStatusFailed:
		return true
	}
	return false
}

func (c *CappedOnboardingQuota) CanMoveTo(next CappedOnboardingQuotaStatus) bool {
	switch c.Status {
	case CappedOnboardingQuotaStatusNew:
		switch next {
		case CappedOnboardingQuotaStatusQueued, CappedOnboardingQuotaStatusDone:
			return true
		}
		return false
	case CappedOnboardingQuotaStatusQueued:
		switch next {
		case CappedOnboardingQuotaStatusDone:
			return true
		}
		return false
	case CappedOnboardingQuotaStatusRunning:
		return next == CappedOnboardingQuotaStatusDone
	case CappedOnboardingQuotaStatusDone:
		switch next {
		case CappedOnboardingQuotaStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CappedOnboardingQuota) MoveTo(next CappedOnboardingQuotaStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped onboarding quota %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *CappedOnboardingQuota) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *CappedOnboardingQuota) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CappedOnboardingQuota) MeasuredValue() float64 {
	return float64(c.StartsAt)
}

func (c *CappedOnboardingQuota) Copy() *CappedOnboardingQuota {
	return &CappedOnboardingQuota{
		Code:     c.Code,
		Name:     c.Name,
		StartsAt: c.StartsAt,
		Brand:    c.Brand,
		Pinned:   c.Pinned,
		Approved: c.Approved,
		StoreID:  c.StoreID,
		Tags:     c.Tags,
		Status:   c.Status,
	}
}

func (c *CappedOnboardingQuota) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCappedOnboardingQuota starts a capped onboarding quota in status new.
func NewCappedOnboardingQuota(code string, name string) *CappedOnboardingQuota {
	return &CappedOnboardingQuota{
		Code:     code,
		Name:     name,
		StartsAt: 0,
		Brand:    "",
		Pinned:   false,
		Approved: false,
		StoreID:  "",
		Tags:     []string{},
		Status:   CappedOnboardingQuotaStatusNew,
	}
}

// CappedOnboardingQuotaStep is one step of the capped onboarding quota calculation.
type CappedOnboardingQuotaStep interface {
	Describe() string
	Adjust(item *CappedOnboardingQuota, value float64) float64
}

type NameCappedOnboardingQuotaAdjuster struct {
	Factors map[string]float64
}

var _ CappedOnboardingQuotaStep = (*NameCappedOnboardingQuotaAdjuster)(nil)

func (n *NameCappedOnboardingQuotaAdjuster) Describe() string {
	return "by name"
}

func (n *NameCappedOnboardingQuotaAdjuster) Adjust(item *CappedOnboardingQuota, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CappedOnboardingQuotaStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ CappedOnboardingQuotaStep = (*CappedOnboardingQuotaStartsAtOffsetAdjuster)(nil)

func (c *CappedOnboardingQuotaStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", c.Weight)
}

func (c *CappedOnboardingQuotaStartsAtOffsetAdjuster) Adjust(item *CappedOnboardingQuota, value float64) float64 {
	return value + float64(item.StartsAt)*c.Weight
}

type FlaggedCappedOnboardingQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedOnboardingQuotaStep = (*FlaggedCappedOnboardingQuotaAdjuster)(nil)

func (f *FlaggedCappedOnboardingQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedOnboardingQuotaAdjuster) Adjust(item *CappedOnboardingQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// CappedOnboardingQuotaEngine runs the capped onboarding quota steps in order and keeps a trace of each.
type CappedOnboardingQuotaEngine struct {
	Steps   []CappedOnboardingQuotaStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedOnboardingQuotaEngine) Evaluate(item *CappedOnboardingQuota) float64 {
	current := item.MeasuredValue()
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

func (c *CappedOnboardingQuotaEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedOnboardingQuotaEngine) EvaluateAll(items []*CappedOnboardingQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCappedOnboardingQuotaEngine(flagsValue *flags.Registry) *CappedOnboardingQuotaEngine {
	return &CappedOnboardingQuotaEngine{
		Steps: []CappedOnboardingQuotaStep{
			&NameCappedOnboardingQuotaAdjuster{
				Factors: map[string]float64{"east": 0.75, "central": 1.3, "south": 0.92},
			},
			&CappedOnboardingQuotaStartsAtOffsetAdjuster{Weight: 1.73},
			&FlaggedCappedOnboardingQuotaAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-onboarding-quota-adaptive",
				Percent: 5.6,
			},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 64113.4,
	}
}

// CappedOnboardingQuotaView how screens and exports show a capped onboarding quota.
type CappedOnboardingQuotaView struct {
	Code        string
	NameText    string
	StartsAt    string
	BrandText   string
	Pinned      string
	Approved    string
	StoreIDText string
	StatusLabel string
}

func ToCappedOnboardingQuotaView(item *CappedOnboardingQuota) *CappedOnboardingQuotaView {
	return &CappedOnboardingQuotaView{
		Code:        item.Code,
		NameText:    item.Name,
		StartsAt:    strconv.Itoa(item.StartsAt),
		BrandText:   item.Brand,
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		Approved:    fmt.Sprintf("%v", item.Approved),
		StoreIDText: item.StoreID,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCappedOnboardingQuotaViews(items []*CappedOnboardingQuota) []*CappedOnboardingQuotaView {
	views := []*CappedOnboardingQuotaView{}
	for _, item := range items {
		views = append(views, ToCappedOnboardingQuotaView(item))
	}
	return views
}

func SumCappedOnboardingQuotaView(view *CappedOnboardingQuotaView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedStartsAt), nil
}

// ClassifyCappedOnboardingQuota names the band a capped onboarding quota score falls in.
func ClassifyCappedOnboardingQuota(score float64) string {
	if score < 15.5 {
		return "ok"
	}
	if score < 87.5 {
		return "critical"
	}
	return "high"
}

// NormalizeCappedOnboardingQuotaCode puts a capped onboarding quota code in its canonical COQ- form.
func NormalizeCappedOnboardingQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "COQ-") {
		return clean
	}
	return fmt.Sprintf("COQ-%v", strings.ReplaceAll(clean, " ", "-"))
}
