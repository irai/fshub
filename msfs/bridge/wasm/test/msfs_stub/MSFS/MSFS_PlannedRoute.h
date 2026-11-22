/*
 * TEST STUB, not the SDK header. Lets the route codec compile natively for
 * the tests. The typedefs are copied from the MSFS 2024 SDK documentation
 * page "Planned Route API" (programming-apis/wasm/planned-route-api). The
 * WASM build uses the real header from the SDK instead.
 */
#ifndef FSHUB_TEST_MSFS_PLANNEDROUTE_H
#define FSHUB_TEST_MSFS_PLANNEDROUTE_H

#include <stdbool.h>

typedef enum { FsFlightAltitudeType_None, FsFlightAltitudeType_Feet, FsFlightAltitudeType_FlightLevel } FsFlightAltitudeType;

typedef enum { FsEnrouteLegType_Normal, FsEnrouteLegType_LatLon, FsEnrouteLegType_PointBearingDistance } FsEnrouteLegType;

typedef enum {
	FsRunwayIdentifierDesignator_None,
	FsRunwayIdentifierDesignator_Left,
	FsRunwayIdentifierDesignator_Right,
	FsRunwayIdentifierDesignator_Center,
	FsRunwayIdentifierDesignator_Water,
	FsRunwayIdentifierDesignator_A,
	FsRunwayIdentifierDesignator_B
} FsRunwayIdentifierDesignator;

typedef enum {
	FsRunwayIdentifierNumber_None,
	FsRunwayIdentifierNumber_1,
	FsRunwayIdentifierNumber_2,
	FsRunwayIdentifierNumber_3,
	FsRunwayIdentifierNumber_4,
	FsRunwayIdentifierNumber_5,
	FsRunwayIdentifierNumber_6,
	FsRunwayIdentifierNumber_7,
	FsRunwayIdentifierNumber_8,
	FsRunwayIdentifierNumber_9,
	FsRunwayIdentifierNumber_10,
	FsRunwayIdentifierNumber_11,
	FsRunwayIdentifierNumber_12,
	FsRunwayIdentifierNumber_13,
	FsRunwayIdentifierNumber_14,
	FsRunwayIdentifierNumber_15,
	FsRunwayIdentifierNumber_16,
	FsRunwayIdentifierNumber_17,
	FsRunwayIdentifierNumber_18,
	FsRunwayIdentifierNumber_19,
	FsRunwayIdentifierNumber_20,
	FsRunwayIdentifierNumber_21,
	FsRunwayIdentifierNumber_22,
	FsRunwayIdentifierNumber_23,
	FsRunwayIdentifierNumber_24,
	FsRunwayIdentifierNumber_25,
	FsRunwayIdentifierNumber_26,
	FsRunwayIdentifierNumber_27,
	FsRunwayIdentifierNumber_28,
	FsRunwayIdentifierNumber_29,
	FsRunwayIdentifierNumber_30,
	FsRunwayIdentifierNumber_31,
	FsRunwayIdentifierNumber_32,
	FsRunwayIdentifierNumber_33,
	FsRunwayIdentifierNumber_34,
	FsRunwayIdentifierNumber_35,
	FsRunwayIdentifierNumber_36,
	FsRunwayIdentifierNumber_North,
	FsRunwayIdentifierNumber_Northeast,
	FsRunwayIdentifierNumber_East,
	FsRunwayIdentifierNumber_Southeast,
	FsRunwayIdentifierNumber_South,
	FsRunwayIdentifierNumber_Southwest,
	FsRunwayIdentifierNumber_West,
	FsRunwayIdentifierNumber_Northwest
} FsRunwayIdentifierNumber;

typedef enum {
	FsApproachProcedureType_None,
	FsApproachProcedureType_Gps,
	FsApproachProcedureType_Vor,
	FsApproachProcedureType_Ndb,
	FsApproachProcedureType_Ils,
	FsApproachProcedureType_Localizer,
	FsApproachProcedureType_Sdf,
	FsApproachProcedureType_Lda,
	FsApproachProcedureType_VorDme,
	FsApproachProcedureType_NdbDme,
	FsApproachProcedureType_Rnav,
	FsApproachProcedureType_Localizer_Backcourse
} FsApproachProcedureType;

typedef struct {
	char type;
	char region[3];
	char airport[9];
	char ident[9];
} FsRouteIcao;

typedef struct {
	FsRunwayIdentifierNumber number;
	FsRunwayIdentifierDesignator designator;
} FsRunwayIdentifier;

typedef struct FsVisualPattern {
	int pattern;
	bool isLeftTraffic;
	float distance;
	float altitude;
} FsVisualPattern;

typedef struct {
	FsApproachProcedureType type;
	FsRunwayIdentifier runway;
	char suffix[2];
} FsApproachIdentifier;

typedef struct {
	FsFlightAltitudeType type;
	int altitude;
} FsFlightAltitude;

typedef struct {
	FsEnrouteLegType type;
	FsRouteIcao fixIcao;
	char via[9];
	char *name;
	FsFlightAltitude altitude;
	double lat;
	double lon;
	FsRouteIcao pbdReferenceIcao;
	double bearing;
	double distance;
} FsEnrouteLeg;

typedef struct {
	FsRouteIcao departureAirport;
	FsRunwayIdentifier departureRunway;
	char departure[9];
	char departureTransition[9];
	FsVisualPattern departureVisualPattern;
	FsRouteIcao destinationAirport;
	FsRunwayIdentifier destinationRunway;
	char arrival[9];
	char arrivalTransition[9];
	FsApproachIdentifier approach;
	char approachTransition[9];
	FsVisualPattern approachVisualPattern;
	FsFlightAltitude cruiseAltitude;
	bool isVfr;
	int numEnrouteLegs;
	FsEnrouteLeg *enrouteLegs;
} FsPlannedRoute;

typedef long FsRouteRequestId;

#endif
