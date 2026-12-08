package hook

import (
	"bytes"
	"fmt"
	"regexp"

	"github.com/google/uuid"
)

const (
	Annotation               = "addon.kubevirt.io/vm-genid"
	LastRestoreUIDAnnotation = "restore.kubevirt.io/lastRestoreUID"
)

var genidElement = regexp.MustCompile(`(?s)<genid>.*?</genid>`)

// SetGenID replaces an existing <genid> or inserts one before </domain>.
func SetGenID(domainXML []byte, genid string) ([]byte, error) {
	if _, err := uuid.Parse(genid); err != nil {
		return nil, fmt.Errorf("invalid genid %q: %w", genid, err)
	}

	element := []byte("<genid>" + genid + "</genid>")
	if genidElement.Match(domainXML) {
		return genidElement.ReplaceAll(domainXML, element), nil
	}

	closing := []byte("</domain>")
	idx := bytes.LastIndex(domainXML, closing)
	if idx < 0 {
		return nil, fmt.Errorf("domain XML has no </domain>")
	}
	out := make([]byte, 0, len(domainXML)+len(element)+1)
	out = append(out, domainXML[:idx]...)
	out = append(out, element...)
	out = append(out, '\n')
	out = append(out, domainXML[idx:]...)
	return out, nil
}
