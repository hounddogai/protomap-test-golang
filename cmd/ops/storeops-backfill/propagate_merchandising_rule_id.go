package main

import (
	"context"
	"fmt"

	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	modelregistryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/modelregistry/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// propagateMerchandisingRuleID reads acme.merchandising.v1.MerchandisingRuleApprovalService/RecallMerchandisingRule and hands what it keeps to the sink of its kind.
func propagateMerchandisingRuleID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := merchandisingv1.NewMerchandisingRuleApprovalServiceClient(conn)
	resp, err := source.RecallMerchandisingRule(ctx, &merchandisingv1.RecallMerchandisingRuleRequest{MerchandisingRuleId: "default-propagate-merchandising-rule-id"})
	if err != nil {
		return fmt.Errorf("acme.merchandising.v1.MerchandisingRuleApprovalService/RecallMerchandisingRule: %w", err)
	}
	rec := propagateMerchandisingRuleIDRecord{
		MerchandisingRuleID: text.Normalize(resp.GetMerchandisingRule().GetMerchandisingRuleId()),
		ReferenceID:         resp.GetOutcome().GetReferenceId(),
		Status:              resp.GetResult().GetStatus(),
	}
	return actOnPropagateMerchandisingRuleID(ctx, "registered-model", rec, conn)
}

// propagateMerchandisingRuleIDTarget is where propagateMerchandisingRuleID hands each record.
type propagateMerchandisingRuleIDTarget interface {
	Write(ctx context.Context, rec propagateMerchandisingRuleIDRecord) error
}

// propagateMerchandisingRuleIDRecord is what propagateMerchandisingRuleID keeps of each RecallMerchandisingRule response.
type propagateMerchandisingRuleIDRecord struct {
	MerchandisingRuleID string
	ReferenceID         string
	Status              string
}

// propagateMerchandisingRuleIDLandingPageIntegration sends records to acme.storefront.v1.LandingPageIntegrationService.
type propagateMerchandisingRuleIDLandingPageIntegration struct {
	client storefrontv1.LandingPageIntegrationServiceClient
}

func (s propagateMerchandisingRuleIDLandingPageIntegration) Write(ctx context.Context, rec propagateMerchandisingRuleIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.TestLandingPageConnection, &storefrontv1.TestLandingPageConnectionRequest{Details: &storefrontv1.TestLandingPageConnectionRequest_Details{MessageId: rec.Status, Endpoint: rec.ReferenceID}})
	return err
}

// propagateMerchandisingRuleIDRegisteredModel passes records to acme.modelregistry.v1.RegisteredModelService.
type propagateMerchandisingRuleIDRegisteredModel struct {
	client modelregistryv1.RegisteredModelServiceClient
}

func (s propagateMerchandisingRuleIDRegisteredModel) Write(ctx context.Context, rec propagateMerchandisingRuleIDRecord) error {
	_, err := s.client.CloneRegisteredModel(ctx, &modelregistryv1.CloneRegisteredModelRequest{RegisteredModel: &modelregistryv1.RegisteredModel{RegisteredModelId: rec.MerchandisingRuleID}, RequestId: rec.Status})
	return err
}

// actOnPropagateMerchandisingRuleID runs the action registered for kind.
func actOnPropagateMerchandisingRuleID(ctx context.Context, kind string, rec propagateMerchandisingRuleIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"landing-page-integration": func(ctx context.Context) error {
			return propagateMerchandisingRuleIDLandingPageIntegration{client: storefrontv1.NewLandingPageIntegrationServiceClient(conn)}.Write(ctx, rec)
		},
		"registered-model": func(ctx context.Context) error {
			return propagateMerchandisingRuleIDRegisteredModel{client: modelregistryv1.NewRegisteredModelServiceClient(conn)}.Write(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
