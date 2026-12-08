package vm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/google/uuid"
	admissionv1 "k8s.io/api/admission/v1"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	"github.com/openshift-cnv/kubevirt-genid-addon/pkg/hook"
)

const (
	annotationHookSidecars = "hooks.kubevirt.io/hookSidecars"
	defaultSidecarImage    = "IMAGE_PLACEHOLDER"
	envSidecarImage        = "SIDECAR_IMAGE"
)

type HookSidecar struct {
	Image           string `json:"image"`
	ImagePullPolicy string `json:"imagePullPolicy,omitempty"`
}

type MutatingHandler struct{}

func NewMutatingHandler() *MutatingHandler {
	return &MutatingHandler{}
}

func (h *MutatingHandler) Handle(_ context.Context, req admission.Request) admission.Response {
	if req.Operation != admissionv1.Create && req.Operation != admissionv1.Update {
		return admission.Allowed("only mutating on create or update")
	}

	var obj map[string]any
	if err := json.Unmarshal(req.Object.Raw, &obj); err != nil {
		return admission.Errored(http.StatusBadRequest, fmt.Errorf("failed to parse VirtualMachine: %w", err))
	}

	var oldObj map[string]any
	if req.Operation == admissionv1.Update && len(req.OldObject.Raw) > 0 {
		if err := json.Unmarshal(req.OldObject.Raw, &oldObj); err != nil {
			return admission.Errored(http.StatusBadRequest, fmt.Errorf("failed to parse old VirtualMachine: %w", err))
		}
	}

	changed, err := mutateVM(obj, oldObj, req.Operation)
	if err != nil {
		return admission.Denied(err.Error())
	}
	if !changed {
		return admission.Allowed("no vm-genid mutation")
	}

	modifiedRaw, err := json.Marshal(obj)
	if err != nil {
		return admission.Errored(http.StatusInternalServerError, err)
	}
	return admission.PatchResponseFromRaw(req.Object.Raw, modifiedRaw)
}

// mutateVM owns addon.kubevirt.io/vm-genid when opted in and injects the sidecar.
func mutateVM(obj, oldObj map[string]any, op admissionv1.Operation) (bool, error) {
	annotations := templateAnnotations(obj)
	if annotations == nil {
		return false, nil
	}
	raw, hasGenid := annotations[hook.Annotation]
	if !hasGenid {
		return false, nil
	}
	genid, _ := raw.(string)
	genid = strings.TrimSpace(genid)

	// Mint when: CREATE (always), genid cleared, or lastRestoreUID changed.
	mint := op == admissionv1.Create || genid == ""
	if op == admissionv1.Update && oldObj != nil {
		newUID := metaAnnotation(obj, hook.LastRestoreUIDAnnotation)
		if newUID != "" && newUID != metaAnnotation(oldObj, hook.LastRestoreUIDAnnotation) {
			mint = true
		}
	}

	if mint {
		genid = uuid.New().String()
	} else if _, err := uuid.Parse(genid); err != nil {
		return false, fmt.Errorf("invalid %s value %q: must be a UUID or empty", hook.Annotation, genid)
	}
	annotations[hook.Annotation] = genid

	return ensureSidecar(annotations), nil
}

func templateAnnotations(obj map[string]any) map[string]any {
	spec, _ := obj["spec"].(map[string]any)
	if spec == nil {
		return nil
	}
	template, _ := spec["template"].(map[string]any)
	if template == nil {
		return nil
	}
	templateMeta, _ := template["metadata"].(map[string]any)
	if templateMeta == nil {
		return nil
	}
	annotations, _ := templateMeta["annotations"].(map[string]any)
	return annotations
}

func ensureSidecar(annotations map[string]any) bool {
	sidecarImage := os.Getenv(envSidecarImage)
	if sidecarImage == "" {
		sidecarImage = defaultSidecarImage
	}
	var sidecars []HookSidecar
	if existing, ok := annotations[annotationHookSidecars].(string); ok && existing != "" {
		if err := json.Unmarshal([]byte(existing), &sidecars); err != nil {
			// Overwrite unparseable hookSidecars with ours.
			sidecars = nil
		}
	}
	for _, sc := range sidecars {
		if sc.Image == sidecarImage {
			return true
		}
	}
	sidecars = append(sidecars, HookSidecar{Image: sidecarImage, ImagePullPolicy: "IfNotPresent"})
	sidecarsJSON, _ := json.Marshal(sidecars)
	annotations[annotationHookSidecars] = string(sidecarsJSON)
	return true
}

func metaAnnotation(obj map[string]any, key string) string {
	metadata, _ := obj["metadata"].(map[string]any)
	if metadata == nil {
		return ""
	}
	annotations, _ := metadata["annotations"].(map[string]any)
	if annotations == nil {
		return ""
	}
	v, _ := annotations[key].(string)
	return v
}
