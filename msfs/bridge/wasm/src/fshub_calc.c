/*
 * fshub bridge: calculator code and watches. See fshub_calc.h.
 */
#include "fshub_calc.h"

#include <math.h>
#include <stdlib.h>
#include <string.h>

void fshb_calc_init(fshb_calc *c, fshb_eval_fn eval, void *ctx) {
	memset(c, 0, sizeof(*c));
	c->eval = eval;
	c->ctx = ctx;
}

static void watch_free(fshb_watch *w) {
	free(w->code);
	free(w->cur_str);
	free(w->last_str);
	memset(w, 0, sizeof(*w));
}

void fshb_calc_watch_clear(fshb_calc *c) {
	for (int i = 0; i < c->n; i++) {
		watch_free(&c->w[i]);
	}
	c->n = 0;
}

void fshb_calc_free(fshb_calc *c) {
	fshb_calc_watch_clear(c);
	free(c->w);
	c->w = NULL;
	c->cap = 0;
}

/* NUL-terminated copy of a CALC_CODE value; NULL when empty, too long or out
 * of memory */
static char *code_dup(const fshb_rec *rec) {
	if (rec->len == 0 || rec->len > FSHB_CALC_MAX_CODE) {
		return NULL;
	}
	return fshb_rec_strdup(rec);
}

bool fshb_calc_exec(fshb_calc *c, fshb_reader *r, fshb_writer *out) {
	/* records may come in any order: find REQUEST_ID and CALC_KIND first */
	fshb_reader scan = *r;
	fshb_rec rec;
	bool has_id = false;
	int64_t id = 0;
	uint8_t kind = FSHB_CALC_NUMBER;
	while (fshb_r_next(&scan, &rec)) {
		if (rec.tag == FSHB_TAG_REQUEST_ID) {
			id = fshb_rec_i64(&rec);
			has_id = true;
		} else if (rec.tag == FSHB_TAG_CALC_KIND) {
			kind = fshb_rec_u8(&rec);
		}
	}
	bool ok = !scan.bad;
	bool ran = false;
	double num = 0;
	char str[FSHB_CALC_MAX_STRING + 1];
	str[0] = 0;
	while (fshb_r_next(r, &rec)) {
		if (rec.tag != FSHB_TAG_CALC_CODE) {
			continue;
		}
		char *code = code_dup(&rec);
		if (!code) {
			ok = false;
			continue;
		}
		num = 0;
		str[0] = 0;
		if (!c->eval(c->ctx, code, &num, kind == FSHB_CALC_STRING ? str : NULL, sizeof(str))) {
			ok = false;
		}
		ran = true;
		free(code);
	}
	if (!ran) {
		ok = false;
	}
	if (!has_id) {
		return false;
	}
	fshb_w_msg(out, FSHB_MSG_CALC_RESULT);
	fshb_w_i64(out, FSHB_TAG_REQUEST_ID, id);
	fshb_w_u8(out, FSHB_TAG_STATUS, ok ? FSHB_STATUS_OK : FSHB_STATUS_ERROR);
	if (ok && kind == FSHB_CALC_NUMBER) {
		fshb_w_f64(out, FSHB_TAG_CALC_NUMBER, num);
	} else if (ok && kind == FSHB_CALC_STRING) {
		fshb_w_bytes(out, FSHB_TAG_CALC_STRING, str, strlen(str));
	}
	return true;
}

static fshb_watch *find_watch(fshb_calc *c, uint32_t id) {
	for (int i = 0; i < c->n; i++) {
		if (c->w[i].id == id) {
			return &c->w[i];
		}
	}
	return NULL;
}

static void remove_watch(fshb_calc *c, uint32_t id) {
	fshb_watch *w = find_watch(c, id);
	if (!w) {
		return;
	}
	watch_free(w);
	int i = (int)(w - c->w);
	if (i != c->n - 1) {
		c->w[i] = c->w[c->n - 1];
		memset(&c->w[c->n - 1], 0, sizeof(fshb_watch));
	}
	c->n--;
}

/* a slot for id: the existing watch (emptied) or a new one; NULL when full */
static fshb_watch *watch_slot(fshb_calc *c, uint32_t id) {
	fshb_watch *w = find_watch(c, id);
	if (w) {
		watch_free(w);
		w->id = id;
		return w;
	}
	if (c->n >= FSHB_MAX_WATCHES) {
		return NULL;
	}
	if (c->n == c->cap) {
		int cap = c->cap ? c->cap * 2 : 16;
		if (cap > FSHB_MAX_WATCHES) {
			cap = FSHB_MAX_WATCHES;
		}
		fshb_watch *nw = (fshb_watch *)realloc(c->w, (size_t)cap * sizeof(fshb_watch));
		if (!nw) {
			return NULL;
		}
		c->w = nw;
		c->cap = cap;
	}
	w = &c->w[c->n++];
	memset(w, 0, sizeof(*w));
	w->id = id;
	return w;
}

bool fshb_calc_watch_set(fshb_calc *c, fshb_reader *r) {
	bool ok = true;
	fshb_rec rec;
	while (fshb_r_next(r, &rec)) {
		if (rec.tag != FSHB_TAG_WATCH) {
			continue;
		}
		fshb_reader sub;
		fshb_rec f;
		bool has_id = false;
		uint32_t id = 0;
		uint8_t kind = FSHB_CALC_NUMBER;
		double eps = 0;
		fshb_rec code_rec;
		bool has_code = false;
		fshb_r_sub(&sub, &rec);
		while (fshb_r_next(&sub, &f)) {
			switch (f.tag) {
			case FSHB_TAG_WATCH_ID:
				id = fshb_rec_u32(&f);
				has_id = true;
				break;
			case FSHB_TAG_CALC_CODE:
				code_rec = f;
				has_code = true;
				break;
			case FSHB_TAG_CALC_KIND:
				kind = fshb_rec_u8(&f);
				break;
			case FSHB_TAG_WATCH_EPSILON:
				eps = fshb_rec_f64(&f);
				break;
			default:
				break;
			}
		}
		if (sub.bad || !has_id) {
			ok = false;
			continue;
		}
		if (!has_code) {
			remove_watch(c, id);
			continue;
		}
		char *code = code_dup(&code_rec);
		if (!code || (kind != FSHB_CALC_NUMBER && kind != FSHB_CALC_STRING)) {
			free(code);
			remove_watch(c, id); /* the old code is no longer wanted either */
			ok = false;
			continue;
		}
		fshb_watch *w = watch_slot(c, id);
		if (!w) {
			free(code);
			ok = false;
			continue;
		}
		w->code = code;
		w->kind = kind;
		w->epsilon = eps < 0 ? -eps : eps;
		if (kind == FSHB_CALC_STRING) {
			w->cur_str = (char *)calloc(FSHB_CALC_MAX_STRING + 1, 1);
			w->last_str = (char *)calloc(FSHB_CALC_MAX_STRING + 1, 1);
			if (!w->cur_str || !w->last_str) {
				remove_watch(c, id);
				ok = false;
			}
		}
	}
	return ok && !r->bad;
}

void fshb_calc_tick(fshb_calc *c, float dt) {
	c->since += dt;
	if (c->since < FSHB_WATCH_PERIOD) {
		return;
	}
	c->since = 0;
	for (int i = 0; i < c->n; i++) {
		fshb_watch *w = &c->w[i];
		double num = 0;
		char str[FSHB_CALC_MAX_STRING + 1];
		str[0] = 0;
		/* a failed evaluation keeps the previous value */
		if (!c->eval(c->ctx, w->code, &num, w->kind == FSHB_CALC_STRING ? str : NULL, sizeof(str))) {
			continue;
		}
		w->have = true;
		w->cur_num = num;
		if (w->kind == FSHB_CALC_STRING) {
			memcpy(w->cur_str, str, sizeof(str));
		}
	}
}

static bool changed(const fshb_watch *w) {
	if (!w->have) {
		return false;
	}
	if (!w->sent) {
		return true;
	}
	if (w->kind == FSHB_CALC_STRING) {
		return strcmp(w->cur_str, w->last_str) != 0;
	}
	double a = w->cur_num, b = w->last_num;
	if (isnan(a) || isnan(b)) {
		return isnan(a) != isnan(b);
	}
	return fabs(a - b) > w->epsilon;
}

bool fshb_calc_values(fshb_calc *c, fshb_writer *out) {
	bool any = false;
	for (int i = 0; i < c->n; i++) {
		fshb_watch *w = &c->w[i];
		if (!changed(w)) {
			continue;
		}
		if (!any) {
			fshb_w_msg(out, FSHB_MSG_WATCH_VALUES);
			any = true;
		}
		size_t mark = fshb_w_open(out, FSHB_TAG_WATCH_VALUE);
		fshb_w_u32(out, FSHB_TAG_WATCH_ID, w->id);
		if (w->kind == FSHB_CALC_STRING) {
			fshb_w_bytes(out, FSHB_TAG_CALC_STRING, w->cur_str, strlen(w->cur_str));
			memcpy(w->last_str, w->cur_str, FSHB_CALC_MAX_STRING + 1);
		} else {
			fshb_w_f64(out, FSHB_TAG_CALC_NUMBER, w->cur_num);
			w->last_num = w->cur_num;
		}
		fshb_w_close(out, mark);
		w->sent = true;
	}
	return any;
}
