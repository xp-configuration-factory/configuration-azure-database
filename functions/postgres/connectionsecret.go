package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/resource"

	metacorev1 "dev.upbound.io/models/io/k8s/core/meta/v1"
	corev1 "dev.upbound.io/models/io/k8s/core/v1"
)

// connectionSecret is the Secret with what a workload needs to connect. It
// exists from the start, without data until the server is observed.
type connectionSecret struct{ noValidate }

func (connectionSecret) Build(in *input) (built, error) {
	secret := &corev1.Secret{
		APIVersion: ptr.To(corev1.SecretAPIVersionV1),
		Kind:       ptr.To(corev1.SecretKindSecret),
		Metadata: &metacorev1.ObjectMeta{
			Name:      in.connectionSecretName, // nil: Crossplane generates one
			Namespace: ptr.To(in.namespace),
		},
	}
	if in.connection != nil {
		secret.Data = ptr.To(in.connection.secretData())
	}
	resources, err := toComposedResources(map[resource.Name]any{keyConnectionSecret: secret})
	if err != nil {
		return built{}, err
	}
	if in.connection != nil {
		// Ready with the server's existence, whatever the data holds by then: what
		// is still missing holds back the server, not the Secret.
		resources[keyConnectionSecret].Ready = resource.ReadyTrue
	}
	return built{resources: resources}, nil
}

// secretData is the data of the Secret. Its values are encoded with the model.
func (c *connection) secretData() map[string][]byte {
	data := map[string][]byte{
		"username": []byte(c.username),
		"port":     []byte("5432"),
	}
	// Left out, not empty, while there is none: a workload then waits for the
	// key.
	if c.password != nil {
		data["password"] = c.password
	}
	if c.host != "" {
		data["host"] = []byte(c.host)
	}
	return data
}
