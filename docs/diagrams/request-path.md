# How a matched request reaches a handler

A successful matched request in one Mux. Middleware may stop processing; error routes, nested routers and response unwinding are omitted. Arrows show the forward handler call path, not separate services.

Verified against `c64ed7d6635f33a8b2feaff7dcfa55677023ac7d` on `master` (2026-12-02).

- [mux.go:63–90](https://github.com/go-chi/chi/blob/c64ed7d6635f33a8b2feaff7dcfa55677023ac7d/mux.go#L63-L90): ServeHTTP invokes the middleware/router handler.
- [mux.go:455–501](https://github.com/go-chi/chi/blob/c64ed7d6635f33a8b2feaff7dcfa55677023ac7d/mux.go#L455-L501): routeHTTP matches method/path and invokes h.ServeHTTP; 404/405 are separate.
- [mux.go:521–527](https://github.com/go-chi/chi/blob/c64ed7d6635f33a8b2feaff7dcfa55677023ac7d/mux.go#L521-L527): updateRouteHandler composes middlewares with routeHTTP.

## Maintenance

Readers use the checked-in SVG; no renderer is required. When the cited structure changes, edit `request-path.yaml`, render and review the SVG at the README display width. Rendering is an optional maintainer step, not part of the application build.

Renderer: iso-topology commit `395a5bb0ea94a4eb42b3bac12eaaff2e03960b5c`. With that version of `isotopo` on `PATH`, run from the repository root:

```sh
cd docs/diagrams
isotopo render --readable --projection top request-path.yaml out
cp out/topology.svg request-path.svg
```

No network assets or runtime dependency changes.

Prepared with AI assistance by the iso-topology maintainer. This is a contribution proposal, not evidence of adoption or endorsement.
