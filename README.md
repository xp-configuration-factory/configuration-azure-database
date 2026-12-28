# Azure Database Configuration

This repository contains an Upbound project, tailored for users establishing their initial control plane with [Upbound](https://cloud.upbound.io). This configuration deploys fully managed Azure database instances, MySQL or PostgreSQL.

## Overview

The core components of a custom API in [Upbound Project](https://docs.upbound.io/learn/control-plane-project/) include:

- **CompositeResourceDefinition (XRD):** Defines the API's structure.
- **Composition(s):** Configures the Functions Pipeline
- **Embedded Function(s):** Encapsulates the Composition logic and implementation within a self-contained, reusable unit

In this specific configuration, the API contains:

- **an [Azure Database](/apis/definition.yaml) custom resource type**, `SQLInstance`.
- **Compositions:** One per engine, configured in [/apis/postgresql/composition.yaml](/apis/postgresql/composition.yaml) and [/apis/mysql/composition.yaml](/apis/mysql/composition.yaml)
- **Embedded Functions:** The Composition logic is encapsulated within [PostgreSQL function](/functions/postgres/) and [MySQL function](/functions/mysql/), both in Go

## Using a SQLInstance

A `SQLInstance` creates an Azure Database flexible server without public access, a database called `upbound` on it, and the private DNS zone that resolves its address in the network. It needs:

- **An engine.** Set `spec.crossplane.compositionSelector.matchLabels.dbengine` to `mysql` or `postgres`. A `SQLInstance` that doesn't select a composition gets one of the two at random.
- **A network.** `spec.parameters.networkRef.id` is the `spec.parameters.id` of a `Network` of [configuration-azure-network](https://github.com/upbound/configuration-azure-network), which can differ from its `metadata.name`. The `Network` must be in the same namespace and the same region as the `SQLInstance`, and have a database subnet with the `serviceType` of the engine, `mysql` or `postgres`. [examples/network-xr.yaml](/examples/network-xr.yaml) has one for each. A network takes one `SQLInstance` per engine, because the Azure resources are named after the network.
- **A password.** `spec.parameters.passwordSecretRef` names a Secret in the same namespace, and the key in it that holds the password of the server's administrator. For MySQL the Secret must exist and hold the password. For PostgreSQL the provider generates a password and writes it to that Secret if it holds none.
- **A version.** `spec.parameters.version` is the major version of the server. PostgreSQL takes a number, for example `16`. MySQL takes `5.7`, `8.0.21` for MySQL 8.0, or, with `provider-azure-dbformysql` v2.7.0 or later, `8.4`; any other value, `8.0` included, isn't valid. A newer version upgrades an existing MySQL server in place, with downtime, and Azure can't take that back.
- **A region and a storage size.** `spec.parameters.region` is an Azure region, for example `westeurope`. `spec.parameters.storageGB` is 20 to 16384 for MySQL, and 32, 64, 128, 256, 512, 1024 or 2048 for PostgreSQL.

### Connecting to the database

The composition writes a Secret to the namespace of the `SQLInstance`. It is empty at first, and gets these keys as the server comes up:

| Key | Value |
|---|---|
| `username` | Name of the server's administrator |
| `password` | Password of the server's administrator |
| `host` | Hostname of the server, once Azure reports it |
| `port` | `3306` for MySQL, `5432` for PostgreSQL |

Name the Secret with `spec.writeConnectionSecretToRef.name`. This is a field of the `SQLInstance` API, which the composition implements; it isn't the Crossplane field of the same name. Without it the name of the Secret is generated, and this command prints it:

```shell
kubectl get sqlinstance <name> -n <namespace> -o jsonpath='{.spec.crossplane.resourceRefs[?(@.kind=="Secret")].name}'
```

## Testing

The configuration can be tested using:

- `up composition render --xrd=apis/definition.yaml apis/postgresql/composition.yaml examples/postgres-xr.yaml` to render the PostgreSQL composition
- `up composition render --xrd=apis/definition.yaml apis/mysql/composition.yaml examples/mysql-xr.yaml` to render the MySQL composition
- `up test run tests/*` to run composition tests in `tests/test-postgres/` and `tests/test-mysql/`
- `up test run tests/* --e2e` to run end-to-end tests in `tests/e2etest-dbs/`

## Deployment

- Execute `up project run`
- Alternatively, install the Configuration from the [Upbound Marketplace](https://marketplace.upbound.io/configurations/upbound/configuration-azure-database)
- Check [examples](/examples/) for example XR(Composite Resource)

## Next steps

This repository serves as a foundational step. To enhance the configuration, consider:

1. create new API definitions in this same repo
2. editing the existing API definition to your needs

To learn more about how to build APIs for your managed control planes in Upbound, read the guide on [Upbound's docs](https://docs.upbound.io/).