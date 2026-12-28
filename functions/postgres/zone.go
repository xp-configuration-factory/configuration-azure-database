package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	networkv1beta1 "dev.upbound.io/models/io/upbound/m/azure/network/v1beta1"
)

// zone is the private DNS zone that resolves the server's address.
type zone struct{ noValidate }

func (zone) Build(in *input) (built, error) {
	meta := in.metadataWithExternalName(in.networkID + ".postgres.database.azure.com")
	meta.Labels = in.networkLabels()
	resources, err := toComposedResources(map[resource.Name]any{
		in.keyZone(): &networkv1beta1.PrivateDNSZone{
			APIVersion: ptr.To(networkv1beta1.PrivateDNSZoneAPIVersionnetworkAzureMUpboundIoV1Beta1),
			Kind:       ptr.To(networkv1beta1.PrivateDNSZoneKindPrivateDNSZone),
			Metadata:   meta,
			Spec: &networkv1beta1.PrivateDNSZoneSpec{
				ManagementPolicies: policies[networkv1beta1.PrivateDNSZoneSpecManagementPoliciesItem](in.parameters),
				ProviderConfigRef:  providerConfigRef[networkv1beta1.PrivateDNSZoneSpecProviderConfigRef](in.parameters),
				ForProvider: &networkv1beta1.PrivateDNSZoneSpecForProvider{
					ResourceGroupNameSelector: &networkv1beta1.PrivateDNSZoneSpecForProviderResourceGroupNameSelector{MatchLabels: in.networkLabels()},
				},
			},
		},
	})
	return built{resources: resources}, err
}

// zoneLink makes the zone known in the virtual network. It has no gate on the
// zone: its selectors wait for it.
type zoneLink struct{ noValidate }

func (zoneLink) Build(in *input) (built, error) {
	resources, err := toComposedResources(map[resource.Name]any{
		keyZoneLink: &networkv1beta1.PrivateDNSZoneVirtualNetworkLink{
			APIVersion: ptr.To(networkv1beta1.PrivateDNSZoneVirtualNetworkLinkAPIVersionnetworkAzureMUpboundIoV1Beta1),
			Kind:       ptr.To(networkv1beta1.PrivateDNSZoneVirtualNetworkLinkKindPrivateDNSZoneVirtualNetworkLink),
			Metadata:   in.metadata(),
			Spec: &networkv1beta1.PrivateDNSZoneVirtualNetworkLinkSpec{
				ManagementPolicies: policies[networkv1beta1.PrivateDNSZoneVirtualNetworkLinkSpecManagementPoliciesItem](in.parameters),
				ProviderConfigRef:  providerConfigRef[networkv1beta1.PrivateDNSZoneVirtualNetworkLinkSpecProviderConfigRef](in.parameters),
				ForProvider: &networkv1beta1.PrivateDNSZoneVirtualNetworkLinkSpecForProvider{
					ResourceGroupNameSelector: &networkv1beta1.PrivateDNSZoneVirtualNetworkLinkSpecForProviderResourceGroupNameSelector{MatchLabels: in.networkLabels()},
					PrivateDNSZoneNameSelector: &networkv1beta1.PrivateDNSZoneVirtualNetworkLinkSpecForProviderPrivateDNSZoneNameSelector{
						// An SQLInstance of the other engine on this network labels its
						// zone the same.
						MatchControllerRef: ptr.To(true),
						MatchLabels:        in.networkLabels(),
					},
					VirtualNetworkIDSelector: &networkv1beta1.PrivateDNSZoneVirtualNetworkLinkSpecForProviderVirtualNetworkIDSelector{MatchLabels: in.networkLabels()},
				},
			},
		},
	})
	return built{resources: resources}, err
}
