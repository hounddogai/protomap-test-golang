package main

import (
	"context"
	"fmt"

	communityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/community/v1"
	configurationv1 "github.com/hounddogai/protomap-test-golang/gen/acme/configuration/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	"google.golang.org/grpc"
)

// forwardReplenishmentPlansID reads acme.inventory.v1.ReplenishmentPlanValidationService/LintReplenishmentPlans and hands what it keeps to the sink of its kind.
func forwardReplenishmentPlansID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := inventoryv1.NewReplenishmentPlanValidationServiceClient(conn)
	got, err := reader.LintReplenishmentPlans(ctx, &inventoryv1.LintReplenishmentPlansRequest{ReplenishmentPlanId: "default-forward-replenishment-plans-id"})
	if err != nil {
		return fmt.Errorf("acme.inventory.v1.ReplenishmentPlanValidationService/LintReplenishmentPlans: %w", err)
	}
	entry := forwardReplenishmentPlansIDRecord{
		CorrelationID:       got.GetResult().GetCorrelationId(),
		ReplenishmentPlanID: got.GetReplenishmentPlan().GetReplenishmentPlanId(),
		Notes:               got.GetReplenishmentPlan().GetNotes(),
		Message:             got.GetOutcome().GetMessage(),
	}
	sinks := map[string]forwardReplenishmentPlansIDSink{
		"forum-query": forwardReplenishmentPlansIDForumQuery{client: communityv1.NewForumQueryServiceClient(conn)},
		"config-set":  forwardReplenishmentPlansIDConfigSet{client: configurationv1.NewConfigSetServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "config-set" {
			continue
		}
		if err := sink.Write(ctx, entry); err != nil {
			return err
		}
	}
	return nil
}

// forwardReplenishmentPlansIDSink is where forwardReplenishmentPlansID hands each record.
type forwardReplenishmentPlansIDSink interface {
	Write(ctx context.Context, rec forwardReplenishmentPlansIDRecord) error
}

// forwardReplenishmentPlansIDRecord is what forwardReplenishmentPlansID keeps of each LintReplenishmentPlans response.
type forwardReplenishmentPlansIDRecord struct {
	CorrelationID       string
	ReplenishmentPlanID string
	Notes               string
	Message             string
}

// forwardReplenishmentPlansIDForumQuery hands records to acme.community.v1.ForumQueryService.
type forwardReplenishmentPlansIDForumQuery struct {
	client communityv1.ForumQueryServiceClient
}

func (s forwardReplenishmentPlansIDForumQuery) Write(ctx context.Context, rec forwardReplenishmentPlansIDRecord) error {
	_, err := s.client.PeekForum(ctx, &communityv1.PeekForumRequest{ForumId: rec.CorrelationID})
	return err
}

// forwardReplenishmentPlansIDConfigSet hands records to acme.configuration.v1.ConfigSetService.
type forwardReplenishmentPlansIDConfigSet struct {
	client configurationv1.ConfigSetServiceClient
}

func (s forwardReplenishmentPlansIDConfigSet) Write(ctx context.Context, rec forwardReplenishmentPlansIDRecord) error {
	_, err := s.client.SearchConfigSets(ctx, &configurationv1.SearchConfigSetsRequest{Filter: &configurationv1.SearchConfigSetsRequest_Filter{Region: rec.ReplenishmentPlanID}, OrderBy: rec.Notes})
	return err
}
