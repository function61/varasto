package stoutils

import (
	"net"
	"strings"

	"github.com/function61/gokit/net/netutil"
)

func ListenTCPOrUnixSocket(addr string, with func(listener net.Listener) error) error {
	domainSocketPath := parseDomainSocketPath(addr)

	if domainSocketPath != "" {
		return netutil.ListenUnixAllowOwnerAndGroup(domainSocketPath, with)
	} else {
		listener, err := net.Listen("tcp", addr)
		if err != nil {
			return err
		}

		return with(listener)
	}
}

func parseDomainSocketPath(baseURL string) string {
	if strings.HasPrefix(baseURL, "unix://") {
		return baseURL[len("unix://"):]
	} else {
		return ""
	}
}
