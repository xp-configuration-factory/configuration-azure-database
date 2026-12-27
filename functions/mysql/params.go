package main

import (
	"strings"

	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/errors"

	platformazurev1alpha1 "dev.upbound.io/models/io/upbound/platform/azure/v1alpha1"
)

// parameters are what the XR's spec asks for, defaulted. A pointer is passed on
// as it is: nil leaves the field out, an empty value is set.
type parameters struct {
	networkID          string
	region             *string
	storageGB          int
	passwordSecretName string
	passwordSecretKey  string
	managementPolicies []string
	providerConfigName string

	// connectionSecretName is spec.writeConnectionSecretToRef.name.
	connectionSecretName *string
}

func parseParameters(xr *platformazurev1alpha1.SQLInstance) (*parameters, error) {
	if xr.Spec == nil || xr.Spec.Parameters == nil {
		return nil, errors.New("required but not set: spec.parameters")
	}
	in := xr.Spec.Parameters
	network := ptr.Deref(in.NetworkRef, platformazurev1alpha1.SQLInstanceSpecParametersNetworkRef{})
	password := ptr.Deref(in.PasswordSecretRef, platformazurev1alpha1.SQLInstanceSpecParametersPasswordSecretRef{})

	var missing []string
	if network.ID == nil {
		missing = append(missing, "spec.parameters.networkRef.id")
	}
	if in.StorageGB == nil {
		missing = append(missing, "spec.parameters.storageGB")
	}
	// The API requires a version, but the server doesn't get it: Azure picks one.
	if in.Version == nil {
		missing = append(missing, "spec.parameters.version")
	}
	if password.Name == nil {
		missing = append(missing, "spec.parameters.passwordSecretRef.name")
	}
	if password.Key == nil {
		missing = append(missing, "spec.parameters.passwordSecretRef.key")
	}
	if len(missing) > 0 {
		return nil, errors.Errorf("required but not set: %s", strings.Join(missing, ", "))
	}

	p := &parameters{
		networkID:          *network.ID,
		region:             in.Region,
		storageGB:          *in.StorageGB,
		passwordSecretName: *password.Name,
		passwordSecretKey:  *password.Key,
		providerConfigName: ptr.Deref(in.ProviderConfigName, ""),
	}
	for _, m := range ptr.Deref(in.ManagementPolicies, nil) {
		p.managementPolicies = append(p.managementPolicies, string(m))
	}
	if len(p.managementPolicies) == 0 {
		p.managementPolicies = []string{"*"}
	}
	if p.providerConfigName == "" {
		p.providerConfigName = "default"
	}
	if ref := xr.Spec.WriteConnectionSecretToRef; ref != nil {
		p.connectionSecretName = ref.Name
	}
	return p, nil
}

// policies converts the management policies to a model's enum type.
func policies[T ~string](p *parameters) *[]T {
	out := make([]T, len(p.managementPolicies))
	for i, m := range p.managementPolicies {
		out[i] = T(m)
	}
	return &out
}

// providerConfigRef refers to the XR's ProviderConfig, in the type of the model
// it is used in.
func providerConfigRef[T ~struct {
	Kind *string `json:"kind,omitempty"`
	Name *string `json:"name,omitempty"`
}](p *parameters) *T {
	return &T{Kind: ptr.To("ProviderConfig"), Name: ptr.To(p.providerConfigName)}
}
