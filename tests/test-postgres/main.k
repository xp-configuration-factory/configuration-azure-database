import base64
import models.io.upbound.azurem.dbforpostgresql.v1beta1 as dbforpostgresqlv1beta1
import models.io.upbound.azurem.network.v1beta1 as networkv1beta1
import models.io.upbound.dev.meta.v1alpha1 as metav1alpha1
import models.io.upbound.platform.azure.v1alpha1 as platformazurev1alpha1

# One XR and what it has to render. The parameters are expected as they are; managementPolicies and providerConfigName
# are what the four Azure resources get, by default what they get from an XR that doesn't set them.
schema Case:
    name: str
    xrName: str
    namespace: str
    parameters: {str:any}
    connectionSecretName?: str
    observedResources: [any] = []
    extraResources: [any] = []
    # The database object's name, where it isn't the one that the function gives a new one.
    databaseName?: str

    managementPolicies: [str] = ["*"]
    providerConfigName: str = "default"
    connectionSecret: {str:any}
    ready: {str:any}

_network = lambda id: str -> {str:str} {
    {"azure.platform.upbound.io/network-id" = id}
}

# The expectations are plain data instead of models: a model fills in defaults, and it has no room for the keys in
# parentheses, which are JMESPath expressions on the object they stand in.
_expected = lambda c: Case -> [any] {
    # The zone, its link, the server and the database are named after the network's id, nothing after the XR.
    _id = c.parameters.networkRef.id
    _name = "{}-postgresql".format(_id)
    _common = {
        managementPolicies = c.managementPolicies
        providerConfigRef = {kind = "ProviderConfig", name = c.providerConfigName}
    }
    [
        {
            apiVersion = "azure.platform.upbound.io/v1alpha1"
            kind = "SQLInstance"
            metadata.name = c.xrName
            # The five resources below, and no other.
            spec.crossplane = {"(length(resourceRefs))" = 5}
            status = {"(conditions[?type == 'Ready'] | [0])" = c.ready}
        }
        {
            apiVersion = "network.azure.m.upbound.io/v1beta1"
            kind = "PrivateDNSZone"
            metadata = {
                name = _name
                annotations = {
                    # Not "privatednszone", which the function means to set and then overwrites: the zone goes by its own
                    # name. Live zones are recorded under it, and Crossplane deletes a zone whose composition resource
                    # name changes.
                    "crossplane.io/composition-resource-name" = _name
                    "crossplane.io/external-name" = "{}.postgres.database.azure.com".format(_id)
                }
                labels = _network(_id)
            }
            spec = {
                **_common
                forProvider.resourceGroupNameSelector.matchLabels = _network(_id)
            }
        }
        {
            apiVersion = "network.azure.m.upbound.io/v1beta1"
            kind = "PrivateDNSZoneVirtualNetworkLink"
            metadata = {
                name = _name
                annotations = {"crossplane.io/composition-resource-name" = "privatednszonevnetlink"}
            }
            spec = {
                **_common
                forProvider = {
                    resourceGroupNameSelector.matchLabels = _network(_id)
                    privateDnsZoneNameSelector = {matchControllerRef = True, matchLabels = _network(_id)}
                    virtualNetworkIdSelector.matchLabels = _network(_id)
                }
            }
        }
        {
            apiVersion = "dbforpostgresql.azure.m.upbound.io/v1beta1"
            kind = "FlexibleServer"
            metadata = {
                name = _name
                annotations = {"crossplane.io/composition-resource-name" = "postgresqlserver"}
            }
            spec = {
                **_common
                forProvider = {
                    administratorLogin = "psqladmin"
                    skuName = "GP_Standard_D4s_v3"
                    publicNetworkAccessEnabled = False
                    version = c.parameters.version
                    autoGeneratePassword = True
                    if "region" not in c.parameters:
                        "(location == null)" = True
                    else:
                        location = c.parameters.region
                    storageMb = c.parameters.storageGB * 1024
                    administratorPasswordSecretRef = c.parameters.passwordSecretRef
                    resourceGroupNameSelector.matchLabels = _network(_id)
                    delegatedSubnetIdSelector.matchLabels = {
                        **_network(_id)
                        "azure.platform.upbound.io/subnet-service-type" = "postgres"
                    }
                    privateDnsZoneIdSelector = {matchControllerRef = True, matchLabels = _network(_id)}
                }
                # What comes before the suffix is the XR's uid.
                writeConnectionSecretToRef = {"(ends_with(name, '-postgresql'))" = True}
            }
        }
        {
            apiVersion = "dbforpostgresql.azure.m.upbound.io/v1beta1"
            kind = "FlexibleServerDatabase"
            metadata = {
                name = c.databaseName or _name
                annotations = {
                    "crossplane.io/composition-resource-name" = "database"
                    # What the database is called on the server.
                    "crossplane.io/external-name" = "upbound"
                }
            }
            spec = {
                **_common
                forProvider = {
                    charset = "utf8"
                    collation = "en_US.utf8"
                    serverIdSelector.matchControllerRef = True
                }
            }
        }
        {
            apiVersion = "v1"
            kind = "Secret"
            metadata = {
                annotations = {"crossplane.io/composition-resource-name" = "connection-secret"}
                if c.connectionSecretName:
                    name = c.connectionSecretName
                else:
                    generateName = "{}-".format(c.xrName)
            }
            **c.connectionSecret
        }
    ]
}

_test = lambda c: Case -> any {
    metav1alpha1.CompositionTest{
        metadata.name: "postgres-{}".format(c.name)
        spec= {
            assertResources: _expected(c)
            observedResources: c.observedResources
            extraResources: c.extraResources
            compositionPath: "apis/postgresql/composition.yaml"
            xr: {
                apiVersion: "azure.platform.upbound.io/v1alpha1"
                kind: "SQLInstance"
                metadata: {name: c.xrName, namespace: c.namespace}
                spec: {
                    crossplane.compositionSelector.matchLabels: {dbengine: "postgres"}
                    parameters: c.parameters
                    if c.connectionSecretName:
                        writeConnectionSecretToRef: {name: c.connectionSecretName}
                }
            }
            xrdPath: "apis/definition.yaml"
            timeoutSeconds: 60
            validate: False
        }
    }
}

# Until the server is observed, the connection Secret is empty and counts as not ready.
_emptySecret = {"(data == null)" = True}
_nothingReady = {
    status = "False"
    "(contains(message || '', 'connection-secret'))" = True
}

# The network of the cases with observed resources. An observed resource counts only with a name and in the XR's
# namespace; the renderer ignores any other without a word.
_observedId = "hub-9"
_observedNamespace = "billing"
_observed = lambda service: str, kind: str, resourceName: str, name: str -> {str:any} {
    {
        apiVersion = "{}.azure.m.upbound.io/v1beta1".format(service)
        kind = kind
        metadata = {
            name = name
            namespace = _observedNamespace
            annotations = {"crossplane.io/composition-resource-name" = resourceName}
        }
    }
}
_readyStatus = {
    conditions = [
        {type = "Ready", status = "True", reason = "Available", lastTransitionTime = "2026-01-01T00:00:00Z"}
        {type = "Synced", status = "True", reason = "ReconcileSuccess", lastTransitionTime = "2026-01-01T00:00:00Z"}
    ]
}
_observedName = "{}-postgresql".format(_observedId)
_observedOthers = lambda databaseName: str -> [any] {
    [r | {status = _readyStatus} for r in [
        _observed("network", "PrivateDNSZone", _observedName, _observedName)
        _observed("network", "PrivateDNSZoneVirtualNetworkLink", "privatednszonevnetlink", _observedName)
        _observed("dbforpostgresql", "FlexibleServerDatabase", "database", databaseName)
    ]]
}
# The login differs from the one the function sets, to tell which of the two reaches the connection Secret.
_observedServer = lambda status: {str:any} -> {str:any} {
    {
        **_observed("dbforpostgresql", "FlexibleServer", "postgresqlserver", _observedName)
        spec = {
            forProvider.administratorLogin = "observedadmin"
            writeConnectionSecretToRef.name = "observed-server-connection"
        }
        status = status
    }
}
# Azure reports the server's address only once it has created it.
_creatingStatus = {atProvider.location = "westeurope"}
_createdStatus = {atProvider.fqdn = "hub-9.postgres.database.azure.com"}
# The provider's own connection Secret, from which Crossplane reads the server's connection details.
_serverConnection = {
    apiVersion = "v1"
    kind = "Secret"
    metadata = {name = "observed-server-connection", namespace = _observedNamespace}
    data = {"attribute.administrator_password" = base64.encode("observed-password")}
}
_filledSecret = {
    data = {
        username = base64.encode("observedadmin")
        password = base64.encode("observed-password")
        host = base64.encode("hub-9.postgres.database.azure.com")
        port = base64.encode("5432")
    }
    "(length(keys(data)))" = 4
}
_observedCase = {
    xrName = "invoices"
    namespace = _observedNamespace
    parameters = {
        storageGB = 64
        version = "15"
        passwordSecretRef = {name = "invoices-admin", key = "pw"}
        networkRef.id = _observedId
    }
    connectionSecretName = "invoices-connection"
    extraResources = [_serverConnection]
    connectionSecret = _filledSecret
}

_cases = [
    # Every parameter has a value that is neither its default nor an example's.
    Case {
        name = "every-parameter"
        xrName = "orders"
        namespace = "shop"
        parameters = {
            region = "swedencentral"
            storageGB = 512
            version = "15"
            managementPolicies = ["Observe"]
            providerConfigName = "other"
            passwordSecretRef = {name = "orders-admin", key = "admin-password"}
            networkRef.id = "hub-7"
        }
        connectionSecretName = "orders-connection"
        managementPolicies = ["Observe"]
        providerConfigName = "other"
        connectionSecret = _emptySecret
        ready = _nothingReady
    }
    # No region, no managementPolicies, no providerConfigName, and no name for the connection Secret.
    Case {
        name = "defaults"
        xrName = "minimal"
        namespace = "shop"
        parameters = {
            storageGB = 64
            version = "15"
            passwordSecretRef = {name = "minimal-admin", key = "secret"}
            networkRef.id = "hub-8"
        }
        connectionSecret = _emptySecret
        ready = _nothingReady
    }
    # An empty managementPolicies or providerConfigName counts as unset; an empty region or version is passed on.
    Case {
        name = "empty-values"
        xrName = "empty"
        namespace = "shop"
        parameters = {
            region = ""
            storageGB = 64
            version = ""
            managementPolicies = []
            providerConfigName = ""
            passwordSecretRef = {name = "empty-admin", key = "secret"}
            networkRef.id = "hub-8"
        }
        connectionSecretName = "empty-connection"
        connectionSecret = _emptySecret
        ready = _nothingReady
    }
    # The server exists, but has neither an address nor a password yet: the connection Secret has no key for them, so that a
    # workload waits for them instead of reading an empty value. Only the server holds the XR back.
    Case {
        **_observedCase
        name = "server-being-created"
        observedResources = [_observedServer(_creatingStatus), *_observedOthers(_observedName)]
        extraResources = []
        connectionSecret = {
            data = {
                username = base64.encode("observedadmin")
                port = base64.encode("5432")
                "(host == null)" = True
                "(password == null)" = True
            }
            "(length(keys(data)))" = 2
        }
        ready = {
            status = "False"
            "(contains(message || '', 'postgresqlserver'))" = True
            "(contains(message || '', 'connection-secret'))" = False
        }
    }
    # A server that publishes no password: the connection Secret has the rest, and the XR is Ready.
    Case {
        **_observedCase
        name = "no-password"
        observedResources = [_observedServer(_createdStatus | _readyStatus), *_observedOthers(_observedName)]
        extraResources = []
        connectionSecret = {
            data = {
                username = base64.encode("observedadmin")
                host = base64.encode("hub-9.postgres.database.azure.com")
                port = base64.encode("5432")
            }
            "(length(keys(data)))" = 3
        }
        ready.status = "True"
    }
    # The server is observed but not Ready yet: the connection Secret is complete, and only the server holds the XR back.
    Case {
        **_observedCase
        name = "server-observed"
        observedResources = [_observedServer(_createdStatus), *_observedOthers(_observedName)]
        ready = {
            status = "False"
            "(contains(message || '', 'postgresqlserver'))" = True
            "(contains(message || '', 'connection-secret'))" = False
        }
    }
    Case {
        **_observedCase
        name = "all-ready"
        observedResources = [_observedServer(_createdStatus | _readyStatus), *_observedOthers(_observedName)]
        ready.status = "True"
    }
    # A database object from when they were all called "upbound" keeps that name. Crossplane recognizes it by its composition
    # resource name, and would delete it, and the database with it, if that changed.
    Case {
        **_observedCase
        name = "database-object-named-upbound"
        observedResources = [_observedServer(_createdStatus | _readyStatus), *_observedOthers("upbound")]
        databaseName = "upbound"
        ready.status = "True"
    }
] + [
    # The smallest and the largest storage that the function accepts.
    Case {
        name = "storage-{}".format(gb)
        xrName = "storage"
        namespace = "shop"
        parameters = {
            storageGB = gb
            version = "15"
            passwordSecretRef = {name = "storage-admin", key = "secret"}
            networkRef.id = "hub-8"
        }
        connectionSecretName = "storage-connection"
        connectionSecret = _emptySecret
        ready = _nothingReady
    } for gb in [32, 2048]
]

_items = [
    metav1alpha1.CompositionTest{
        metadata.name: "pg-flexibleserver"
        spec= {
            assertResources: [
                platformazurev1alpha1.SQLInstance{
                    metadata = {
                        name = "configuration-azure-database-db-postgresql"
                        namespace = "default"
                    }
                    spec = {
                        crossplane.compositionSelector = {
                            matchLabels = {
                                dbengine = "postgres"
                            }
                        }
                        parameters = {
                            networkRef = {
                                id = "configuration-azure-database"
                            }
                            passwordSecretRef = {
                                key = "password"
                                name = "psqlsecret"
                            }
                            region = "westus"
                            storageGB = 32
                            version = "11"
                        }
                        writeConnectionSecretToRef = {
                            name = "configuration-azure-database-db-conn-postgresql"
                        }
                    }
                }
                networkv1beta1.PrivateDNSZone {
                    metadata = {
                        annotations = {
                            "crossplane.io/external-name" = "configuration-azure-database.postgres.database.azure.com"
                        }
                        name = "configuration-azure-database-postgresql"
                        labels = {
                            "azure.platform.upbound.io/network-id" = "configuration-azure-database"
                        }
                    }
                    spec = {
                        forProvider = {
                            resourceGroupNameSelector = {
                                matchLabels = {
                                    "azure.platform.upbound.io/network-id" = "configuration-azure-database"
                                }
                            }
                        }
                    }
                }
                networkv1beta1.PrivateDNSZoneVirtualNetworkLink {
                    metadata = {
                        annotations = {
                            "crossplane.io/composition-resource-name" = "privatednszonevnetlink"
                        }
                        name = "configuration-azure-database-postgresql"
                    }
                    spec = {
                        forProvider = {
                            resourceGroupNameSelector = {
                                matchLabels = {
                                    "azure.platform.upbound.io/network-id" = "configuration-azure-database"
                                }
                            }
                            privateDnsZoneNameSelector = {
                                matchControllerRef = True
                                matchLabels = {
                                    "azure.platform.upbound.io/network-id" = "configuration-azure-database"
                                }
                            }
                            virtualNetworkIdSelector = {
                                matchLabels = {
                                    "azure.platform.upbound.io/network-id" = "configuration-azure-database"
                                }
                            }
                        }
                    }
                }
                dbforpostgresqlv1beta1.FlexibleServer{
                    metadata = {
                        annotations = {
                            "crossplane.io/composition-resource-name" = "postgresqlserver"
                        }
                        name = "configuration-azure-database-postgresql"
                    }
                    spec = {
                        forProvider = {
                            administratorLogin = "psqladmin"
                            administratorPasswordSecretRef = {
                                key = "password"
                                name = "psqlsecret"
                            }
                            location = "westus"
                            resourceGroupNameSelector = {
                                matchLabels = {
                                    "azure.platform.upbound.io/network-id" = "configuration-azure-database"
                                }
                            }
                            skuName = "GP_Standard_D4s_v3"
                            storageMb = 32768
                            version = "11"
                            delegatedSubnetIdSelector = {
                                matchLabels = {
                                    "azure.platform.upbound.io/network-id" = "configuration-azure-database"
                                    "azure.platform.upbound.io/subnet-service-type" = "postgres"
                                }
                            }
                            publicNetworkAccessEnabled = False
                            privateDnsZoneIdSelector = {
                                matchControllerRef = True
                                matchLabels = {
                                    "azure.platform.upbound.io/network-id" = "configuration-azure-database"
                                }
                            }
                        }
                    }
                }
                dbforpostgresqlv1beta1.FlexibleServerDatabase{
                    metadata = {
                        annotations = {
                            "crossplane.io/composition-resource-name" = "database"
                            "crossplane.io/external-name" = "upbound"
                        }
                        name = "configuration-azure-database-postgresql"
                    }
                    spec = {
                        forProvider = {
                            charset = "utf8"
                            collation = "en_US.utf8"
                            serverIdSelector = {
                                matchControllerRef = True
                            }
                        }
                    }

                }
            ]
            compositionPath: "apis/postgresql/composition.yaml"
            xrPath: "examples/postgres-xr.yaml"
            xrdPath: "apis/definition.yaml"
            timeoutSeconds: 60
            validate: False
        }
    }
] + [_test(c) for c in _cases]
items= _items
