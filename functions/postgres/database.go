package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	dbforpostgresqlv1beta1 "dev.upbound.io/models/io/upbound/m/azure/dbforpostgresql/v1beta1"
)

// database is the database upbound on the server.
type database struct{ noValidate }

func (database) Build(in *input) (built, error) {
	resources, err := toComposedResources(map[resource.Name]any{
		keyDatabase: &dbforpostgresqlv1beta1.FlexibleServerDatabase{
			APIVersion: ptr.To(dbforpostgresqlv1beta1.FlexibleServerDatabaseAPIVersiondbforpostgresqlAzureMUpboundIoV1Beta1),
			Kind:       ptr.To(dbforpostgresqlv1beta1.FlexibleServerDatabaseKindFlexibleServerDatabase),
			Metadata:   in.metadataWithExternalName("upbound"),
			Spec: &dbforpostgresqlv1beta1.FlexibleServerDatabaseSpec{
				ManagementPolicies: policies[dbforpostgresqlv1beta1.FlexibleServerDatabaseSpecManagementPoliciesItem](in.parameters),
				ProviderConfigRef:  providerConfigRef[dbforpostgresqlv1beta1.FlexibleServerDatabaseSpecProviderConfigRef](in.parameters),
				ForProvider: &dbforpostgresqlv1beta1.FlexibleServerDatabaseSpecForProvider{
					Charset:          ptr.To("utf8"),
					Collation:        ptr.To("en_US.utf8"),
					ServerIDSelector: &dbforpostgresqlv1beta1.FlexibleServerDatabaseSpecForProviderServerIDSelector{MatchControllerRef: ptr.To(true)},
				},
			},
		},
	})
	return built{resources: resources}, err
}
