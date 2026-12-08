# Sidecar genid stop-gap (VIRTSTRAT-981)

Native design: [design-kubevirt.md](design-kubevirt.md).

Opt-in stop-gap that gives guests a VM Generation ID. Platform-owned UUID (not configurable). Opt-in because of sidecar cost; native will be always-on.

## Behavior

| Event | Genid |
|-------|--------|
| Annotation absent | Unchanged (no sidecar) |
| CREATE (opted in) | Always mint |
| UPDATE, `lastRestoreUID` changed | Remint |
| UPDATE, annotation cleared to `""` | Mint |
| Stop/start, migrate, hotplug | Keep |

`lastRestoreUID` is the addon stand-in for native “clear genid on restore”. DR UPDATE without that stamp: clear the annotation to `""` or recreate the VM.

```mermaid
flowchart TD
  admit[VM admit opted-in] --> op{Operation}
  op -->|CREATE| mint[Mint UUID]
  op -->|UPDATE| signal{lastRestoreUID changed or genid empty?}
  signal -->|yes| mint
  signal -->|no| keep[Keep UUID]
  mint --> side[Sidecar writes domain genid]
  keep --> side
```

## Contract

```yaml
spec:
  template:
    metadata:
      annotations:
        addon.kubevirt.io/vm-genid: ""   # opt-in; webhook mints and persists
```

Persist on the VirtualMachine (not only the VMI) so stop/start does not remint.
