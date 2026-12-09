# kubevirt-genid-addon

Gives guests a QEMU VM Generation ID (`vmgenid`) when opted in. Stop/start and live migration keep the ID; create, clone, and restore mint a new one.


Requires OpenShift Virtualization and the `Sidecar` feature gate.

## Install

Enable the Sidecar feature gate, then apply the release:

```sh
oc annotate --overwrite -n openshift-cnv hco kubevirt-hyperconverged \
  kubevirt.kubevirt.io/jsonpatch='[{"op": "add", "path": "/spec/configuration/developerConfiguration/featureGates/-", "value": "Sidecar"}]'

oc apply -f https://github.com/openshift-cnv/kubevirt-genid-addon/releases/latest/download/genid-addon-openshift.yaml
```

## Use

Add the annotation under `spec.template.metadata.annotations`. Leave the value empty — the webhook mints a UUID on create:

```yaml
apiVersion: kubevirt.io/v1
kind: VirtualMachine
metadata:
  name: genid-example
spec:
  running: false
  template:
    metadata:
      annotations:
        addon.kubevirt.io/vm-genid: ""
```

## Limitations

- Opt-in: set `addon.kubevirt.io/vm-genid: ""` on the VM.
- Guest must reboot (stop/start) to pick up a new GenID.
- CNV `VirtualMachineRestore` remints; other backups (e.g. DIY CSI restore into the same PVC) may not.

## Uninstall

```sh
oc delete -f https://github.com/openshift-cnv/kubevirt-genid-addon/releases/latest/download/genid-addon-openshift.yaml
# or: make undeploy-openshift
```
