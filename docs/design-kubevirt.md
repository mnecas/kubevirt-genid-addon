# Native VM Generation ID in KubeVirt (VIRTSTRAT-981)

Upstream design for first-class VM Generation ID. The sidecar addon in [design.md](design.md) is a stop-gap until this lands.

**Goal:** behave like **VMware / Microsoft** — always present, platform-owned, remint on restore/clone/import/DR; keep across reboot and live migration. No Velero labels. No `lastRestoreUID` in the webhook.

## VMware parity

| Behavior | VMware | Native KubeVirt |
|----------|--------|-----------------|
| Present on every VM | Yes (hw ≥ 7) | **Yes — always-on** (like `firmware.uuid`) |
| User picks the UUID | No | **No** — platform-owned |
| Import / new VM | New | CREATE **always mints** |
| Clone / copy | New | Clone clears → admit mints |
| Snapshot restore | New | Restore clears → admit mints |
| Backup / DR failover | New | CREATE mint; UPDATE DR clears field |
| Reboot / stop-start | Keep | Keep (persisted on VM) |
| Live migration / vMotion | Keep | Keep |
| HA / cluster failover | Keep | Keep (same object) |

Do not reuse `spec.domain.firmware.uuid` (SMBIOS / TPM / domain UUID).

## API

Add on `spec.domain.firmware` (VM template and VMI), same shape as `Serial`:

```go
// GenID is the VM Generation ID (libvirt <genid>, QEMU vmgenid).
// Always set to a concrete UUID after admit (VMware-like).
// Empty means "mint now" (clone/restore clear).
// +optional
GenID string `json:"genid,omitempty"`
```

| Case | Behavior |
|------|----------|
| CREATE (any supplied value) | **Always mint** (ignore caller; import parity) |
| UPDATE, `""` | Mint and persist |
| UPDATE, valid UUID | Keep |
| UPDATE, invalid non-empty | Deny |

`render.NewVMI` deep-copies the template, so the VMI receives the persisted UUID with no extra step.

## Minting (VM mutating webhook)

Same place as firmware UUID/serial: `setFirmwareDefaultsIfEmpty` in `pkg/virt-api/webhooks/mutating-webhook/mutators/vm-mutator.go`.

```text
CREATE            → always mint new GenID
UPDATE, GenID == "" → mint
UPDATE, GenID set  → keep
```

Never leave empty after admit. Stop/start recreates the VMI from the template; an empty field on the VM would mint every boot.

The native webhook does **not** watch `restore.kubevirt.io/lastRestoreUID` or Velero labels.

### Addon handoff

On UPDATE, if **previous** GenID was also empty and template annotation `addon.kubevirt.io/vm-genid` holds a UUID, copy it once before mint. That preserves the guest-visible value when removing the sidecar.

If GenID was **cleared from a non-empty value** (restore), do **not** copy the annotation — mint a new UUID so rollback stays detectable.

## Remint: clear-to-empty at producers

Same pattern as clone clearing `firmware.uuid`:

```go
// clone — addFirmwareUUIDPatches sibling
patch.WithReplace("/spec/template/spec/domain/firmware/genid", "")
```

| Event | Firmware UUID | GenID |
|-------|---------------|--------|
| Clone | Clear → remint | Clear → remint |
| In-place / restore-to-new | **Keep** | Clear → remint |
| Stop/start, migrate, hotplug | Keep | Keep |
| Import / MTV CREATE | Keep or set | Always mint new |

### Clone

In `pkg/virt-controller/watch/clone/vm-target.go`, always clear `firmware.genid` when firmware is present (every VM will have GenID once always-on).

### Restore

In `pkg/storage/snapshot/restore.go`, before Create/Update of the restored VM, set `firmware.genid = ""` (create firmware if missing). Keep `firmware.uuid`. The snapshot would otherwise copy the old GUID back.

## Domain XML

Hook-only `<genid>` is dropped on redefine. Native must model it:

- Add `GenID` on `pkg/virt-launcher/virtwrap/api` `DomainSpec` (`xml:"genid,omitempty"`)
- Converter: if `vmi.Spec.Domain.Firmware.GenID` is non-empty, set `domain.Spec.GenID`
- Never emit empty `<genid/>`

virt-launcher does not mint; it only projects the VMI field.

## Cluster DR (no Velero coupling)

KubeVirt must not special-case backup vendors.

| Path | Handling |
|------|----------|
| OADP/Velero **CREATE** (empty site / deleted VM) | CREATE always mints |
| `VirtualMachineRestore` | Controller clears genid |
| `VirtualMachineClone` | Clone clears genid |
| Velero **UPDATE** in-place | **External**: clear `firmware.genid` to `""`, or delete+recreate |
| Custom DR | Same clear-or-recreate contract |

## Lifecycle summary

| Event | GenID |
|-------|--------|
| Stop / start, launcher recreate | Same |
| Live migration | Same |
| Disk hotplug | Same |
| In-place restore | New — restore clears, webhook mints |
| Clone / restore-to-new | New — clear then mint |
| Import / CREATE | New — always mint |
| DR CREATE | New — always mint |
| DR UPDATE | New only if genid cleared (or VM recreated) |

## Migration from the addon

1. Addon stores GUID in `spec.template.metadata.annotations["addon.kubevirt.io/vm-genid"]` (opt-in + sidecar).
2. After native lands, first UPDATE with empty `firmware.genid` and previous GenID empty copies the annotation (handoff above).
3. Remove sidecar / annotation once converter owns `<genid>`.

## What not to do

- Do not watch `lastRestoreUID` or Velero labels in the **native** webhook
- Do not preserve a source/VMware genid across import
- Do not derive genid from `metadata.uid`
- Do not emit empty `<genid/>` on each define
- Do not clear firmware UUID on restore just because genid clears

## Implementation touch list (when coding)

| Area | Change |
|------|--------|
| `staging/src/kubevirt.io/api/core/v1` | `Firmware.GenID string` |
| VM mutating webhook | CREATE always mint; UPDATE mint-if-empty; addon annotation handoff |
| Validating webhook | reject non-UUID when non-empty |
| Clone (`vm-target.go`) | clear `firmware.genid` to `""` |
| Restore (`restore.go`) | clear `firmware.genid` to `""` before Create/Update |
| Domain API + converter | emit `<genid>` from `firmware.genid` |

No new controller. No sidecar once the converter ships.

## Addon vs native

| | Addon (stop-gap) | Native (this doc) |
|--|------------------|-------------------|
| Scope | Opt-in (sidecar cost) | Always-on |
| Remint restore | Watch `lastRestoreUID` | Clear field in restore controller |
| Remint DR UPDATE | Velero label (stop-gap) | External clear / recreate |
| Remint CREATE | Always mint | Always mint |
| User-configurable UUID | No | No |
