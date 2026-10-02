package main

import (
	"context"
	"fmt"

	authorizationv1 "github.com/hounddogai/protomap-test-golang/gen/acme/authorization/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	featurestorev1 "github.com/hounddogai/protomap-test-golang/gen/acme/featurestore/v1"
	keymanagementv1 "github.com/hounddogai/protomap-test-golang/gen/acme/keymanagement/v1"
	localizationv1 "github.com/hounddogai/protomap-test-golang/gen/acme/localization/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// copyAccessPoliciesID reads acme.authorization.v1.AccessPolicyService/ListAccessPolicies and hands what it keeps to the sink of its kind.
func copyAccessPoliciesID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := authorizationv1.NewAccessPolicyServiceClient(conn)
	reply, err := reader.ListAccessPolicies(ctx, &authorizationv1.ListAccessPoliciesRequest{OrderBy: "primary-copy-access-policies-id"})
	if err != nil {
		return fmt.Errorf("acme.authorization.v1.AccessPolicyService/ListAccessPolicies: %w", err)
	}
	record := copyAccessPoliciesIDRecord{
		CorrelationID: reply.GetResult().GetCorrelationId(),
		Message:       text.Normalize(reply.GetResult().GetMessage()),
	}
	return actOnCopyAccessPoliciesID(ctx, "translation-key-query", record, conn)
}

// copyAccessPoliciesIDTarget is where copyAccessPoliciesID hands each record.
type copyAccessPoliciesIDTarget interface {
	Write(ctx context.Context, rec copyAccessPoliciesIDRecord) error
}

// copyAccessPoliciesIDRecord is what copyAccessPoliciesID keeps of each ListAccessPolicies response.
type copyAccessPoliciesIDRecord struct {
	CorrelationID string
	Message       string
}

// copyAccessPoliciesIDCryptoKey hands records to acme.keymanagement.v1.CryptoKeyService.
type copyAccessPoliciesIDCryptoKey struct {
	client keymanagementv1.CryptoKeyServiceClient
}

func (s copyAccessPoliciesIDCryptoKey) Write(ctx context.Context, rec copyAccessPoliciesIDRecord) error {
	_, err := s.client.CreateCryptoKey(ctx, &keymanagementv1.CreateCryptoKeyRequest{CryptoKey: &keymanagementv1.CryptoKey{CurrencyCode: rec.Message}})
	return err
}

// copyAccessPoliciesIDFeatureViewCalculation sends records to acme.featurestore.v1.FeatureViewCalculationService.
type copyAccessPoliciesIDFeatureViewCalculation struct {
	client featurestorev1.FeatureViewCalculationServiceClient
}

func (s copyAccessPoliciesIDFeatureViewCalculation) Write(ctx context.Context, rec copyAccessPoliciesIDRecord) error {
	_, err := s.client.RecalculateFeatureViews(ctx, &featurestorev1.RecalculateFeatureViewsRequest{FeatureViewId: rec.CorrelationID, FeatureView: &featurestorev1.FeatureView{Name: rec.Message}})
	return err
}

// copyAccessPoliciesIDTranslationKeyQuery writes records to acme.localization.v1.TranslationKeyQueryService.
type copyAccessPoliciesIDTranslationKeyQuery struct {
	client localizationv1.TranslationKeyQueryServiceClient
}

func (s copyAccessPoliciesIDTranslationKeyQuery) Write(ctx context.Context, rec copyAccessPoliciesIDRecord) error {
	_, err := s.client.CountTranslationKeys(ctx, &localizationv1.CountTranslationKeysRequest{Page: &commonv1.PageRequest{PageToken: rec.CorrelationID}, Filter: &localizationv1.CountTranslationKeysRequest_Filter{Query: rec.Message}})
	return err
}

// actOnCopyAccessPoliciesID runs the action registered for kind.
func actOnCopyAccessPoliciesID(ctx context.Context, kind string, rec copyAccessPoliciesIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"crypto-key": func(ctx context.Context) error {
			return copyAccessPoliciesIDCryptoKey{client: keymanagementv1.NewCryptoKeyServiceClient(conn)}.Write(ctx, rec)
		},
		"feature-view-calculation": func(ctx context.Context) error {
			return copyAccessPoliciesIDFeatureViewCalculation{client: featurestorev1.NewFeatureViewCalculationServiceClient(conn)}.Write(ctx, rec)
		},
		"translation-key-query": func(ctx context.Context) error {
			return copyAccessPoliciesIDTranslationKeyQuery{client: localizationv1.NewTranslationKeyQueryServiceClient(conn)}.Write(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
