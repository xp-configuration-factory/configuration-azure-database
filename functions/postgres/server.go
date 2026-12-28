package main

import (
	"slices"

	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/errors"
	"github.com/crossplane/function-sdk-go/resource"

	dbforpostgresqlv1beta1 "dev.upbound.io/models/io/upbound/m/azure/dbforpostgresql/v1beta1"
)

// supportedStorageGB is the storage Azure offers for a PostgreSQL flexible
// server, in GiB.
var supportedStorageGB = []int{32, 64, 128, 256, 512, 1024, 2048}

// server is the PostgreSQL flexible server. It has no gate on the zone and the
// network: its selectors wait for them.
type server struct{}

func (server) Validate(in *input) error {
	if !slices.Contains(supportedStorageGB, in.storageGB) {
		return errors.New("storageGB supported values are 32,64,128,256,512,1024,2048")
	}
	return nil
}

func (server) Build(in *input) (built, error) {
	subnetLabels := in.networkLabels()
	(*subnetLabels)[subnetServiceTypeLabel] = "postgres"
	resources, err := toComposedResources(map[resource.Name]any{
		keyServer: &dbforpostgresqlv1beta1.FlexibleServer{
			APIVersion: ptr.To(dbforpostgresqlv1beta1.FlexibleServerAPIVersiondbforpostgresqlAzureMUpboundIoV1Beta1),
			Kind:       ptr.To(dbforpostgresqlv1beta1.FlexibleServerKindFlexibleServer),
			Metadata:   in.metadata(),
			Spec: &dbforpostgresqlv1beta1.FlexibleServerSpec{
				ManagementPolicies: policies[dbforpostgresqlv1beta1.FlexibleServerSpecManagementPoliciesItem](in.parameters),
				ProviderConfigRef:  providerConfigRef[dbforpostgresqlv1beta1.FlexibleServerSpecProviderConfigRef](in.parameters),
				ForProvider: &dbforpostgresqlv1beta1.FlexibleServerSpecForProvider{
					Location:           in.region,
					Version:            in.version,
					AdministratorLogin: ptr.To("psqladmin"),
					// While the Secret in administratorPasswordSecretRef holds no password,
					// the provider generates one and writes it there.
					AutoGeneratePassword:       ptr.To(true),
					SkuName:                    ptr.To("GP_Standard_D4s_v3"),
					StorageMb:                  ptr.To(float32(in.storageGB * 1024)),
					PublicNetworkAccessEnabled: ptr.To(false),
					AdministratorPasswordSecretRef: &dbforpostgresqlv1beta1.FlexibleServerSpecForProviderAdministratorPasswordSecretRef{
						Name: ptr.To(in.passwordSecretName),
						Key:  ptr.To(in.passwordSecretKey),
					},
					ResourceGroupNameSelector: &dbforpostgresqlv1beta1.FlexibleServerSpecForProviderResourceGroupNameSelector{MatchLabels: in.networkLabels()},
					DelegatedSubnetIDSelector: &dbforpostgresqlv1beta1.FlexibleServerSpecForProviderDelegatedSubnetIDSelector{MatchLabels: subnetLabels},
					PrivateDNSZoneIDSelector: &dbforpostgresqlv1beta1.FlexibleServerSpecForProviderPrivateDNSZoneIDSelector{
						// An SQLInstance of the other engine on this network labels its
						// zone the same.
						MatchControllerRef: ptr.To(true),
						MatchLabels:        in.networkLabels(),
					},
				},
				// Crossplane reads the server's connection details from this
				// Secret, and connectionSecret gets them from there.
				WriteConnectionSecretToRef: &dbforpostgresqlv1beta1.FlexibleServerSpecWriteConnectionSecretToRef{
					Name: ptr.To(in.uid + "-postgresql"),
				},
			},
		},
	})
	return built{resources: resources}, err
}
