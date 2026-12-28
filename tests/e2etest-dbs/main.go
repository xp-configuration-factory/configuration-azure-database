// Package main generates the E2ETest for SQLInstance: a MySQL and a PostgreSQL SQLInstance, each in a
// Network of its own, applied and waited for until Ready, then deleted. The ProviderConfig authenticates
// through Upbound web identity, so the test runs on an Upbound Space.
//
// The output holds the password of the servers' administrators, another one on every run: don't print or
// save the output of a run whose servers exist.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"

	"k8s.io/utils/ptr"
	"sigs.k8s.io/yaml"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
	azurev1beta1 "dev.upbound.io/models/io/upbound/m/azure/v1beta1"
	platformazurev1alpha1 "dev.upbound.io/models/io/upbound/platform/azure/v1alpha1"
)

const (
	namespace      = "default"
	region         = "westeurope"
	providerConfig = "default"

	// The ids of the two Networks, from which the names of the Azure resources derive.
	mysqlNetworkID      = "configuration-azure-database-mysql"
	postgresqlNetworkID = "configuration-azure-database-postgresql"

	passwordSecret    = "psqlsecret"
	passwordSecretKey = "password"
)

func main() {
	password, err := newPassword()
	if err != nil {
		fmt.Fprintf(os.Stderr, "generating the administrators' password: %v\n", err)
		os.Exit(1)
	}
	out, err := yaml.Marshal(map[string]any{"items": []metav1alpha1.E2ETest{e2eTest(password)}})
	if err != nil {
		fmt.Fprintf(os.Stderr, "encoding YAML: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(string(out))
}

func e2eTest(password string) metav1alpha1.E2ETest {
	manifests := []metav1alpha1.E2ETestSpecManifestsItem{
		toMap(sqlInstance("configuration-azure-database-db-mysql", "mysql", "8.0.21", 20, mysqlNetworkID,
			"configuration-azure-database-db-conn-mysql")),
		toMap(sqlInstance("configuration-azure-database-db-postgresql", "postgres", "16", 32, postgresqlNetworkID,
			"configuration-azure-database-db-conn-postgresql")),
		toMap(network("ref-azure-network-postgresql", postgresqlNetworkID, "10.0.2.0/24",
			platformazurev1alpha1.NetworkSpecParametersDatabaseSubnetsItemServiceTypepostgres)),
		toMap(network("ref-azure-network-mysql", mysqlNetworkID, "10.0.3.0/24",
			platformazurev1alpha1.NetworkSpecParametersDatabaseSubnetsItemServiceTypemysql)),
	}
	extraResources := []metav1alpha1.E2ETestSpecExtraResourcesItem{
		{
			"apiVersion": "v1",
			"kind":       "Secret",
			"metadata":   map[string]any{"name": passwordSecret, "namespace": namespace},
			"data":       map[string][]byte{passwordSecretKey: []byte(password)},
		},
		toMap(azurev1beta1.ProviderConfig{
			APIVersion: ptr.To(azurev1beta1.ProviderConfigAPIVersionazureMUpboundIoV1Beta1),
			Kind:       ptr.To(azurev1beta1.ProviderConfigKindProviderConfig),
			Metadata:   &metav1.ObjectMeta{Name: ptr.To(providerConfig), Namespace: ptr.To(namespace)},
			Spec: &azurev1beta1.ProviderConfigSpec{
				Credentials: &azurev1beta1.ProviderConfigSpecCredentials{
					Source: ptr.To(azurev1beta1.ProviderConfigSpecCredentialsSourceUpbound),
				},
				ClientID:       ptr.To("bcf40abd-283c-494b-b186-03d6c864be51"),
				TenantID:       ptr.To("b9925bc4-8383-4c37-b9d2-fa456d1bb1c7"),
				SubscriptionID: ptr.To("038f2b7c-3265-43b8-8624-c9ad5da610a8"),
			},
		}),
	}
	return metav1alpha1.E2ETest{
		APIVersion: ptr.To(metav1alpha1.E2ETestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.E2ETestKindE2ETest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To("dbs")},
		Spec: &metav1alpha1.E2ETestSpec{
			Crossplane: &metav1alpha1.E2ETestSpecCrossplane{
				Version: ptr.To("2.5.0-up.2"),
				State:   ptr.To(metav1alpha1.E2ETestSpecCrossplaneStateRunning),
				AutoUpgrade: &metav1alpha1.E2ETestSpecCrossplaneAutoUpgrade{
					Channel: ptr.To(metav1alpha1.E2ETestSpecCrossplaneAutoUpgradeChannelNone), // stay on Version
				},
			},
			DefaultConditions:     &[]string{"Ready"},
			Manifests:             &manifests,
			ExtraResources:        &extraResources,
			SetupTimeoutSeconds:   ptr.To(600),
			TimeoutSeconds:        ptr.To(4500),
			CleanupTimeoutSeconds: ptr.To(600),
			SkipDelete:            ptr.To(false),
		},
	}
}

func sqlInstance(name, engine, version string, storageGB int, networkID, connectionSecret string) platformazurev1alpha1.SQLInstance {
	return platformazurev1alpha1.SQLInstance{
		APIVersion: ptr.To(platformazurev1alpha1.SQLInstanceAPIVersionazurePlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(platformazurev1alpha1.SQLInstanceKindSQLInstance),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(name), Namespace: ptr.To(namespace)},
		Spec: &platformazurev1alpha1.SQLInstanceSpec{
			Crossplane: &platformazurev1alpha1.SQLInstanceSpecCrossplane{
				CompositionSelector: &platformazurev1alpha1.SQLInstanceSpecCrossplaneCompositionSelector{
					MatchLabels: &map[string]string{"dbengine": engine},
				},
			},
			Parameters: &platformazurev1alpha1.SQLInstanceSpecParameters{
				Region:    ptr.To(region),
				StorageGB: ptr.To(storageGB),
				Version:   ptr.To(version),
				PasswordSecretRef: &platformazurev1alpha1.SQLInstanceSpecParametersPasswordSecretRef{
					Name: ptr.To(passwordSecret),
					Key:  ptr.To(passwordSecretKey),
				},
				NetworkRef:         &platformazurev1alpha1.SQLInstanceSpecParametersNetworkRef{ID: ptr.To(networkID)},
				ManagementPolicies: &[]platformazurev1alpha1.SQLInstanceSpecParametersManagementPoliciesItem{"*"},
				ProviderConfigName: ptr.To(providerConfig),
			},
			WriteConnectionSecretToRef: &platformazurev1alpha1.SQLInstanceSpecWriteConnectionSecretToRef{Name: ptr.To(connectionSecret)},
		},
	}
}

// network has one database subnet, which is delegated to the engine serviceType.
func network(name, id, subnetRange string, serviceType platformazurev1alpha1.NetworkSpecParametersDatabaseSubnetsItemServiceType) platformazurev1alpha1.Network {
	return platformazurev1alpha1.Network{
		APIVersion: ptr.To(platformazurev1alpha1.NetworkAPIVersionazurePlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(platformazurev1alpha1.NetworkKindNetwork),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(name), Namespace: ptr.To(namespace)},
		Spec: &platformazurev1alpha1.NetworkSpec{
			Parameters: &platformazurev1alpha1.NetworkSpecParameters{
				ID:                 ptr.To(id),
				Region:             ptr.To(region),
				AddressRange:       ptr.To("10.0.0.0/16"),
				GeneralSubnetRange: ptr.To("10.0.1.0/24"),
				DatabaseSubnets: &[]platformazurev1alpha1.NetworkSpecParametersDatabaseSubnetsItem{
					{AddressRange: ptr.To(subnetRange), ServiceType: ptr.To(serviceType)},
				},
				ManagementPolicies: &[]platformazurev1alpha1.NetworkSpecParametersManagementPoliciesItem{"*"},
				ProviderConfigName: ptr.To(providerConfig),
			},
		},
	}
}

// newPassword generates the administrators' password. Azure wants 8 to 128 characters of at least three
// kinds: the prefix has all four, whatever the random part holds.
func newPassword() (string, error) {
	random := make([]byte, 24)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return "Aa1-" + hex.EncodeToString(random), nil
}

func toMap(model any) map[string]any {
	var out map[string]any
	bs, err := json.Marshal(model)
	if err == nil {
		err = json.Unmarshal(bs, &out)
	}
	if err != nil {
		panic(fmt.Sprintf("converting %T: %v", model, err))
	}
	return out
}
