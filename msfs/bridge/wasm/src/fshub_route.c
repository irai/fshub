/* FsPlannedRoute <-> ROUTE records, see fshub_route.h */
#include "fshub_route.h"

#include <stdlib.h>
#include <string.h>

static const char *const compass[8] = {"N", "NE", "E", "SE", "S", "SW", "W", "NW"};

void fshb_runway_str(const FsRunwayIdentifier *rw, char out[8]) {
	out[0] = 0;
	int n = (int)rw->number;
	int first = (int)FsRunwayIdentifierNumber_1;
	int north = (int)FsRunwayIdentifierNumber_North;
	int pos = 0;
	if (n >= first && n < first + 36) {
		int num = n - first + 1;
		out[pos++] = (char)('0' + num / 10);
		out[pos++] = (char)('0' + num % 10);
	} else if (n >= north && n < north + 8) {
		const char *c = compass[n - north];
		while (*c) {
			out[pos++] = *c++;
		}
		out[pos] = 0;
		return; /* compass runways have no designator */
	} else {
		return;
	}
	switch (rw->designator) {
	case FsRunwayIdentifierDesignator_Left:
		out[pos++] = 'L';
		break;
	case FsRunwayIdentifierDesignator_Right:
		out[pos++] = 'R';
		break;
	case FsRunwayIdentifierDesignator_Center:
		out[pos++] = 'C';
		break;
	case FsRunwayIdentifierDesignator_Water:
		out[pos++] = 'W';
		break;
	case FsRunwayIdentifierDesignator_A:
		out[pos++] = 'A';
		break;
	case FsRunwayIdentifierDesignator_B:
		out[pos++] = 'B';
		break;
	default:
		break;
	}
	out[pos] = 0;
}

void fshb_runway_parse(const char *s, FsRunwayIdentifier *rw) {
	rw->number = FsRunwayIdentifierNumber_None;
	rw->designator = FsRunwayIdentifierDesignator_None;
	if (!s || !*s) {
		return;
	}
	if (s[0] >= '0' && s[0] <= '9') {
		int num = 0;
		int i = 0;
		while (s[i] >= '0' && s[i] <= '9' && i < 2) {
			num = num * 10 + (s[i] - '0');
			i++;
		}
		if (num < 1 || num > 36) {
			return;
		}
		rw->number = (FsRunwayIdentifierNumber)((int)FsRunwayIdentifierNumber_1 + num - 1);
		switch (s[i]) {
		case 'L':
			rw->designator = FsRunwayIdentifierDesignator_Left;
			break;
		case 'R':
			rw->designator = FsRunwayIdentifierDesignator_Right;
			break;
		case 'C':
			rw->designator = FsRunwayIdentifierDesignator_Center;
			break;
		case 'W':
			rw->designator = FsRunwayIdentifierDesignator_Water;
			break;
		case 'A':
			rw->designator = FsRunwayIdentifierDesignator_A;
			break;
		case 'B':
			rw->designator = FsRunwayIdentifierDesignator_B;
			break;
		default:
			break;
		}
		return;
	}
	for (int i = 0; i < 8; i++) {
		if (strcmp(s, compass[i]) == 0) {
			rw->number = (FsRunwayIdentifierNumber)((int)FsRunwayIdentifierNumber_North + i);
			return;
		}
	}
}

static void w_icao(fshb_writer *w, uint16_t tag, const FsRouteIcao *icao) {
	if (icao->type == 0 && icao->ident[0] == 0) {
		return;
	}
	fshb_w_icao(w, tag, icao->type, icao->region, icao->airport, icao->ident);
}

static void w_runway(fshb_writer *w, uint16_t tag, const FsRunwayIdentifier *rw) {
	char s[8];
	fshb_runway_str(rw, s);
	fshb_w_str(w, tag, s);
}

static void w_pattern(fshb_writer *w, uint16_t tag, const FsVisualPattern *p) {
	if (p->pattern != 0) {
		fshb_w_pattern(w, tag, p->pattern, p->isLeftTraffic, p->distance, p->altitude);
	}
}

static void w_alt(fshb_writer *w, uint16_t tag, const FsFlightAltitude *a) {
	if (a->type != FsFlightAltitudeType_None) {
		fshb_w_alt(w, tag, (uint8_t)a->type, a->altitude);
	}
}

#define W_ARRAY_STR(w, tag, arr) fshb_w_strn((w), (tag), (arr), sizeof(arr))

void fshb_write_route(fshb_writer *w, const FsPlannedRoute *r) {
	size_t route = fshb_w_open(w, FSHB_TAG_ROUTE);

	w_icao(w, FSHB_TAG_DEP_AIRPORT, &r->departureAirport);
	w_runway(w, FSHB_TAG_DEP_RUNWAY, &r->departureRunway);
	W_ARRAY_STR(w, FSHB_TAG_DEP_PROC, r->departure);
	W_ARRAY_STR(w, FSHB_TAG_DEP_TRANS, r->departureTransition);
	w_pattern(w, FSHB_TAG_DEP_PATTERN, &r->departureVisualPattern);

	w_icao(w, FSHB_TAG_DST_AIRPORT, &r->destinationAirport);
	w_runway(w, FSHB_TAG_DST_RUNWAY, &r->destinationRunway);
	W_ARRAY_STR(w, FSHB_TAG_ARR_PROC, r->arrival);
	W_ARRAY_STR(w, FSHB_TAG_ARR_TRANS, r->arrivalTransition);

	if (r->approach.type != FsApproachProcedureType_None) {
		size_t app = fshb_w_open(w, FSHB_TAG_APPROACH);
		fshb_w_u8(w, FSHB_TAG_APP_TYPE, (uint8_t)r->approach.type);
		w_runway(w, FSHB_TAG_APP_RUNWAY, &r->approach.runway);
		W_ARRAY_STR(w, FSHB_TAG_APP_SUFFIX, r->approach.suffix);
		fshb_w_close(w, app);
	}
	W_ARRAY_STR(w, FSHB_TAG_APP_TRANS, r->approachTransition);
	w_pattern(w, FSHB_TAG_APP_PATTERN, &r->approachVisualPattern);

	w_alt(w, FSHB_TAG_CRUISE_ALT, &r->cruiseAltitude);
	fshb_w_u8(w, FSHB_TAG_RULES, r->isVfr ? 1 : 0);

	for (int i = 0; i < r->numEnrouteLegs && r->enrouteLegs; i++) {
		const FsEnrouteLeg *g = &r->enrouteLegs[i];
		size_t leg = fshb_w_open(w, FSHB_TAG_LEG);
		fshb_w_u8(w, FSHB_TAG_LEG_KIND, (uint8_t)g->type);
		switch (g->type) {
		case FsEnrouteLegType_LatLon:
			fshb_w_f64x2(w, FSHB_TAG_LATLON, g->lat, g->lon);
			break;
		case FsEnrouteLegType_PointBearingDistance:
			w_icao(w, FSHB_TAG_PBD_REF, &g->pbdReferenceIcao);
			fshb_w_f64x2(w, FSHB_TAG_PBD, g->bearing, g->distance);
			break;
		default:
			/* lat/lon of facility legs are not meaningful (by design, per
			 * MSFS dev support): resolve the fix through the facilities */
			w_icao(w, FSHB_TAG_FIX, &g->fixIcao);
			break;
		}
		W_ARRAY_STR(w, FSHB_TAG_VIA, g->via);
		fshb_w_str(w, FSHB_TAG_NAME, g->name);
		w_alt(w, FSHB_TAG_ALT, &g->altitude);
		fshb_w_close(w, leg);
	}

	fshb_w_close(w, route);
}

static void r_icao(const fshb_rec *rec, FsRouteIcao *icao) {
	fshb_icao v;
	fshb_rec_icao(rec, &v);
	memset(icao, 0, sizeof(*icao));
	icao->type = v.type;
	strncpy(icao->region, v.region, sizeof(icao->region) - 1);
	strncpy(icao->airport, v.airport, sizeof(icao->airport) - 1);
	strncpy(icao->ident, v.ident, sizeof(icao->ident) - 1);
}

static void r_runway(const fshb_rec *rec, FsRunwayIdentifier *rw) {
	char s[8];
	fshb_rec_str(rec, s, sizeof(s));
	fshb_runway_parse(s, rw);
}

static void r_pattern(const fshb_rec *rec, FsVisualPattern *p) {
	int32_t pattern;
	bool left;
	float dist, alt;
	fshb_rec_pattern(rec, &pattern, &left, &dist, &alt);
	p->pattern = pattern;
	p->isLeftTraffic = left;
	p->distance = dist;
	p->altitude = alt;
}

static void r_alt(const fshb_rec *rec, FsFlightAltitude *a) {
	uint8_t kind;
	int32_t value;
	fshb_rec_alt(rec, &kind, &value);
	a->type = kind <= (uint8_t)FsFlightAltitudeType_FlightLevel ? (FsFlightAltitudeType)kind : FsFlightAltitudeType_None;
	a->altitude = a->type == FsFlightAltitudeType_None ? 0 : value;
}

#define R_ARRAY_STR(rec, arr) fshb_rec_str((rec), (arr), sizeof(arr))

static bool r_leg(const fshb_rec *rec, FsEnrouteLeg *g) {
	fshb_reader r;
	fshb_rec f;
	memset(g, 0, sizeof(*g));
	fshb_r_sub(&r, rec);
	while (fshb_r_next(&r, &f)) {
		switch (f.tag) {
		case FSHB_TAG_LEG_KIND: {
			uint8_t k = fshb_rec_u8(&f);
			g->type = k <= (uint8_t)FsEnrouteLegType_PointBearingDistance ? (FsEnrouteLegType)k
			                                                               : FsEnrouteLegType_Normal;
			break;
		}
		case FSHB_TAG_FIX:
			r_icao(&f, &g->fixIcao);
			break;
		case FSHB_TAG_VIA:
			R_ARRAY_STR(&f, g->via);
			break;
		case FSHB_TAG_NAME:
			free(g->name);
			g->name = fshb_rec_strdup(&f);
			if (!g->name) {
				return false;
			}
			break;
		case FSHB_TAG_ALT:
			r_alt(&f, &g->altitude);
			break;
		case FSHB_TAG_LATLON:
			fshb_rec_f64x2(&f, &g->lat, &g->lon);
			break;
		case FSHB_TAG_PBD_REF:
			r_icao(&f, &g->pbdReferenceIcao);
			break;
		case FSHB_TAG_PBD:
			fshb_rec_f64x2(&f, &g->bearing, &g->distance);
			break;
		default:
			break; /* unknown: skip */
		}
	}
	return !r.bad;
}

static void r_approach(const fshb_rec *rec, FsApproachIdentifier *a) {
	fshb_reader r;
	fshb_rec f;
	fshb_r_sub(&r, rec);
	while (fshb_r_next(&r, &f)) {
		switch (f.tag) {
		case FSHB_TAG_APP_TYPE: {
			uint8_t t = fshb_rec_u8(&f);
			a->type = t <= (uint8_t)FsApproachProcedureType_Localizer_Backcourse ? (FsApproachProcedureType)t
			                                                                      : FsApproachProcedureType_None;
			break;
		}
		case FSHB_TAG_APP_RUNWAY:
			r_runway(&f, &a->runway);
			break;
		case FSHB_TAG_APP_SUFFIX:
			R_ARRAY_STR(&f, a->suffix);
			break;
		default:
			break;
		}
	}
}

void fshb_free_route_contents(FsPlannedRoute *route) {
	if (route->enrouteLegs) {
		for (int i = 0; i < route->numEnrouteLegs; i++) {
			free(route->enrouteLegs[i].name);
		}
		free(route->enrouteLegs);
	}
	memset(route, 0, sizeof(*route));
}

bool fshb_read_route(const fshb_rec *rec, FsPlannedRoute *out) {
	fshb_reader r;
	fshb_rec f;
	memset(out, 0, sizeof(*out));

	/* count legs first */
	int legs = 0;
	fshb_r_sub(&r, rec);
	while (fshb_r_next(&r, &f)) {
		if (f.tag == FSHB_TAG_LEG) {
			legs++;
		}
	}
	if (r.bad) {
		return false;
	}
	if (legs > 0) {
		out->enrouteLegs = (FsEnrouteLeg *)calloc((size_t)legs, sizeof(FsEnrouteLeg));
		if (!out->enrouteLegs) {
			return false;
		}
	}

	fshb_r_sub(&r, rec);
	while (fshb_r_next(&r, &f)) {
		switch (f.tag) {
		case FSHB_TAG_DEP_AIRPORT:
			r_icao(&f, &out->departureAirport);
			break;
		case FSHB_TAG_DEP_RUNWAY:
			r_runway(&f, &out->departureRunway);
			break;
		case FSHB_TAG_DEP_PROC:
			R_ARRAY_STR(&f, out->departure);
			break;
		case FSHB_TAG_DEP_TRANS:
			R_ARRAY_STR(&f, out->departureTransition);
			break;
		case FSHB_TAG_DEP_PATTERN:
			r_pattern(&f, &out->departureVisualPattern);
			break;
		case FSHB_TAG_DST_AIRPORT:
			r_icao(&f, &out->destinationAirport);
			break;
		case FSHB_TAG_DST_RUNWAY:
			r_runway(&f, &out->destinationRunway);
			break;
		case FSHB_TAG_ARR_PROC:
			R_ARRAY_STR(&f, out->arrival);
			break;
		case FSHB_TAG_ARR_TRANS:
			R_ARRAY_STR(&f, out->arrivalTransition);
			break;
		case FSHB_TAG_APPROACH:
			r_approach(&f, &out->approach);
			break;
		case FSHB_TAG_APP_TRANS:
			R_ARRAY_STR(&f, out->approachTransition);
			break;
		case FSHB_TAG_APP_PATTERN:
			r_pattern(&f, &out->approachVisualPattern);
			break;
		case FSHB_TAG_CRUISE_ALT:
			r_alt(&f, &out->cruiseAltitude);
			break;
		case FSHB_TAG_RULES:
			out->isVfr = fshb_rec_u8(&f) == 1;
			break;
		case FSHB_TAG_LEG:
			/* numEnrouteLegs counts legs read so far, so a failure frees
			 * exactly the names allocated */
			if (!r_leg(&f, &out->enrouteLegs[out->numEnrouteLegs++])) {
				fshb_free_route_contents(out);
				return false;
			}
			break;
		default:
			break; /* unknown: skip */
		}
	}
	return true;
}
