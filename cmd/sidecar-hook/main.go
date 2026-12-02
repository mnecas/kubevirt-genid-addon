package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/spf13/pflag"

	"github.com/openshift-cnv/kubevirt-genid-addon/pkg/hook"
)

func onDefineDomain(vmiJSON, domainXML []byte) (string, error) {
	var vmi struct {
		Metadata struct {
			Annotations map[string]string `json:"annotations"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(vmiJSON, &vmi); err != nil {
		return "", fmt.Errorf("failed to unmarshal VMI: %w", err)
	}

	genid, ok := vmi.Metadata.Annotations[hook.Annotation]
	if !ok {
		return string(domainXML), nil
	}
	genid = strings.TrimSpace(genid)
	if genid == "" {
		return "", fmt.Errorf("%s is empty on the VMI; the VirtualMachine webhook must mint a concrete UUID", hook.Annotation)
	}

	modified, err := hook.SetGenID(domainXML, genid)
	if err != nil {
		return "", err
	}
	log.Printf("set domain genid to %s", genid)
	return string(modified), nil
}

func main() {
	var vmiJSON, domainXML string
	pflag.StringVar(&vmiJSON, "vmi", "", "VMI spec in JSON format")
	pflag.StringVar(&domainXML, "domain", "", "Domain spec in XML format")
	pflag.Parse()

	logger := log.New(os.Stderr, "genid-hook ", log.Ldate)
	if vmiJSON == "" || domainXML == "" {
		logger.Printf("Bad input vmi=%d, domain=%d", len(vmiJSON), len(domainXML))
		os.Exit(1)
	}

	result, err := onDefineDomain([]byte(vmiJSON), []byte(domainXML))
	if err != nil {
		logger.Printf("onDefineDomain failed: %s", err)
		panic(err)
	}
	fmt.Println(result)
}
