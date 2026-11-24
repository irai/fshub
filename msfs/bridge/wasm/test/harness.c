/*
 * Native test harness for the bridge C code (built and run by the Go tests in
 * msfs/bridge, see cinterop_test.go). Modes:
 *
 *   harness roundtrip IN OUT   IN: message with a ROUTE record -> FsPlannedRoute
 *                              -> OUT: ROUTE message (source copied)
 *   harness fragment IN OUT    IN: message -> OUT: data frames the C link sends
 *   harness reassemble IN OUT  IN: concatenated frames -> OUT: delivered message
 *   harness selftest           C link to C link over a lossy channel
 *   harness calc IN OUT        IN: messages for fshub_calc -> OUT: its replies
 *                              and WATCH_VALUES (see calc() below)
 */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "../src/fshub_calc.h"
#include "../src/fshub_proto.h"
#include "../src/fshub_route.h"

static uint8_t *read_file(const char *path, size_t *len) {
	FILE *f = fopen(path, "rb");
	if (!f) {
		return NULL;
	}
	fseek(f, 0, SEEK_END);
	long n = ftell(f);
	fseek(f, 0, SEEK_SET);
	uint8_t *b = (uint8_t *)malloc(n > 0 ? (size_t)n : 1);
	if (b && fread(b, 1, (size_t)n, f) != (size_t)n) {
		free(b);
		b = NULL;
	}
	fclose(f);
	*len = (size_t)n;
	return b;
}

static int write_file(const char *path, const uint8_t *b, size_t len) {
	FILE *f = fopen(path, "wb");
	if (!f) {
		return 1;
	}
	size_t n = fwrite(b, 1, len, f);
	fclose(f);
	return n == len ? 0 : 1;
}

static int roundtrip(const char *in, const char *out) {
	size_t len;
	uint8_t *msg = read_file(in, &len);
	if (!msg) {
		return 2;
	}
	fshb_reader r;
	fshb_rec rec, route_rec;
	uint16_t type;
	uint8_t source = 0;
	bool found = false;
	fshb_r_init(&r, msg, len);
	if (!fshb_r_msg(&r, &type)) {
		return 3;
	}
	while (fshb_r_next(&r, &rec)) {
		if (rec.tag == FSHB_TAG_ROUTE) {
			route_rec = rec;
			found = true;
		} else if (rec.tag == FSHB_TAG_SOURCE) {
			source = fshb_rec_u8(&rec);
		}
	}
	if (r.bad || !found) {
		return 4;
	}
	FsPlannedRoute route;
	if (!fshb_read_route(&route_rec, &route)) {
		return 5;
	}
	fshb_writer w;
	fshb_w_init(&w);
	fshb_w_msg(&w, FSHB_MSG_ROUTE);
	fshb_w_u8(&w, FSHB_TAG_SOURCE, source);
	fshb_write_route(&w, &route);
	fshb_free_route_contents(&route);
	if (w.failed) {
		return 6;
	}
	int rc = write_file(out, w.buf, w.len);
	fshb_w_free(&w);
	free(msg);
	return rc;
}

/* ---- fragment ---- */

typedef struct {
	FILE *out;
	uint8_t last[FSHB_AREA_SIZE];
	bool pending;
} capture;

static void capture_send(void *ctx, const uint8_t *frame) {
	capture *c = (capture *)ctx;
	if (frame[5] & FSHB_FLAG_ACK) {
		return;
	}
	fwrite(frame, 1, FSHB_AREA_SIZE, c->out);
	memcpy(c->last, frame, FSHB_AREA_SIZE);
	c->pending = true;
}

static void ignore_msg(void *ctx, const uint8_t *msg, size_t len) {
	(void)ctx;
	(void)msg;
	(void)len;
}

static void make_ack(uint8_t *f, uint32_t seq) {
	memset(f, 0, FSHB_AREA_SIZE);
	memcpy(f, "FSHB", 4);
	f[4] = FSHB_FRAME_VERSION;
	f[5] = FSHB_FLAG_ACK;
	fshb_put_u32(f + 12, 0x5eed);
	fshb_put_u32(f + 20, seq);
}

static int fragment(const char *in, const char *out) {
	size_t len;
	uint8_t *msg = read_file(in, &len);
	if (!msg) {
		return 2;
	}
	capture c;
	memset(&c, 0, sizeof(c));
	c.out = fopen(out, "wb");
	if (!c.out) {
		return 2;
	}
	fshb_link l;
	fshb_link_init(&l, 0xC0FFEE, capture_send, ignore_msg, &c);
	if (!fshb_link_send(&l, msg, len)) {
		return 3;
	}
	static uint8_t ack[FSHB_AREA_SIZE];
	while (c.pending) {
		c.pending = false;
		make_ack(ack, fshb_get_u32(c.last + 16));
		fshb_link_receive(&l, ack, sizeof(ack));
	}
	fclose(c.out);
	fshb_link_free(&l);
	free(msg);
	return l.queued == 0 ? 0 : 4;
}

/* ---- reassemble ---- */

typedef struct {
	uint8_t *msg;
	size_t len;
	int count;
} delivered;

static void drop_send(void *ctx, const uint8_t *frame) {
	(void)ctx;
	(void)frame;
}

static void keep_msg(void *ctx, const uint8_t *msg, size_t len) {
	delivered *d = (delivered *)ctx;
	free(d->msg);
	d->msg = (uint8_t *)malloc(len ? len : 1);
	memcpy(d->msg, msg, len);
	d->len = len;
	d->count++;
}

static int reassemble(const char *in, const char *out) {
	size_t len;
	uint8_t *frames = read_file(in, &len);
	if (!frames || len % FSHB_AREA_SIZE != 0) {
		return 2;
	}
	delivered d;
	memset(&d, 0, sizeof(d));
	fshb_link l;
	fshb_link_init(&l, 1, drop_send, keep_msg, &d);
	for (size_t off = 0; off < len; off += FSHB_AREA_SIZE) {
		fshb_link_receive(&l, frames + off, FSHB_AREA_SIZE);
	}
	fshb_link_free(&l);
	free(frames);
	if (d.count != 1) {
		fprintf(stderr, "delivered %d messages\n", d.count);
		return 3;
	}
	int rc = write_file(out, d.msg, d.len);
	free(d.msg);
	return rc;
}

/* ---- selftest: two C links over a channel that drops every third frame ---- */

typedef struct {
	fshb_link *peer;
	uint8_t q[64][FSHB_AREA_SIZE];
	int n;
} wire;

static int frame_counter = 0;

static void wire_send(void *ctx, const uint8_t *frame) {
	wire *w = (wire *)ctx;
	if (++frame_counter % 3 == 0) {
		return; /* lost */
	}
	if (w->n < 64) {
		memcpy(w->q[w->n++], frame, FSHB_AREA_SIZE);
	}
}

static delivered got;

static void got_msg(void *ctx, const uint8_t *msg, size_t len) {
	keep_msg(&got, msg, len);
	(void)ctx;
}

static int selftest(void) {
	static wire a2b, b2a;
	static fshb_link a, b;
	memset(&got, 0, sizeof(got));
	fshb_link_init(&a, 11, wire_send, ignore_msg, &a2b);
	fshb_link_init(&b, 22, wire_send, got_msg, &b2a);
	/* 3 fragments */
	size_t len = (size_t)FSHB_FRAME_PAYLOAD * 2 + 100;
	uint8_t *msg = (uint8_t *)malloc(len);
	for (size_t i = 0; i < len; i++) {
		msg[i] = (uint8_t)(i * 7);
	}
	fshb_link_send(&a, msg, len);
	for (int step = 0; step < 400 && (a.queued || a2b.n || b2a.n); step++) {
		int n = a2b.n;
		a2b.n = 0;
		static uint8_t buf[64][FSHB_AREA_SIZE];
		memcpy(buf, a2b.q, (size_t)n * FSHB_AREA_SIZE);
		for (int i = 0; i < n; i++) {
			fshb_link_receive(&b, buf[i], FSHB_AREA_SIZE);
		}
		n = b2a.n;
		b2a.n = 0;
		memcpy(buf, b2a.q, (size_t)n * FSHB_AREA_SIZE);
		for (int i = 0; i < n; i++) {
			fshb_link_receive(&a, buf[i], FSHB_AREA_SIZE);
		}
		fshb_link_tick(&a, 0.1f);
		fshb_link_tick(&b, 0.1f);
	}
	int ok = got.count == 1 && got.len == len && memcmp(got.msg, msg, len) == 0 && a.queued == 0;
	if (!ok) {
		fprintf(stderr, "selftest: count=%d len=%zu queued=%d\n", got.count, got.len, a.queued);
	}
	fshb_link_free(&a);
	fshb_link_free(&b);
	free(msg);
	free(got.msg);
	return ok ? 0 : 1;
}

/* ---- calc: fshub_calc with a fake evaluator ----
 *
 * IN and OUT are sequences of messages, each preceded by its uint32 length.
 * Each IN message goes to fshub_calc as the bridge would route it; after it
 * the watches are evaluated once and any WATCH_VALUES is written to OUT, after
 * the CALC_RESULT reply if there was one.
 *
 * The fake evaluator: code "fail..." fails; "(L:X)" is the number set by the
 * harness message type 0xFFFF (record CALC_NUMBER); any other code is its own
 * number (strtod) and its own string. */

#define HARNESS_SET_X 0xFFFF

static double fake_x = 0;
static int fake_evals = 0;

static bool fake_eval(void *ctx, const char *code, double *num, char *str, size_t strsize) {
	(void)ctx;
	fake_evals++;
	if (strncmp(code, "fail", 4) == 0) {
		return false;
	}
	*num = strcmp(code, "(L:X)") == 0 ? fake_x : strtod(code, NULL);
	if (str) {
		snprintf(str, strsize, "%s", code);
	}
	return true;
}

static void put_msg(FILE *f, const fshb_writer *w) {
	uint8_t n[4];
	fshb_put_u32(n, (uint32_t)w->len);
	fwrite(n, 1, 4, f);
	fwrite(w->buf, 1, w->len, f);
}

static int calc(const char *in, const char *out) {
	size_t len;
	uint8_t *b = read_file(in, &len);
	if (!b) {
		return 2;
	}
	FILE *f = fopen(out, "wb");
	if (!f) {
		return 2;
	}
	fshb_calc c;
	fshb_calc_init(&c, fake_eval, NULL);
	size_t off = 0;
	while (off + 4 <= len) {
		uint32_t n = fshb_get_u32(b + off);
		off += 4;
		if (n > len - off) {
			return 3;
		}
		fshb_reader r;
		uint16_t type;
		fshb_r_init(&r, b + off, n);
		off += n;
		if (!fshb_r_msg(&r, &type)) {
			return 4;
		}
		fshb_writer w;
		fshb_w_init(&w);
		switch (type) {
		case FSHB_MSG_CALC_EXEC:
			if (fshb_calc_exec(&c, &r, &w)) {
				put_msg(f, &w);
			}
			break;
		case FSHB_MSG_WATCH_SET:
			if (!fshb_calc_watch_set(&c, &r)) {
				/* stands in for the bridge's RESULT error */
				fshb_w_msg(&w, FSHB_MSG_RESULT);
				fshb_w_u16(&w, FSHB_TAG_REF_MSG_TYPE, FSHB_MSG_WATCH_SET);
				fshb_w_u8(&w, FSHB_TAG_STATUS, FSHB_STATUS_ERROR);
				put_msg(f, &w);
			}
			break;
		case FSHB_MSG_WATCH_CLEAR:
			fshb_calc_watch_clear(&c);
			break;
		case HARNESS_SET_X: {
			fshb_rec rec;
			while (fshb_r_next(&r, &rec)) {
				if (rec.tag == FSHB_TAG_CALC_NUMBER) {
					fake_x = fshb_rec_f64(&rec);
				}
			}
			break;
		}
		default:
			break;
		}
		fshb_w_free(&w);

		/* half a period does nothing, a full one evaluates */
		int before = fake_evals;
		fshb_calc_tick(&c, FSHB_WATCH_PERIOD / 2);
		if (fake_evals != before) {
			return 5;
		}
		fshb_calc_tick(&c, FSHB_WATCH_PERIOD / 2 + 0.001f);
		fshb_w_init(&w);
		if (fshb_calc_values(&c, &w)) {
			put_msg(f, &w);
		}
		if (w.failed) {
			return 6;
		}
		fshb_w_free(&w);
	}
	fclose(f);
	fshb_calc_free(&c);
	free(b);
	return off == len ? 0 : 7;
}

int main(int argc, char **argv) {
	if (argc == 2 && strcmp(argv[1], "selftest") == 0) {
		return selftest();
	}
	if (argc == 4 && strcmp(argv[1], "calc") == 0) {
		return calc(argv[2], argv[3]);
	}
	if (argc == 4 && strcmp(argv[1], "roundtrip") == 0) {
		return roundtrip(argv[2], argv[3]);
	}
	if (argc == 4 && strcmp(argv[1], "fragment") == 0) {
		return fragment(argv[2], argv[3]);
	}
	if (argc == 4 && strcmp(argv[1], "reassemble") == 0) {
		return reassemble(argv[2], argv[3]);
	}
	fprintf(stderr, "usage: harness selftest | roundtrip IN OUT | fragment IN OUT | reassemble IN OUT | calc IN OUT\n");
	return 64;
}
