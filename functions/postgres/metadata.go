package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
)

// The composition resource names. Renaming one deletes the live resource and
// creates another: for the server, an empty one.
const (
	keyZoneLink         resource.Name = "privatednszonevnetlink"
	keyServer           resource.Name = "postgresqlserver"
	keyDatabase         resource.Name = "database"
	keyConnectionSecret resource.Name = "connection-secret"
)

// keyZone is the composition resource name of the private DNS zone: the zone's
// own name, unlike the fixed ones above. It looks like a mistake, but every live
// zone is recorded under it. Under another one Crossplane deletes the zone, and
// with it the server's name resolution.
func (p *parameters) keyZone() resource.Name { return resource.Name(p.name()) }

const (
	// The Network with the same id puts these labels on its resources.
	networkIDLabel         = "azure.platform.upbound.io/network-id"
	subnetServiceTypeLabel = "azure.platform.upbound.io/subnet-service-type"

	externalNameAnnotation = "crossplane.io/external-name"
)

// name is the name of every Azure resource. It is also the server's name in
// Azure: under another one the server is a new, empty one.
func (p *parameters) name() string { return p.networkID + "-postgresql" }

func (p *parameters) metadata() *metav1.ObjectMeta {
	return &metav1.ObjectMeta{Name: ptr.To(p.name())}
}

// metadataWithExternalName is for a resource that is called something else in
// Azure.
func (p *parameters) metadataWithExternalName(externalName string) *metav1.ObjectMeta {
	m := p.metadata()
	m.Annotations = &map[string]string{externalNameAnnotation: externalName}
	return m
}

func (p *parameters) networkLabels() *map[string]string {
	return &map[string]string{networkIDLabel: p.networkID}
}
