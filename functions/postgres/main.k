import models.io.upbound.azurem.dbforpostgresql.v1beta1 as dbforpostgresqlv1beta1
import models.io.upbound.azurem.network.v1beta1 as networkv1beta1
import models.io.k8s.api.core.v1 as corev1

import base64

oxr = option("params").oxr # observed composite resource
ocds = option("params").ocds # observed composed resources

schema DefaultSpec:
    managementPolicies: [str]
    providerConfigRef: {str:str}
    forProvider: {str:str}

_metadata = lambda name: str -> any {
    { annotations = { "krm.kcl.dev/composition-resource-name" = name }}
}

# spec defaults
_defaultSpec = DefaultSpec {
    managementPolicies = oxr.spec.parameters.managementPolicies or ["*"]
    providerConfigRef = {
        kind = "ProviderConfig"
        name = oxr.spec.parameters.providerConfigName or "default"
    }
    forProvider = {}
}

assert oxr.spec.parameters.storageGB in [32,64,128,256,512,1024,2048], "storageGB supported values are 32,64,128,256,512,1024,2048"

_items = [
    networkv1beta1.PrivateDNSZone {
        metadata = {
            **_metadata("privatednszone")
            name = "{}-postgresql".format(oxr.spec.parameters.networkRef.id)
            annotations = {
                "crossplane.io/external-name" = "{}.postgres.database.azure.com".format(oxr.spec.parameters.networkRef.id)
            }
            labels = {
                "azure.platform.upbound.io/network-id" = oxr.spec.parameters.networkRef.id
            }
        }
        spec = {
            **_defaultSpec
            forProvider = {
                resourceGroupNameSelector = {
                    matchLabels = {
                        "azure.platform.upbound.io/network-id" = oxr.spec.parameters.networkRef.id
                    }
                }
            }
        }
    }
    networkv1beta1.PrivateDNSZoneVirtualNetworkLink {
        metadata = {
            **_metadata("privatednszonevnetlink")
            name = "{}-postgresql".format(oxr.spec.parameters.networkRef.id)
        }
        spec = {
            **_defaultSpec
            forProvider = {
                resourceGroupNameSelector = {
                    matchLabels = {
                        "azure.platform.upbound.io/network-id" = oxr.spec.parameters.networkRef.id
                    }
                }
                privateDnsZoneNameSelector = {
                    # An SQLInstance of the other engine on this network labels its zone the same.
                    matchControllerRef = True
                    matchLabels = {
                        "azure.platform.upbound.io/network-id" = oxr.spec.parameters.networkRef.id
                    }
                }
                virtualNetworkIdSelector = {
                    matchLabels = {
                        "azure.platform.upbound.io/network-id" = oxr.spec.parameters.networkRef.id
                    }
                }
            }
        }
    }
    dbforpostgresqlv1beta1.FlexibleServer {
        metadata = {
            **_metadata("postgresqlserver")
            name = "{}-postgresql".format(oxr.spec.parameters.networkRef.id)
        }
        spec = {
            **_defaultSpec
            forProvider = {
                administratorLogin = "psqladmin"
                autoGeneratePassword = True
                skuName = "GP_Standard_D4s_v3"
                location = oxr.spec.parameters.region
                administratorPasswordSecretRef= {
                    key = oxr.spec.parameters.passwordSecretRef.key
                    name = oxr.spec.parameters.passwordSecretRef.name
                }
                resourceGroupNameSelector = {
                    matchLabels = {
                        "azure.platform.upbound.io/network-id" = oxr.spec.parameters.networkRef.id
                    }
                }
                storageMb = oxr.spec.parameters.storageGB * 1024
                version = oxr.spec.parameters.version
                delegatedSubnetIdSelector = {
                    matchLabels = {
                        "azure.platform.upbound.io/network-id" = oxr.spec.parameters.networkRef.id
                        "azure.platform.upbound.io/subnet-service-type" = "postgres"
                    }
                }
                publicNetworkAccessEnabled = False
                privateDnsZoneIdSelector = {
                    # An SQLInstance of the other engine on this network labels its zone the same.
                    matchControllerRef = True
                    matchLabels = {
                        "azure.platform.upbound.io/network-id" = oxr.spec.parameters.networkRef.id
                    }
                }
            }
            writeConnectionSecretToRef = {
                name = "{}-postgresql".format(oxr.metadata.uid)
            }
        }
    }
    dbforpostgresqlv1beta1.FlexibleServerDatabase{
        metadata = {
            name = "{}-postgresql".format(oxr.spec.parameters.networkRef.id)
            # Both in one block: a second one next to _metadata(...) would replace it, not add to it. Crossplane deletes the
            # databases that exist if the composition resource name changes.
            annotations = {
                "krm.kcl.dev/composition-resource-name" = "database"
                # What the database is called on the server.
                "crossplane.io/external-name" = "upbound"
            }
        }
        spec = {
            **_defaultSpec
            forProvider = {
                charset = "utf8"
                collation = "en_US.utf8"
                serverIdSelector = {
                    matchControllerRef = True
                }
            }
        }
    }
    corev1.Secret {
        metadata = {
            name = oxr.spec?.writeConnectionSecretToRef?.name
            namespace = oxr.metadata.namespace
            annotations = {
                "krm.kcl.dev/composition-resource-name" = "connection-secret"
                if "postgresqlserver" in ocds:
                    "krm.kcl.dev/ready" = "True"
            }
        }
        if "postgresqlserver" in ocds:
            data = {
                username = base64.encode(ocds["postgresqlserver"].Resource?.spec?.forProvider?.administratorLogin)
                password = ocds["postgresqlserver"].ConnectionDetails["attribute.administrator_password"]
                # Left out, not empty, until Azure reports the address: a workload then waits for the key.
                if ocds["postgresqlserver"].Resource?.status?.atProvider?.fqdn:
                    host = base64.encode(ocds["postgresqlserver"].Resource?.status?.atProvider?.fqdn)
                port = base64.encode("5432")
            }
    }
]

items = _items
