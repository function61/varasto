// Access SMART data of disks
package smart

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
)

type Backend func(device string) ([]byte, error)

func Scan(device string, back Backend) (*SmartCtlJSONReport, error) {
	smartCtlOutput, err := back(device)
	if err != nil {
		return nil, fmt.Errorf("%v, output: %s", err, smartCtlOutput)
	}

	return parseSmartCtlJSONReport(smartCtlOutput)
}

func SmartCtlBackend(device string) ([]byte, error) {
	stdout, err := exec.Command("smartctl", "--json", "--all", device).Output()

	return stdout, silenceSmartCtlAutomationHostileErrors(err)
}

/*
joonas/smartmontools built from simple Dockerfile:

FROM alpine:edge
RUN apk add --update smartmontools
*/
func SmartCtlViaDockerBackend(device string) ([]byte, error) {
	// disks in /dev are visible without --privileged (by mapping /dev:/dev) but
	// /dev/disk/by-uuid et al. are not
	// maybe related: https://github.com/moby/moby/issues/16160
	stdout, err := exec.Command(
		"docker", "run",
		"--rm",
		"-t",
		"--privileged",
		"-v", "/dev:/dev:ro",
		"joonas/smartmontools@sha256:4b2ebaf1c9d6fe8a5e6e0e1c9a61691ebb7018ff19ef17d26777f8c63ed56f8f", // tag `20191015`
		"smartctl",
		"--json",
		"--all",
		device,
	).Output()

	return stdout, silenceSmartCtlAutomationHostileErrors(err)
}

func parseSmartCtlJSONReport(reportJSON []byte) (*SmartCtlJSONReport, error) {
	rep := &SmartCtlJSONReport{}

	if err := json.Unmarshal(reportJSON, rep); err != nil {
		return nil, err
	}

	if len(rep.JSONFormatVersion) < 2 || rep.JSONFormatVersion[0] != 1 {
		return nil, errors.New("invalid json_format_version")
	}

	return rep, nil
}

func silenceSmartCtlAutomationHostileErrors(err error) error {
	if err != nil {
		if exitError, is := err.(*exec.ExitError); is {
			// unset bits 4-8 because they're not errors in getting the report itself
			// https://sourceforge.net/p/smartmontools/mailman/message/7330895/
			masked := exitError.ExitCode() &^ 0xf8

			if masked == 0 { // not error anymore
				return nil
			}
		}
	}

	return err
}
