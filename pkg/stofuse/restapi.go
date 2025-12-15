package stofuse

import (
	"context"
	"net"
	"net/http"

	"github.com/function61/gokit/net/http/httpauth"
	"github.com/function61/gokit/net/http/httputils"
	"github.com/function61/gokit/sync/taskrunner"
	"github.com/function61/varasto/pkg/stofuse/stofusetypes"
	"github.com/function61/varasto/pkg/stoutils"
)

type handlers struct {
	sigs *sigFabric
}

func (h *handlers) FuseUnmountAll(rctx *httpauth.RequestContext, w http.ResponseWriter, r *http.Request) {
	h.sigs.unmountAll <- nil
}

func rpcStart(addr string, sigs *sigFabric, tasks *taskrunner.Runner) error {
	router := http.NewServeMux()

	han := stofusetypes.HttpHandlers(&handlers{sigs})

	stofusetypes.RegisterRoutes(han, createDummyMiddlewares(), func(method, path string, fn http.HandlerFunc) {
		router.HandleFunc(method+" "+path, fn)
	})

	srv := &http.Server{
		Handler:           router,
		ReadHeaderTimeout: httputils.DefaultReadHeaderTimeout,
	}

	tasks.Start("rpc "+addr, func(ctx context.Context) error {
		return stoutils.ListenTCPOrUnixSocket(addr, func(listener net.Listener) error {
			defer listener.Close()

			return httputils.CancelableServer(ctx, srv, func() error { return srv.Serve(listener) })
		})
	})

	return nil
}

func createDummyMiddlewares() httpauth.MiddlewareChainMap {
	return httpauth.MiddlewareChainMap{
		"public": func(w http.ResponseWriter, r *http.Request) *httpauth.RequestContext {
			return &httpauth.RequestContext{}
		},
	}
}
