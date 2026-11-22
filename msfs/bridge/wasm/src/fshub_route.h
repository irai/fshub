/*
 * FsPlannedRoute <-> fshub bridge ROUTE records (msfs/bridge/PROTOCOL.md).
 */
#ifndef FSHUB_ROUTE_H
#define FSHUB_ROUTE_H

#include <MSFS/MSFS_PlannedRoute.h>

#include "fshub_proto.h"

#ifdef __cplusplus
extern "C" {
#endif

/* writes a ROUTE container record for route */
void fshb_write_route(fshb_writer *w, const FsPlannedRoute *route);

/*
 * fills out from a ROUTE container record. out->enrouteLegs and each leg's
 * name are malloc'ed: release them with fshb_free_route_contents. Returns
 * false on a malformed record or allocation failure (out is then empty).
 */
bool fshb_read_route(const fshb_rec *rec, FsPlannedRoute *out);
void fshb_free_route_contents(FsPlannedRoute *route);

/* runway <-> "04", "27L", "N" ... */
void fshb_runway_str(const FsRunwayIdentifier *rw, char out[8]);
void fshb_runway_parse(const char *s, FsRunwayIdentifier *rw);

#ifdef __cplusplus
}
#endif

#endif
