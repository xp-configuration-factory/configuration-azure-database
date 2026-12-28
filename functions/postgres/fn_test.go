package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"

	"github.com/crossplane/function-sdk-go/logging"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/resource"
)

func mustResource(t *testing.T, v any) *fnv1.Resource {
	t.Helper()
	bs, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return &fnv1.Resource{Resource: resource.MustStructJSON(string(bs))}
}

// xr is an SQLInstance with this spec, in the namespace team-a.
func xr(t *testing.T, spec map[string]any) *fnv1.Resource {
	t.Helper()
	return mustResource(t, map[string]any{
		"apiVersion": "azure.platform.upbound.io/v1alpha1",
		"kind":       "SQLInstance",
		"metadata":   map[string]any{"name": "orders", "namespace": "team-a", "uid": "0b1c"},
		"spec":       spec,
	})
}

// with is a spec with the required parameters and these.
func with(parameters map[string]any) map[string]any {
	p := map[string]any{
		"storageGB":         64,
		"version":           "15",
		"passwordSecretRef": map[string]any{"name": "orders-admin", "key": "pw"},
		"networkRef":        map[string]any{"id": "hub"},
	}
	maps.Copy(p, parameters)
	return map[string]any{"parameters": p}
}

// without is a spec with the required parameters but the one at this path.
func without(path ...string) map[string]any {
	spec := with(nil)
	at := spec["parameters"].(map[string]any)
	for _, k := range path[:len(path)-1] {
		at = at[k].(map[string]any)
	}
	delete(at, path[len(path)-1])
	return spec
}

func run(t *testing.T, req *fnv1.RunFunctionRequest) *fnv1.RunFunctionResponse {
	t.Helper()
	rsp, err := (&Function{log: logging.NewNopLogger()}).RunFunction(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return rsp
}

func fatals(rsp *fnv1.RunFunctionResponse) []string {
	var msgs []string
	for _, r := range rsp.GetResults() {
		if r.GetSeverity() == fnv1.Severity_SEVERITY_FATAL {
			msgs = append(msgs, r.GetMessage())
		}
	}
	return msgs
}

// wantResources are the complete resources of an XR with only the required
// parameters, by composition resource name.
func wantResources() map[string]map[string]any {
	labels := func() map[string]any { return map[string]any{"azure.platform.upbound.io/network-id": "hub"} }
	byNetwork := func() map[string]any { return map[string]any{"matchLabels": labels()} }
	zoneSelector := func() map[string]any { return map[string]any{"matchControllerRef": true, "matchLabels": labels()} }
	spec := func(forProvider map[string]any) map[string]any {
		return map[string]any{
			"managementPolicies": []any{"*"},
			"providerConfigRef":  map[string]any{"kind": "ProviderConfig", "name": "default"},
			"forProvider":        forProvider,
		}
	}
	serverSpec := spec(map[string]any{
		"administratorLogin":             "psqladmin",
		"administratorPasswordSecretRef": map[string]any{"name": "orders-admin", "key": "pw"},
		"autoGeneratePassword":           true,
		"skuName":                        "GP_Standard_D4s_v3",
		"storageMb":                      float64(65536),
		"publicNetworkAccessEnabled":     false,
		"version":                        "15",
		"resourceGroupNameSelector":      byNetwork(),
		"delegatedSubnetIdSelector": map[string]any{"matchLabels": map[string]any{
			"azure.platform.upbound.io/network-id":          "hub",
			"azure.platform.upbound.io/subnet-service-type": "postgres",
		}},
		"privateDnsZoneIdSelector": zoneSelector(),
	})
	serverSpec["writeConnectionSecretToRef"] = map[string]any{"name": "0b1c-postgresql"}

	return map[string]map[string]any{
		"hub-postgresql": {
			"apiVersion": "network.azure.m.upbound.io/v1beta1",
			"kind":       "PrivateDNSZone",
			"metadata": map[string]any{
				"name":        "hub-postgresql",
				"labels":      labels(),
				"annotations": map[string]any{"crossplane.io/external-name": "hub.postgres.database.azure.com"},
			},
			"spec": spec(map[string]any{"resourceGroupNameSelector": byNetwork()}),
		},
		"privatednszonevnetlink": {
			"apiVersion": "network.azure.m.upbound.io/v1beta1",
			"kind":       "PrivateDNSZoneVirtualNetworkLink",
			"metadata":   map[string]any{"name": "hub-postgresql"},
			"spec": spec(map[string]any{
				"resourceGroupNameSelector":  byNetwork(),
				"privateDnsZoneNameSelector": zoneSelector(),
				"virtualNetworkIdSelector":   byNetwork(),
			}),
		},
		"postgresqlserver": {
			"apiVersion": "dbforpostgresql.azure.m.upbound.io/v1beta1",
			"kind":       "FlexibleServer",
			"metadata":   map[string]any{"name": "hub-postgresql"},
			"spec":       serverSpec,
		},
		"database": {
			"apiVersion": "dbforpostgresql.azure.m.upbound.io/v1beta1",
			"kind":       "FlexibleServerDatabase",
			"metadata": map[string]any{
				"name":        "hub-postgresql",
				"annotations": map[string]any{"crossplane.io/external-name": "upbound"},
			},
			"spec": spec(map[string]any{
				"charset":          "utf8",
				"collation":        "en_US.utf8",
				"serverIdSelector": map[string]any{"matchControllerRef": true},
			}),
		},
		"connection-secret": {
			"apiVersion": "v1",
			"kind":       "Secret",
			"metadata":   map[string]any{"namespace": "team-a"},
		},
	}
}

// Every resource is compared whole: a default that the function doesn't set, or
// an empty value that is dropped, is a change to a live database.
func TestResources(t *testing.T) {
	type resources = map[string]map[string]any
	serverForProvider := func(want resources) map[string]any {
		return want["postgresqlserver"]["spec"].(map[string]any)["forProvider"].(map[string]any)
	}
	azure := []string{"hub-postgresql", "privatednszonevnetlink", "postgresqlserver", "database"}
	named := with(nil)
	named["writeConnectionSecretToRef"] = map[string]any{"name": "orders-connection"}

	type testCase struct {
		spec map[string]any
		edit func(want resources)
	}
	cases := map[string]testCase{
		"OnlyRequired": {with(nil), func(resources) {}},
		"Region": {with(map[string]any{"region": "westeurope"}), func(want resources) {
			serverForProvider(want)["location"] = "westeurope"
		}},
		"EmptyValues": {
			with(map[string]any{"region": "", "version": "", "managementPolicies": []any{}, "providerConfigName": ""}),
			func(want resources) {
				serverForProvider(want)["location"] = ""
				serverForProvider(want)["version"] = ""
			},
		},
		"PoliciesAndProviderConfig": {
			with(map[string]any{"managementPolicies": []any{"Create", "Observe"}, "providerConfigName": "other"}),
			func(want resources) {
				for _, name := range azure {
					spec := want[name]["spec"].(map[string]any)
					spec["managementPolicies"] = []any{"Create", "Observe"}
					spec["providerConfigRef"] = map[string]any{"kind": "ProviderConfig", "name": "other"}
				}
			},
		},
		"Version": {with(map[string]any{"version": "16"}), func(want resources) {
			serverForProvider(want)["version"] = "16"
		}},
		// The API requires a version, the function doesn't.
		"NoVersion": {without("version"), func(want resources) {
			delete(serverForProvider(want), "version")
		}},
		"ConnectionSecretName": {named, func(want resources) {
			want["connection-secret"]["metadata"].(map[string]any)["name"] = "orders-connection"
		}},
	}
	for _, gb := range []int{32, 64, 128, 256, 512, 1024, 2048} {
		cases[fmt.Sprintf("Storage%d", gb)] = testCase{
			with(map[string]any{"storageGB": gb}),
			func(want resources) { serverForProvider(want)["storageMb"] = float64(gb * 1024) },
		}
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rsp := run(t, &fnv1.RunFunctionRequest{Observed: &fnv1.State{Composite: xr(t, tc.spec)}})
			if r := rsp.GetResults(); len(r) != 0 {
				t.Fatalf("results: want none, got %v", r)
			}
			want := wantResources()
			tc.edit(want)
			got := resources{}
			for n, r := range rsp.GetDesired().GetResources() {
				got[n] = r.GetResource().AsMap()
				if r.GetReady() != fnv1.Ready_READY_UNSPECIFIED {
					t.Errorf("%s: readiness is set, want it left to a later step", n)
				}
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("composed resources (-want +got):\n%s", diff)
			}
			if s := rsp.GetDesired().GetComposite().GetResource().AsMap()["status"]; s != nil {
				t.Errorf("status: want none, got %v", s)
			}
		})
	}
}

// The Secret has data, and is ready, as soon as the server is observed. A key
// without a value yet is left out. The other resources don't change.
func TestConnectionSecret(t *testing.T) {
	encoded := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	const passwordKey = "attribute.administrator_password"
	cases := map[string]struct {
		server  map[string]any
		details map[string][]byte
		want    map[string]any
	}{
		"NoAddressAndNoPassword": {
			map[string]any{"spec": map[string]any{"forProvider": map[string]any{"administratorLogin": "observed"}}},
			nil,
			map[string]any{"username": encoded("observed"), "port": encoded("5432")},
		},
		"EmptyAddressAndPassword": {
			map[string]any{
				"spec":   map[string]any{"forProvider": map[string]any{"administratorLogin": "observed"}},
				"status": map[string]any{"atProvider": map[string]any{"fqdn": ""}},
			},
			map[string][]byte{passwordKey: {}},
			map[string]any{"username": encoded("observed"), "password": "", "port": encoded("5432")},
		},
		"NoLogin": {map[string]any{}, nil, map[string]any{"username": "", "port": encoded("5432")}},
		"AddressAndPassword": {
			map[string]any{
				"spec":   map[string]any{"forProvider": map[string]any{"administratorLogin": "observed"}},
				"status": map[string]any{"atProvider": map[string]any{"fqdn": "hub.example.org"}},
			},
			map[string][]byte{passwordKey: []byte("p\xff+/="), "other": []byte("x")},
			map[string]any{
				"username": encoded("observed"),
				"password": encoded("p\xff+/="),
				"host":     encoded("hub.example.org"),
				"port":     encoded("5432"),
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			observed := map[string]any{"apiVersion": "dbforpostgresql.azure.m.upbound.io/v1beta1", "kind": "FlexibleServer"}
			maps.Copy(observed, tc.server)
			server := mustResource(t, observed)
			server.ConnectionDetails = tc.details
			rsp := run(t, &fnv1.RunFunctionRequest{Observed: &fnv1.State{
				Composite: xr(t, with(nil)),
				Resources: map[string]*fnv1.Resource{"postgresqlserver": server},
			}})
			if r := rsp.GetResults(); len(r) != 0 {
				t.Fatalf("results: want none, got %v", r)
			}

			want := wantResources()
			want["connection-secret"]["data"] = tc.want
			got := map[string]map[string]any{}
			for n, r := range rsp.GetDesired().GetResources() {
				got[n] = r.GetResource().AsMap()
				wantReady := fnv1.Ready_READY_UNSPECIFIED
				if n == "connection-secret" {
					wantReady = fnv1.Ready_READY_TRUE
				}
				if r.GetReady() != wantReady {
					t.Errorf("%s: ready: want %s, got %s", n, wantReady, r.GetReady())
				}
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("composed resources (-want +got):\n%s", diff)
			}
		})
	}
}

// Nothing is composed from such an XR, and what earlier steps desire stays as it
// was.
func TestInvalidParameters(t *testing.T) {
	const storage = "storageGB supported values are 32,64,128,256,512,1024,2048"
	cases := map[string]struct {
		spec map[string]any
		want string
	}{
		"StorageZero":     {with(map[string]any{"storageGB": 0}), storage},
		"StorageTooSmall": {with(map[string]any{"storageGB": 16}), storage},
		"StorageBetween":  {with(map[string]any{"storageGB": 96}), storage},
		"StorageTooLarge": {with(map[string]any{"storageGB": 4096}), storage},
		"NoParameters":    {map[string]any{}, "required but not set: spec.parameters"},
		"EmptyParameters": {
			map[string]any{"parameters": map[string]any{}},
			"required but not set: spec.parameters.networkRef.id, spec.parameters.storageGB, spec.parameters.passwordSecretRef.name, spec.parameters.passwordSecretRef.key",
		},
		"NoNetwork":      {without("networkRef"), "required but not set: spec.parameters.networkRef.id"},
		"NoNetworkID":    {without("networkRef", "id"), "required but not set: spec.parameters.networkRef.id"},
		"NoStorage":      {without("storageGB"), "required but not set: spec.parameters.storageGB"},
		"NoPasswordName": {without("passwordSecretRef", "name"), "required but not set: spec.parameters.passwordSecretRef.name"},
		"NoPasswordKey":  {without("passwordSecretRef", "key"), "required but not set: spec.parameters.passwordSecretRef.key"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			earlier := &fnv1.State{Resources: map[string]*fnv1.Resource{
				"earlier": mustResource(t, map[string]any{"apiVersion": "v1", "kind": "ConfigMap"}),
			}}
			rsp := run(t, &fnv1.RunFunctionRequest{Observed: &fnv1.State{Composite: xr(t, tc.spec)}, Desired: earlier})
			if diff := cmp.Diff([]string{tc.want}, fatals(rsp)); diff != "" {
				t.Errorf("fatal results (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(earlier, rsp.GetDesired(), protocmp.Transform()); diff != "" {
				t.Errorf("desired state (-want +got):\n%s", diff)
			}
		})
	}
}

// What earlier pipeline steps desire is added to, never replaced.
func TestEarlierStepsAreKept(t *testing.T) {
	rsp := run(t, &fnv1.RunFunctionRequest{
		Observed: &fnv1.State{Composite: xr(t, with(nil))},
		Desired: &fnv1.State{
			Composite: mustResource(t, map[string]any{"status": map[string]any{"earlier": "kept"}}),
			Resources: map[string]*fnv1.Resource{"earlier": mustResource(t, map[string]any{"apiVersion": "v1", "kind": "ConfigMap"})},
		},
	})
	if f := fatals(rsp); len(f) != 0 {
		t.Fatalf("fatal results: %q", f)
	}
	if n := len(rsp.GetDesired().GetResources()); rsp.GetDesired().GetResources()["earlier"] == nil || n != 6 {
		t.Errorf("desired resources: want the earlier one and 5 more, got %d", n)
	}
	want := map[string]any{"earlier": "kept"}
	if diff := cmp.Diff(want, rsp.GetDesired().GetComposite().GetResource().AsMap()["status"]); diff != "" {
		t.Errorf("status (-want +got):\n%s", diff)
	}
}

func TestSameResourceTwiceIsAnError(t *testing.T) {
	in, err := newInput(&fnv1.RunFunctionRequest{Observed: &fnv1.State{Composite: xr(t, with(nil))}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = compose(in, []component{database{}, database{}}, nil)
	want := "more than one component builds the resource database"
	if err == nil || err.Error() != want {
		t.Errorf("error: want %q, got %v", want, err)
	}
}
