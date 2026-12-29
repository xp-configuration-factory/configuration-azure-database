package main

import (
	"k8s.io/utils/ptr"

	platformazurev1alpha1 "dev.upbound.io/models/io/upbound/platform/azure/v1alpha1"
)

// testCases are the shipped example and one XR per input shape and state of the
// server.
func testCases() []testCase {
	return []testCase{
		{
			name:      "pg-flexibleserver",
			xrPath:    "examples/postgres-xr.yaml",
			xrName:    "configuration-azure-database-db-postgresql",
			namespace: "default",
			parameters: parameters{
				Region:             ptr.To("westus"),
				StorageGB:          ptr.To(32),
				Version:            ptr.To("16"),
				ManagementPolicies: &[]managementPolicy{"*"},
				ProviderConfigName: ptr.To("default"), // from the XRD
				PasswordSecretRef:  passwordSecretRef("psqlsecret", "password"),
				NetworkRef:         networkRef("configuration-azure-database"),
			},
			connectionSecretName: "configuration-azure-database-db-conn-postgresql",
			connectionSecret:     emptySecret(),
			ready:                nothingReady(),
		},
		{
			// Every parameter has a value that is neither its default nor an
			// example's.
			name:      "postgres-every-parameter",
			xrName:    "orders",
			namespace: "shop",
			parameters: parameters{
				Region:             ptr.To("swedencentral"),
				StorageGB:          ptr.To(512),
				Version:            ptr.To("15"),
				ManagementPolicies: &[]managementPolicy{"Observe"},
				ProviderConfigName: ptr.To("other"),
				PasswordSecretRef:  passwordSecretRef("orders-admin", "admin-password"),
				NetworkRef:         networkRef("hub-7"),
			},
			connectionSecretName: "orders-connection",
			managementPolicies:   []string{"Observe"},
			providerConfigName:   "other",
			connectionSecret:     emptySecret(),
			ready:                nothingReady(),
		},
		{
			// No region, no managementPolicies, no providerConfigName, and no name
			// for the connection Secret.
			name:      "postgres-defaults",
			xrName:    "minimal",
			namespace: "shop",
			parameters: parameters{
				StorageGB:         ptr.To(64),
				Version:           ptr.To("15"),
				PasswordSecretRef: passwordSecretRef("minimal-admin", "secret"),
				NetworkRef:        networkRef("hub-8"),
			},
			connectionSecret: emptySecret(),
			ready:            nothingReady(),
		},
		{
			// An empty managementPolicies or providerConfigName counts as unset; an
			// empty region or version is passed on.
			name:      "postgres-empty-values",
			xrName:    "empty",
			namespace: "shop",
			parameters: parameters{
				Region:             ptr.To(""),
				StorageGB:          ptr.To(64),
				Version:            ptr.To(""),
				ManagementPolicies: &[]managementPolicy{},
				ProviderConfigName: ptr.To(""),
				PasswordSecretRef:  passwordSecretRef("empty-admin", "secret"),
				NetworkRef:         networkRef("hub-8"),
			},
			connectionSecretName: "empty-connection",
			connectionSecret:     emptySecret(),
			ready:                nothingReady(),
		},
		// The server exists, but has neither an address nor a password yet: the
		// connection Secret has no key for them, so that a workload waits for them
		// instead of reading an empty value. Only the server holds the XR back.
		observedCase("postgres-server-being-created", observedState{
			server:           creatingStatus(),
			connectionSecret: secretData(map[string]string{"username": observedLogin, "port": port}, "host", "password"),
			ready:            waitingForServer(),
		}),
		// A server that publishes no password: the connection Secret has the rest,
		// and the XR is Ready.
		observedCase("postgres-no-password", observedState{
			server:           createdStatus(true),
			connectionSecret: secretData(map[string]string{"username": observedLogin, "host": observedHost, "port": port}),
			ready:            ready(),
		}),
		// The server is observed but not Ready yet: the connection Secret is
		// complete, and only the server holds the XR back.
		observedCase("postgres-server-observed", observedState{
			server:            createdStatus(false),
			publishesPassword: true,
			connectionSecret:  completeSecret(),
			ready:             waitingForServer(),
		}),
		observedCase("postgres-all-ready", observedState{
			server:            createdStatus(true),
			publishesPassword: true,
			connectionSecret:  completeSecret(),
			ready:             ready(),
		}),
		// A database object from when they were all called "upbound" keeps that
		// name. Crossplane recognizes it by its composition resource name, and
		// would delete it, and the database with it, if that changed.
		observedCase("postgres-database-object-named-upbound", observedState{
			server:            createdStatus(true),
			publishesPassword: true,
			databaseName:      "upbound",
			connectionSecret:  completeSecret(),
			ready:             ready(),
		}),
		// The smallest and the largest storage that the function accepts.
		storageCase("postgres-storage-32", 32),
		storageCase("postgres-storage-2048", 2048),
	}
}

func storageCase(name string, storageGB int) testCase {
	return testCase{
		name:      name,
		xrName:    "storage",
		namespace: "shop",
		parameters: parameters{
			StorageGB:         ptr.To(storageGB),
			Version:           ptr.To("15"),
			PasswordSecretRef: passwordSecretRef("storage-admin", "secret"),
			NetworkRef:        networkRef("hub-8"),
		},
		connectionSecretName: "storage-connection",
		connectionSecret:     emptySecret(),
		ready:                nothingReady(),
	}
}

type (
	parameters       = platformazurev1alpha1.SQLInstanceSpecParameters
	managementPolicy = platformazurev1alpha1.SQLInstanceSpecParametersManagementPoliciesItem
)

func passwordSecretRef(name, key string) *platformazurev1alpha1.SQLInstanceSpecParametersPasswordSecretRef {
	return &platformazurev1alpha1.SQLInstanceSpecParametersPasswordSecretRef{Name: ptr.To(name), Key: ptr.To(key)}
}

func networkRef(id string) *platformazurev1alpha1.SQLInstanceSpecParametersNetworkRef {
	return &platformazurev1alpha1.SQLInstanceSpecParametersNetworkRef{ID: ptr.To(id)}
}
