/* fshub bridge protocol, see fshub_proto.h and msfs/bridge/PROTOCOL.md */
#include "fshub_proto.h"

#include <stdlib.h>
#include <string.h>

void fshb_put_u16(uint8_t *p, uint16_t v) {
	p[0] = (uint8_t)v;
	p[1] = (uint8_t)(v >> 8);
}

void fshb_put_u32(uint8_t *p, uint32_t v) {
	p[0] = (uint8_t)v;
	p[1] = (uint8_t)(v >> 8);
	p[2] = (uint8_t)(v >> 16);
	p[3] = (uint8_t)(v >> 24);
}

void fshb_put_u64(uint8_t *p, uint64_t v) {
	fshb_put_u32(p, (uint32_t)v);
	fshb_put_u32(p + 4, (uint32_t)(v >> 32));
}

uint16_t fshb_get_u16(const uint8_t *p) { return (uint16_t)(p[0] | (p[1] << 8)); }

uint32_t fshb_get_u32(const uint8_t *p) {
	return (uint32_t)p[0] | ((uint32_t)p[1] << 8) | ((uint32_t)p[2] << 16) | ((uint32_t)p[3] << 24);
}

uint64_t fshb_get_u64(const uint8_t *p) { return (uint64_t)fshb_get_u32(p) | ((uint64_t)fshb_get_u32(p + 4) << 32); }

static uint32_t f32_bits(float f) {
	uint32_t u;
	memcpy(&u, &f, 4);
	return u;
}

static uint64_t f64_bits(double f) {
	uint64_t u;
	memcpy(&u, &f, 8);
	return u;
}

static float bits_f32(uint32_t u) {
	float f;
	memcpy(&f, &u, 4);
	return f;
}

static double bits_f64(uint64_t u) {
	double f;
	memcpy(&f, &u, 8);
	return f;
}

/* ---- writer ---- */

void fshb_w_init(fshb_writer *w) { memset(w, 0, sizeof(*w)); }

void fshb_w_free(fshb_writer *w) {
	free(w->buf);
	memset(w, 0, sizeof(*w));
}

/* reserves n bytes and returns a pointer to them, NULL on failure */
static uint8_t *w_grow(fshb_writer *w, size_t n) {
	if (w->failed) {
		return NULL;
	}
	if (w->len + n > w->cap) {
		size_t cap = w->cap ? w->cap : 256;
		while (cap < w->len + n) {
			cap *= 2;
		}
		uint8_t *b = (uint8_t *)realloc(w->buf, cap);
		if (!b) {
			w->failed = true;
			return NULL;
		}
		w->buf = b;
		w->cap = cap;
	}
	uint8_t *p = w->buf + w->len;
	w->len += n;
	return p;
}

void fshb_w_msg(fshb_writer *w, uint16_t type) {
	uint8_t *p = w_grow(w, 4);
	if (p) {
		fshb_put_u16(p, type);
		fshb_put_u16(p + 2, 0);
	}
}

static uint8_t *w_rec(fshb_writer *w, uint16_t tag, size_t n) {
	uint8_t *p = w_grow(w, 6 + n);
	if (!p) {
		return NULL;
	}
	fshb_put_u16(p, tag);
	fshb_put_u32(p + 2, (uint32_t)n);
	return p + 6;
}

size_t fshb_w_open(fshb_writer *w, uint16_t tag) {
	size_t mark = w->len;
	w_rec(w, tag, 0);
	return mark;
}

void fshb_w_close(fshb_writer *w, size_t mark) {
	if (w->failed) {
		return;
	}
	fshb_put_u32(w->buf + mark + 2, (uint32_t)(w->len - mark - 6));
}

void fshb_w_bytes(fshb_writer *w, uint16_t tag, const void *v, size_t n) {
	uint8_t *p = w_rec(w, tag, n);
	if (p && n) {
		memcpy(p, v, n);
	}
}

void fshb_w_u8(fshb_writer *w, uint16_t tag, uint8_t v) { fshb_w_bytes(w, tag, &v, 1); }

void fshb_w_u16(fshb_writer *w, uint16_t tag, uint16_t v) {
	uint8_t *p = w_rec(w, tag, 2);
	if (p) {
		fshb_put_u16(p, v);
	}
}

void fshb_w_u32(fshb_writer *w, uint16_t tag, uint32_t v) {
	uint8_t *p = w_rec(w, tag, 4);
	if (p) {
		fshb_put_u32(p, v);
	}
}

void fshb_w_i64(fshb_writer *w, uint16_t tag, int64_t v) {
	uint8_t *p = w_rec(w, tag, 8);
	if (p) {
		fshb_put_u64(p, (uint64_t)v);
	}
}

void fshb_w_f64(fshb_writer *w, uint16_t tag, double v) {
	uint8_t *p = w_rec(w, tag, 8);
	if (p) {
		fshb_put_u64(p, f64_bits(v));
	}
}

void fshb_w_strn(fshb_writer *w, uint16_t tag, const char *s, size_t max) {
	if (!s) {
		return;
	}
	size_t n = 0;
	while (n < max && s[n]) {
		n++;
	}
	if (n) {
		fshb_w_bytes(w, tag, s, n);
	}
}

void fshb_w_str(fshb_writer *w, uint16_t tag, const char *s) {
	if (s) {
		fshb_w_strn(w, tag, s, strlen(s));
	}
}

/* copies at most n bytes of s, stopping at NUL, and NUL-pads to n */
static void put_padded(uint8_t *dst, const char *s, size_t n) {
	size_t i = 0;
	if (s) {
		for (; i < n && s[i]; i++) {
			dst[i] = (uint8_t)s[i];
		}
	}
	for (; i < n; i++) {
		dst[i] = 0;
	}
}

void fshb_w_icao(fshb_writer *w, uint16_t tag, char type, const char *region, const char *airport,
                 const char *ident) {
	uint8_t *p = w_rec(w, tag, FSHB_ICAO_SIZE);
	if (!p) {
		return;
	}
	p[0] = (uint8_t)type;
	put_padded(p + 1, region, 2);
	put_padded(p + 3, airport, 8);
	put_padded(p + 11, ident, 8);
}

void fshb_w_alt(fshb_writer *w, uint16_t tag, uint8_t kind, int32_t value) {
	uint8_t *p = w_rec(w, tag, FSHB_ALT_SIZE);
	if (p) {
		p[0] = kind;
		fshb_put_u32(p + 1, (uint32_t)value);
	}
}

void fshb_w_pattern(fshb_writer *w, uint16_t tag, int32_t pattern, bool left, float distance, float altitude) {
	uint8_t *p = w_rec(w, tag, FSHB_PATTERN_SIZE);
	if (p) {
		fshb_put_u32(p, (uint32_t)pattern);
		p[4] = left ? 1 : 0;
		fshb_put_u32(p + 5, f32_bits(distance));
		fshb_put_u32(p + 9, f32_bits(altitude));
	}
}

void fshb_w_f64x2(fshb_writer *w, uint16_t tag, double a, double b) {
	uint8_t *p = w_rec(w, tag, 16);
	if (p) {
		fshb_put_u64(p, f64_bits(a));
		fshb_put_u64(p + 8, f64_bits(b));
	}
}

/* ---- reader ---- */

void fshb_r_init(fshb_reader *r, const uint8_t *p, size_t len) {
	r->p = p;
	r->len = len;
	r->off = 0;
	r->bad = false;
}

bool fshb_r_msg(fshb_reader *r, uint16_t *type) {
	if (r->len < 4) {
		r->bad = true;
		return false;
	}
	*type = fshb_get_u16(r->p);
	r->off = 4;
	return true;
}

bool fshb_r_next(fshb_reader *r, fshb_rec *rec) {
	if (r->bad || r->off >= r->len) {
		return false;
	}
	if (r->len - r->off < 6) {
		r->bad = true;
		return false;
	}
	const uint8_t *h = r->p + r->off;
	uint32_t n = fshb_get_u32(h + 2);
	if (n > r->len - r->off - 6) {
		r->bad = true;
		return false;
	}
	rec->tag = fshb_get_u16(h);
	rec->len = n;
	rec->val = h + 6;
	r->off += 6 + (size_t)n;
	return true;
}

void fshb_r_sub(fshb_reader *sub, const fshb_rec *rec) { fshb_r_init(sub, rec->val, rec->len); }

uint8_t fshb_rec_u8(const fshb_rec *rec) { return rec->len >= 1 ? rec->val[0] : 0; }

uint16_t fshb_rec_u16(const fshb_rec *rec) { return rec->len >= 2 ? fshb_get_u16(rec->val) : 0; }

uint32_t fshb_rec_u32(const fshb_rec *rec) { return rec->len >= 4 ? fshb_get_u32(rec->val) : 0; }

int64_t fshb_rec_i64(const fshb_rec *rec) { return rec->len >= 8 ? (int64_t)fshb_get_u64(rec->val) : 0; }

double fshb_rec_f64(const fshb_rec *rec) { return rec->len >= 8 ? bits_f64(fshb_get_u64(rec->val)) : 0; }

void fshb_rec_str(const fshb_rec *rec, char *dst, size_t dstsize) {
	if (!dstsize) {
		return;
	}
	size_t n = rec->len < dstsize - 1 ? rec->len : dstsize - 1;
	memcpy(dst, rec->val, n);
	dst[n] = 0;
}

char *fshb_rec_strdup(const fshb_rec *rec) {
	char *s = (char *)malloc((size_t)rec->len + 1);
	if (s) {
		memcpy(s, rec->val, rec->len);
		s[rec->len] = 0;
	}
	return s;
}

static void get_padded(char *dst, const uint8_t *src, size_t n) {
	memcpy(dst, src, n);
	dst[n] = 0;
}

void fshb_rec_icao(const fshb_rec *rec, fshb_icao *out) {
	memset(out, 0, sizeof(*out));
	if (rec->len < FSHB_ICAO_SIZE) {
		return;
	}
	out->type = (char)rec->val[0];
	get_padded(out->region, rec->val + 1, 2);
	get_padded(out->airport, rec->val + 3, 8);
	get_padded(out->ident, rec->val + 11, 8);
}

void fshb_rec_alt(const fshb_rec *rec, uint8_t *kind, int32_t *value) {
	*kind = 0;
	*value = 0;
	if (rec->len >= FSHB_ALT_SIZE) {
		*kind = rec->val[0];
		*value = (int32_t)fshb_get_u32(rec->val + 1);
	}
}

void fshb_rec_pattern(const fshb_rec *rec, int32_t *pattern, bool *left, float *distance, float *altitude) {
	*pattern = 0;
	*left = false;
	*distance = 0;
	*altitude = 0;
	if (rec->len >= FSHB_PATTERN_SIZE) {
		*pattern = (int32_t)fshb_get_u32(rec->val);
		*left = rec->val[4] != 0;
		*distance = bits_f32(fshb_get_u32(rec->val + 5));
		*altitude = bits_f32(fshb_get_u32(rec->val + 9));
	}
}

void fshb_rec_f64x2(const fshb_rec *rec, double *a, double *b) {
	*a = 0;
	*b = 0;
	if (rec->len >= 16) {
		*a = bits_f64(fshb_get_u64(rec->val));
		*b = bits_f64(fshb_get_u64(rec->val + 8));
	}
}

/* ---- link ---- */

void fshb_link_init(fshb_link *l, uint32_t session, fshb_send_fn send, fshb_msg_fn on_msg, void *ctx) {
	memset(l, 0, sizeof(*l));
	l->session = session;
	l->send = send;
	l->on_msg = on_msg;
	l->ctx = ctx;
}

static void pop_out(fshb_link *l) {
	fshb_out *o = l->head;
	if (!o) {
		return;
	}
	l->head = o->next;
	if (!l->head) {
		l->tail = NULL;
	}
	l->queued--;
	free(o->data);
	free(o);
	l->in_flight = false;
}

void fshb_link_free(fshb_link *l) {
	while (l->head) {
		pop_out(l);
	}
	free(l->rx_buf);
	l->rx_buf = NULL;
	l->rx_cap = l->rx_len = 0;
}

static void frame_header(fshb_link *l, uint8_t flags, uint16_t frag, uint16_t count, uint16_t plen, uint32_t seq,
                         uint32_t ack, uint32_t msg_id) {
	uint8_t *f = l->frame;
	memcpy(f, "FSHB", 4);
	f[4] = FSHB_FRAME_VERSION;
	f[5] = flags;
	fshb_put_u16(f + 6, frag);
	fshb_put_u16(f + 8, count);
	fshb_put_u16(f + 10, plen);
	fshb_put_u32(f + 12, l->session);
	fshb_put_u32(f + 16, seq);
	fshb_put_u32(f + 20, ack);
	fshb_put_u32(f + 24, msg_id);
}

/* (re)sends the current fragment of the head message */
static void send_current(fshb_link *l) {
	fshb_out *o = l->head;
	size_t off = (size_t)l->frag * FSHB_FRAME_PAYLOAD;
	size_t n = o->len - off;
	if (n > FSHB_FRAME_PAYLOAD) {
		n = FSHB_FRAME_PAYLOAD;
	}
	memset(l->frame, 0, sizeof(l->frame));
	frame_header(l, 0, l->frag, l->frag_count, (uint16_t)n, l->wait_seq, 0, l->cur_msg_id);
	memcpy(l->frame + FSHB_FRAME_HEADER, o->data + off, n);
	l->since = 0;
	l->tries++;
	l->send(l->ctx, l->frame);
}

/* starts the next fragment (or message) if nothing is in flight */
static void pump(fshb_link *l) {
	if (l->in_flight || !l->head) {
		return;
	}
	fshb_out *o = l->head;
	l->in_flight = true;
	l->cur_msg_id = ++l->next_msg_id;
	l->frag = 0;
	l->frag_count = (uint16_t)(o->len == 0 ? 1 : (o->len + FSHB_FRAME_PAYLOAD - 1) / FSHB_FRAME_PAYLOAD);
	l->wait_seq = ++l->tx_seq;
	l->tries = 0;
	send_current(l);
}

bool fshb_link_send(fshb_link *l, const uint8_t *msg, size_t len) {
	if (len > (size_t)FSHB_FRAME_PAYLOAD * 0xFFFF) {
		return false;
	}
	fshb_out *o = (fshb_out *)malloc(sizeof(fshb_out));
	if (!o) {
		return false;
	}
	o->data = (uint8_t *)malloc(len ? len : 1);
	if (!o->data) {
		free(o);
		return false;
	}
	memcpy(o->data, msg, len);
	o->len = len;
	o->next = NULL;
	/* drop the oldest queued message that is not in flight */
	if (l->queued >= FSHB_MAX_QUEUE) {
		fshb_out *prev = l->in_flight ? l->head : NULL;
		fshb_out *victim = prev ? prev->next : l->head;
		if (victim) {
			if (prev) {
				prev->next = victim->next;
			} else {
				l->head = victim->next;
			}
			if (l->tail == victim) {
				l->tail = prev;
			}
			l->queued--;
			free(victim->data);
			free(victim);
		}
	}
	if (l->tail) {
		l->tail->next = o;
	} else {
		l->head = o;
	}
	l->tail = o;
	l->queued++;
	pump(l);
	return true;
}

static void send_ack(fshb_link *l, uint32_t seq) {
	memset(l->frame, 0, FSHB_FRAME_HEADER);
	frame_header(l, FSHB_FLAG_ACK, 0, 0, 0, 0, seq, 0);
	memset(l->frame + FSHB_FRAME_HEADER, 0, FSHB_FRAME_PAYLOAD);
	l->send(l->ctx, l->frame);
}

static void rx_reset(fshb_link *l) {
	l->rx_active = false;
	l->rx_len = 0;
	l->rx_next = 0;
}

void fshb_link_receive(fshb_link *l, const uint8_t *f, size_t len) {
	if (len < FSHB_FRAME_HEADER || memcmp(f, "FSHB", 4) != 0 || f[4] != FSHB_FRAME_VERSION) {
		return;
	}
	uint8_t flags = f[5];
	uint16_t frag = fshb_get_u16(f + 6);
	uint16_t count = fshb_get_u16(f + 8);
	uint16_t plen = fshb_get_u16(f + 10);
	uint32_t session = fshb_get_u32(f + 12);
	uint32_t seq = fshb_get_u32(f + 16);
	uint32_t ack = fshb_get_u32(f + 20);
	uint32_t msg_id = fshb_get_u32(f + 24);

	if (flags & FSHB_FLAG_ACK) {
		if (l->in_flight && ack == l->wait_seq) {
			if (++l->frag >= l->frag_count) {
				pop_out(l);
				pump(l);
			} else {
				l->wait_seq = ++l->tx_seq;
				l->tries = 0;
				send_current(l);
			}
		}
		return;
	}

	if (plen > FSHB_FRAME_PAYLOAD || plen > len - FSHB_FRAME_HEADER || count == 0 || frag >= count) {
		return;
	}
	send_ack(l, seq);
	if (!l->have_rx || session != l->rx_session) {
		l->have_rx = true;
		l->rx_session = session;
		rx_reset(l);
	} else if (seq == l->last_rx_seq) {
		return; /* duplicate: our ACK was lost */
	}
	l->last_rx_seq = seq;

	if (frag == 0) {
		rx_reset(l);
		l->rx_active = true;
		l->rx_msg_id = msg_id;
	} else if (!l->rx_active || msg_id != l->rx_msg_id || frag != l->rx_next) {
		rx_reset(l);
		return;
	}
	if (l->rx_len + plen > l->rx_cap) {
		size_t cap = l->rx_cap ? l->rx_cap : FSHB_FRAME_PAYLOAD;
		while (cap < l->rx_len + plen) {
			cap *= 2;
		}
		uint8_t *b = (uint8_t *)realloc(l->rx_buf, cap);
		if (!b) {
			rx_reset(l);
			return;
		}
		l->rx_buf = b;
		l->rx_cap = cap;
	}
	memcpy(l->rx_buf + l->rx_len, f + FSHB_FRAME_HEADER, plen);
	l->rx_len += plen;
	l->rx_next++;
	if (l->rx_next == count) {
		size_t n = l->rx_len;
		rx_reset(l);
		l->on_msg(l->ctx, l->rx_buf, n);
	}
}

void fshb_link_tick(fshb_link *l, float dt) {
	if (!l->in_flight) {
		return;
	}
	l->since += dt;
	if (l->since < FSHB_RETRY_SECONDS) {
		return;
	}
	if (l->tries >= FSHB_MAX_TRIES) {
		pop_out(l); /* peer not listening: drop it */
		pump(l);
		return;
	}
	send_current(l);
}
