package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/errors"
	"github.com/crossplane/function-sdk-go/resource"

	dbformysqlv1beta1 "dev.upbound.io/models/io/upbound/m/azure/dbformysql/v1beta1"
)

// The storage Azure offers for a MySQL flexible server, in GiB.
const (
	minStorageGB = 20
	maxStorageGB = 16384
)

// server is the MySQL flexible server. It has no gate on the zone and the
// network: its selectors wait for them.
type server struct{}

func (server) Validate(in *input) error {
	if in.storageGB < minStorageGB || in.storageGB > maxStorageGB {
		return errors.Errorf("storageGB supported values for MySQL FlexibleServer are between %d and %d", minStorageGB, maxStorageGB)
	}
	return nil
}

func (server) Build(in *input) (built, error) {
	subnetLabels := in.networkLabels()
	(*subnetLabels)[subnetServiceTypeLabel] = "mysql"
	resources, err := toComposedResources(map[resource.Name]any{
		keyServer: &dbformysqlv1beta1.FlexibleServer{
			APIVersion: ptr.To(dbformysqlv1beta1.FlexibleServerAPIVersiondbformysqlAzureMUpboundIoV1Beta1),
			Kind:       ptr.To(dbformysqlv1beta1.FlexibleServerKindFlexibleServer),
			Metadata:   in.metadata(),
			Spec: &dbformysqlv1beta1.FlexibleServerSpec{
				ManagementPolicies: policies[dbformysqlv1beta1.FlexibleServerSpecManagementPoliciesItem](in.parameters),
				ProviderConfigRef:  providerConfigRef[dbformysqlv1beta1.FlexibleServerSpecProviderConfigRef](in.parameters),
				ForProvider: &dbformysqlv1beta1.FlexibleServerSpecForProvider{
					Location:            in.region,
					Version:             in.version,
					AdministratorLogin:  ptr.To("mysqladmin"),
					SkuName:             ptr.To("GP_Standard_D2ds_v4"),
					BackupRetentionDays: ptr.To[float32](7),
					Storage:             &dbformysqlv1beta1.FlexibleServerSpecForProviderStorage{SizeGb: ptr.To(float32(in.storageGB))},
					AdministratorPasswordSecretRef: &dbformysqlv1beta1.FlexibleServerSpecForProviderAdministratorPasswordSecretRef{
						Name: ptr.To(in.passwordSecretName),
						Key:  ptr.To(in.passwordSecretKey),
					},
					ResourceGroupNameSelector: &dbformysqlv1beta1.FlexibleServerSpecForProviderResourceGroupNameSelector{MatchLabels: in.networkLabels()},
					DelegatedSubnetIDSelector: &dbformysqlv1beta1.FlexibleServerSpecForProviderDelegatedSubnetIDSelector{MatchLabels: subnetLabels},
					PrivateDNSZoneIDSelector: &dbformysqlv1beta1.FlexibleServerSpecForProviderPrivateDNSZoneIDSelector{
						// An SQLInstance of the other engine on this network labels its
						// zone the same.
						MatchControllerRef: ptr.To(true),
						MatchLabels:        in.networkLabels(),
					},
				},
				// Crossplane reads the server's connection details from this
				// Secret, and connectionSecret gets them from there.
				WriteConnectionSecretToRef: &dbformysqlv1beta1.FlexibleServerSpecWriteConnectionSecretToRef{
					Name: ptr.To(in.uid + "-mysql"),
				},
			},
		},
	})
	return built{resources: resources}, err
}
