package main

import (
	"github.com/crossplane/function-sdk-go/errors"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/request"
	"github.com/crossplane/function-sdk-go/resource"

	platformazurev1alpha1 "dev.upbound.io/models/io/upbound/platform/azure/v1alpha1"
)

// input is everything a run needs, read once from the request and never
// changed.
type input struct {
	*parameters

	namespace string // the XR's
	uid       string // the XR's

	// connection is nil until the server is observed.
	connection *connection
}

// connection is what the observed server says about how to connect to it.
type connection struct {
	username string
	password []byte // nil: the server publishes none
	host     string // empty until Azure reports the address
}

func newInput(req *fnv1.RunFunctionRequest) (*input, error) {
	oxr, err := request.GetObservedCompositeResource(req)
	if err != nil {
		return nil, errors.Wrap(err, "cannot get observed composite resource")
	}
	var xr platformazurev1alpha1.SQLInstance
	if err := convertViaJSON(&xr, oxr.Resource); err != nil {
		return nil, errors.Wrap(err, "cannot convert composite resource")
	}
	p, err := parseParameters(&xr)
	if err != nil {
		return nil, err
	}
	observed, err := request.GetObservedComposedResources(req)
	if err != nil {
		return nil, errors.Wrap(err, "cannot get observed composed resources")
	}
	in := &input{parameters: p, namespace: oxr.Resource.GetNamespace(), uid: string(oxr.Resource.GetUID())}
	if s, ok := observed[keyServer]; ok {
		in.connection = connectionOf(s)
	}
	return in, nil
}

func connectionOf(server resource.ObservedComposed) *connection {
	// A field that isn't there yet stays empty.
	username, _ := server.Resource.GetString("spec.forProvider.administratorLogin")
	host, _ := server.Resource.GetString("status.atProvider.fqdn")
	c := &connection{username: username, host: host}
	if password, ok := server.ConnectionDetails["attribute.administrator_password"]; ok {
		// Not nil, even if it is empty.
		c.password = append([]byte{}, password...)
	}
	return c
}
