package main

import (
	"encoding/json"
	"fmt"
	"maps"

	"k8s.io/utils/ptr"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
	dbformysqlv1beta1 "dev.upbound.io/models/io/upbound/m/azure/dbformysql/v1beta1"
	networkv1beta1 "dev.upbound.io/models/io/upbound/m/azure/network/v1beta1"
	platformazurev1alpha1 "dev.upbound.io/models/io/upbound/platform/azure/v1alpha1"
)

const (
	networkIDLabel         = "azure.platform.upbound.io/network-id"
	subnetServiceTypeLabel = "azure.platform.upbound.io/subnet-service-type"

	compositionResourceNameAnnotation = "crossplane.io/composition-resource-name"
	externalNameAnnotation            = "crossplane.io/external-name"

	port = "3306"
)

// A testCase is one XR and what it has to render. The parameters are expected as
// they are; managementPolicies and providerConfigName are what the four Azure
// resources get.
type testCase struct {
	name   string
	xrPath string // the example to render; empty: the XR below

	xrName               string
	namespace            string
	parameters           parameters
	connectionSecretName string // spec.writeConnectionSecretToRef.name; empty: not set

	observedResources []map[string]any
	extraResources    []map[string]any

	databaseName       string   // the database object's name; empty: the one the function gives a new one
	managementPolicies []string // empty: what an XR gets that doesn't set them
	providerConfigName string   // empty: what an XR gets that doesn't set it
	connectionSecret   map[string]any
	ready              map[string]any // the XR's Ready condition
}

func (c testCase) compositionTest() metav1alpha1.CompositionTest {
	composite := map[string]any{
		"apiVersion": string(platformazurev1alpha1.SQLInstanceAPIVersionazurePlatformUpboundIoV1Alpha1),
		"kind":       string(platformazurev1alpha1.SQLInstanceKindSQLInstance),
		"metadata":   map[string]any{"name": c.xrName},
		// The five resources below, and no other.
		"spec":   map[string]any{"crossplane": map[string]any{"(length(resourceRefs))": 5}},
		"status": map[string]any{"(conditions[?type == 'Ready'] | [0])": c.ready},
	}
	spec := &metav1alpha1.CompositionTestSpec{
		CompositionPath: ptr.To("apis/mysql/composition.yaml"),
		XrdPath:         ptr.To("apis/definition.yaml"),
		TimeoutSeconds:  ptr.To(60),
		Validate:        ptr.To(false),
	}
	if c.xrPath != "" {
		spec.XrPath = ptr.To(c.xrPath)
		// The example is in another file: expect all of it.
		composite = merge(toMap(c.xr()), composite)
	} else {
		spec.Xr = ptr.To(toMap(c.xr()))
	}
	if len(c.observedResources) > 0 {
		spec.ObservedResources = &c.observedResources
	}
	if len(c.extraResources) > 0 {
		spec.ExtraResources = &c.extraResources
	}
	spec.AssertResources = &[]metav1alpha1.CompositionTestSpecAssertResourcesItem{
		composite, c.zone(), c.zoneLink(), c.server(), c.database(), c.secret(),
	}
	return metav1alpha1.CompositionTest{
		APIVersion: ptr.To(metav1alpha1.CompositionTestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.CompositionTestKindCompositionTest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(c.name)},
		Spec:       spec,
	}
}

func (c testCase) xr() platformazurev1alpha1.SQLInstance {
	xr := platformazurev1alpha1.SQLInstance{
		APIVersion: ptr.To(platformazurev1alpha1.SQLInstanceAPIVersionazurePlatformUpboundIoV1Alpha1),
		Kind:       ptr.To(platformazurev1alpha1.SQLInstanceKindSQLInstance),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(c.xrName), Namespace: ptr.To(c.namespace)},
		Spec: &platformazurev1alpha1.SQLInstanceSpec{
			Crossplane: &platformazurev1alpha1.SQLInstanceSpecCrossplane{
				CompositionSelector: &platformazurev1alpha1.SQLInstanceSpecCrossplaneCompositionSelector{
					MatchLabels: &map[string]string{"dbengine": "mysql"},
				},
			},
			Parameters: &c.parameters,
		},
	}
	if c.connectionSecretName != "" {
		xr.Spec.WriteConnectionSecretToRef = &platformazurev1alpha1.SQLInstanceSpecWriteConnectionSecretToRef{Name: ptr.To(c.connectionSecretName)}
	}
	return xr
}

// azureName is the name of the zone, its link, the server and the database: after
// the network's id, nothing after the XR.
func (c testCase) azureName() string { return c.networkID() + "-mysql" }

func (c testCase) networkID() string { return *c.parameters.NetworkRef.ID }

func (c testCase) networkLabels() *map[string]string {
	return &map[string]string{networkIDLabel: c.networkID()}
}

func (c testCase) zone() map[string]any {
	return c.azureResource(networkv1beta1.PrivateDNSZone{
		APIVersion: ptr.To(networkv1beta1.PrivateDNSZoneAPIVersionnetworkAzureMUpboundIoV1Beta1),
		Kind:       ptr.To(networkv1beta1.PrivateDNSZoneKindPrivateDNSZone),
		Metadata: &metav1.ObjectMeta{
			Name: ptr.To(c.azureName()),
			Annotations: &map[string]string{
				// Not a fixed name like the others': the zone goes by its own name.
				// Live zones are recorded under it, and Crossplane deletes a zone
				// whose composition resource name changes.
				compositionResourceNameAnnotation: c.azureName(),
				externalNameAnnotation:            c.networkID() + ".mysql.database.azure.com",
			},
			Labels: c.networkLabels(),
		},
		Spec: &networkv1beta1.PrivateDNSZoneSpec{
			ForProvider: &networkv1beta1.PrivateDNSZoneSpecForProvider{
				ResourceGroupNameSelector: &networkv1beta1.PrivateDNSZoneSpecForProviderResourceGroupNameSelector{MatchLabels: c.networkLabels()},
			},
		},
	})
}

func (c testCase) zoneLink() map[string]any {
	return c.azureResource(networkv1beta1.PrivateDNSZoneVirtualNetworkLink{
		APIVersion: ptr.To(networkv1beta1.PrivateDNSZoneVirtualNetworkLinkAPIVersionnetworkAzureMUpboundIoV1Beta1),
		Kind:       ptr.To(networkv1beta1.PrivateDNSZoneVirtualNetworkLinkKindPrivateDNSZoneVirtualNetworkLink),
		Metadata: &metav1.ObjectMeta{
			Name:        ptr.To(c.azureName()),
			Annotations: &map[string]string{compositionResourceNameAnnotation: "privatednszonevnetlink"},
		},
		Spec: &networkv1beta1.PrivateDNSZoneVirtualNetworkLinkSpec{
			ForProvider: &networkv1beta1.PrivateDNSZoneVirtualNetworkLinkSpecForProvider{
				ResourceGroupNameSelector: &networkv1beta1.PrivateDNSZoneVirtualNetworkLinkSpecForProviderResourceGroupNameSelector{MatchLabels: c.networkLabels()},
				PrivateDNSZoneNameSelector: &networkv1beta1.PrivateDNSZoneVirtualNetworkLinkSpecForProviderPrivateDNSZoneNameSelector{
					MatchControllerRef: ptr.To(true),
					MatchLabels:        c.networkLabels(),
				},
				VirtualNetworkIDSelector: &networkv1beta1.PrivateDNSZoneVirtualNetworkLinkSpecForProviderVirtualNetworkIDSelector{MatchLabels: c.networkLabels()},
			},
		},
	})
}

func (c testCase) server() map[string]any {
	subnetLabels := maps.Clone(*c.networkLabels())
	subnetLabels[subnetServiceTypeLabel] = "mysql"
	server := c.azureResource(dbformysqlv1beta1.FlexibleServer{
		APIVersion: ptr.To(dbformysqlv1beta1.FlexibleServerAPIVersiondbformysqlAzureMUpboundIoV1Beta1),
		Kind:       ptr.To(dbformysqlv1beta1.FlexibleServerKindFlexibleServer),
		Metadata: &metav1.ObjectMeta{
			Name:        ptr.To(c.azureName()),
			Annotations: &map[string]string{compositionResourceNameAnnotation: "mysqlserver"},
		},
		Spec: &dbformysqlv1beta1.FlexibleServerSpec{
			ForProvider: &dbformysqlv1beta1.FlexibleServerSpecForProvider{
				Location:            c.parameters.Region,
				AdministratorLogin:  ptr.To("mysqladmin"),
				SkuName:             ptr.To("GP_Standard_D2ds_v4"),
				BackupRetentionDays: ptr.To[float32](7),
				Storage:             &dbformysqlv1beta1.FlexibleServerSpecForProviderStorage{SizeGb: ptr.To(float32(*c.parameters.StorageGB))},
				AdministratorPasswordSecretRef: &dbformysqlv1beta1.FlexibleServerSpecForProviderAdministratorPasswordSecretRef{
					Name: c.parameters.PasswordSecretRef.Name,
					Key:  c.parameters.PasswordSecretRef.Key,
				},
				ResourceGroupNameSelector: &dbformysqlv1beta1.FlexibleServerSpecForProviderResourceGroupNameSelector{MatchLabels: c.networkLabels()},
				DelegatedSubnetIDSelector: &dbformysqlv1beta1.FlexibleServerSpecForProviderDelegatedSubnetIDSelector{MatchLabels: &subnetLabels},
				PrivateDNSZoneIDSelector: &dbformysqlv1beta1.FlexibleServerSpecForProviderPrivateDNSZoneIDSelector{
					MatchControllerRef: ptr.To(true),
					MatchLabels:        c.networkLabels(),
				},
			},
		},
	})
	absent := map[string]any{
		// The XR's version is ignored, and no password is generated.
		"(version == null)":              true,
		"(autoGeneratePassword == null)": true,
	}
	if c.parameters.Region == nil {
		absent["(location == null)"] = true
	}
	return merge(server, map[string]any{"spec": map[string]any{
		"forProvider": absent,
		// What comes before the suffix is the XR's uid.
		"writeConnectionSecretToRef": map[string]any{"(ends_with(name, '-mysql'))": true},
	}})
}

func (c testCase) database() map[string]any {
	name := c.databaseName
	if name == "" {
		name = c.azureName()
	}
	return c.azureResource(dbformysqlv1beta1.FlexibleDatabase{
		APIVersion: ptr.To(dbformysqlv1beta1.FlexibleDatabaseAPIVersiondbformysqlAzureMUpboundIoV1Beta1),
		Kind:       ptr.To(dbformysqlv1beta1.FlexibleDatabaseKindFlexibleDatabase),
		Metadata: &metav1.ObjectMeta{
			Name: ptr.To(name),
			Annotations: &map[string]string{
				compositionResourceNameAnnotation: "database",
				// What the database is called on the server.
				externalNameAnnotation: "upbound",
			},
		},
		Spec: &dbformysqlv1beta1.FlexibleDatabaseSpec{
			ForProvider: &dbformysqlv1beta1.FlexibleDatabaseSpecForProvider{
				Charset:                   ptr.To("utf8mb4"),
				Collation:                 ptr.To("utf8mb4_unicode_ci"),
				ResourceGroupNameSelector: &dbformysqlv1beta1.FlexibleDatabaseSpecForProviderResourceGroupNameSelector{MatchLabels: c.networkLabels()},
				ServerNameSelector:        &dbformysqlv1beta1.FlexibleDatabaseSpecForProviderServerNameSelector{MatchControllerRef: ptr.To(true)},
			},
		},
	})
}

func (c testCase) secret() map[string]any {
	metadata := map[string]any{"annotations": map[string]any{compositionResourceNameAnnotation: "connection-secret"}}
	if c.connectionSecretName != "" {
		metadata["name"] = c.connectionSecretName
	} else {
		metadata["generateName"] = c.xrName + "-"
	}
	return merge(map[string]any{"apiVersion": "v1", "kind": "Secret", "metadata": metadata}, c.connectionSecret)
}

// azureResource adds what all four Azure resources get to the model of one.
func (c testCase) azureResource(model any) map[string]any {
	policies, providerConfig := c.managementPolicies, c.providerConfigName
	if len(policies) == 0 {
		policies = []string{"*"}
	}
	if providerConfig == "" {
		providerConfig = "default"
	}
	return merge(toMap(model), map[string]any{"spec": map[string]any{
		"managementPolicies": policies,
		"providerConfigRef":  map[string]any{"kind": "ProviderConfig", "name": providerConfig},
	}})
}

// emptySecret is the connection Secret until the server is observed. It counts as
// not ready.
func emptySecret() map[string]any { return map[string]any{"(data == null)": true} }

func completeSecret() map[string]any {
	return secretData(map[string]string{
		"username": observedLogin,
		"password": observedPassword,
		"host":     observedHost,
		"port":     port,
	})
}

// secretData expects the keys of values and no other. The count rules out the
// absent ones too, but a failure names only what is asserted by name.
func secretData(values map[string]string, absent ...string) map[string]any {
	data := map[string]any{}
	for k, v := range values {
		data[k] = []byte(v)
	}
	for _, k := range absent {
		data["("+k+" == null)"] = true
	}
	return map[string]any{"data": data, "(length(keys(data)))": len(values)}
}

func ready() map[string]any { return map[string]any{"status": "True"} }

func nothingReady() map[string]any {
	return map[string]any{"status": "False", "(contains(message || '', 'connection-secret'))": true}
}

func waitingForServer() map[string]any {
	return map[string]any{
		"status": "False",
		"(contains(message || '', 'mysqlserver'))":       true,
		"(contains(message || '', 'connection-secret'))": false,
	}
}

// merge adds the fields of extra to base, at every depth. The keys in
// parentheses, JMESPath expressions on the object they stand in, have no place in
// a model.
func merge(base, extra map[string]any) map[string]any {
	out := maps.Clone(base)
	for k, v := range extra {
		b, isMap := out[k].(map[string]any)
		e, alsoMap := v.(map[string]any)
		if isMap && alsoMap {
			v = merge(b, e)
		}
		out[k] = v
	}
	return out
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
