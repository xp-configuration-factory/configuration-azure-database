package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	dbformysqlv1beta1 "dev.upbound.io/models/io/upbound/m/azure/dbformysql/v1beta1"
)

// database is the database upbound on the server.
type database struct{ noValidate }

func (database) Build(in *input) (built, error) {
	resources, err := toComposedResources(map[resource.Name]any{
		keyDatabase: &dbformysqlv1beta1.FlexibleDatabase{
			APIVersion: ptr.To(dbformysqlv1beta1.FlexibleDatabaseAPIVersiondbformysqlAzureMUpboundIoV1Beta1),
			Kind:       ptr.To(dbformysqlv1beta1.FlexibleDatabaseKindFlexibleDatabase),
			Metadata:   in.metadataWithExternalName("upbound"),
			Spec: &dbformysqlv1beta1.FlexibleDatabaseSpec{
				ManagementPolicies: policies[dbformysqlv1beta1.FlexibleDatabaseSpecManagementPoliciesItem](in.parameters),
				ProviderConfigRef:  providerConfigRef[dbformysqlv1beta1.FlexibleDatabaseSpecProviderConfigRef](in.parameters),
				ForProvider: &dbformysqlv1beta1.FlexibleDatabaseSpecForProvider{
					Charset:                   ptr.To("utf8mb4"),
					Collation:                 ptr.To("utf8mb4_unicode_ci"),
					ServerNameSelector:        &dbformysqlv1beta1.FlexibleDatabaseSpecForProviderServerNameSelector{MatchControllerRef: ptr.To(true)},
					ResourceGroupNameSelector: &dbformysqlv1beta1.FlexibleDatabaseSpecForProviderResourceGroupNameSelector{MatchLabels: in.networkLabels()},
				},
			},
		},
	})
	return built{resources: resources}, err
}
