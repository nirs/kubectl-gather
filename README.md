# kubectl-gather

[![Actions Status](https://github.com/nirs/kubectl-gather/workflows/Test/badge.svg)](https://github.com/nirs/kubectl-gather/actions)
[![GoReport Status](https://goreportcard.com/badge/github.com/nirs/kubectl-gather)](https://goreportcard.com/report/github.com/nirs/kubectl-gather)
[![GitHub All Releases](https://img.shields.io/github/downloads/nirs/kubectl-gather/total.svg)](https://github.com/nirs/kubectl-gather/releases/latest)
[![Latest Release](https://img.shields.io/github/v/release/nirs/kubectl-gather)](https://github.com/nirs/kubectl-gather/releases/latest)
[![Go Reference](https://pkg.go.dev/badge/github.com/nirs/kubectl-gather.svg)](https://pkg.go.dev/github.com/nirs/kubectl-gather)

This is a kubectl plugin for gathering data about your cluster that may
help to debug issues.

Kubernetes is big and complicated, and when something breaks it is hard
to tell which info is needed for debugging. Even if you known which
resources or logs are needed, it is hard to get the data manually. When
working with multiple related clusters gathering the right data from the
right cluster is even harder.

The `kubectl gather` tool makes it easy to gather data quickly from
multiple clusters with a single command. It gathers *all* resources from
*all* clusters. It also gather related data such as pods logs, on for
specific cases, external logs stored on the nodes. The data is stored in
a local directory, one file per resource, making it easy to navigate and
inspect using standard tools. If you know what you want to gather, it
is much faster and consume fraction of the storage to gather only
specific namespaces from all clusters.

## Installing

Download the executable for your operating system and architecture and
install in the PATH.

To install the latest version on Linux and macOS, run:

```
bash -o pipefail <<'EOF'
os="$(uname | tr '[:upper:]' '[:lower:]')"
machine="$(uname -m)"
if [ "$machine" = "aarch64" ]; then machine="arm64"; fi
if [ "$machine" = "x86_64" ]; then machine="amd64"; fi
curl --fail --silent --show-error --location --output kubectl-gather \
    https://github.com/nirs/kubectl-gather/releases/latest/download/kubectl-gather-$os-$machine
sudo install kubectl-gather /usr/local/bin
rm kubectl-gather
EOF
kubectl gather --version
```

## Shell completion

To enable shell completion install the
[kubectl_complete-gather](kubectl_complete-gather) script in the PATH.

```
curl -L -O https://raw.githubusercontent.com/nirs/kubectl-gather/main/kubectl_complete-gather
sudo install kubectl_complete-gather /usr/local/bin
rm kubectl_complete-gather
```

> [!NOTE]
> To enable shell completion when running as an `oc` plugin, the name of
> the completion script must be `oc_complete-gather`.

## Gathering everything from the current cluster

The simplest way is to gather everything from the current cluster named
"hub":

```
$ kubectl gather -o gather.one
2024-05-27T23:03:58.838+0300	INFO	gather	Using kubeconfig "/home/nsoffer/.kube/config"
2024-05-27T23:03:58.840+0300	INFO	gather	Using current context "hub"
2024-05-27T23:03:58.841+0300	INFO	gather	Gathering from all namespaces
2024-05-27T23:03:58.841+0300	INFO	gather	Gathering from cluster "hub"
2024-05-27T23:04:00.219+0300	INFO	gather	Gathered 1439 resources from cluster "hub" in 1.379 seconds
2024-05-27T23:04:00.220+0300	INFO	gather	Gathered 1439 resources from 1 clusters in 1.379 seconds
```

This gathers 15 MiB of data into the directory "gather.one":

```
$ du -sh gather.one/
15M	gather.one/
```

The "cluster" directory contains the cluster scope resources, and the
"namespaces" directory contains the namespaced resources:

```
$ tree -L 2 gather.one/
gather.one/
├── gather.log
└── hub
    ├── cluster
    └── namespaces
```

Here is example content from the "pods" directory in the "ramen-system"
namespace:

```
$ tree gather.one/hub/namespaces/ramen-system/pods/
gather.one/hub/namespaces/ramen-system/pods/
├── ramen-hub-operator-84d7dc89bd-7qkwm
│   ├── kube-rbac-proxy
│   │   └── current.log
│   └── manager
│       └── current.log
└── ramen-hub-operator-84d7dc89bd-7qkwm.yaml
```

We can use standard tools to inspect the data. In this example we grep
all current and previous logs in all namespaces:

```
$ grep WARN gather.one/hub/namespaces/*/pods/*/*/*.log
gather.one/hub/namespaces/kube-system/pods/coredns-7db6d8ff4d-9cj6c/coredns/current.log:[WARNING] plugin/kubernetes: starting server with unsynced Kubernetes API
gather.one/hub/namespaces/kube-system/pods/kube-controller-manager-hub/kube-controller-manager/current.log:E0527 19:52:08.593071       1 core.go:105] "Failed to start service controller" err="WARNING: no cloud provider provided, services of type LoadBalancer will fail" logger="service-lb-controller"
```

## Gathering data from multiple clusters

In this example we have 3 clusters configured for disaster recovery:

```
$ kubectl config get-contexts
CURRENT   NAME          CLUSTER         AUTHINFO        NAMESPACE
          dr1           dr1             dr1             default
          dr2           dr2             dr2             default
*         hub           hub             hub             default
```

To gather data from all clusters run:

```
$ kubectl gather --contexts hub,dr1,dr2 -o gather.all
2024-05-27T23:16:16.459+0300	INFO	gather	Using kubeconfig "/home/nsoffer/.kube/config"
2024-05-27T23:16:16.460+0300	INFO	gather	Gathering from all namespaces
2024-05-27T23:16:16.460+0300	INFO	gather	Gathering from cluster "hub"
2024-05-27T23:16:16.461+0300	INFO	gather	Gathering from cluster "dr1"
2024-05-27T23:16:16.461+0300	INFO	gather	Gathering from cluster "dr2"
2024-05-27T23:16:18.624+0300	INFO	gather	Gathered 1441 resources from cluster "hub" in 2.163 seconds
2024-05-27T23:16:20.316+0300	INFO	gather	Gathered 1934 resources from cluster "dr2" in 3.855 seconds
2024-05-27T23:16:20.705+0300	INFO	gather	Gathered 1979 resources from cluster "dr1" in 4.244 seconds
2024-05-27T23:16:20.705+0300	INFO	gather	Gathered 5354 resources from 3 clusters in 4.245 seconds
```

This gathers 78 MiB of data into the directory "gather.all":

```
$ du -sh gather.all/
78M	gather.all/
```

The data compresses well and can be attached to a bug tracker:

```
$ tar czf gather.all.tar.gz gather.all
$ du -sh gather.all.tar.gz
6.4M	gather.all.tar.gz
```

The gather directory includes now all clusters:

```
$ tree -L 2 gather.all/
gather.all/
├── dr1
│   ├── addons
│   ├── cluster
│   └── namespaces
├── dr2
│   ├── addons
│   ├── cluster
│   └── namespaces
├── gather.log
└── hub
    ├── cluster
    └── namespaces
```

Clusters "dr1" and "dr2" have a "rook-ceph" storage system, so the
"rook" addon collected more data in the "addons" directory. The
"commands" directory contains output from various ceph commands, and the
"logs" directory contains external logs stored on the nodes. Since this
is a single node minikube cluster, we have only one node, "dr1".

```
$ tree gather.all/dr1/addons/rook/
gather.all/dr1/addons/rook/
├── commands
│   ├── ceph-osd-blocklist-ls
│   └── ceph-status
└── logs
    └── dr1
        ├── 59ccb238-dd08-4225-af2f-d9aef1ad4d29-client.rbd-mirror-peer.log
        ├── ceph-client.ceph-exporter.log
        ├── ceph-client.rbd-mirror.a.log
        ├── ceph-mds.myfs-a.log
        ├── ceph-mds.myfs-b.log
        ├── ceph-mgr.a.log
        ├── ceph-mon.a.log
        ├── ceph-osd.0.log
        └── ceph-volume.log
```

## Using separate kubeconfig files

When working with multiple clusters you often get a separate kubeconfig
file per cluster, exported from CI or another system. These files
typically have duplicate entries and use the same generic names (e.g.
"admin" for every context and user), so they cannot be merged with
standard tools.

To gather from separate kubeconfig files, pass them all to
`--kubeconfig`:

```
$ kubectl gather --kubeconfig ocp/hub.yaml,ocp/c1.yaml,ocp/c2.yaml -o gather.dr
2026-05-06T00:15:32.100+0300	INFO	gather	Using cluster "hub" from kubeconfig "ocp/hub.yaml"
2026-05-06T00:15:32.101+0300	INFO	gather	Using cluster "c1" from kubeconfig "ocp/c1.yaml"
2026-05-06T00:15:32.102+0300	INFO	gather	Using cluster "c2" from kubeconfig "ocp/c2.yaml"
2026-05-06T00:15:32.102+0300	INFO	gather	Gathering from all namespaces
2026-05-06T00:15:32.102+0300	INFO	gather	Gathering from cluster "hub"
2026-05-06T00:15:32.102+0300	INFO	gather	Gathering from cluster "c1"
2026-05-06T00:15:32.102+0300	INFO	gather	Gathering from cluster "c2"
...
```

When using multiple kubeconfig files, each file provides one cluster.
The cluster name is derived from the filename (without directory and
extension), and the actual context names inside the files (e.g. "admin")
are not used for naming. The gathered data is stored in one directory
per cluster:

```
$ tree -L 2 gather.dr/
gather.dr/
├── c1
│   ├── cluster
│   └── namespaces
├── c2
│   ├── cluster
│   └── namespaces
├── gather.log
└── hub
    ├── cluster
    └── namespaces
```

File names must be unique across all specified kubeconfig files, even
if the files are in different directories.

The cluster name is always derived from the filename, even for a single
file:

```
$ kubectl gather --kubeconfig hub.yaml -o gather.one
2026-05-06T00:15:32.100+0300	INFO	gather	Using cluster "hub" from kubeconfig "hub.yaml"
2026-05-06T00:15:32.100+0300	INFO	gather	Gathering from all namespaces
2026-05-06T00:15:32.100+0300	INFO	gather	Gathering from cluster "hub"
...
```

Use `--contexts` to select specific contexts from a kubeconfig file.

`kubectl gather` never modifies the provided kubeconfig files or the
default kubeconfig (`~/.kube/config`).

## Gathering data for specific namespaces

When debugging a problem, it is useful to gather data for specific
namespaces. This is very quick and produce a small amount of data.

Lets gather data from the "deployment-rbd" namespace. The namespace
exists on the "hub" and "dr1" clusters. Depending on the application
state, the namespace can be also on cluster "dr2".

To gather the "deployment-rbd" namespace from all clusters use:

```
$ kubectl gather --contexts hub,dr1,dr2 -n deployment-rbd -o gather.before
2024-05-27T23:33:45.883+0300	INFO	gather	Using kubeconfig "/home/nsoffer/.kube/config"
2024-05-27T23:33:45.888+0300	INFO	gather	Gathering from namespaces [deployment-rbd]
2024-05-27T23:33:45.888+0300	INFO	gather	Gathering from cluster "hub"
2024-05-27T23:33:45.888+0300	INFO	gather	Gathering from cluster "dr1"
2024-05-27T23:33:45.888+0300	INFO	gather	Gathering from cluster "dr2"
2024-05-27T23:33:45.905+0300	INFO	gather	Gathered 0 resources from cluster "dr2" in 0.017 seconds
2024-05-27T23:33:45.987+0300	INFO	gather	Gathered 18 resources from cluster "hub" in 0.099 seconds
2024-05-27T23:33:46.024+0300	INFO	gather	Gathered 24 resources from cluster "dr1" in 0.136 seconds
2024-05-27T23:33:46.024+0300	INFO	gather	Gathered 42 resources from 3 clusters in 0.137 seconds
```

This gathered tiny amount of data very quickly:

```
$ du -sh gather.before/
244K	gather.before/
```

This gathered everything under the specified namespace in all clusters
having this namespace:

```
$ tree -L 4 gather.before/
gather.before/
├── dr1
│   └── namespaces
│       └── deployment-rbd
│           ├── apps
│           ├── apps.open-cluster-management.io
│           ├── configmaps
│           ├── events.k8s.io
│           ├── persistentvolumeclaims
│           ├── pods
│           ├── ramendr.openshift.io
│           ├── replication.storage.openshift.io
│           └── serviceaccounts
├── gather.log
└── hub
    └── namespaces
        └── deployment-rbd
            ├── apps.open-cluster-management.io
            ├── cluster.open-cluster-management.io
            ├── configmaps
            ├── events.k8s.io
            ├── ramendr.openshift.io
            └── serviceaccounts
```

After failing over the application to cluster "dr2", we can gather the
data again to compare the application state before and after the
failover:

```
$ kubectl gather --contexts hub,dr1,dr2 -n deployment-rbd -o gather.after
2024-05-27T23:45:20.292+0300	INFO	gather	Using kubeconfig "/home/nsoffer/.kube/config"
2024-05-27T23:45:20.297+0300	INFO	gather	Gathering from namespaces [deployment-rbd]
2024-05-27T23:45:20.297+0300	INFO	gather	Gathering from cluster "hub"
2024-05-27T23:45:20.297+0300	INFO	gather	Gathering from cluster "dr1"
2024-05-27T23:45:20.297+0300	INFO	gather	Gathering from cluster "dr2"
2024-05-27T23:45:20.418+0300	INFO	gather	Gathered 23 resources from cluster "hub" in 0.121 seconds
2024-05-27T23:45:20.421+0300	INFO	gather	Gathered 20 resources from cluster "dr1" in 0.123 seconds
2024-05-27T23:45:20.435+0300	INFO	gather	Gathered 19 resources from cluster "dr2" in 0.137 seconds
2024-05-27T23:45:20.435+0300	INFO	gather	Gathered 62 resources from 3 clusters in 0.138 seconds
```

We can see that the application is running on cluster "dr2":

```
$ tree -L 4 gather.after/
gather.after/
├── dr1
│   └── namespaces
│       └── deployment-rbd
│           ├── configmaps
│           ├── events.k8s.io
│           └── serviceaccounts
├── dr2
│   └── namespaces
│       └── deployment-rbd
│           ├── apps
│           ├── apps.open-cluster-management.io
│           ├── configmaps
│           ├── events.k8s.io
│           ├── persistentvolumeclaims
│           ├── pods
│           ├── ramendr.openshift.io
│           ├── replication.storage.openshift.io
│           └── serviceaccounts
├── gather.log
└── hub
    └── namespaces
        └── deployment-rbd
            ├── apps.open-cluster-management.io
            ├── cluster.open-cluster-management.io
            ├── configmaps
            ├── events.k8s.io
            ├── ramendr.openshift.io
            └── serviceaccounts
```

Now we can compare application resource before and after the failover:

```
$ diff -u gather.before/hub/namespaces/deployment-rbd/ramendr.openshift.io/drplacementcontrols/deployment-rbd-drpc.yaml \
          gather.after/hub/namespaces/deployment-rbd/ramendr.openshift.io/drplacementcontrols/deployment-rbd-drpc.yaml
--- gather.before/hub/namespaces/deployment-rbd/ramendr.openshift.io/drplacementcontrols/deployment-rbd-drpc.yaml	2024-05-27 23:33:45.979547024 +0300
+++ gather.after/hub/namespaces/deployment-rbd/ramendr.openshift.io/drplacementcontrols/deployment-rbd-drpc.yaml	2024-05-27 23:45:20.405342350 +0300
@@ -3,13 +3,13 @@
 metadata:
   annotations:
     drplacementcontrol.ramendr.openshift.io/app-namespace: deployment-rbd
-    drplacementcontrol.ramendr.openshift.io/last-app-deployment-cluster: dr1
+    drplacementcontrol.ramendr.openshift.io/last-app-deployment-cluster: dr2
     kubectl.kubernetes.io/last-applied-configuration: |
...
```

## Gathering cluster scoped resources

When gathering specific namespaces, addons gather related cluster-scoped 
resources. Use "--cluster=true" to gather all cluster resources instead of 
just those related to your namespaced resources.

To gather specific namespaces along with cluster scoped resources:

```
$ kubectl-gather --contexts dr1,dr2 --namespaces=e2e-appset-deploy-cephfs --cluster --output-dir gather.mixed
2025-08-01T14:25:15.029+0530	INFO	gather	Using kubeconfig "/Users/pari/.kube/config"
2025-08-01T14:25:15.031+0530	INFO	gather	Gathering from namespaces ["e2e-appset-deploy-cephfs"]
2025-08-01T14:25:15.031+0530	INFO	gather	Gathering cluster scoped resources
2025-08-01T14:25:15.031+0530	INFO	gather	Using all addons
2025-08-01T14:25:15.031+0530	INFO	gather	Gathering from cluster "dr1"
2025-08-01T14:25:15.031+0530	INFO	gather	Gathering from cluster "dr2"
2025-08-01T14:25:15.965+0530	INFO	gather	Gathered 458 resources from cluster "dr2" in 0.934 seconds
2025-08-01T14:25:15.966+0530	INFO	gather	Gathered 475 resources from cluster "dr1" in 0.934 seconds
2025-08-01T14:25:15.966+0530	INFO	gather	Gathered 933 resources from 2 clusters in 0.934 seconds
```

This gathers 12M MiB of data into the directory "gather.mixed":

```
$ du -sh gather.mixed/
12M	gather.mixed
```

The gather directory should include namespace and cluster scoped resources:

```
$ tree -L 3 gather.mixed/
gather.mixed/
├── dr1
│   ├── cluster
│   │   ├── apiextensions.k8s.io
│   │   ├── apiregistration.k8s.io
│   │   ├── certificates.k8s.io
│   │   ├── cluster.open-cluster-management.io
│   │   ├── flowcontrol.apiserver.k8s.io
│   │   ├── namespaces
│   │   ├── networking.k8s.io
│   │   ├── nodes
│   │   ├── operator.open-cluster-management.io
│   │   ├── operators.coreos.com
│   │   ├── persistentvolumes
│   │   ├── ramendr.openshift.io
│   │   ├── rbac.authorization.k8s.io
│   │   ├── replication.storage.openshift.io
│   │   ├── scheduling.k8s.io
│   │   ├── snapshot.storage.k8s.io
│   │   ├── storage.k8s.io
│   │   ├── submariner.io
│   │   └── work.open-cluster-management.io
│   └── namespaces
│       └── e2e-appset-deploy-cephfs
├── dr2
│   ├── cluster
│   │   ├── apiextensions.k8s.io
│   │   ├── apiregistration.k8s.io
│   │   ├── certificates.k8s.io
│   │   ├── cluster.open-cluster-management.io
│   │   ├── flowcontrol.apiserver.k8s.io
│   │   ├── namespaces
│   │   ├── networking.k8s.io
│   │   ├── nodes
│   │   ├── operator.open-cluster-management.io
│   │   ├── operators.coreos.com
│   │   ├── persistentvolumes
│   │   ├── ramendr.openshift.io
│   │   ├── rbac.authorization.k8s.io
│   │   ├── replication.storage.openshift.io
│   │   ├── scheduling.k8s.io
│   │   ├── snapshot.storage.k8s.io
│   │   ├── storage.k8s.io
│   │   ├── submariner.io
│   │   └── work.open-cluster-management.io
│   └── namespaces
│       └── e2e-appset-deploy-cephfs
└── gather.log
```

## Gathering remote clusters

When gathering remote clusters it can be faster to gather the data on
the remote clusters and download the data to the local directory.

> [!IMPORTANT]
> Gathering remotely require the "oc" command.

Use `--salt` to ensure all remote clusters use the same salt for
consistent secret hashing. See [Secret
sanitization](#secret-sanitization) for more info.

In this example we gather data from OpenShift Data Foundation clusters
configured for disaster recovery. Gathering everything takes more than 6
minutes:

    $ kubectl gather --contexts kevin-rdr-hub,kevin-rdr-c1,kevin-rdr-c2 --remote --salt "$(openssl rand -base64 16)" --output-dir gather.remote
    2024-05-28T20:57:32.684+0300	INFO	gather	Using kubeconfig "/home/nsoffer/.kube/config"
    2024-05-28T20:57:32.686+0300	INFO	gather	Gathering from all namespaces
    2024-05-28T20:57:32.686+0300	INFO	gather	Gathering on remote cluster "kevin-rdr-c2"
    2024-05-28T20:57:32.686+0300	INFO	gather	Gathering on remote cluster "kevin-rdr-c1"
    2024-05-28T20:57:32.686+0300	INFO	gather	Gathering on remote cluster "kevin-rdr-hub"
    2024-05-28T20:59:49.362+0300	INFO	gather	Gathered on remote cluster "kevin-rdr-hub" in 136.676 seconds
    2024-05-28T21:02:45.090+0300	INFO	gather	Gathered on remote cluster "kevin-rdr-c2" in 312.404 seconds
    2024-05-28T21:03:51.841+0300	INFO	gather	Gathered on remote cluster "kevin-rdr-c1" in 379.155 seconds
    2024-05-28T21:03:51.841+0300	INFO	gather	Gathered 3 clusters in 379.155 seconds

This gathered 11 GiB of data:

```
$ du -sh gather.remote/
11G	gather.remote/
```

Most of the data is Ceph logs stored on the nodes:

```
$ du -sm gather.remote/*/*/*/* | sort -rn | head
2288	gather.remote/kevin-rdr-c1/quay-io-nirsof-gather-sha256-8999a022a9f243df3255f8bb41977fd6936c311cb20a015cbc632a873530da9e/addons/rook
2190	gather.remote/kevin-rdr-c2/quay-io-nirsof-gather-sha256-8999a022a9f243df3255f8bb41977fd6936c311cb20a015cbc632a873530da9e/addons/rook
583	gather.remote/kevin-rdr-c2/quay-io-nirsof-gather-sha256-8999a022a9f243df3255f8bb41977fd6936c311cb20a015cbc632a873530da9e/namespaces/openshift-storage
501	gather.remote/kevin-rdr-c1/quay-io-nirsof-gather-sha256-8999a022a9f243df3255f8bb41977fd6936c311cb20a015cbc632a873530da9e/namespaces/openshift-storage
282	gather.remote/kevin-rdr-hub/quay-io-nirsof-gather-sha256-8999a022a9f243df3255f8bb41977fd6936c311cb20a015cbc632a873530da9e/namespaces/openshift-openstack-infra
241	gather.remote/kevin-rdr-c1/quay-io-nirsof-gather-sha256-8999a022a9f243df3255f8bb41977fd6936c311cb20a015cbc632a873530da9e/namespaces/openshift-openstack-infra
232	gather.remote/kevin-rdr-c2/quay-io-nirsof-gather-sha256-8999a022a9f243df3255f8bb41977fd6936c311cb20a015cbc632a873530da9e/namespaces/openshift-ovn-kubernetes
189	gather.remote/kevin-rdr-c1/quay-io-nirsof-gather-sha256-8999a022a9f243df3255f8bb41977fd6936c311cb20a015cbc632a873530da9e/namespaces/openshift-monitoring
185	gather.remote/kevin-rdr-hub/quay-io-nirsof-gather-sha256-8999a022a9f243df3255f8bb41977fd6936c311cb20a015cbc632a873530da9e/namespaces/openshift-ovn-kubernetes
174	gather.remote/kevin-rdr-c2/quay-io-nirsof-gather-sha256-8999a022a9f243df3255f8bb41977fd6936c311cb20a015cbc632a873530da9e/namespaces/openshift-openstack-infra
```

For remove gathering the directory structure is a little bit deeper. If
you used `must-gather` this probably looks familiar:

```
$ tree -L 3 gather.remote/
gather.remote/
├── gather.log
├── kevin-rdr-c1
│   ├── event-filter.html
│   ├── must-gather.log
│   ├── quay-io-nirsof-gather-sha256-8999a022a9f243df3255f8bb41977fd6936c311cb20a015cbc632a873530da9e
│   │   ├── addons
│   │   ├── cluster
│   │   ├── gather.log
│   │   ├── namespaces
│   │   └── version
│   └── timestamp
├── kevin-rdr-c2
│   ├── event-filter.html
│   ├── must-gather.log
│   ├── quay-io-nirsof-gather-sha256-8999a022a9f243df3255f8bb41977fd6936c311cb20a015cbc632a873530da9e
│   │   ├── addons
│   │   ├── cluster
│   │   ├── gather.log
│   │   ├── namespaces
│   │   └── version
│   └── timestamp
└── kevin-rdr-hub
    ├── event-filter.html
    ├── must-gather.log
    ├── quay-io-nirsof-gather-sha256-8999a022a9f243df3255f8bb41977fd6936c311cb20a015cbc632a873530da9e
    │   ├── cluster
    │   ├── gather.log
    │   ├── namespaces
    │   └── version
    └── timestamp
```

Gathering only specific namespaces from these clusters is much quicker.
In this example we gather data related to single DR protected VM:

```
$ kubectl gather --contexts kevin-rdr-hub,kevin-rdr-c1,kevin-rdr-c2 --namespaces openshift-dr-ops,ui-vms3 --remote --salt "$(openssl rand -base64 16)" -o gather.remote.app
2024-05-28T21:14:15.883+0300	INFO	gather	Using kubeconfig "/home/nsoffer/.kube/config"
2024-05-28T21:14:15.884+0300	INFO	gather	Gathering from namespaces [openshift-dr-ops ui-vms3]
2024-05-28T21:14:15.884+0300	INFO	gather	Gathering on remote cluster "kevin-rdr-c2"
2024-05-28T21:14:15.884+0300	INFO	gather	Gathering on remote cluster "kevin-rdr-c1"
2024-05-28T21:14:15.884+0300	INFO	gather	Gathering on remote cluster "kevin-rdr-hub"
2024-05-28T21:14:33.247+0300	INFO	gather	Gathered on remote cluster "kevin-rdr-c2" in 17.363 seconds
2024-05-28T21:14:33.491+0300	INFO	gather	Gathered on remote cluster "kevin-rdr-c1" in 17.607 seconds
2024-05-28T21:14:33.577+0300	INFO	gather	Gathered on remote cluster "kevin-rdr-hub" in 17.692 seconds
2024-05-28T21:14:33.577+0300	INFO	gather	Gathered 3 clusters in 17.693 seconds
```

This gathers only 2.7 MiB:

```
$ du -sh gather.remote.app/
2.7M	gather.remote.app/
```

## Addons

Addons enrich gathered resources and collect related data. By default all
addons are enabled.

### logs

Gathers current and previous container logs for pods.

### pvcs

Gathers related PersistentVolumes and StorageClasses for
PersistentVolumeClaims.

### ramen

Annotates DRPlacementControl and VolumeReplicationGroup resources with
the cluster time when the resource was gathered:

```yaml
metadata:
  annotations:
    kubectl-gather.nirs.github.com/cluster-time: "2026-05-08T18:44:02Z"
```

This enables tools like ramenctl to validate replication freshness
offline by comparing `lastGroupSyncTime` against the cluster time.

For DRPlacementControl resources, the addon also gathers the referenced
DRPolicy (cluster-scoped), which contains the scheduling interval
needed for validation.

### rook

Gathers ceph commands output and external logs from nodes for
CephClusters.

### Enabling specific addons

To control which addons are enabled, use the `--addons` flag. If the
flag is not set all addons are enabled.

Gathering only resources:

```
$ kubectl gather --contexts dr1,dr2 --addons= -o gather.resources
2024-06-01T02:13:08.117+0300	INFO	gather	Using kubeconfig "/home/nsoffer/.kube/config"
2024-06-01T02:13:08.118+0300	INFO	gather	Gathering from all namespaces
2024-06-01T02:13:08.119+0300	INFO	gather	Using addons []
2024-06-01T02:13:08.119+0300	INFO	gather	Gathering from cluster "dr1"
2024-06-01T02:13:08.119+0300	INFO	gather	Gathering from cluster "dr2"
2024-06-01T02:13:08.942+0300	INFO	gather	Gathered 557 resources from cluster "dr1" in 0.823 seconds
2024-06-01T02:13:08.946+0300	INFO	gather	Gathered 557 resources from cluster "dr2" in 0.828 seconds
2024-06-01T02:13:08.946+0300	INFO	gather	Gathered 1114 resources from 2 clusters in 0.828 seconds
```

Gathering resource and pod container logs:

```
$ kubectl gather --contexts dr1,dr2 --addons logs -o gather.logs
2024-06-01T02:12:07.775+0300	INFO	gather	Using kubeconfig "/home/nsoffer/.kube/config"
2024-06-01T02:12:07.776+0300	INFO	gather	Gathering from all namespaces
2024-06-01T02:12:07.777+0300	INFO	gather	Using addons ["logs"]
2024-06-01T02:12:07.777+0300	INFO	gather	Gathering from cluster "dr1"
2024-06-01T02:12:07.777+0300	INFO	gather	Gathering from cluster "dr2"
2024-06-01T02:12:11.580+0300	INFO	gather	Gathered 553 resources from cluster "dr2" in 3.803 seconds
2024-06-01T02:12:11.799+0300	INFO	gather	Gathered 553 resources from cluster "dr1" in 4.022 seconds
2024-06-01T02:12:11.799+0300	INFO	gather	Gathered 1106 resources from 2 clusters in 4.022 seconds
```

Gathering everything:

```
$ kubectl gather --contexts dr1,dr2 -o gather.all
2024-06-01T02:11:46.490+0300	INFO	gather	Using kubeconfig "/home/nsoffer/.kube/config"
2024-06-01T02:11:46.492+0300	INFO	gather	Gathering from all namespaces
2024-06-01T02:11:46.492+0300	INFO	gather	Using all addons
2024-06-01T02:11:46.492+0300	INFO	gather	Gathering from cluster "dr1"
2024-06-01T02:11:46.492+0300	INFO	gather	Gathering from cluster "dr2"
2024-06-01T02:11:50.680+0300	INFO	gather	Gathered 549 resources from cluster "dr1" in 4.189 seconds
2024-06-01T02:11:50.788+0300	INFO	gather	Gathered 549 resources from cluster "dr2" in 4.296 seconds
2024-06-01T02:11:50.788+0300	INFO	gather	Gathered 1098 resources from 2 clusters in 4.297 seconds
```

Comparing the gathered data:

```
$ du -sh gather.*
108M	gather.all
35M	    gather.logs
8.8M	gather.resources
```

## Secret sanitization

All Secret resources are automatically sanitized before writing. Each
data value is replaced with a deterministic PBKDF2-HMAC-SHA256 hash,
and the `kubectl.kubernetes.io/last-applied-configuration` annotation
is stripped to prevent plaintext leaks.

Use `--insecure-secrets` to disable sanitization for debugging or in
test environments where secrets are not sensitive.
`--insecure-secrets` cannot be used with `--salt`.

A `kubectl-gather.nirs.github.com/sanitized` annotation is added to
each sanitized secret with the base64-encoded salt. The salt can be
used to verify the original secret hash value.

Example sanitized secret:

```yaml
apiVersion: v1
data:
  AWS_ACCESS_KEY_ID: gu0xORLNeFqMRH0DSUpjIbSs3P0P28gG6+MdPbHHUxo=
  AWS_SECRET_ACCESS_KEY: RL48ILSpQlWV+bASMHSd4n4iUuq5Lf6e1dj+WSMbtKE=
kind: Secret
metadata:
  annotations:
    kubectl-gather.nirs.github.com/sanitized: zEdexb4iV78Arm9PrF7MTw==
  creationTimestamp: "2026-03-25T06:49:34Z"
...
```

By default a random salt is generated. To use a specific salt, use the
`--salt` flag with `--remote` to ensure all remote clusters use the
same salt. `--salt` cannot be used with `--insecure-secrets`.

```
$ kubectl gather --contexts dr1,dr2,hub --remote --salt "$(openssl rand -base64 16)" -o gather.remote
```

Specifying a salt is also useful when comparing changes between two
gather runs:

```
salt=$(openssl rand -base64 16)
kubectl gather --contexts hub,dr1,dr2 -o gather.a --salt "$salt"
sleep 60
kubectl gather --contexts hub,dr1,dr2 -o gather.b --salt "$salt"
diff -ur gather.a gather.b
```

Without a specified salt, the diff would include unwanted changes in
secret hashes and annotations.

Gathering secrets can be slower than other resources. The impact is
small when gathering only a few namespaces.

## Integrating with other programs

When running the *kubectl gather* from another program you may want to
use JSON logs to extract certain fields from the gather logs.

Example: extracting the "msg" field from gather JSON logs:

```
% kubectl gather --kubeconfig e2e/clusters.yaml \
                 --contexts kind-c1,kind-c2 \
                 --log-format json 2>&1 | jq -r .msg
Using kubeconfig "e2e/clusters.yaml"
Gathering from all namespaces
Using all addons
Storing data in "gather.20250114190449"
Gathering from cluster "kind-c1"
Gathering from cluster "kind-c2"
Gathered 321 resources from cluster "kind-c2" in 0.137 seconds
Gathered 338 resources from cluster "kind-c1" in 0.140 seconds
Gathered 659 resources from 2 clusters in 0.140 seconds
```

To extract also debug level logs you can use the `gather.log` file from
the gather directory.

### Go library migration in v0.16.0

`gather.New` now takes a `context.Context` as its first argument. Pass your
own context to cancel the gather or set a deadline. To preserve the previous
behavior, use `gather.New(context.Background(), config, directory, opts)`.

## Similar projects

- [must-gather](https://github.com/openshift/must-gather) - similar tool
for collecting data from OpenShift cluster.
- [SoS](https://github.com/sosreport/sos) - similar tool for collecting
data from a host.

## License

kubectl-gather is under the [Apache 2.0 license](/LICENSE)
