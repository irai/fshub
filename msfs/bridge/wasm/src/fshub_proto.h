/*
 * fshub bridge protocol: frames, stop-and-wait link and tag-length-value
 * records. See msfs/bridge/PROTOCOL.md. No MSFS dependencies: this file is
 * also compiled natively for the tests.
 *
 * Written to compile as C99 and as C++ (the WASM build compiles it as C++).
 */
#ifndef FSHUB_PROTO_H
#define FSHUB_PROTO_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

#define FSHB_AREA_TO_CLIENT "FSHUB.Bridge.ToClient"
#define FSHB_AREA_TO_BRIDGE "FSHUB.Bridge.ToBridge"

#define FSHB_AREA_SIZE 8192
#define FSHB_FRAME_HEADER 28
#define FSHB_FRAME_PAYLOAD (FSHB_AREA_SIZE - FSHB_FRAME_HEADER)
#define FSHB_FRAME_VERSION 1
#define FSHB_PROTOCOL_VERSION 1
#define FSHB_FLAG_ACK 0x01

#define FSHB_RETRY_SECONDS 0.5f
#define FSHB_MAX_TRIES 10
#define FSHB_MAX_QUEUE 16

/* message types */
enum {
	FSHB_MSG_HELLO = 1,
	FSHB_MSG_ROUTE = 2,
	FSHB_MSG_GET_ROUTE = 3,
	FSHB_MSG_ROUTE_REQUEST = 4,
	FSHB_MSG_ROUTE_RESPONSE = 5,
	FSHB_MSG_RESULT = 6,
	FSHB_MSG_CALC_EXEC = 7,
	FSHB_MSG_CALC_RESULT = 8,
	FSHB_MSG_WATCH_SET = 9,
	FSHB_MSG_WATCH_CLEAR = 10,
	FSHB_MSG_WATCH_VALUES = 11
};

/* calculator tags */
enum {
	FSHB_TAG_CALC_CODE = 0x1001,
	FSHB_TAG_CALC_KIND = 0x1002,
	FSHB_TAG_CALC_NUMBER = 0x1003,
	FSHB_TAG_CALC_STRING = 0x1004,
	FSHB_TAG_WATCH = 0x1005,
	FSHB_TAG_WATCH_ID = 0x1006,
	FSHB_TAG_WATCH_VALUE = 0x1007,
	FSHB_TAG_WATCH_EPSILON = 0x1008
};

enum { FSHB_CALC_NONE = 0, FSHB_CALC_NUMBER = 1, FSHB_CALC_STRING = 2 };

/* generic tags */
enum {
	FSHB_TAG_REQUEST_ID = 0x0001,
	FSHB_TAG_SOURCE = 0x0002,
	FSHB_TAG_STATUS = 0x0003,
	FSHB_TAG_TEXT = 0x0004,
	FSHB_TAG_PROTOCOL_VERSION = 0x0005,
	FSHB_TAG_SOFTWARE = 0x0006,
	FSHB_TAG_CAPABILITY = 0x0007,
	FSHB_TAG_REF_MSG_TYPE = 0x0008,
	FSHB_TAG_ROUTE = 0x0009
};

/* route tags (inside FSHB_TAG_ROUTE) */
enum {
	FSHB_TAG_DEP_AIRPORT = 0x0101,
	FSHB_TAG_DEP_RUNWAY = 0x0102,
	FSHB_TAG_DEP_PROC = 0x0103,
	FSHB_TAG_DEP_TRANS = 0x0104,
	FSHB_TAG_DEP_PATTERN = 0x0105,
	FSHB_TAG_DST_AIRPORT = 0x0106,
	FSHB_TAG_DST_RUNWAY = 0x0107,
	FSHB_TAG_ARR_PROC = 0x0108,
	FSHB_TAG_ARR_TRANS = 0x0109,
	FSHB_TAG_APPROACH = 0x010A,
	FSHB_TAG_APP_TRANS = 0x010B,
	FSHB_TAG_APP_PATTERN = 0x010C,
	FSHB_TAG_CRUISE_ALT = 0x010D,
	FSHB_TAG_RULES = 0x010E,
	FSHB_TAG_LEG = 0x010F,
	FSHB_TAG_APP_TYPE = 0x0111,
	FSHB_TAG_APP_RUNWAY = 0x0112,
	FSHB_TAG_APP_SUFFIX = 0x0113
};

/* leg tags (inside FSHB_TAG_LEG) */
enum {
	FSHB_TAG_LEG_KIND = 0x0201,
	FSHB_TAG_FIX = 0x0202,
	FSHB_TAG_VIA = 0x0203,
	FSHB_TAG_NAME = 0x0204,
	FSHB_TAG_ALT = 0x0205,
	FSHB_TAG_LATLON = 0x0206,
	FSHB_TAG_PBD_REF = 0x0207,
	FSHB_TAG_PBD = 0x0208
};

enum { FSHB_SOURCE_EFB_BROADCAST = 1, FSHB_SOURCE_EFB_QUERY = 2 };

enum {
	FSHB_STATUS_OK = 0,
	FSHB_STATUS_ERROR = 1,
	FSHB_STATUS_UNSUPPORTED = 2,
	FSHB_STATUS_NO_ROUTE = 3,
	FSHB_STATUS_UNKNOWN_REQUEST = 4
};

#define FSHB_ICAO_SIZE 19
#define FSHB_ALT_SIZE 5
#define FSHB_PATTERN_SIZE 13

/* little-endian helpers */
void fshb_put_u16(uint8_t *p, uint16_t v);
void fshb_put_u32(uint8_t *p, uint32_t v);
void fshb_put_u64(uint8_t *p, uint64_t v);
uint16_t fshb_get_u16(const uint8_t *p);
uint32_t fshb_get_u32(const uint8_t *p);
uint64_t fshb_get_u64(const uint8_t *p);

/* ---- record writer ---- */

typedef struct {
	uint8_t *buf;
	size_t len;
	size_t cap;
	bool failed; /* allocation failure: the buffer is unusable */
} fshb_writer;

void fshb_w_init(fshb_writer *w);
void fshb_w_free(fshb_writer *w);
/* message header: type + reserved */
void fshb_w_msg(fshb_writer *w, uint16_t type);
/* opens a container record; returns a mark for fshb_w_close */
size_t fshb_w_open(fshb_writer *w, uint16_t tag);
void fshb_w_close(fshb_writer *w, size_t mark);
void fshb_w_bytes(fshb_writer *w, uint16_t tag, const void *v, size_t n);
void fshb_w_u8(fshb_writer *w, uint16_t tag, uint8_t v);
void fshb_w_u16(fshb_writer *w, uint16_t tag, uint16_t v);
void fshb_w_u32(fshb_writer *w, uint16_t tag, uint32_t v);
void fshb_w_i64(fshb_writer *w, uint16_t tag, int64_t v);
void fshb_w_f64(fshb_writer *w, uint16_t tag, double v);
/* string record; nothing is written for NULL or "" */
void fshb_w_str(fshb_writer *w, uint16_t tag, const char *s);
/* string record of at most max bytes (stops at the first NUL) */
void fshb_w_strn(fshb_writer *w, uint16_t tag, const char *s, size_t max);
/* icao value: type, region[2], airport[8], ident[8]; source strings may be
 * longer or NUL-terminated, they are truncated / NUL-padded */
void fshb_w_icao(fshb_writer *w, uint16_t tag, char type, const char *region, const char *airport,
                 const char *ident);
void fshb_w_alt(fshb_writer *w, uint16_t tag, uint8_t kind, int32_t value);
void fshb_w_pattern(fshb_writer *w, uint16_t tag, int32_t pattern, bool left, float distance, float altitude);
void fshb_w_f64x2(fshb_writer *w, uint16_t tag, double a, double b);

/* ---- record reader ---- */

typedef struct {
	const uint8_t *p;
	size_t len;
	size_t off;
	bool bad; /* a record overran the buffer */
} fshb_reader;

typedef struct {
	uint16_t tag;
	const uint8_t *val;
	uint32_t len;
} fshb_rec;

void fshb_r_init(fshb_reader *r, const uint8_t *p, size_t len);
/* reads a message header; false if too short */
bool fshb_r_msg(fshb_reader *r, uint16_t *type);
/* next record; false at the end or on a malformed record (r->bad) */
bool fshb_r_next(fshb_reader *r, fshb_rec *rec);
/* a reader over a container record's value */
void fshb_r_sub(fshb_reader *sub, const fshb_rec *rec);

uint8_t fshb_rec_u8(const fshb_rec *rec);
uint16_t fshb_rec_u16(const fshb_rec *rec);
uint32_t fshb_rec_u32(const fshb_rec *rec);
int64_t fshb_rec_i64(const fshb_rec *rec);
double fshb_rec_f64(const fshb_rec *rec);
/* copies a string value into dst (NUL-terminated, truncated to dstsize-1) */
void fshb_rec_str(const fshb_rec *rec, char *dst, size_t dstsize);
/* malloc'ed NUL-terminated copy of a string value, NULL on failure */
char *fshb_rec_strdup(const fshb_rec *rec);
typedef struct {
	char type;
	char region[3];
	char airport[9];
	char ident[9];
} fshb_icao;
void fshb_rec_icao(const fshb_rec *rec, fshb_icao *out);
void fshb_rec_alt(const fshb_rec *rec, uint8_t *kind, int32_t *value);
void fshb_rec_pattern(const fshb_rec *rec, int32_t *pattern, bool *left, float *distance, float *altitude);
void fshb_rec_f64x2(const fshb_rec *rec, double *a, double *b);

/* ---- link: fragmentation + stop-and-wait ---- */

/* writes one frame (FSHB_AREA_SIZE bytes) to the outgoing client data area */
typedef void (*fshb_send_fn)(void *ctx, const uint8_t *frame);
/* a complete message arrived; msg is only valid during the call */
typedef void (*fshb_msg_fn)(void *ctx, const uint8_t *msg, size_t len);

typedef struct fshb_out {
	uint8_t *data;
	size_t len;
	struct fshb_out *next;
} fshb_out;

typedef struct {
	fshb_send_fn send;
	fshb_msg_fn on_msg;
	void *ctx;
	uint32_t session;

	/* outbound */
	uint32_t tx_seq;
	uint32_t next_msg_id;
	fshb_out *head;
	fshb_out *tail;
	int queued;
	bool in_flight;
	uint32_t cur_msg_id;
	uint16_t frag;
	uint16_t frag_count;
	uint32_t wait_seq;
	float since;
	int tries;

	/* inbound */
	bool have_rx;
	uint32_t rx_session;
	uint32_t last_rx_seq;
	uint8_t *rx_buf;
	size_t rx_len;
	size_t rx_cap;
	uint32_t rx_msg_id;
	uint16_t rx_next;
	bool rx_active;

	uint8_t frame[FSHB_AREA_SIZE];
} fshb_link;

void fshb_link_init(fshb_link *l, uint32_t session, fshb_send_fn send, fshb_msg_fn on_msg, void *ctx);
void fshb_link_free(fshb_link *l);
/* queues a copy of msg; false if it could not be queued */
bool fshb_link_send(fshb_link *l, const uint8_t *msg, size_t len);
/* feeds one received frame */
void fshb_link_receive(fshb_link *l, const uint8_t *frame, size_t len);
/* advances retransmission timers by dt seconds */
void fshb_link_tick(fshb_link *l, float dt);

#ifdef __cplusplus
}
#endif

#endif
