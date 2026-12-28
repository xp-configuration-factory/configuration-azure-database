package main

import (
	"k8s.io/utils/ptr"
)

// What the cases with observed resources share. An observed resource counts only
// with a name and in the XR's namespace; the renderer ignores any other without
// a word.
const (
	observedNamespace = "billing"
	observedNetworkID = "hub-9"
	observedName      = observedNetworkID + "-postgresql"
	observedHost      = observedNetworkID + ".postgres.database.azure.com"
	// Not the login the function sets, to tell which of the two reaches the
	// connection Secret.
	observedLogin    = "observedadmin"
	observedPassword = "observed-password"
	// The provider's own connection Secret, from which Crossplane reads the
	// server's connection details.
	serverConnectionSecret = "observed-server-connection"
)

// observedState is what differs between the cases with observed resources.
type observedState struct {
	server            map[string]any // the server's status
	publishesPassword bool
	databaseName      string // the database object's name; empty: the one the function gives a new one
	connectionSecret  map[string]any
	ready             map[string]any
}

func observedCase(name string, state observedState) testCase {
	databaseName := state.databaseName
	if databaseName == "" {
		databaseName = observedName
	}
	server := observed("dbforpostgresql", "FlexibleServer", "postgresqlserver", observedName, state.server)
	server["spec"] = map[string]any{
		"forProvider":                map[string]any{"administratorLogin": observedLogin},
		"writeConnectionSecretToRef": map[string]any{"name": serverConnectionSecret},
	}
	c := testCase{
		name:      name,
		xrName:    "invoices",
		namespace: observedNamespace,
		parameters: parameters{
			StorageGB:         ptr.To(64),
			Version:           ptr.To("15"),
			PasswordSecretRef: passwordSecretRef("invoices-admin", "pw"),
			NetworkRef:        networkRef(observedNetworkID),
		},
		connectionSecretName: "invoices-connection",
		observedResources: []map[string]any{
			server,
			observed("network", "PrivateDNSZone", observedName, observedName, readyStatus()),
			observed("network", "PrivateDNSZoneVirtualNetworkLink", "privatednszonevnetlink", observedName, readyStatus()),
			observed("dbforpostgresql", "FlexibleServerDatabase", "database", databaseName, readyStatus()),
		},
		databaseName:     state.databaseName,
		connectionSecret: state.connectionSecret,
		ready:            state.ready,
	}
	if state.publishesPassword {
		c.extraResources = []map[string]any{{
			"apiVersion": "v1",
			"kind":       "Secret",
			"metadata":   map[string]any{"name": serverConnectionSecret, "namespace": observedNamespace},
			"data":       map[string][]byte{"attribute.administrator_password": []byte(observedPassword)},
		}}
	}
	return c
}

func observed(service, kind, resourceName, name string, status map[string]any) map[string]any {
	return map[string]any{
		"apiVersion": service + ".azure.m.upbound.io/v1beta1",
		"kind":       kind,
		"metadata": map[string]any{
			"name":        name,
			"namespace":   observedNamespace,
			"annotations": map[string]any{compositionResourceNameAnnotation: resourceName},
		},
		"status": status,
	}
}

func readyStatus() map[string]any {
	condition := func(kind, reason string) map[string]any {
		return map[string]any{"type": kind, "status": "True", "reason": reason, "lastTransitionTime": "2026-01-01T00:00:00Z"}
	}
	return map[string]any{"conditions": []any{condition("Ready", "Available"), condition("Synced", "ReconcileSuccess")}}
}

// creatingStatus has no address: Azure reports it only once it has created the
// server.
func creatingStatus() map[string]any {
	return map[string]any{"atProvider": map[string]any{"location": "westeurope"}}
}

func createdStatus(isReady bool) map[string]any {
	status := map[string]any{}
	if isReady {
		status = readyStatus()
	}
	status["atProvider"] = map[string]any{"fqdn": observedHost}
	return status
}
