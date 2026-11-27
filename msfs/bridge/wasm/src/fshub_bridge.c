/*
 * fshub bridge: MSFS 2024 standalone WASM module.
 *
 * Gives out-of-process fshub clients the WASM-only EFB Planned Route API over
 * two SimConnect client data areas (msfs/bridge/PROTOCOL.md):
 *
 *   EFB "Send Route To Avionics"   -> ROUTE (source 1)          -> client
 *   client GET_ROUTE               -> fsPlannedRouteGetEfbRoute -> ROUTE (source 2)
 *   EFB "Sync Route From Avionics" -> ROUTE_REQUEST             -> client
 *   client ROUTE_RESPONSE          -> fsPlannedRouteRespondToRequest
 *   client CALC_EXEC               -> execute_calculator_code -> CALC_RESULT
 *   client WATCH_SET               -> evaluated every 50 ms   -> WATCH_VALUES
 *
 * Compiled as C++ for WASM (build.ps1); the code is also valid C.
 */
#include <MSFS/Legacy/gauges.h>
#include <MSFS/MSFS.h>
#include <MSFS/MSFS_PlannedRoute.h>
#include <SimConnect.h>

#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

#include "fshub_calc.h"
#include "fshub_proto.h"
#include "fshub_route.h"

#define BRIDGE_SOFTWARE "fshub-bridge 0.2.0"

/* client data ids, definitions and requests: private to this SimConnect
 * connection */
enum { AREA_TO_CLIENT = 1, AREA_TO_BRIDGE = 2 };
enum { DEF_TO_CLIENT = 1, DEF_TO_BRIDGE = 2 };
enum { REQ_TO_BRIDGE = 1 };

#define MAX_PENDING 8
#define PENDING_SECONDS 60.0f

typedef struct {
	FsRouteRequestId id;
	float age;
	bool used;
} pending_request;

static HANDLE g_sim = 0;
static fshb_link g_link;
static bool g_link_ready = false;
static pending_request g_pending[MAX_PENDING];
static fshb_calc g_calc;

static void logf_(const char *msg) { fprintf(stderr, "[fshub-bridge] %s\n", msg); }

/* runs gauge RPN in the context of the user aircraft (SDK, "Gauge API",
 * execute_calculator_code); the string result is only valid until the next
 * call, so it is copied */
static bool gauge_eval(void *ctx, const char *code, double *num, char *str, size_t strsize) {
	(void)ctx;
	FLOAT64 f = 0;
	SINT32 i = 0;
	PCSTRINGZ s = NULL;
	if (!execute_calculator_code(code, &f, &i, &s)) {
		return false;
	}
	*num = f;
	if (str && strsize) {
		size_t n = s ? strlen(s) : 0;
		if (n >= strsize) {
			n = strsize - 1;
		}
		if (n) {
			memcpy(str, s, n);
		}
		str[n] = 0;
	}
	return true;
}

/* ---- outgoing messages ---- */

static void send_msg(fshb_writer *w) {
	if (w->failed) {
		logf_("out of memory encoding a message");
	} else if (!fshb_link_send(&g_link, w->buf, w->len)) {
		logf_("could not queue a message");
	}
	fshb_w_free(w);
}

static void send_hello(void) {
	fshb_writer w;
	fshb_w_init(&w);
	fshb_w_msg(&w, FSHB_MSG_HELLO);
	fshb_w_u16(&w, FSHB_TAG_PROTOCOL_VERSION, FSHB_PROTOCOL_VERSION);
	fshb_w_str(&w, FSHB_TAG_SOFTWARE, BRIDGE_SOFTWARE);
	fshb_w_str(&w, FSHB_TAG_CAPABILITY, "route.efb.get");
	fshb_w_str(&w, FSHB_TAG_CAPABILITY, "route.efb.broadcast");
	fshb_w_str(&w, FSHB_TAG_CAPABILITY, "route.efb.request");
	fshb_w_str(&w, FSHB_TAG_CAPABILITY, "calc.exec");
	fshb_w_str(&w, FSHB_TAG_CAPABILITY, "calc.watch");
	send_msg(&w);
}

static void send_result(uint16_t ref, uint8_t status, const char *text, bool has_id, FsRouteRequestId id) {
	fshb_writer w;
	fshb_w_init(&w);
	fshb_w_msg(&w, FSHB_MSG_RESULT);
	fshb_w_u16(&w, FSHB_TAG_REF_MSG_TYPE, ref);
	fshb_w_u8(&w, FSHB_TAG_STATUS, status);
	fshb_w_str(&w, FSHB_TAG_TEXT, text);
	if (has_id) {
		fshb_w_i64(&w, FSHB_TAG_REQUEST_ID, (int64_t)id);
	}
	send_msg(&w);
}

static void send_route(const FsPlannedRoute *route, uint8_t source) {
	fshb_writer w;
	fshb_w_init(&w);
	fshb_w_msg(&w, FSHB_MSG_ROUTE);
	fshb_w_u8(&w, FSHB_TAG_SOURCE, source);
	fshb_write_route(&w, route);
	send_msg(&w);
}

/* fsPlannedRouteGetEfbRoute allocates the route, its leg array and each leg
 * name; the caller frees them (SDK page for fsPlannedRouteGetEfbRoute) */
static void free_efb_route(FsPlannedRoute *route) {
	if (!route) {
		return;
	}
	if (route->enrouteLegs) {
		for (int i = 0; i < route->numEnrouteLegs; i++) {
			free(route->enrouteLegs[i].name);
		}
		free(route->enrouteLegs);
	}
	free(route);
}

/* ---- planned route callbacks ---- */

static void on_broadcast(const FsPlannedRoute *route, void *ctx) {
	(void)ctx;
	if (route) {
		send_route(route, FSHB_SOURCE_EFB_BROADCAST); /* copied: valid only here */
	}
}

static void on_request(FsRouteRequestId id, void *ctx) {
	(void)ctx;
	int slot = -1;
	float oldest = -1;
	for (int i = 0; i < MAX_PENDING; i++) {
		if (!g_pending[i].used) {
			slot = i;
			break;
		}
		if (g_pending[i].age > oldest) {
			oldest = g_pending[i].age;
			slot = i;
		}
	}
	g_pending[slot].id = id;
	g_pending[slot].age = 0;
	g_pending[slot].used = true;

	fshb_writer w;
	fshb_w_init(&w);
	fshb_w_msg(&w, FSHB_MSG_ROUTE_REQUEST);
	fshb_w_i64(&w, FSHB_TAG_REQUEST_ID, (int64_t)id);
	send_msg(&w);
}

/* ---- incoming messages ---- */

static void handle_get_route(void) {
	FsPlannedRoute *route = fsPlannedRouteGetEfbRoute();
	if (!route) {
		send_result(FSHB_MSG_GET_ROUTE, FSHB_STATUS_NO_ROUTE, "no EFB route", false, 0);
		return;
	}
	send_route(route, FSHB_SOURCE_EFB_QUERY);
	free_efb_route(route);
}

static void handle_route_response(fshb_reader *r) {
	fshb_rec rec;
	bool has_id = false;
	FsRouteRequestId id = 0;
	bool has_route = false;
	fshb_rec route_rec;
	memset(&route_rec, 0, sizeof(route_rec));
	while (fshb_r_next(r, &rec)) {
		if (rec.tag == FSHB_TAG_REQUEST_ID) {
			id = (FsRouteRequestId)fshb_rec_i64(&rec);
			has_id = true;
		} else if (rec.tag == FSHB_TAG_ROUTE) {
			route_rec = rec;
			has_route = true;
		}
	}
	if (!has_id || !has_route || r->bad) {
		send_result(FSHB_MSG_ROUTE_RESPONSE, FSHB_STATUS_ERROR, "malformed ROUTE_RESPONSE", has_id, id);
		return;
	}
	int slot = -1;
	for (int i = 0; i < MAX_PENDING; i++) {
		if (g_pending[i].used && g_pending[i].id == id) {
			slot = i;
			break;
		}
	}
	if (slot < 0) {
		/* answered already, expired or never asked: the EFB must get at
		 * most one answer per request */
		send_result(FSHB_MSG_ROUTE_RESPONSE, FSHB_STATUS_UNKNOWN_REQUEST, "no pending request with this id", true,
		            id);
		return;
	}
	FsPlannedRoute route;
	if (!fshb_read_route(&route_rec, &route)) {
		send_result(FSHB_MSG_ROUTE_RESPONSE, FSHB_STATUS_ERROR, "malformed ROUTE", true, id);
		return;
	}
	g_pending[slot].used = false;
	bool ok = fsPlannedRouteRespondToRequest(id, &route);
	fshb_free_route_contents(&route);
	send_result(FSHB_MSG_ROUTE_RESPONSE, ok ? FSHB_STATUS_OK : FSHB_STATUS_ERROR,
	            ok ? "" : "fsPlannedRouteRespondToRequest failed", true, id);
}

static void on_msg(void *ctx, const uint8_t *msg, size_t len) {
	(void)ctx;
	fshb_reader r;
	uint16_t type;
	fshb_r_init(&r, msg, len);
	if (!fshb_r_msg(&r, &type)) {
		return;
	}
	switch (type) {
	case FSHB_MSG_HELLO:
		/* client (re)connected: its watches belong to the old session, and it
		 * sends them again when it gets our HELLO */
		fshb_calc_watch_clear(&g_calc);
		send_hello();
		break;
	case FSHB_MSG_CALC_EXEC: {
		fshb_writer w;
		fshb_w_init(&w);
		if (fshb_calc_exec(&g_calc, &r, &w)) {
			send_msg(&w);
		} else {
			fshb_w_free(&w);
		}
		break;
	}
	case FSHB_MSG_WATCH_SET:
		if (!fshb_calc_watch_set(&g_calc, &r)) {
			send_result(type, FSHB_STATUS_ERROR, "some watches were malformed or did not fit", false, 0);
		}
		break;
	case FSHB_MSG_WATCH_CLEAR:
		fshb_calc_watch_clear(&g_calc);
		break;
	case FSHB_MSG_GET_ROUTE:
		handle_get_route();
		break;
	case FSHB_MSG_ROUTE_RESPONSE:
		handle_route_response(&r);
		break;
	default:
		send_result(type, FSHB_STATUS_UNSUPPORTED, "unsupported message type", false, 0);
		break;
	}
}

/* ---- SimConnect ---- */

static void link_send(void *ctx, const uint8_t *frame) {
	(void)ctx;
	SimConnect_SetClientData(g_sim, AREA_TO_CLIENT, DEF_TO_CLIENT, SIMCONNECT_CLIENT_DATA_SET_FLAG_DEFAULT, 0,
	                         FSHB_AREA_SIZE, (void *)frame);
}

static void CALLBACK dispatch(SIMCONNECT_RECV *data, DWORD size, void *ctx) {
	(void)ctx;
	switch (data->dwID) {
	case SIMCONNECT_RECV_ID_CLIENT_DATA: {
		SIMCONNECT_RECV_CLIENT_DATA *cd = (SIMCONNECT_RECV_CLIENT_DATA *)data;
		if (cd->dwRequestID == REQ_TO_BRIDGE && g_link_ready) {
			/* the struct derives from SIMCONNECT_RECV in C++, so offsetof
			 * warns; the pointer difference is the same */
			size_t off = (size_t)((const uint8_t *)&cd->dwData - (const uint8_t *)cd);
			if (size > off) {
				fshb_link_receive(&g_link, (const uint8_t *)&cd->dwData, size - off);
			}
		}
		break;
	}
	case SIMCONNECT_RECV_ID_EXCEPTION: {
		SIMCONNECT_RECV_EXCEPTION *e = (SIMCONNECT_RECV_EXCEPTION *)data;
		/* ALREADY_CREATED is expected when the client created the areas */
		if (e->dwException != SIMCONNECT_EXCEPTION_ALREADY_CREATED) {
			fprintf(stderr, "[fshub-bridge] SimConnect exception %u (send id %u)\n", (unsigned)e->dwException,
			        (unsigned)e->dwSendID);
		}
		break;
	}
	default:
		break;
	}
}

static uint32_t new_session(void) {
	static uint32_t counter = 0;
	int local = 0;
	uint32_t s = (uint32_t)time(NULL) * 2654435761u;
	s ^= (uint32_t)(uintptr_t)&local;
	s ^= ++counter * 40503u;
	return s ? s : 1;
}

static bool setup_simconnect(void) {
	if (FAILED(SimConnect_Open(&g_sim, "fshub-bridge", NULL, 0, 0, 0))) {
		logf_("SimConnect_Open failed");
		return false;
	}
	SimConnect_MapClientDataNameToID(g_sim, FSHB_AREA_TO_CLIENT, AREA_TO_CLIENT);
	SimConnect_MapClientDataNameToID(g_sim, FSHB_AREA_TO_BRIDGE, AREA_TO_BRIDGE);
	SimConnect_CreateClientData(g_sim, AREA_TO_CLIENT, FSHB_AREA_SIZE, SIMCONNECT_CREATE_CLIENT_DATA_FLAG_DEFAULT);
	SimConnect_CreateClientData(g_sim, AREA_TO_BRIDGE, FSHB_AREA_SIZE, SIMCONNECT_CREATE_CLIENT_DATA_FLAG_DEFAULT);
	SimConnect_AddToClientDataDefinition(g_sim, DEF_TO_CLIENT, 0, FSHB_AREA_SIZE, 0, SIMCONNECT_UNUSED);
	SimConnect_AddToClientDataDefinition(g_sim, DEF_TO_BRIDGE, 0, FSHB_AREA_SIZE, 0, SIMCONNECT_UNUSED);
	SimConnect_RequestClientData(g_sim, AREA_TO_BRIDGE, REQ_TO_BRIDGE, DEF_TO_BRIDGE,
	                             SIMCONNECT_CLIENT_DATA_PERIOD_ON_SET, SIMCONNECT_CLIENT_DATA_REQUEST_FLAG_DEFAULT, 0, 0,
	                             0);
	/* in WASM, CallDispatch registers the callback, which the sim then calls
	 * for every message; it is called once */
	SimConnect_CallDispatch(g_sim, dispatch, NULL);
	return true;
}

#ifdef __cplusplus
extern "C" {
#endif

MSFS_CALLBACK void module_init(void) {
	memset(g_pending, 0, sizeof(g_pending));
	fshb_calc_init(&g_calc, gauge_eval, NULL);
	fshb_link_init(&g_link, new_session(), link_send, on_msg, NULL);
	if (!setup_simconnect()) {
		return;
	}
	g_link_ready = true;
	if (!fsPlannedRouteRegisterForBroadcast(on_broadcast, NULL)) {
		logf_("fsPlannedRouteRegisterForBroadcast failed");
	}
	if (!fsPlannedRouteRegisterForRequest(on_request, NULL)) {
		logf_("fsPlannedRouteRegisterForRequest failed");
	}
	send_hello();
	logf_("started");
}

MSFS_CALLBACK void module_late_update(float dTime) {
	if (!g_link_ready) {
		return;
	}
	fshb_link_tick(&g_link, dTime);
	fshb_calc_tick(&g_calc, dTime);
	if (g_link.queued == 0) {
		/* only when idle: changes collapse into the next message instead of
		 * queueing behind each other (PROTOCOL.md, "Calculator code") */
		fshb_writer w;
		fshb_w_init(&w);
		if (fshb_calc_values(&g_calc, &w)) {
			send_msg(&w);
		} else {
			fshb_w_free(&w);
		}
	}
	for (int i = 0; i < MAX_PENDING; i++) {
		if (g_pending[i].used) {
			g_pending[i].age += dTime;
			if (g_pending[i].age > PENDING_SECONDS) {
				g_pending[i].used = false;
			}
		}
	}
}

MSFS_CALLBACK void module_deinit(void) {
	fsPlannedRouteUnregisterForBroadcast(on_broadcast);
	fsPlannedRouteUnregisterForRequest(on_request);
	g_link_ready = false;
	if (g_sim) {
		SimConnect_Close(g_sim);
		g_sim = 0;
	}
	fshb_link_free(&g_link);
	fshb_calc_free(&g_calc);
}

#ifdef __cplusplus
}
#endif
